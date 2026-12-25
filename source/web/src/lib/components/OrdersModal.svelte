<script lang="ts">
  // Dialog kasir Mode Restoran: meja per area dan pesanan terbuka di outlet aktif, dari semua perangkat. Batal wajib beralasan.
  // mode: open = buka/mulai pesanan; move = pilih meja kosong; merge = pilih pesanan tujuan.
  import Modal from '#lib/components/Modal.svelte';
  import { can } from '#lib/auth/session.svelte.ts';
  import { focusOnMount } from '#lib/focus.ts';
  import { t, formatCurrency, formatDateTime } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';
  import type { FnbTable } from '#lib/outlets/api.ts';
  import { loadFloor, orders, type Order } from '#lib/orders/api.ts';

  let {
    busy,
    mode,
    current,
    refresh,
    onopen,
    ontable,
    onclose
  }: { busy: boolean; mode: 'open' | 'move' | 'merge'; current: { id: string; title: string } | null; /** berubah = muat ulang */ refresh: number; onopen: (o: Order) => void; ontable: (x: FnbTable) => void; onclose: () => void } = $props();

  let floor = $state.raw<Awaited<ReturnType<typeof loadFloor>> | null>(null); // null = belum termuat
  let tab = $state<'tables' | 'list'>('tables');
  const list = $derived(floor?.orders);
  const at = $derived(new Map(floor?.orders.map((o) => [o.table_id, o])));
  const loose = $derived(mode === 'move' ? [] : (list?.filter((o) => !o.table_id) ?? []));
  let error = $state('');
  let cancelling = $state('');
  let reason = $state('');
  let saving = $state(false);

  async function load() {
    error = '';
    try {
      floor = await loadFloor();
    } catch (e) {
      error = errorMessage(e);
    }
  }
  $effect(() => {
    void refresh;
    void load();
    const timer = setInterval(load, 15_000); // perangkat lain juga membuka dan membayar meja
    return () => clearInterval(timer);
  });

  async function cancel(e: SubmitEvent) {
    e.preventDefault();
    if (saving || reason.trim().length < 3) return;
    saving = true;
    let failed = '';
    try {
      await orders.cancel(cancelling, reason.trim());
      cancelling = '';
    } catch (err) {
      failed = errorMessage(err);
    } finally {
      saving = false;
    }
    await load();
    if (failed) error = failed;
  }
</script>

{#snippet card(title: string, o: Order | undefined, disabled: boolean, onclick: () => void)}
  <button
    type="button"
    class="flex min-h-[84px] flex-col items-start gap-0.5 rounded-lg border-2 p-2.5 text-start transition-colors enabled:hover:border-[var(--color-primary-500)] disabled:opacity-50 {o ? 'border-[var(--color-warning-500)] bg-[color-mix(in_oklab,var(--color-warning-500)_14%,transparent)]' : 'border-[var(--border-default)]'}"
    disabled={busy || disabled}
    {onclick}
  >
    <span class="w-full truncate text-[14.5px] font-bold">{title}</span>
    {#if o}
      <span class="text-[13.5px] font-bold tabular-nums">{o.total ? formatCurrency(Number(o.total)) : '–'}</span>
      <span class="w-full truncate text-[11.5px] text-[var(--text-secondary)]">{[t('pos.orders.no', { no: o.queue_no }), o.label, formatDateTime(new Date(o.created_at), { timeStyle: 'short' })].filter(Boolean).join(' · ')}</span>
    {:else}
      <span class="text-[12.5px] text-[var(--color-success-600)]">{t('pos.orders.free')}</span>
    {/if}
  </button>
{/snippet}

<Modal title={t(mode === 'move' ? 'pos.orders.move' : mode === 'merge' ? 'pos.orders.mergeTitle' : 'pos.orders.button')} wide {onclose}>
  {#if mode === 'open'}
    <div class="mb-3 grid grid-cols-2 gap-2">
      {#each ['tables', 'list'] as const as id (id)}
        <button type="button" class="h-11 rounded-md border text-[13px] font-semibold {tab === id ? 'border-[var(--color-primary-500)] bg-[color-mix(in_oklab,var(--color-primary-500)_9%,transparent)]' : 'border-[var(--border-default)]'}" aria-pressed={tab === id} onclick={() => (tab = id)}>
          {t(`pos.orders.${id}`)}{id === 'list' && list?.length ? ` (${list.length})` : ''}
        </button>
      {/each}
    </div>
  {/if}
  <div class="mb-3 flex items-center justify-between gap-3">
    <p class="text-[12px] text-[var(--text-tertiary)]">{mode === 'open' ? t(tab === 'tables' ? 'pos.orders.tableHint' : 'pos.orders.listHint') : t(`pos.orders.${mode}Hint`, { order: current?.title ?? '' })}</p>
    <button type="button" class="btn btn-sm shrink-0" onclick={load}><i class="icon-refresh-cw me-1"></i>{t('pos.refresh')}</button>
  </div>
  {#if error}<p role="alert" class="mb-3 text-[13px] text-[var(--color-danger-600)]">{error}</p>{/if}
  {#if floor && (mode !== 'open' || tab === 'tables')}
    {#if mode === 'merge' && floor.orders.every((o) => o.id === current?.id)}
      <p class="py-8 text-center text-[13px] text-[var(--text-tertiary)]">{t('pos.orders.mergeEmpty')}</p>
    {:else}
      <div class="space-y-4">
        {#each floor.areas as [area, tables] (area)}
          {@const shown = mode === 'merge' ? tables.filter((x) => at.has(x.id)) : tables}
          {#if shown.length}
            <section>
              {#if area || floor.areas.length > 1}<h3 class="mb-1.5 text-[12px] font-bold uppercase tracking-wide text-[var(--text-secondary)]">{area || t('pos.orders.otherArea')}</h3>{/if}
              <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
                {#each shown as x (x.id)}
                  {@const o = at.get(x.id)}
                  {@render card(x.name, o, mode === 'move' ? !!o : mode === 'merge' && o?.id === current?.id, () => (o ? onopen(o) : ontable(x)))}
                {/each}
              </div>
            </section>
          {/if}
        {:else}
          {#if mode !== 'merge'}
            <p class="py-4 text-center text-[13px] text-[var(--text-tertiary)]">{t('pos.orders.noTables')}{#if can('outlets', 'update')}<a href="/tables" class="ms-1 font-semibold text-[var(--color-primary-600)] underline">{t('pos.orders.manage')}</a>{/if}</p>
          {/if}
        {/each}
        {#if loose.length}
          <section>
            <h3 class="mb-1.5 text-[12px] font-bold uppercase tracking-wide text-[var(--text-secondary)]">{t('pos.orders.noTable')}</h3>
            <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
              {#each loose as o (o.id)}
                {@render card(t(`pos.orders.${o.service_type}`), o, mode === 'merge' && o.id === current?.id, () => onopen(o))}
              {/each}
            </div>
          </section>
        {/if}
      </div>
    {/if}
  {:else if list?.length}
    <ul class="divide-y divide-[var(--border-subtle)] rounded-lg border border-[var(--border-subtle)]">
      {#each list as o (o.id)}
        <li class="p-3">
          <div class="flex flex-wrap items-center gap-3">
            <span class="grid h-11 min-w-11 shrink-0 place-items-center rounded-md bg-[var(--color-primary-600)] px-2 text-[17px] font-extrabold tabular-nums text-white">{o.queue_no}</span>
            <div class="min-w-0 grow leading-tight">
              <div class="truncate text-[13.5px] font-bold">{[o.table_name, o.label].filter(Boolean).join(' · ') || t('pos.orders.no', { no: o.queue_no })}</div>
              <div class="text-[12px] text-[var(--text-secondary)]">{t(`pos.orders.${o.service_type}`)} · {t('pos.pendingLines', { count: o.line_count })}{o.total ? ` · ${formatCurrency(Number(o.total))}` : ''} · {formatDateTime(new Date(o.created_at), { dateStyle: 'short', timeStyle: 'short' })}</div>
            </div>
            <button type="button" class="btn btn-primary btn-sm" disabled={busy} onclick={() => onopen(o)}>{t('pos.pendingOpen')}</button>
            {#if can('sales_orders', 'delete')}
              <button type="button" class="btn btn-sm" aria-expanded={cancelling === o.id} onclick={() => ((cancelling = cancelling === o.id ? '' : o.id), (reason = ''))}>{t('pos.orders.cancel')}</button>
            {/if}
          </div>
          {#if cancelling === o.id}
            <form class="mt-3 flex gap-2" onsubmit={cancel}>
              <input class="h-10 min-w-0 grow rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-2 text-[13px]" maxlength="200" bind:value={reason} aria-label={t('pos.orders.reason')} placeholder={t('pos.orders.reason')} use:focusOnMount />
              <button type="submit" class="btn btn-danger btn-sm" disabled={saving || reason.trim().length < 3}>{t('pos.orders.cancelConfirm')}</button>
            </form>
          {/if}
        </li>
      {/each}
    </ul>
  {:else if list}
    <p class="py-8 text-center text-[13px] text-[var(--text-tertiary)]">{t('pos.orders.empty')}</p>
  {:else if !error}
    <p class="py-8 text-center text-[13px] text-[var(--text-tertiary)]">{t('pos.loading')}</p>
  {/if}
</Modal>
