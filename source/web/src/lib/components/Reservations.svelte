<script lang="ts">
  // Reservasi meja per hari di outlet aktif: catat, terima DP, tamu datang, batal. Pelayan boleh semuanya kecuali yang menyangkut uang DP.
  import DatePicker from '#lib/components/DatePicker.svelte';
  import MoneyInput from '#lib/components/MoneyInput.svelte';
  import Select from '#lib/components/Select.svelte';
  import { ApiError } from '#lib/api/client.ts';
  import { approvals, type Approver } from '#lib/approval/api.ts';
  import { can } from '#lib/auth/session.svelte.ts';
  import { paymentMethodsLookup, type PaymentMethod } from '#lib/catalog/api.ts';
  import { t, formatCurrency, formatDateTime } from '#lib/i18n/index.ts';
  import { errorMessage, fieldMessage } from '#lib/i18n/errors.ts';
  import { printDepositSlip, reservations, type Reservation, type ReservationDay } from '#lib/orders/reservations.ts';
  import type { FnbTable } from '#lib/outlets/api.ts';
  import { erapay } from '#lib/pos/erapay.ts';
  import { toCents } from '#lib/pos/money.ts';
  import { printErrorMessage } from '#lib/pos/receipt.ts';
  import { newIdempotencyKey } from '#lib/sales/api.ts';

  let { busy, tables, refresh, onopen, onchange }: { busy: boolean; tables: FnbTable[]; /** berubah = muat ulang */ refresh: number; onopen: (orderId: string) => void; /** ada yang tersimpan */ onchange: () => void } = $props();

  type View = 'form' | 'deposit' | 'arrive' | 'settle';
  const cashier = $derived(can('sales_orders', 'create'));

  let date = $state('');
  let day = $state.raw<ReservationDay | null>(null);
  let view = $state<View | null>(null);
  let picked = $state.raw<Reservation | null>(null); // null di form = reservasi baru
  let working = $state(false);
  let error = $state('');
  let key = ''; // satu kunci per formulir yang dibuka: kirim ulang setelah jaringan putus tidak menggandakan uang

  let form = $state({ name: '', phone: '', guests: '2', date: '', time: '', table: '', note: '' });
  let amount = $state('');
  let methodId = $state('');
  let ref = $state('');
  let outcome = $state<'cancelled' | 'no_show'>('cancelled');
  let approverId = $state('');
  let pin = $state('');
  let methods = $state.raw<PaymentMethod[]>([]);
  let approvers = $state.raw<Approver[] | null>(null);

  const money = (s: string) => formatCurrency(Math.abs(Number(s)));
  const has = (r: Reservation) => toCents(r.deposit) > 0n;
  const when = (r: Reservation) => formatDateTime(new Date(r.at), { timeStyle: 'short' });
  const method = $derived(methods.find((m) => m.id === methodId));
  const refund = $derived(view === 'settle' && picked?.settle === 'refund');
  const refOk = $derived(method?.kind === 'cash' || ref.trim() !== '');
  const tableOptions = $derived([{ value: '', label: t('pos.orders.noTable') }, ...tables.map((x) => ({ value: x.id, label: x.area ? `${x.name} · ${x.area}` : x.name }))]);
  const ready = $derived(
    view === 'form'
      ? form.name.trim() !== '' && /^[1-9]\d{0,2}$/.test(form.guests) && form.date !== '' && form.time !== ''
      : view === 'deposit'
        ? toCents(amount) > 0n && !!method && refOk
        : view === 'settle' && picked && has(picked)
          ? (!refund || (!!method && refOk)) && approverId !== '' && /^[0-9]{6}$/.test(pin)
          : true
  );

  async function load() {
    try {
      day = await reservations.day(date);
      error = '';
    } catch (e) {
      error = errorMessage(e);
    }
  }
  $effect(() => {
    void [refresh, date];
    void load();
  });

  function open(v: View, r: Reservation | null) {
    view = v;
    picked = r;
    error = '';
    key = newIdempotencyKey();
    amount = ref = pin = '';
    outcome = 'cancelled';
    form = r
      ? { name: r.name, phone: r.phone, guests: String(r.guests), date: r.at.slice(0, 10), time: r.at.slice(11), table: r.table_id ?? '', note: r.note }
      : { name: '', phone: '', guests: '2', date: day?.date ?? '', time: '', table: '', note: '' };
    if (v === 'deposit' || (v === 'settle' && r && has(r))) void loadMoney(v === 'settle');
  }
  async function loadMoney(approval: boolean) {
    try {
      // QRIS EraPay belum bisa dipakai untuk DP; server juga menolaknya.
      const [list, era, people] = await Promise.all([paymentMethodsLookup.all('sale'), erapay.config().catch(() => null), approval ? approvals.approvers('sale_edit') : null]);
      methods = list.filter((m) => m.kind !== 'deposit' && m.id !== era?.method_id);
      methodId = (methods.find((m) => m.kind === 'cash') ?? methods[0])?.id ?? '';
      approvers = people;
      if (people?.length === 1) approverId = people[0].id;
    } catch (e) {
      error = errorMessage(e);
    }
  }

  async function submit() {
    if (!view || !ready || working) return;
    working = true;
    error = '';
    try {
      let saved: Reservation;
      if (view === 'form') {
        const input = { name: form.name.trim(), phone: form.phone.trim(), guests: Number(form.guests), at: `${form.date}T${form.time.slice(0, 5)}`, table_id: form.table || null, note: form.note.trim() };
        saved = picked ? await reservations.update(picked.id, input) : await reservations.create(input, key);
        if (saved.at.slice(0, 10) !== day?.date) date = saved.at.slice(0, 10);
      } else if (!picked) return;
      else if (view === 'arrive') {
        saved = await reservations.arrive(picked.id, form.table || null);
        if (saved.order_id) return onopen(saved.order_id);
      } else if (view === 'deposit') saved = await reservations.deposit(picked.id, { amount, method_id: methodId, ref_no: ref.trim() }, key);
      else
        saved = await reservations.settle(
          picked.id,
          { ...(picked.status === 'booked' ? { outcome } : {}), ...(refund ? { method_id: methodId, ref_no: ref.trim() } : {}), ...(has(picked) ? { approval: { user_id: approverId, pin } } : {}) },
          key
        );
      const slip = view === 'deposit' || (view === 'settle' && has(picked!));
      view = null;
      onchange();
      await load();
      if (slip) await print(saved);
    } catch (e) {
      pin = '';
      error = e instanceof ApiError && e.code === 'VALIDATION' ? Object.values(e.fields).map((c) => fieldMessage(c) ?? c).join(' ') || errorMessage(e) : errorMessage(e);
    } finally {
      working = false;
    }
  }
  async function print(r: Reservation) {
    try {
      await printDepositSlip(r);
    } catch (e) {
      error = printErrorMessage(e); // uangnya sudah tersimpan; bukti bisa dicetak ulang dari daftar
    }
  }

  const label = 'mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]';
  const input = 'h-11 w-full rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-3 text-[13px] outline-none focus:border-[var(--color-primary-500)]';
</script>

{#snippet tableField()}
  <div>
    <span class={label}>{t('pos.orders.table')}</span>
    <Select bind:value={form.table} options={tableOptions} ariaLabel={t('pos.orders.table')} />
  </div>
{/snippet}

{#snippet moneyFields()}
  <div class="grid gap-3 sm:grid-cols-2">
    <div>
      <span class={label}>{t('pos.reserve.method')}</span>
      <Select bind:value={methodId} options={methods.map((m) => ({ value: m.id, label: m.name }))} ariaLabel={t('pos.reserve.method')} />
    </div>
    {#if method && method.kind !== 'cash'}
      <div>
        <label class={label} for="rs-ref">{t('pos.reserve.ref')}</label>
        <input id="rs-ref" class={input} bind:value={ref} maxlength="100" autocomplete="off" />
      </div>
    {/if}
  </div>
{/snippet}

{#snippet row(r: Reservation, old: boolean)}
  <li class="p-3">
    <div class="flex flex-wrap items-start gap-3">
      <span class="grid h-11 min-w-14 shrink-0 place-items-center rounded-md px-2 text-[14px] font-extrabold tabular-nums {r.held ? 'bg-[var(--color-warning-500)]' : 'bg-[var(--surface-sunken)]'}">{when(r)}</span>
      <div class="min-w-0 grow basis-40 leading-tight">
        <div class="break-words text-[13.5px] font-bold">{r.name}</div>
        <div class="text-[12px] text-[var(--text-secondary)]">
          {[old && formatDateTime(new Date(r.at), { dateStyle: 'medium' }), t('pos.reserve.people', { n: r.guests }), r.table_name ? `${t('pos.orders.table')} ${r.table_name}` : t('pos.orders.noTable'), r.phone].filter(Boolean).join(' · ')}
        </div>
        {#if r.note}<div class="break-words text-[12px] text-[var(--text-tertiary)]">{r.note}</div>{/if}
        <div class="text-[12px] font-semibold">
          {t(`pos.reserve.status.${r.status}`)}{#if has(r)}<span class="text-[var(--color-success-600)]">{` · ${t('pos.reserve.dp', { amount: money(r.deposit) })}`}</span>{/if}
        </div>
      </div>
      <div class="flex flex-wrap justify-end gap-1.5">
        {#if r.moves.length}<button type="button" class="btn min-h-11" aria-label={t('pos.reserve.print')} title={t('pos.reserve.print')} onclick={() => print(r)}><i class="icon-printer"></i></button>{/if}
        {#if r.status === 'booked'}
          <button type="button" class="btn min-h-11" onclick={() => open('form', r)}>{t('pos.reserve.edit')}</button>
          {#if cashier || !has(r)}<button type="button" class="btn min-h-11" onclick={() => open('settle', r)}>{t('pos.reserve.cancel')}</button>{/if}
          {#if cashier}<button type="button" class="btn min-h-11" onclick={() => open('deposit', r)}>{t('pos.reserve.receive')}</button>{/if}
          <button type="button" class="btn btn-primary min-h-11" disabled={busy} onclick={() => open('arrive', r)}>{t('pos.reserve.arrive')}</button>
        {:else if r.order_status === 'open' && r.order_id}
          <!-- Pesanan yang sudah digabung dibuka dari daftar pesanan tujuannya. -->
          <button type="button" class="btn min-h-11" disabled={busy} onclick={() => onopen(r.order_id!)}>{t('pos.pendingOpen')}</button>
        {:else if r.settle && cashier}
          <button type="button" class="btn btn-primary min-h-11" onclick={() => open('settle', r)}>{t(`pos.reserve.fate.${r.settle}`)}</button>
        {/if}
      </div>
    </div>
  </li>
{/snippet}

{#if view}
  <form
    class="space-y-3"
    onsubmit={(e) => {
      e.preventDefault();
      void submit();
    }}
  >
    <h3 class="text-[15px] font-bold">{picked ? `${t(`pos.reserve.title.${view}`)} · ${picked.name}, ${when(picked)}` : t('pos.reserve.new')}</h3>
    {#if view === 'form'}
      <div class="grid gap-3 sm:grid-cols-2">
        <div>
          <label class={label} for="rs-name">{t('pos.reserve.name')}</label>
          <input id="rs-name" class={input} bind:value={form.name} maxlength="60" autocomplete="off" required />
        </div>
        <div>
          <label class={label} for="rs-phone">{t('pos.reserve.phone')}</label>
          <input id="rs-phone" class={input} type="tel" bind:value={form.phone} maxlength="30" autocomplete="off" />
        </div>
        <div>
          <label class={label} for="rs-date">{t('pos.reserve.date')}</label>
          <DatePicker id="rs-date" bind:value={form.date} clearable={false} />
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label class={label} for="rs-time">{t('pos.reserve.time')}</label>
            <input id="rs-time" class={input} type="time" bind:value={form.time} required />
          </div>
          <div>
            <label class={label} for="rs-guests">{t('pos.reserve.guests')}</label>
            <input id="rs-guests" class="{input} text-end tabular-nums" inputmode="numeric" maxlength="3" bind:value={form.guests} required />
          </div>
        </div>
        {@render tableField()}
        <div>
          <label class={label} for="rs-note">{t('pos.reserve.note')}</label>
          <input id="rs-note" class={input} bind:value={form.note} maxlength="200" autocomplete="off" />
        </div>
      </div>
      <p class="text-[12px] text-[var(--text-tertiary)]">{t('pos.reserve.holdHint')}</p>
    {:else if view === 'arrive'}
      <p class="text-[12.5px] text-[var(--text-secondary)]">{t('pos.reserve.arriveHint')}</p>
      {@render tableField()}
    {:else if view === 'deposit'}
      <div>
        <label class={label} for="rs-amount">{t('pos.reserve.amount')}</label>
        <MoneyInput id="rs-amount" bind:value={amount} placeholder="0" class="{input} text-end text-[17px] font-bold tabular-nums" />
      </div>
      {@render moneyFields()}
      <p class="text-[12px] text-[var(--text-tertiary)]">{t('pos.reserve.receiveHint')}</p>
    {:else if picked}
      {#if picked.status === 'booked'}
        <div class="grid grid-cols-2 gap-2">
          {#each ['cancelled', 'no_show'] as const as o (o)}
            <button type="button" class="h-11 rounded-md border text-[13px] font-semibold {outcome === o ? 'border-[var(--color-primary-500)] bg-[color-mix(in_oklab,var(--color-primary-500)_9%,transparent)]' : 'border-[var(--border-default)]'}" aria-pressed={outcome === o} onclick={() => (outcome = o)}>{t(`pos.reserve.outcome.${o}`)}</button>
          {/each}
        </div>
      {/if}
      {#if has(picked)}
        <p class="rounded-lg bg-[var(--surface-sunken)] px-3 py-2 text-[13px] font-semibold">{t(refund ? 'pos.reserve.refundInfo' : 'pos.reserve.forfeitInfo', { amount: money(picked.deposit) })}</p>
        {#if refund}{@render moneyFields()}{/if}
        {#if approvers && !approvers.length}
          <p class="text-[12.5px] text-[var(--color-danger-600)]">{t('sales.detail.void.noApprover')}</p>
        {:else}
          <div class="grid grid-cols-[minmax(0,1fr)_130px] gap-2">
            <div>
              <span class={label}>{t('sales.detail.void.approver')}</span>
              <Select bind:value={approverId} options={[{ value: '', label: t('sales.detail.void.approverPlaceholder'), disabled: true }, ...(approvers ?? []).map((a) => ({ value: a.id, label: a.name }))]} ariaLabel={t('sales.detail.void.approver')} />
            </div>
            <div>
              <label class={label} for="rs-pin">{t('sales.detail.void.pin')}</label>
              <input id="rs-pin" class="{input} text-center tracking-widest" type="password" inputmode="numeric" autocomplete="off" maxlength="6" bind:value={pin} />
            </div>
          </div>
        {/if}
      {/if}
    {/if}
    {#if error}<p role="alert" class="text-[12.5px] text-[var(--color-danger-600)]">{error}</p>{/if}
    <div class="flex justify-end gap-2 pt-1">
      <button type="button" class="btn min-h-11" disabled={working} onclick={() => ((view = null), (error = ''))}>{t('pos.reserve.back')}</button>
      <button type="submit" class="btn btn-primary min-h-11" disabled={!ready || working || busy}>{t(`pos.reserve.submit.${view}`)}</button>
    </div>
  </form>
{:else}
  <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
    <div class="w-56"><DatePicker bind:value={() => date || (day?.date ?? ''), (v) => (date = v)} clearable={false} /></div>
    <button type="button" class="btn btn-primary min-h-11" onclick={() => open('form', null)}><i class="icon-plus me-1"></i>{t('pos.reserve.new')}</button>
  </div>
  {#if error}<p role="alert" class="mb-3 text-[13px] text-[var(--color-danger-600)]">{error}</p>{/if}
  {#if day?.unsettled.length}
    <h3 class="mb-1.5 text-[12.5px] font-bold text-[var(--color-warning-600)]">{t('pos.reserve.unsettled')}</h3>
    <ul class="mb-4 divide-y divide-[var(--border-subtle)] rounded-lg border border-[var(--color-warning-500)]">
      {#each day.unsettled as r (r.id)}{@render row(r, true)}{/each}
    </ul>
  {/if}
  {#if day?.data.length}
    <ul class="divide-y divide-[var(--border-subtle)] rounded-lg border border-[var(--border-subtle)]">
      {#each day.data as r (r.id)}{@render row(r, false)}{/each}
    </ul>
  {:else if day || !error}
    <p class="py-8 text-center text-[13px] text-[var(--text-tertiary)]">{t(day ? 'pos.reserve.empty' : 'pos.loading')}</p>
  {/if}
{/if}
