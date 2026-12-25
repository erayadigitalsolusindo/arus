<script lang="ts">
  // Split bill pesanan terbuka (FR-RES-10): bagi item per nama, gabung/pisah nama, lalu bayar atau cetak per tagihan.
  // Pembagian disimpan di server beberapa saat setelah ketukan terakhir; semua nominal dari server.
  import { onMount } from 'svelte';
  import Modal from '#lib/components/Modal.svelte';
  import MoneyInput from '#lib/components/MoneyInput.svelte';
  import PayModal from '#lib/components/PayModal.svelte';
  import SplitAssign from '#lib/components/SplitAssign.svelte';
  import SplitReceiptModal from '#lib/components/SplitReceiptModal.svelte';
  import { ApiError } from '#lib/api/client.ts';
  import { errorMessage, fieldMessage } from '#lib/i18n/errors.ts';
  import { t, formatCurrency } from '#lib/i18n/index.ts';
  import { orders, type Division, type Split, type SplitBill } from '#lib/orders/api.ts';
  import { toCents } from '#lib/pos/money.ts';
  import { printErrorMessage, printReceipts } from '#lib/pos/receipt.ts';

  let {
    order,
    tax,
    extras,
    note,
    salesperson,
    waiter = false,
    onclose
  }: {
    order: { id: string; title: string };
    /** Pajak yang sudah dipilih di kasir; dipakai untuk pembagian pertama. */
    tax: boolean;
    /** Kasir sudah mengisi member, kupon, atau biaya lain, yang tidak berlaku di sini. */
    extras: boolean;
    note: string;
    salesperson?: string;
    /** Mode pelayan: atur dan cetak pembagian tanpa menerima pembayaran, diskon, atau membuka nota. */
    waiter?: boolean;
    /** done = semua tagihan sudah dibayar. */
    onclose: (done: boolean) => void;
  } = $props();

  let split = $state.raw<Split | null>(null);
  let draft = $state.raw<Division>({ names: [], bills: [], payers: {} });
  let discount = $state('');
  let applyTax = $state(false);
  let unsaved = $state(false); // ada ketukan yang belum dikirim
  let saving = $state(false);
  let error = $state('');
  let tab = $state<'items' | 'bills'>('items');
  let picked = $state.raw<string[]>([]); // rev tagihan yang dicentang untuk digabung
  let paying = $state.raw<SplitBill | null>(null);
  let paidOnce = false;
  let receiptsOf = $state<string | null>(null);
  let printing = $state(false);
  const busy = $derived(unsaved || saving || printing);
  const items = $derived(split?.lines.map((l) => ({ key: l.line_id, name: l.name, detail: [l.options?.map((o) => o.name).join(', '), l.note].filter(Boolean).join(' · '), qty: l.qty, amount: l.line_total })) ?? []);
  const money = (s: string) => formatCurrency(Number(s), 'IDR', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  const nameOf = (b: SplitBill) => b.members.map((i) => split?.names[i]).join(', ') || t('pos.split.unassigned');

  function show(s: Split) {
    split = s;
    draft = { names: s.names, bills: s.bills.flatMap((b) => (b.members.length ? [b.members] : [])), payers: Object.fromEntries(s.lines.map((l) => [l.line_id, l.payers])) };
    if (toCents(s.discount) !== toCents(discount)) discount = Number(s.discount) ? s.discount : ''; // jangan mengganti teks yang sedang diketik
    applyTax = s.apply_tax;
    picked = [];
  }
  /** Memuat keadaan terbaru. Pesanan yang sudah tertutup = semua tagihan sudah dibayar (atau dibatalkan perangkat lain). */
  async function load() {
    try {
      show(await orders.split(order.id));
    } catch (e) {
      if ((paidOnce || split?.locked) && e instanceof ApiError && e.code === 'ORDER_CLOSED') onclose(true);
      else error = errorMessage(e);
    }
  }
  onMount(async () => {
    await load();
    if (split?.version === 0 && tax) {
      applyTax = true;
      change();
    }
  });

  let timer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => () => clearTimeout(timer));
  function change(next: Division = draft) {
    draft = next;
    unsaved = true;
    error = '';
    clearTimeout(timer);
    timer = setTimeout(save, 400);
  }
  async function save() {
    if (saving || !split) return; // putaran yang berjalan akan mengirim perubahan terakhir
    saving = true;
    while (unsaved) {
      unsaved = false;
      try {
        const s: Split = await orders.saveSplit(order.id, {
          version: split.version,
          names: draft.names,
          bills: draft.bills,
          lines: split.lines.flatMap((l) => (draft.payers[l.line_id]?.length ? [{ line_id: l.line_id, qty: l.qty, payers: draft.payers[l.line_id] }] : [])),
          discount: discount || '0',
          apply_tax: applyTax
        });
        if (unsaved) split = s;
        else show(s);
      } catch (e) {
        unsaved = false;
        const text = e instanceof ApiError && e.code === 'VALIDATION' ? (fieldMessage(Object.values(e.fields)[0]) ?? errorMessage(e)) : errorMessage(e);
        show(split);
        await load();
        error = text;
      }
    }
    saving = false;
  }
  function merge() {
    const chosen = split?.bills.filter((b) => picked.includes(b.rev)).flatMap((b) => b.members) ?? [];
    change({ ...draft, bills: [...draft.bills.filter((b) => !b.some((i) => chosen.includes(i))), chosen] });
  }
  async function bill(b: SplitBill, each: boolean) {
    printing = true;
    error = '';
    try {
      await printReceipts(await orders.splitBill(order.id, b.rev, each));
    } catch (e) {
      error = printErrorMessage(e);
      if (e instanceof ApiError) await load();
    } finally {
      printing = false;
    }
  }
  async function afterPay(paid: boolean) {
    paying = null;
    paidOnce ||= paid;
    tab = 'bills';
    await load();
  }
  function close() {
    // Ketukan terakhir tetap dikirim walau jendelanya ditutup.
    if (unsaved) void save();
    onclose(false);
  }
</script>

{#if receiptsOf}
  <SplitReceiptModal id={receiptsOf} onclose={() => (receiptsOf = null)} />
{:else if paying}
  {@const b = paying}
  <PayModal
    order={order.id}
    total={toCents(b.total.total)}
    deposit={toCents(split?.deposit ?? '')}
    split={{ rev: b.rev, payers: b.shares.flatMap((s) => (s.name ? [{ name: s.name, total: toCents(s.total) }] : [])) }}
    build={() => ({ lines: [], apply_tax: false, ...(note ? { note } : {}), ...(salesperson ? { salesperson_id: salesperson } : {}) })}
    lineName={() => ''}
    onclose={() => afterPay(false)}
    ondone={() => afterPay(true)}
  />
{:else}
  <Modal title={t('pos.split.title', { order: order.title })} full onclose={close}>
    {#if split}
      <div class="mb-3 grid grid-cols-3 gap-2 text-center">
        {#each [['total', split.total], ['paid', split.paid], ['remaining', split.remaining]] as const as [k, v] (k)}
          <div class="rounded-lg border border-[var(--border-subtle)] px-1 py-1.5 {k === 'remaining' ? 'text-[var(--color-danger-600)]' : k === 'paid' ? 'text-[var(--color-success-600)]' : ''}">
            <div class="text-[11.5px]">{t(`pos.split.${k}`)}</div>
            <div class="text-[12px] font-extrabold tabular-nums sm:text-[18px]">{money(v)}</div>
          </div>
        {/each}
      </div>
      {#if split.deposit}<p class="mb-3 text-[13px] font-semibold text-[var(--color-success-600)]">{t('pos.reserve.splitHint', { amount: money(split.deposit) })}</p>{/if}
      {#if error}<p role="alert" class="mb-3 text-[13px] font-semibold text-[var(--color-danger-600)]">{error}</p>{/if}
      {#if extras}<p class="mb-3 text-[12.5px] text-[var(--color-warning-600)]">{t('pos.split.extras')}</p>{/if}

      <div class="mb-3 grid grid-cols-2 gap-2 lg:hidden">
        {#each ['items', 'bills'] as const as id (id)}
          <button type="button" class="h-11 rounded-md border text-[13px] font-semibold {tab === id ? 'border-[var(--color-primary-500)] bg-[color-mix(in_oklab,var(--color-primary-500)_9%,transparent)]' : 'border-[var(--border-default)]'}" aria-pressed={tab === id} onclick={() => (tab = id)}>
            {id === 'items' ? t('pos.split.tabItems') : `${t('pos.split.tabBills')} (${split.bills.length})`}
          </button>
        {/each}
      </div>

      <div class="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <section class={tab === 'items' ? '' : 'max-lg:hidden'}>
          <SplitAssign {items} value={draft} hint={t('pos.split.noNamesOrder')} onchange={change} />
        </section>

        <section class="space-y-3 {tab === 'bills' ? '' : 'max-lg:hidden'}" aria-busy={busy}>
          <div class="flex flex-wrap items-center gap-x-4 gap-y-2 text-[13px]">
            <label class="flex min-h-11 items-center gap-2 font-semibold"><input type="checkbox" class="size-5" bind:checked={applyTax} disabled={split.locked} onchange={() => change()} />{t('pos.split.tax')}</label>
            {#if !waiter || toCents(split.discount) > 0n}<label class="flex items-center gap-2"><span class="font-semibold">{t('pos.split.discount')}</span>
              <MoneyInput bind:value={discount} oninput={() => change()} disabled={split.locked || waiter} placeholder="0" class="h-11 w-32 rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-2 text-end tabular-nums outline-none focus:border-[var(--color-primary-500)] disabled:opacity-60" />
            </label>{/if}
            {#if split.locked}<p class="w-full text-[12px] text-[var(--text-tertiary)]">{t('pos.split.locked')}</p>{/if}
          </div>
          {#if split.names.length > 1}
            <div class="flex min-h-11 items-center justify-between gap-2 text-[12.5px] text-[var(--text-tertiary)]">
              <span>{unsaved || saving ? t('pos.split.saving') : t('pos.split.mergeHint')}</span>
              {#if picked.length > 1}<button type="button" class="btn btn-primary min-h-11 shrink-0" disabled={busy} onclick={merge}>{t('pos.split.merge', { n: picked.length })}</button>{/if}
            </div>
          {/if}
          <ul class="space-y-2">
            {#each split.bills as b (b.members.join())}
              <li class="rounded-lg border border-[var(--border-default)] p-3 {busy ? 'opacity-60' : ''}">
                <div class="flex items-start gap-3">
                  {#if b.members.length && split.names.length > 1}
                    <input type="checkbox" class="mt-0.5 size-6 shrink-0" aria-label={t('pos.split.pick', { names: nameOf(b) })} disabled={busy || !b.rev} checked={picked.includes(b.rev)} onchange={() => (picked = picked.includes(b.rev) ? picked.filter((x) => x !== b.rev) : [...picked, b.rev])} />
                  {/if}
                  <div class="min-w-0 grow">
                    <div class="break-words text-[14.5px] font-bold {b.members.length ? '' : 'text-[var(--color-warning-600)]'}">{nameOf(b)}</div>
                    {#if b.shares.length > 1}
                      <div class="text-[12px] text-[var(--text-secondary)]">{b.shares.map((s) => `${s.name} ${money(s.total)}`).join(' · ')}</div>
                    {/if}
                  </div>
                  <div class="shrink-0 text-[16px] font-extrabold tabular-nums">{money(b.total.total)}</div>
                </div>
                {#if b.rev}
                  <div class="mt-2 flex flex-wrap justify-end gap-2">
                    {#if b.members.length > 1}
                      <button type="button" class="btn min-h-11" disabled={busy} onclick={() => change({ ...draft, bills: draft.bills.filter((x) => !x.includes(b.members[0])) })}>{t('pos.split.separate')}</button>
                      <button type="button" class="btn min-h-11" disabled={busy} onclick={() => bill(b, true)}><i class="icon-printer me-1"></i>{t('pos.split.billEach')}</button>
                    {/if}
                    <button type="button" class="btn min-h-11" disabled={busy} onclick={() => bill(b, false)}><i class="icon-printer me-1"></i>{t('pos.orders.bill')}</button>
                    {#if !waiter}<button type="button" class="btn btn-primary min-h-11 min-w-24" disabled={busy} onclick={() => (paying = b)}><i class="icon-wallet me-1"></i>{t('pos.split.pay')}</button>{/if}
                  </div>
                {:else}
                  <p class="text-[12px] text-[var(--text-tertiary)]">{t('pos.split.empty')}</p>
                {/if}
              </li>
            {/each}
          </ul>
          {#if split.paid_sales.length}
            <h3 class="pt-2 text-[12px] font-bold uppercase tracking-wide text-[var(--text-secondary)]">{t('pos.split.paidBills')}</h3>
            <ul class="divide-y divide-[var(--border-subtle)] rounded-lg border border-[var(--border-subtle)]">
              {#each split.paid_sales as p (p.sale_id)}
                <li class="flex items-center gap-3 px-3 py-2">
                  <i class="icon-check text-[var(--color-success-600)]"></i>
                  <div class="min-w-0 grow">
                    <div class="break-words text-[13.5px] font-semibold">{p.names.filter(Boolean).join(', ') || t('pos.split.unassigned')}</div>
                    <div class="font-mono text-[12px] text-[var(--text-secondary)]">{p.doc_no}</div>
                  </div>
                  <span class="text-[13.5px] font-bold tabular-nums">{money(p.total)}</span>
                  {#if !waiter}<button type="button" class="btn min-h-11 shrink-0" onclick={() => (receiptsOf = p.sale_id)}>{t('pos.split.receipts')}</button>{/if}
                </li>
              {/each}
            </ul>
          {/if}
        </section>
      </div>
    {:else}
      <p class="py-10 text-center text-[13px] {error ? 'text-[var(--color-danger-600)]' : 'text-[var(--text-tertiary)]'}" role={error ? 'alert' : undefined}>{error || t('pos.loading')}</p>
    {/if}
  </Modal>
{/if}
