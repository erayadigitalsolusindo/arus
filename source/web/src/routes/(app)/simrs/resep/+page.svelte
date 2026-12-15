<script lang="ts">
  import { onMount, onDestroy } from 'svelte';
  import { resep, type Resep, type ResepStatus } from '#lib/resep/api.ts';
  import { can } from '#lib/auth/session.svelte.ts';
  import { t, formatDateTime } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';
  import ErrorAlert from '#lib/components/ErrorAlert.svelte';

  const canApprove = $derived(can('simrs_resep', 'approve'));

  let status = $state<ResepStatus>('menunggu');
  let rows = $state<Resep[]>([]);
  let loading = $state(true);
  let loadError = $state('');
  let notice = $state('');
  let busy = $state<string | null>(null); // id resep yang sedang diproses
  let live = $state<'connecting' | 'live' | 'offline'>('connecting');

  async function load() {
    loading = true;
    loadError = '';
    try {
      const res = await resep.list(status);
      rows = res.data;
    } catch (err) {
      loadError = errorMessage(err);
    } finally {
      loading = false;
    }
  }

  function pick(s: ResepStatus) {
    status = s;
    void load();
  }

  async function serahkan(r: Resep) {
    if (!confirm(t('resep.confirmSubmit', { patient: r.pasien_nama, bucket: r.bucket }))) return;
    busy = r.id;
    try {
      const hasil = await resep.serahkan(r.id);
      notice = t('resep.submitDone', { patient: r.pasien_nama, doc: hasil.issue_nomor });
      await load();
    } catch (err) {
      loadError = errorMessage(err);
    } finally {
      busy = null;
    }
  }

  async function tolak(r: Resep) {
    if (!confirm(t('resep.confirmReject', { patient: r.pasien_nama }))) return;
    const alasan = prompt(t('resep.rejectReasonLabel')) ?? '';
    busy = r.id;
    try {
      await resep.tolak(r.id, alasan);
      notice = t('resep.rejectDone', { patient: r.pasien_nama });
      await load();
    } catch (err) {
      loadError = errorMessage(err);
    } finally {
      busy = null;
    }
  }

  // SSE sinyal "ada perubahan" (pola sama dengan #lib/live/sales.svelte.ts, disederhanakan untuk satu halaman).
  let ctl: AbortController | null = null;
  let stop = false;
  async function streamLoop() {
    let delay = 1000;
    while (!stop) {
      ctl = new AbortController();
      try {
        const res = await resep.stream(ctl.signal);
        const reader = res.body!.pipeThrough(new TextDecoderStream()).getReader();
        let buf = '';
        for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          buf += value;
          let i: number;
          while ((i = buf.indexOf('\n\n')) >= 0) {
            const block = buf.slice(0, i);
            buf = buf.slice(i + 2);
            if (block.includes('event: ready')) {
              live = 'live';
              delay = 1000;
            } else if (block.includes('event: resep')) {
              void load();
            }
          }
        }
        delay = 1000;
      } catch {
        if (stop) return;
        live = 'offline';
        await new Promise((r) => setTimeout(r, delay));
        delay = Math.min(delay * 2, 30_000);
      }
    }
  }

  onMount(() => {
    void load();
    void streamLoop();
  });
  onDestroy(() => {
    stop = true;
    ctl?.abort();
  });
</script>

<svelte:head><title>{t('resep.docTitle')}</title></svelte:head>

<div class="px-4 lg:px-6 py-3 border-b border-[var(--border-subtle)] bg-[var(--surface-sunken)]">
  <div class="flex flex-wrap items-center justify-between gap-2 max-w-[1600px] mx-auto">
    <h2 class="font-display font-bold text-[13px] tracking-wide uppercase">{t('resep.title')}</h2>
    <div class="flex items-center gap-1.5 text-[12px] font-medium">
      <a href="/dashboard" class="text-[var(--color-primary-600)]">{t('nav.dashboard')}</a>
      <span class="text-[var(--text-tertiary)]">/</span>
      <span class="text-[var(--text-tertiary)]">{t('resep.title')}</span>
    </div>
  </div>
</div>

<main class="p-4 lg:p-6 space-y-5 max-w-[1200px] mx-auto w-full">
  <div class="flex items-start justify-between gap-3 flex-wrap">
    <div>
      <h1 class="font-display font-bold text-[19px]">{t('resep.title')}</h1>
      <p class="text-[12.5px] mt-1 leading-relaxed text-[var(--text-tertiary)]">{t('resep.subtitle')}</p>
    </div>
    <span class="flex items-center gap-1.5 text-[11.5px] font-semibold rounded-full px-2.5 py-1 {live === 'live' ? 'badge-success' : 'badge-neutral'}">
      <i class="icon-circle text-[7px] {live === 'live' ? 'text-[var(--color-success-600,#16a34a)]' : 'text-[var(--text-tertiary)]'}"></i>
      {live === 'live' ? t('resep.live') : t('resep.offline')}
    </span>
  </div>

  {#if notice}
    <div role="status" class="flex items-center gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-success">
      <i class="icon-circle-check text-[14px] shrink-0"></i><span>{notice}</span>
      <button type="button" class="ms-auto" aria-label={t('common.close')} onclick={() => (notice = '')}><i class="icon-x text-[13px]"></i></button>
    </div>
  {/if}

  <div class="flex gap-1.5">
    {#each ['menunggu', 'diserahkan', 'ditolak'] as const as s (s)}
      <button type="button" class="btn !text-[12px] {status === s ? 'btn-primary' : ''}" onclick={() => pick(s)}>
        {t(`resep.tabs.${s}`)}
      </button>
    {/each}
  </div>

  {#if loadError}
    <ErrorAlert message={`${t('resep.loadFailed')} ${loadError}`} />
  {/if}

  <div class="surface-card !p-0 overflow-hidden">
    <div class="overflow-x-auto scroll-thin">
      <table class="w-full text-[12.5px] min-w-[860px]">
        <thead>
          <tr class="text-[11.5px] uppercase tracking-wide text-[var(--text-tertiary)] bg-[var(--surface-sunken)]">
            <th class="px-4 py-2.5 text-start font-semibold" scope="col">{t('resep.table.patient')}</th>
            <th class="px-4 py-2.5 text-start font-semibold" scope="col">{t('resep.table.doctor')}</th>
            <th class="px-4 py-2.5 text-start font-semibold" scope="col">{t('resep.table.class')}</th>
            <th class="px-4 py-2.5 text-start font-semibold" scope="col">{t('resep.table.drugs')}</th>
            <th class="px-4 py-2.5 text-start font-semibold" scope="col">{t('resep.table.time')}</th>
            {#if status === 'menunggu' && canApprove}
              <th class="px-4 py-2.5 text-end font-semibold" scope="col">{t('resep.table.actions')}</th>
            {/if}
          </tr>
        </thead>
        <tbody>
          {#each rows as r (r.id)}
            <tr class="border-t border-[var(--border-subtle)] align-top">
              <td class="px-4 py-3 font-semibold">{r.pasien_nama}</td>
              <td class="px-4 py-3">{r.dokter_nama || '—'}</td>
              <td class="px-4 py-3">
                <span class="badge-neutral rounded-full px-2 py-0.5 text-[11px]">{t(`resep.class.${r.kelas}`)}</span>
                <div class="text-[11px] text-[var(--text-tertiary)] mt-0.5">{r.bucket}</div>
              </td>
              <td class="px-4 py-3 min-w-0">
                {#each r.items as it (it.item_id)}
                  <div class="flex items-baseline gap-1.5 truncate">
                    <span class="font-semibold">{it.qty}×</span><span class="truncate">{it.nama_obat}</span>
                    {#if it.dosis}<span class="text-[11px] text-[var(--text-tertiary)]">({it.dosis})</span>{/if}
                  </div>
                {/each}
              </td>
              <td class="px-4 py-3 whitespace-nowrap">{formatDateTime(new Date(r.dibuat_pada))}</td>
              {#if status === 'menunggu' && canApprove}
                <td class="px-4 py-3 text-end whitespace-nowrap">
                  <div class="flex justify-end gap-1.5">
                    <button type="button" class="btn !text-[12px]" disabled={busy === r.id} onclick={() => tolak(r)}>
                      <i class="icon-x text-[13px]"></i>{t('resep.reject')}
                    </button>
                    <button type="button" class="btn btn-primary !text-[12px]" disabled={busy === r.id} onclick={() => serahkan(r)}>
                      <i class="icon-check text-[13px]"></i>{t('resep.submit')}
                    </button>
                  </div>
                </td>
              {/if}
            </tr>
          {:else}
            <tr><td colspan="6" class="px-4 py-8 text-center text-[var(--text-tertiary)]">{loading ? '…' : t('resep.empty')}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </div>
</main>
