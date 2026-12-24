<script lang="ts">
  import { t, formatNumber, formatCurrency } from '#lib/i18n/index.ts';
  import { formatDateTime } from '#lib/i18n/index.ts';
  import { session } from '#lib/auth/session.svelte.ts';
  import { LiveSales } from '#lib/live/sales.svelte.ts';
  import LiveStore from '#lib/live/store/LiveStore.svelte';

  const live = new LiveSales();

  // Outlet aktif berubah (atau komponen dibuka) → sambung ulang.
  $effect(() => {
    void session.outlet?.id;
    live.stop();
    live.clear();
    live.start();
    return () => live.stop();
  });

  const rp = (n: number) => formatCurrency(n, { minimumFractionDigits: 0, maximumFractionDigits: 0 });
  const num = (s: string | undefined) => Number(s ?? 0);

  const d = $derived(live.data);

  // Layar penuh untuk dipajang di TV/monitor toko.
  let root = $state<HTMLElement>();
  let full = $state(false);
  const toggleFull = () => void (document.fullscreenElement ? document.exitFullscreen() : root?.requestFullscreen())?.catch(() => {});

  // Pembanding: kemarin sampai jam yang sama.
  const delta = $derived.by(() => {
    if (!d) return null;
    const y = num(d.yesterday.total);
    if (y <= 0) return { none: true as const };
    const pct = ((num(d.sales.total) - y) / y) * 100;
    return { none: false as const, pct, up: pct >= 0 };
  });

  // Grafik per jam: tampilkan jam kerja wajar, melebar bila ada penjualan di luar itu.
  const hourNow = $derived.by(() => {
    if (!d) return -1;
    return Number(new Intl.DateTimeFormat('en-GB', { hour: '2-digit', hour12: false, timeZone: d.timezone }).format(new Date(d.as_of))) % 24;
  });
  const bars = $derived.by(() => {
    if (!d) return [];
    const active = d.hours.filter((h) => h.count > 0).map((h) => h.hour);
    const from = Math.min(7, ...active);
    const to = Math.max(21, hourNow, ...active);
    const max = Math.max(1, ...d.hours.map((h) => num(h.total)));
    return d.hours.slice(from, to + 1).map((h) => ({ ...h, pct: (num(h.total) / max) * 100 }));
  });

  const RECENT_SHOWN = 6; // server mengirim 10 untuk animasi toko

  type Row = { name: string; value: string; pct: number };
  const ranked = (rows: { name: string; n: number; value: string }[]): Row[] => {
    const max = Math.max(1e-9, ...rows.map((r) => r.n));
    return rows.map((r) => ({ name: r.name, value: r.value, pct: (r.n / max) * 100 }));
  };
  const topItems = $derived(ranked((d?.top_items ?? []).map((i) => ({ name: i.name, n: num(i.qty), value: `${formatNumber(num(i.qty), { maximumFractionDigits: 3 })} ${i.unit}` }))));
  const methods = $derived.by(() => {
    const rows = (d?.methods ?? []).map((m) => ({ name: m.name, n: num(m.total), value: rp(num(m.total)) }));
    const credit = num(d?.receivable);
    if (credit > 0) rows.push({ name: t('dashboard.live.receivable'), n: credit, value: rp(credit) });
    return ranked(rows.sort((a, b) => b.n - a.n).slice(0, 5));
  });

  // Nota yang baru muncul (setelah muat pertama) berkedip sebentar.
  let seen = new Set<string>();
  let primed = false;
  let fresh = $state(new Set<string>());
  $effect(() => {
    if (!d) {
      primed = false;
      return;
    }
    const incoming = d.recent.map((r) => r.id).filter((id) => !seen.has(id));
    d.recent.forEach((r) => seen.add(r.id));
    if (!primed) {
      primed = true;
      return;
    }
    if (incoming.length) {
      fresh = new Set(incoming);
      const timer = setTimeout(() => (fresh = new Set()), 2500);
      return () => clearTimeout(timer);
    }
  });

  const time = (iso: string) => formatDateTime(iso, { hour: '2-digit', minute: '2-digit', second: '2-digit', timeZone: d?.timezone });
  const statusKey = $derived(live.status === 'live' ? 'dashboard.live.statusLive' : live.status === 'offline' ? 'dashboard.live.statusOffline' : 'dashboard.live.statusConnecting');
</script>

{#snippet ranking(title: string, rows: Row[])}
  <article class="surface-card p-4 min-w-0">
    <h3 class="text-[12.5px] font-semibold mb-3">{title}</h3>
    {#if rows.length === 0}
      <p class="text-[12.5px] u-color-text-tertiary py-6 text-center">{d ? t('dashboard.live.empty') : ''}</p>
    {:else}
      <ul class="space-y-2.5">
        {#each rows as r, i (i)}
          <li>
            <div class="flex items-baseline justify-between gap-3 text-[12px]">
              <span class="truncate">{r.name}</span>
              <span class="font-bold tabular-nums shrink-0">{r.value}</span>
            </div>
            <div class="h-1.5 mt-1 rounded-full bg-[var(--surface-sunken)] overflow-hidden">
              <div class="h-full rounded-full bg-[var(--color-primary-500)] transition-[width] duration-500" style="width:{r.pct}%"></div>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  </article>
{/snippet}

<svelte:document onfullscreenchange={() => (full = !!root && document.fullscreenElement === root)} />

<section bind:this={root} class="live-root space-y-4" aria-label={t('dashboard.live.title')}>
  <div class="flex flex-wrap items-center justify-between gap-2">
    <div class="flex items-center gap-2.5">
      <h2 class="font-display font-bold text-[15px]">{t('dashboard.live.title')}</h2>
      <span class="inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[10.5px] font-bold tracking-wide {live.status === 'live' ? 'badge-solid-success' : live.status === 'offline' ? 'badge-solid-danger' : 'badge-solid-warning'}" role="status">
        <span class="size-1.5 rounded-full bg-current {live.status === 'live' ? 'live-dot' : ''}"></span>{t(statusKey)}
      </span>
    </div>
    <p class="text-[11.5px] u-color-text-tertiary">
      {t('dashboard.live.subtitle', { outlet: session.outlet?.name ?? '' })}
      {#if d}· {t('dashboard.live.updated', { time: time(d.as_of) })}{/if}
    </p>
  </div>

  {#if live.failed}
    <p class="text-[12px] px-3 py-2 rounded-lg bg-[var(--surface-sunken)] border border-[var(--border-subtle)]" role="alert">{t('dashboard.live.failed')}</p>
  {/if}

  <LiveStore data={d} outlet={session.outlet?.name ?? ''}>
    {#snippet comparison()}
      <p class="text-[11.5px] mt-1 font-semibold {delta === null || delta.none ? 'text-[#5d586b]' : delta.up ? 'text-[#15803d]' : 'text-[#dc2626]'}">
        {#if delta === null}&nbsp;
        {:else if delta.none}{t('dashboard.live.noBaseline')}
        {:else}{delta.up ? '▲' : '▼'} {formatNumber(Math.abs(delta.pct), { maximumFractionDigits: 1 })}% {t('dashboard.live.vsYesterday')}{/if}
      </p>
    {/snippet}
    {#snippet actions()}
      {#if document.fullscreenEnabled}
        <button type="button" class="grid place-items-center size-9 rounded-full bg-[#fff] text-[#1d1a26] cursor-pointer" onclick={toggleFull} aria-label={t(full ? 'dashboard.live.exitFullscreen' : 'dashboard.live.fullscreen')} title={t(full ? 'dashboard.live.exitFullscreen' : 'dashboard.live.fullscreen')}>
          <svg class="size-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={full ? 'M9 3v6H3M15 3v6h6M9 21v-6H3M15 21v-6h6' : 'M3 9V3h6M21 9V3h-6M3 15v6h6M21 15v6h-6'} /></svg>
        </button>
      {/if}
    {/snippet}
  </LiveStore>

  <div class="bento-grid">
    <div class="col-span-12 lg:col-span-7 flex flex-col gap-4 min-w-0">
    <article class="surface-card p-4 flex-1 flex flex-col">
      <h3 class="text-[12.5px] font-semibold mb-3">{t('dashboard.live.perHour')}</h3>
      <div class="bars flex items-stretch gap-1 flex-1" role="img" aria-label={t('dashboard.live.perHour')}>
        {#each bars as b (b.hour)}
          <div class="flex-1 min-w-0 flex flex-col items-center gap-1" title="{String(b.hour).padStart(2, '0')}:00 · {rp(num(b.total))} · {t('dashboard.live.receipts')} {b.count}">
            <div class="w-full flex-1 relative"><div class="absolute inset-x-0 bottom-0 rounded-t-sm transition-[height] duration-500 {b.hour === hourNow ? 'bg-[var(--color-primary-500)]' : 'bg-[var(--color-primary-300,#93c5fd)]'} {b.count === 0 ? 'opacity-25' : ''}" style="height:{Math.max(b.count > 0 ? 3 : 1, b.pct)}%"></div></div>
            <span class="text-[9.5px] tabular-nums {b.hour === hourNow ? 'font-bold' : 'u-color-text-tertiary'}">{String(b.hour).padStart(2, '0')}</span>
          </div>
        {/each}
      </div>
    </article>
      <div class="grid sm:grid-cols-2 gap-4">
        {@render ranking(t('dashboard.live.topItems'), topItems)}
        {@render ranking(t('dashboard.live.methods'), methods)}
      </div>
    </div>

    <article class="surface-card col-span-12 lg:col-span-5 p-4 flex flex-col">
      <h3 class="text-[12.5px] font-semibold mb-3">{t('dashboard.live.recent')}</h3>
      {#if !d || d.recent.length === 0}
        <p class="text-[12.5px] u-color-text-tertiary py-6 text-center">{d ? t('dashboard.live.empty') : ''}</p>
      {:else}
        <ul class="divide-y divide-[var(--border-subtle)] flex-1 flex flex-col">
          {#each d.recent.slice(0, RECENT_SHOWN) as r (r.id)}
            <li class="flex-1 flex items-center justify-between gap-3 py-2 px-1 rounded {fresh.has(r.id) ? 'live-fresh' : ''}">
              <div class="min-w-0">
                <p class="text-[12.5px] font-semibold truncate">{r.doc_no}</p>
                <p class="text-[11px] u-color-text-tertiary truncate">{time(r.created_at)} · {r.cashier} · {r.member || t('dashboard.live.walkIn')} · {t('dashboard.live.lines', { count: r.line_count })}</p>
              </div>
              <span class="text-[13px] font-bold tabular-nums shrink-0">{rp(num(r.total))}</span>
            </li>
          {/each}
        </ul>
      {/if}
    </article>
  </div>
</section>

<style>
  .live-root:fullscreen {
    background: var(--surface-base, var(--surface-sunken));
    padding: 20px;
    overflow: auto;
  }
  .bars {
    min-height: 150px;
  }
  .live-dot {
    animation: live-pulse 1.6s ease-in-out infinite;
  }
  .live-fresh {
    animation: live-flash 2.4s ease-out;
  }
  @keyframes live-pulse {
    50% {
      opacity: 0.3;
    }
  }
  @keyframes live-flash {
    from {
      background: color-mix(in srgb, var(--color-primary-500) 22%, transparent);
    }
    to {
      background: transparent;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .live-dot,
    .live-fresh {
      animation: none;
    }
  }
</style>
