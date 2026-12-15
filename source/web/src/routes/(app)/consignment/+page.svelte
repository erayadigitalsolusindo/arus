<script lang="ts">
  import { onMount } from 'svelte';
  import DateRange from '#lib/components/DateRange.svelte';
  import ErrorAlert from '#lib/components/ErrorAlert.svelte';
  import Modal from '#lib/components/Modal.svelte';
  import Select from '#lib/components/Select.svelte';
  import { ApiError } from '#lib/api/client.ts';
  import { paymentMethodsLookup, type PaymentMethod } from '#lib/catalog/api.ts';
  import { consignment as api, type OwnerReportRow, type Payout } from '#lib/consignment/api.ts';
  import { can } from '#lib/auth/session.svelte.ts';
  import { t, formatCurrency, formatDate } from '#lib/i18n/index.ts';
  import { errorMessage, fieldMessage } from '#lib/i18n/errors.ts';
  import { cleanText } from '#lib/validation.ts';
  import { focusOnMount } from '#lib/focus.ts';

  const money = (s: string) => formatCurrency(Number(s));
  const cents = (s: string) => Math.round(Number(s) * 100);

  const todayISO = () => {
    const d = new Date();
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  };
  let from = $state(todayISO().slice(0, 8) + '01');
  let to = $state(todayISO());
  let rows = $state<OwnerReportRow[]>([]);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');

  let seq = 0;
  async function load() {
    if (!from || !to) return;
    const mine = ++seq;
    loading = true;
    error = '';
    try {
      const res = await api.report({ from, to });
      if (mine === seq) rows = res;
    } catch (e) {
      if (mine === seq) error = errorMessage(e);
    } finally {
      if (mine === seq) loading = false;
    }
  }

  onMount(() => {
    document.title = t('consignment.report.docTitle');
  });
  $effect(() => {
    void from;
    void to;
    void load();
  });

  const sum = (pick: (r: OwnerReportRow) => string) => rows.reduce((a, r) => a + cents(pick(r)), 0) / 100;

  // ---- Setoran ----
  type Pay = {
    owner: OwnerReportRow;
    amount: string;
    methodId: string;
    ref: string;
    note: string;
    key: string;
    saving: boolean;
    error: string;
    errors: Partial<Record<'amount' | 'method_id' | 'ref_no' | 'note', string>>;
  };
  let pay = $state<Pay | null>(null);
  let methods = $state<PaymentMethod[]>([]);

  async function openPay(o: OwnerReportRow) {
    pay = { owner: o, amount: '', methodId: '', ref: '', note: '', key: crypto.randomUUID(), saving: false, error: '', errors: {} };
    try {
      if (!methods.length) methods = await paymentMethodsLookup.all();
      if (pay && !pay.methodId) pay.methodId = methods.find((m) => m.kind === 'cash')?.id ?? methods[0]?.id ?? '';
    } catch (e) {
      if (pay) pay.error = errorMessage(e);
    }
  }

  const methodKind = (id: string) => methods.find((m) => m.id === id)?.kind;

  async function submitPay(ev: SubmitEvent) {
    ev.preventDefault();
    if (!pay) return;
    const p = pay;
    p.error = '';
    const next: Pay['errors'] = {};
    const amount = p.amount.trim().replace(',', '.');
    if (!/^\d{1,12}(\.\d{1,2})?$/.test(amount) || Number(amount) <= 0) next.amount = fieldMessage('INVALID');
    else if (cents(amount) > cents(p.owner.balance)) next.amount = fieldMessage('BALANCE_INSUFFICIENT');
    if (!p.methodId) next.method_id = fieldMessage('REQUIRED');
    const ref = cleanText(p.ref);
    if (ref === null || [...ref].length > 100) next.ref_no = fieldMessage('INVALID');
    else if (p.methodId && methodKind(p.methodId) !== 'cash' && !ref) next.ref_no = fieldMessage('REQUIRED');
    const note = cleanText(p.note);
    if (note === null || [...note].length > 200) next.note = fieldMessage('INVALID');
    p.errors = next;
    if (Object.keys(next).length) return;

    p.saving = true;
    try {
      // Kunci idempotensi tetap selama modal terbuka: mengulang kirim (mis. timeout) tidak menggandakan setoran.
      const res = await api.pay(p.owner.owner_id, { amount, method_id: p.methodId, ref_no: ref ?? '', note: note ?? '' }, p.key);
      notice = t('consignment.payout.done', { doc: res.doc_no });
      pay = null;
      await load();
    } catch (e) {
      if (e instanceof ApiError && e.code === 'VALIDATION') {
        for (const [k, c] of Object.entries(e.fields)) p.errors[k as keyof Pay['errors']] = fieldMessage(c);
      } else {
        p.error = errorMessage(e);
      }
    } finally {
      p.saving = false;
    }
  }

  // ---- Riwayat setoran ----
  let hist = $state<{ owner: OwnerReportRow; list: Payout[]; more: boolean; next: number; loading: boolean; error: string } | null>(null);

  async function openHistory(o: OwnerReportRow) {
    hist = { owner: o, list: [], more: false, next: 0, loading: true, error: '' };
    await loadMore();
  }
  async function loadMore() {
    if (!hist) return;
    const h = hist;
    h.loading = true;
    try {
      const res = await api.payouts(h.owner.owner_id, h.next);
      h.list = [...h.list, ...res.data];
      h.more = res.has_more;
      h.next = res.next_before;
    } catch (e) {
      h.error = errorMessage(e);
    } finally {
      h.loading = false;
    }
  }

  const inputClass = 'w-full field-control';
  const labelClass = 'text-[11.5px] font-semibold uppercase tracking-wide mb-1.5 block text-[var(--text-tertiary)]';
  const th = 'p-3 text-end';
</script>

<svelte:head><title>{t('consignment.report.docTitle')}</title></svelte:head>

<div class="px-4 lg:px-6 py-3 border-b border-[var(--border-subtle)] bg-[var(--surface-sunken)]">
  <div class="flex flex-wrap items-center justify-between gap-2 max-w-[1600px] mx-auto">
    <h2 class="font-display font-bold text-[13px] tracking-wide uppercase">{t('consignment.report.title')}</h2>
    <div class="flex items-center gap-1.5 text-[12px] font-medium">
      <a href="/dashboard" class="text-[var(--color-primary-600)]">{t('nav.dashboard')}</a>
      <span class="text-[var(--text-tertiary)]">/</span>
      <span class="text-[var(--text-tertiary)]">{t('consignment.report.title')}</span>
    </div>
  </div>
</div>

<main class="p-4 lg:p-6 space-y-4 max-w-full mx-auto w-full">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="font-display font-bold text-[19px]">{t('consignment.report.title')}</h1>
      <p class="text-[12px] mt-0.5 text-[var(--text-tertiary)]">{t('consignment.report.subtitle')}</p>
    </div>
    {#if can('item_owners', 'view')}
      <a href="/item-owners" class="btn !text-[12.5px]"><i class="icon-users text-[13px]"></i>{t('consignment.report.owners')}</a>
    {/if}
  </div>

  {#if notice}
    <div role="status" class="flex items-center gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-success">
      <i class="icon-circle-check text-[14px] shrink-0"></i><span>{notice}</span>
      <button type="button" class="ms-auto" aria-label={t('catalog.close')} onclick={() => (notice = '')}><i class="icon-x text-[13px]"></i></button>
    </div>
  {/if}
  {#if error}
    <ErrorAlert message={error} />
  {/if}

  <div class="surface-card !p-0 overflow-hidden">
    <div class="flex flex-wrap items-center gap-2 p-3 border-b border-[var(--border-subtle)]">
      <DateRange bind:from bind:to ariaLabel={t('consignment.report.period')} />
    </div>

    <div class="overflow-x-auto scroll-thin">
      <table class="w-full text-[12.5px] min-w-[860px]">
        <thead>
          <tr class="text-[11.5px] uppercase tracking-wide text-[var(--text-tertiary)]">
            <th class="p-3 text-start" scope="col">{t('consignment.report.owner')}</th>
            <th class={th} scope="col">{t('consignment.report.gross')}</th>
            <th class={th} scope="col">{t('consignment.report.commission')}</th>
            <th class={th} scope="col">{t('consignment.report.share')}</th>
            <th class={th} scope="col">{t('consignment.report.returned')}</th>
            <th class={th} scope="col">{t('consignment.report.paid')}</th>
            <th class={th} scope="col">{t('consignment.report.balance')}</th>
            <th class={th} scope="col"></th>
          </tr>
        </thead>
        <tbody>
          {#each rows as r (r.owner_id)}
            <tr class="border-t border-[var(--border-subtle)] hover:bg-[var(--surface-sunken)]">
              <td class="p-3 font-semibold">
                {r.name}
                {#if Number(r.commission_pct)}<span class="text-[11px] font-normal text-[var(--text-tertiary)]"> · {r.commission_pct}%</span>{/if}
                {#if !r.active}<span class="badge-soft badge-danger ms-1.5">{t('catalog.inactive')}</span>{/if}
              </td>
              <td class="p-3 text-end tabular-nums">{money(r.gross)}</td>
              <td class="p-3 text-end tabular-nums">{money(r.commission)}</td>
              <td class="p-3 text-end tabular-nums">{money(r.share)}</td>
              <td class="p-3 text-end tabular-nums">{Number(r.return_share) ? money(r.return_share) : ''}</td>
              <td class="p-3 text-end tabular-nums">{Number(r.paid) ? money(r.paid) : ''}</td>
              <td class="p-3 text-end tabular-nums font-semibold">{money(r.balance)}</td>
              <td class="p-3 text-end whitespace-nowrap">
                <button type="button" class="header-icon-btn !size-8" aria-label={t('consignment.report.history')} title={t('consignment.report.history')} onclick={() => openHistory(r)}>
                  <i class="icon-history text-[13px]"></i>
                </button>
                {#if can('consignment', 'create') && Number(r.balance) > 0}
                  <button type="button" class="btn btn-primary !text-[12px]" onclick={() => openPay(r)}>{t('consignment.report.pay')}</button>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="8" class="p-6 text-center text-[var(--text-tertiary)]">{loading ? '…' : t('consignment.report.empty')}</td></tr>
          {/each}
        </tbody>
        {#if rows.length > 1}
          <tfoot>
            <tr class="border-t border-[var(--border-default)] font-semibold">
              <td class="p-3">{t('consignment.report.total')}</td>
              <td class="p-3 text-end tabular-nums">{formatCurrency(sum((r) => r.gross))}</td>
              <td class="p-3 text-end tabular-nums">{formatCurrency(sum((r) => r.commission))}</td>
              <td class="p-3 text-end tabular-nums">{formatCurrency(sum((r) => r.share))}</td>
              <td class="p-3 text-end tabular-nums">{formatCurrency(sum((r) => r.return_share))}</td>
              <td class="p-3 text-end tabular-nums">{formatCurrency(sum((r) => r.paid))}</td>
              <td class="p-3 text-end tabular-nums">{formatCurrency(sum((r) => r.balance))}</td>
              <td></td>
            </tr>
          </tfoot>
        {/if}
      </table>
    </div>
  </div>
  <p class="text-[11.5px] text-[var(--text-tertiary)]">{t('consignment.report.balanceHint')}</p>
</main>

{#if pay}
  {@const p = pay}
  <Modal title={t('consignment.payout.title', { name: p.owner.name })} onclose={() => (pay = null)}>
    <form class="space-y-3.5" onsubmit={submitPay} novalidate>
      {#if p.error}
        <ErrorAlert message={p.error} />
      {/if}
      <p class="text-[12.5px]">
        <span class="text-[var(--text-tertiary)]">{t('consignment.payout.balance')}:</span>
        <span class="font-semibold tabular-nums">{money(p.owner.balance)}</span>
      </p>
      <div>
        <label for="p-amount" class={labelClass}>{t('consignment.payout.amount')}</label>
        <div class="flex gap-2">
          <input id="p-amount" inputmode="decimal" class={inputClass} bind:value={p.amount} maxlength="15" aria-invalid={!!p.errors.amount} use:focusOnMount />
          <button type="button" class="btn !text-[12px] whitespace-nowrap" onclick={() => (p.amount = p.owner.balance)}>{t('consignment.payout.all')}</button>
        </div>
        {#if p.errors.amount}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{p.errors.amount}</p>{/if}
      </div>
      <div>
        <label for="p-method" class={labelClass}>{t('consignment.payout.method')}</label>
        <Select id="p-method" bind:value={p.methodId} ariaLabel={t('consignment.payout.method')} options={methods.map((m) => ({ value: m.id, label: m.name }))} />
        {#if p.errors.method_id}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{p.errors.method_id}</p>{/if}
      </div>
      <div>
        <label for="p-ref" class={labelClass}>{t('consignment.payout.ref')}</label>
        <input id="p-ref" class={inputClass} bind:value={p.ref} maxlength="100" aria-invalid={!!p.errors.ref_no} />
        {#if p.errors.ref_no}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{p.errors.ref_no}</p>{:else}<p class="text-[11px] mt-1 text-[var(--text-tertiary)]">{t('consignment.payout.refHint')}</p>{/if}
      </div>
      <div>
        <label for="p-note" class={labelClass}>{t('consignment.payout.note')}</label>
        <input id="p-note" class={inputClass} bind:value={p.note} maxlength="200" aria-invalid={!!p.errors.note} />
        {#if p.errors.note}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{p.errors.note}</p>{/if}
      </div>
      <div class="flex justify-end gap-2 pt-1">
        <button type="button" class="btn !text-[12.5px]" onclick={() => (pay = null)}>{t('catalog.cancel')}</button>
        <button type="submit" class="btn btn-primary !text-[12.5px]" disabled={p.saving}>{p.saving ? t('consignment.payout.saving') : t('consignment.payout.submit')}</button>
      </div>
    </form>
  </Modal>
{/if}

{#if hist}
  {@const h = hist}
  <Modal wide title={t('consignment.payout.historyTitle', { name: h.owner.name })} onclose={() => (hist = null)}>
    {#if h.error}
      <ErrorAlert message={h.error} />
    {/if}
    <div class="overflow-x-auto scroll-thin">
      <table class="w-full text-[12.5px] min-w-[480px]">
        <thead>
          <tr class="text-[11.5px] uppercase tracking-wide text-[var(--text-tertiary)]">
            <th class="p-2.5 text-start" scope="col">{t('consignment.payout.docNo')}</th>
            <th class="p-2.5 text-start" scope="col">{t('consignment.payout.date')}</th>
            <th class="p-2.5 text-start" scope="col">{t('consignment.payout.method')}</th>
            <th class="p-2.5 text-end" scope="col">{t('consignment.payout.amount')}</th>
          </tr>
        </thead>
        <tbody>
          {#each h.list as x (x.id)}
            <tr class="border-t border-[var(--border-subtle)]">
              <td class="p-2.5 font-mono text-[12px]">{x.doc_no}</td>
              <td class="p-2.5">{formatDate(x.pay_date)}</td>
              <td class="p-2.5">{x.method_name}{x.ref_no ? ` · ${x.ref_no}` : ''}</td>
              <td class="p-2.5 text-end tabular-nums">{money(x.amount)}</td>
            </tr>
          {:else}
            <tr><td colspan="4" class="p-5 text-center text-[var(--text-tertiary)]">{h.loading ? '…' : t('consignment.payout.none')}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if h.more}
      <div class="flex justify-center pt-3">
        <button type="button" class="btn !text-[12px]" disabled={h.loading} onclick={loadMore}>{t('consignment.payout.more')}</button>
      </div>
    {/if}
  </Modal>
{/if}
