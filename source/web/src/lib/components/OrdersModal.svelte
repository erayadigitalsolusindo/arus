<script lang="ts">
  // Dialog kasir: pesanan terbuka di outlet aktif (Mode Restoran), dari semua perangkat. Batal wajib beralasan.
  import { onMount } from 'svelte';
  import Modal from '#lib/components/Modal.svelte';
  import { can } from '#lib/auth/session.svelte.ts';
  import { focusOnMount } from '#lib/focus.ts';
  import { t, formatDateTime } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';
  import { orders, type Order } from '#lib/orders/api.ts';

  let { busy, onopen, onclose }: { busy: boolean; onopen: (id: string) => void; onclose: () => void } = $props();

  let list = $state.raw<Order[] | null>(null); // null = belum termuat
  let error = $state('');
  let cancelling = $state('');
  let reason = $state('');
  let saving = $state(false);

  async function load() {
    error = '';
    try {
      list = await orders.list();
    } catch (e) {
      error = errorMessage(e);
    }
  }
  onMount(load);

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

<Modal title={t('pos.orders.title')} wide {onclose}>
  <div class="mb-3 flex items-center justify-between gap-3">
    <p class="text-[12px] text-[var(--text-tertiary)]">{t('pos.orders.listHint')}</p>
    <button type="button" class="btn btn-sm shrink-0" onclick={load}><i class="icon-refresh-cw me-1"></i>{t('pos.refresh')}</button>
  </div>
  {#if error}<p role="alert" class="mb-3 text-[13px] text-[var(--color-danger-600)]">{error}</p>{/if}
  {#if list?.length}
    <ul class="divide-y divide-[var(--border-subtle)] rounded-lg border border-[var(--border-subtle)]">
      {#each list as o (o.id)}
        <li class="p-3">
          <div class="flex flex-wrap items-center gap-3">
            <span class="grid h-11 min-w-11 shrink-0 place-items-center rounded-md bg-[var(--color-primary-600)] px-2 text-[17px] font-extrabold tabular-nums text-white">{o.queue_no}</span>
            <div class="min-w-0 grow leading-tight">
              <div class="truncate text-[13.5px] font-bold">{o.label || t('pos.orders.no', { no: o.queue_no })}</div>
              <div class="text-[12px] text-[var(--text-secondary)]">{t(`pos.orders.${o.service_type}`)} · {t('pos.pendingLines', { count: o.line_count })} · {formatDateTime(new Date(o.created_at), { dateStyle: 'short', timeStyle: 'short' })}</div>
            </div>
            <button type="button" class="btn btn-primary btn-sm" disabled={busy} onclick={() => onopen(o.id)}>{t('pos.pendingOpen')}</button>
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
