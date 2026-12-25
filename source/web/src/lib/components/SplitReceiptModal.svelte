<script lang="ts">
  // Struk per nama dari nota yang sudah lunas (FR-RES-10): hanya mencetak, notanya tidak berubah.
  import { onMount } from 'svelte';
  import Modal from '#lib/components/Modal.svelte';
  import SplitAssign from '#lib/components/SplitAssign.svelte';
  import type { Division } from '#lib/orders/api.ts';
  import { printErrorMessage, printReceipts } from '#lib/pos/receipt.ts';
  import { sales, type Sale } from '#lib/sales/api.ts';
  import { ApiError } from '#lib/api/client.ts';
  import { errorMessage, fieldMessage } from '#lib/i18n/errors.ts';
  import { t } from '#lib/i18n/index.ts';

  let { id, onclose }: { id: string; onclose: () => void } = $props();

  let sale = $state.raw<Sale | null>(null);
  let value = $state.raw<Division>({ names: [], bills: [], payers: {} });
  let printing = $state(false);
  let error = $state('');
  // Nota dari split bill: barisnya sudah per nama, jadi langsung dicetak dengan pembagian yang tersimpan.
  const saved = $derived([...new Set(sale?.lines.flatMap((l) => (l.payer ? [l.payer] : [])))]);
  const items = $derived(sale?.lines.map((l, i) => ({ key: String(i + 1), name: l.name, detail: l.options?.map((o) => o.name).join(', ') ?? '', qty: l.qty, amount: l.line_total })) ?? []);
  const text = (e: unknown) => (e instanceof ApiError && e.code === 'VALIDATION' ? (fieldMessage(Object.values(e.fields)[0]) ?? errorMessage(e)) : '');

  onMount(async () => {
    try {
      sale = (await sales.receipt(id)).sale;
    } catch (e) {
      error = errorMessage(e);
    }
  });
  async function print() {
    printing = true;
    error = '';
    try {
      const lines = Object.entries(value.payers).map(([k, payers]) => ({ position: Number(k), payers }));
      await printReceipts(await sales.splitReceipts(id, saved.length ? {} : { names: value.names, lines }));
    } catch (e) {
      error = text(e) || printErrorMessage(e);
    } finally {
      printing = false;
    }
  }
</script>

<Modal title={t('pos.split.receiptsTitle', { doc: sale?.doc_no ?? '' })} full {onclose}>
  <div class="space-y-3">
    <p class="text-[12.5px] text-[var(--text-secondary)]">{t('pos.split.receiptsHint')}</p>
    {#if sale}
      {#if saved.length}
        <p class="text-[13.5px] font-semibold">{t('pos.split.receiptsSaved', { names: saved.join(', ') })}</p>
      {:else}
        <SplitAssign {items} {value} hint={t('pos.split.noNamesOrder')} onchange={(v) => (value = v)} />
      {/if}
    {:else if !error}
      <p class="py-8 text-center text-[13px] text-[var(--text-tertiary)]">{t('pos.loading')}</p>
    {/if}
    {#if error}<p role="alert" class="text-[13px] text-[var(--color-danger-600)]">{error}</p>{/if}
    <div class="flex justify-end gap-2">
      <button type="button" class="btn min-h-11" onclick={onclose}>{t('common.close')}</button>
      <button type="button" class="btn btn-primary min-h-11" disabled={!sale || printing || (!saved.length && !value.names.length)} onclick={print}><i class="icon-printer me-1.5"></i>{printing ? t('pos.split.printing') : t('pos.split.print')}</button>
    </div>
  </div>
</Modal>
