<script lang="ts" module>
  export type CancelInput = { reason: string; approval: { user_id: string; pin: string } };
</script>

<script lang="ts">
  // Pembatalan yang butuh persetujuan (nota, pesanan, item pesanan): alasan + penyetuju (izin sale_edit) + PIN-nya.
  import { onMount } from 'svelte';
  import Modal from '#lib/components/Modal.svelte';
  import MoneyInput from '#lib/components/MoneyInput.svelte';
  import Select from '#lib/components/Select.svelte';
  import { approvals, type Approver } from '#lib/approval/api.ts';
  import { toMilli } from '#lib/pos/money.ts';
  import { t, formatNumber } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';

  let {
    title,
    hint,
    confirm,
    qty: max,
    save,
    onclose
  }: { title: string; hint: string; confirm: string; /** Jumlah yang bisa dibatalkan; kosong = seluruhnya, tanpa pilihan jumlah. */ qty?: string; /** Melempar galat = dialog tetap terbuka dan menampilkannya. */ save: (input: CancelInput, qty: string) => Promise<void>; onclose: () => void } = $props();

  let qty = $derived(max ?? ''); // kembali ke semua bila perangkat lain mengubah jumlahnya
  const partial = $derived(toMilli(max ?? '') > 1000n);
  const qtyOk = $derived(!max || (toMilli(qty) > 0n && toMilli(qty) <= toMilli(max)));
  /** Tombol −/+: satu porsi, tidak keluar dari 1..max. */
  function step(by: number) {
    const n = Number(qty) + by;
    qty = n <= 0 ? '1' : n >= Number(max) ? (max ?? '') : String(Math.round(n * 1000) / 1000);
  }

  let reason = $state('');
  let approverId = $state('');
  let pin = $state('');
  let approvers = $state<Approver[]>([]);
  let loaded = $state(false);
  let working = $state(false);
  let error = $state('');

  const ready = $derived(qtyOk && reason.trim().length >= 3 && approverId !== '' && /^[0-9]{6}$/.test(pin));
  const options = $derived([{ value: '', label: t('sales.detail.void.approverPlaceholder'), disabled: true }, ...approvers.map((a) => ({ value: a.id, label: a.name }))]);

  onMount(() => {
    approvals
      .approvers('sale_edit')
      .then((r) => (approvers = r))
      .catch(() => {})
      .finally(() => (loaded = true));
  });

  async function submit() {
    if (!ready || working) return;
    working = true;
    error = '';
    try {
      await save({ reason: reason.trim(), approval: { user_id: approverId, pin } }, qty);
    } catch (e) {
      error = errorMessage(e);
      pin = '';
    } finally {
      working = false;
    }
  }

  const label = 'mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]';
  const input = 'h-10 w-full rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-3 text-[13px] outline-none focus:border-[var(--color-primary-500)]';
</script>

<Modal {title} {onclose}>
  <form
    class="space-y-3"
    onsubmit={(e) => {
      e.preventDefault();
      void submit();
    }}
  >
    <p class="rounded-lg bg-[var(--surface-sunken)] px-3 py-2 text-[12.5px] text-[var(--text-secondary)]">{hint}</p>
    {#if partial}
      <div>
        <label class={label} for="void-qty">{t('pos.orders.cancelQty', { max: formatNumber(Number(max)) })}</label>
        <div class="flex gap-2">
          <button type="button" class="btn !h-[2.75rem] !w-[3.5rem]" aria-label={t('pos.qtyDec')} onclick={() => step(-1)}><i class="icon-minus"></i></button>
          <MoneyInput id="void-qty" bind:value={qty} decimals={3} pad={false} class="h-[2.75rem] min-w-0 grow rounded border border-[var(--border-default)] bg-[var(--surface-base)] text-center text-[17px] font-bold tabular-nums outline-none focus:border-[var(--color-primary-500)]" />
          <button type="button" class="btn !h-[2.75rem] !w-[3.5rem]" aria-label={t('pos.qtyInc')} onclick={() => step(1)}><i class="icon-plus"></i></button>
        </div>
      </div>
    {/if}
    <div>
      <label class={label} for="void-reason">{t('sales.detail.void.reason')}</label>
      <input id="void-reason" class={input} bind:value={reason} maxlength="200" autocomplete="off" placeholder={t('sales.detail.void.reasonPlaceholder')} />
    </div>
    {#if loaded && approvers.length === 0}
      <p class="text-[12.5px] text-[var(--color-danger-600)]">{t('sales.detail.void.noApprover')}</p>
    {:else}
      <div class="grid grid-cols-[minmax(0,1fr)_130px] gap-2">
        <div>
          <span class={label}>{t('sales.detail.void.approver')}</span>
          <Select bind:value={approverId} {options} ariaLabel={t('sales.detail.void.approver')} />
        </div>
        <div>
          <label class={label} for="void-pin">{t('sales.detail.void.pin')}</label>
          <input id="void-pin" class="{input} text-center tracking-widest" type="password" inputmode="numeric" autocomplete="off" maxlength="6" bind:value={pin} />
        </div>
      </div>
    {/if}
    {#if error}<p role="alert" class="text-[12.5px] text-[var(--color-danger-600)]">{error}</p>{/if}
    <div class="flex justify-end gap-2 pt-1">
      <button type="button" class="btn" onclick={onclose} disabled={working}>{t('sales.detail.void.cancel')}</button>
      <button type="submit" class="btn btn-primary" disabled={!ready || working}>
        <i class="icon-ban me-1.5"></i>{working ? t('sales.detail.void.working') : confirm}
      </button>
    </div>
  </form>
</Modal>
