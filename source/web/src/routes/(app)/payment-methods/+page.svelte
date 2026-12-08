<script lang="ts">
  import Select from '#lib/components/Select.svelte';
  import { later } from '#lib/debounce.svelte.ts';
  import Modal from '#lib/components/Modal.svelte';
  import ErrorAlert from '#lib/components/ErrorAlert.svelte';
  import { ApiError, API_URL } from '#lib/api/client.ts';
  import { paymentMethods as api, type FeeBearer, type PaymentKind, type PaymentMethod, isWalletKind } from '#lib/catalog/api.ts';
  import { accounting, type Account } from '#lib/accounting/api.ts';
  import { can } from '#lib/auth/session.svelte.ts';
  import { t, formatCurrency, formatNumber } from '#lib/i18n/index.ts';
  import { errorMessage, fieldMessage } from '#lib/i18n/errors.ts';
  import { checkName } from '#lib/validation.ts';
  import { focusOnMount } from '#lib/focus.ts';
  import { erapay, type EraPayConfig } from '#lib/pos/erapay.ts';

  const PAGE = 20;
  // Jenis dasar yang boleh dipilih untuk metode baru. Tunai hanya satu (bawaan), jadi tidak ditawarkan.
  const NEW_KINDS: PaymentKind[] = ['transfer', 'debit', 'credit_card', 'ewallet'];
  // Pintasan nama + jenis untuk metode baru (bank, dompet digital, QRIS). Tiap metode mendapat akun COA sendiri.
  const PRESETS: { name: string; kind: PaymentKind }[] = [
    { name: 'Transfer BCA', kind: 'transfer' },
    { name: 'Transfer BNI', kind: 'transfer' },
    { name: 'Transfer BRI', kind: 'transfer' },
    { name: 'Transfer Mandiri', kind: 'transfer' },
    { name: 'QRIS', kind: 'ewallet' },
    { name: 'DANA', kind: 'ewallet' },
    { name: 'OVO', kind: 'ewallet' },
    { name: 'GoPay', kind: 'ewallet' },
    { name: 'ShopeePay', kind: 'ewallet' }
  ];
  const kindLabel =(k: PaymentKind) => t(`sales.method.${k}` as 'sales.method.cash');

  type Field = 'name' | 'kind' | 'fee_pct' | 'fee_flat' | 'small_tx_limit' | 'small_tx_flat' | 'fee_bearer' | 'account_id';
  type Editor = {
    id: string | null;
    name: string;
    kind: PaymentKind;
    accountId: string; // '' = otomatis (baru) / tetap (ubah)
    feePct: string;
    feeFlat: string;
    smallOn: boolean; // aturan transaksi kecil (BI)
    smallLimit: string;
    smallFlat: string;
    bearer: FeeBearer;
    system: boolean;
    locked: boolean; // tarif milik EraPay
    saving: boolean;
    error: string;
    errors: Partial<Record<Field, string>>;
  };

  let rows = $state<PaymentMethod[]>([]);
  let total = $state(0);
  let offset = $state(0);
  let loading = $state(true);
  let loadError = $state('');
  let notice = $state('');
  let q = $state('');
  let filter = $state<'all' | 'active' | 'inactive'>('all');
  let editor = $state<Editor | null>(null);
  let busyId = $state<string | null>(null);

  // EraPay QRIS: tiap toko memasang API key EraPay-nya sendiri (diverifikasi server, disimpan terenkripsi).
  let era = $state<EraPayConfig | null>(null);
  let eraKey = $state('');
  let eraBusy = $state(false);
  let eraError = $state('');
  $effect(() => {
    if (can('payment_methods', 'update'))
      void erapay
        .config()
        .then((c) => {
          era = c;
          if (c.enabled) void load(); // tarif EraPay mungkin baru saja disegarkan server: ambil ulang daftar metode
        })
        .catch(() => (era = null));
  });
  async function eraSave(e: SubmitEvent) {
    e.preventDefault();
    if (eraBusy || !eraKey.trim()) return;
    eraBusy = true;
    eraError = notice = '';
    try {
      era = await erapay.saveKey(eraKey.trim());
      eraKey = '';
      notice = t('catalog.paymentMethods.era.saved');
      await load();
    } catch (err) {
      eraError = errorMessage(err);
    } finally {
      eraBusy = false;
    }
  }
  // Webhook EraPay -> ARUS: URL penerima untuk didaftarkan di EraPay + rahasia whsec_… yang ditempel di sini.
  let whSecret = $state('');
  let whCopied = $state(false);
  const whUrl = $derived(era?.webhook_path ? `${API_URL || location.origin}${era.webhook_path}` : '');
  async function whCopy() {
    try {
      await navigator.clipboard.writeText(whUrl);
      whCopied = true;
      setTimeout(() => (whCopied = false), 2000);
    } catch {
      /* clipboard tidak tersedia: URL tetap tampil untuk disalin manual */
    }
  }
  async function whSave(e: SubmitEvent) {
    e.preventDefault();
    if (eraBusy || !whSecret.trim()) return;
    eraBusy = true;
    eraError = notice = '';
    try {
      era = await erapay.saveWebhookSecret(whSecret.trim());
      whSecret = '';
      notice = t('catalog.paymentMethods.era.whSaved');
    } catch (err) {
      eraError = errorMessage(err);
    } finally {
      eraBusy = false;
    }
  }
  async function whRemove() {
    if (eraBusy || !confirm(t('catalog.paymentMethods.era.whRemoveConfirm'))) return;
    eraBusy = true;
    eraError = notice = '';
    try {
      await erapay.removeWebhookSecret();
      era = await erapay.config();
      notice = t('catalog.paymentMethods.era.whRemoved');
    } catch (err) {
      eraError = errorMessage(err);
    } finally {
      eraBusy = false;
    }
  }
  async function eraRemove() {
    if (eraBusy || !confirm(t('catalog.paymentMethods.era.removeConfirm'))) return;
    eraBusy = true;
    eraError = notice = '';
    try {
      await erapay.removeKey();
      era = await erapay.config();
      notice = t('catalog.paymentMethods.era.removed');
    } catch (err) {
      eraError = errorMessage(err);
    } finally {
      eraBusy = false;
    }
  }

  let seq = 0;
  async function load() {
    const mine = ++seq;
    loading = true;
    loadError = '';
    try {
      const res = await api.list({ q: q.trim(), active: filter === 'all' ? undefined : filter === 'active', limit: PAGE, offset });
      if (mine !== seq) return;
      rows = res.data;
      total = res.total;
    } catch (err) {
      if (mine === seq) loadError = errorMessage(err);
    } finally {
      if (mine === seq) loading = false;
    }
  }

  $effect(() => {
    void q;
    void filter;
    return later(() => {
      offset = 0;
      void load();
    });
  });

  function go(next: number) {
    offset = Math.max(0, next);
    void load();
  }

  // Pilihan akun COA hanya untuk pengguna yang boleh melihat bagan akun; selain itu akun diurus otomatis oleh server.
  let accounts = $state<Account[]>([]);
  async function loadAccounts() {
    if (!can('accounts', 'view')) return;
    try {
      accounts = (await accounting.accounts()).filter((a) => a.kind === 'ledger' && a.active && (a.class === 'asset' || a.class === 'liability'));
    } catch {
      accounts = [];
    }
  }
  const accountOptions = (ed: Editor) => {
    const internal = isWalletKind(ed.kind);
    const opts = accounts.filter((a) => a.class === 'asset' || internal).map((a) => ({ value: a.id, label: `${a.code} · ${a.name}` }));
    return ed.id ? opts : [{ value: '', label: t('catalog.paymentMethods.accountAuto') }, ...opts];
  };

  const canWrite = (m: PaymentMethod | null) => (m ? can('payment_methods', 'update') : can('payment_methods', 'create'));
  const openNew = () => {
    void loadAccounts();
    editor = { id: null, accountId: '', name: '', kind: 'ewallet', feePct: '', feeFlat: '', smallOn: false, smallLimit: '', smallFlat: '', bearer: 'store', system: false, locked: false, saving: false, error: '', errors: {} };
  };
  const openMethod = (m: PaymentMethod) => {
    void loadAccounts();
    editor = { id: m.id, accountId: m.account?.id ?? '', name: m.name, kind: m.kind, feePct: Number(m.fee_pct) ? m.fee_pct : '', feeFlat: Number(m.fee_flat) ? m.fee_flat : '', smallOn: Number(m.small_tx_limit) > 0, smallLimit: Number(m.small_tx_limit) ? m.small_tx_limit : '', smallFlat: Number(m.small_tx_flat) ? m.small_tx_flat : '', bearer: m.fee_bearer ?? 'store', system: m.is_system, locked: !!m.fee_locked, saving: false, error: '', errors: {} };
  };

  /** Ringkasan biaya untuk tabel, mis. "0,7% + Rp100"; "—" bila tanpa biaya. Metode terkunci EraPay: rincian MDR + markup bila sudah ada. */
  function feeText(m: PaymentMethod): string {
    const parts: string[] = [];
    if (m.fee_locked && era?.mdr_fee_pct != null && era?.platform_fee_pct != null && (Number(era.mdr_fee_pct) > 0 || Number(era.platform_fee_pct) > 0)) {
      parts.push(t('catalog.paymentMethods.feeBreakdown', { mdr: formatNumber(Number(era.mdr_fee_pct), { maximumFractionDigits: 2 }), platform: formatNumber(Number(era.platform_fee_pct), { maximumFractionDigits: 2 }) }));
    } else if (Number(m.fee_pct) > 0) parts.push(`${formatNumber(Number(m.fee_pct), { maximumFractionDigits: 2 })}%`);
    if (Number(m.fee_flat) > 0) parts.push(formatCurrency(Number(m.fee_flat), { maximumFractionDigits: 2 }));
    if (Number(m.small_tx_limit) > 0) parts.push(t('catalog.paymentMethods.smallTxText', { limit: formatCurrency(Number(m.small_tx_limit), { maximumFractionDigits: 2 }), flat: formatCurrency(Number(m.small_tx_flat), { maximumFractionDigits: 2 }) }));
    if (!parts.length) return t('catalog.paymentMethods.noFee');
    return `${parts.join(' + ')} · ${t(m.fee_bearer === 'customer' ? 'catalog.paymentMethods.bearerCustomer' : 'catalog.paymentMethods.bearerStore')}`;
  }

  const DEC_RE = /^\d+([.,]\d{1,2})?$/;

  async function save(ev: SubmitEvent) {
    ev.preventDefault();
    if (!editor) return;
    const ed = editor;
    ed.error = '';
    const next: Partial<Record<Field, string>> = {};
    const name = checkName(ed.name);
    if (name.code) next.name = fieldMessage(name.code);
    const pct = ed.feePct.trim().replace(',', '.');
    const flat = ed.feeFlat.trim().replace(',', '.');
    if (pct && (!DEC_RE.test(ed.feePct.trim()) || Number(pct) > 100)) next.fee_pct = fieldMessage('INVALID');
    if (flat && !DEC_RE.test(ed.feeFlat.trim())) next.fee_flat = fieldMessage('INVALID');
    const sLimit = ed.smallOn ? ed.smallLimit.trim().replace(',', '.') : '';
    const sFlat = ed.smallOn ? ed.smallFlat.trim().replace(',', '.') : '';
    if (ed.smallOn && (!sLimit || !DEC_RE.test(ed.smallLimit.trim()) || Number(sLimit) <= 0)) next.small_tx_limit = fieldMessage(sLimit ? 'INVALID' : 'REQUIRED');
    if (sFlat && !DEC_RE.test(ed.smallFlat.trim())) next.small_tx_flat = fieldMessage('INVALID');
    ed.errors = next;
    if (Object.keys(next).length) return;

    // Kolom biaya yang kosong TIDAK dikirim: API membaca angka sebagai json.Number dan menolak teks kosong ("").
    const body = { name: name.value, kind: ed.kind, fee_bearer: ed.bearer, ...(ed.accountId ? { account_id: ed.accountId } : {}), ...(pct ? { fee_pct: pct } : {}), ...(flat ? { fee_flat: flat } : {}), ...(sLimit ? { small_tx_limit: sLimit } : {}), ...(sFlat ? { small_tx_flat: sFlat } : {}) };
    ed.saving = true;
    try {
      if (ed.id) {
        await api.update(ed.id, body);
        notice = t('catalog.saved');
      } else {
        await api.create(body);
        notice = t('catalog.created');
      }
      editor = null;
      await load();
    } catch (err) {
      if (err instanceof ApiError && err.code === 'VALIDATION') {
        for (const [k, c] of Object.entries(err.fields)) ed.errors[k as Field] = fieldMessage(c);
      } else if (err instanceof ApiError && err.code === 'NAME_TAKEN') {
        ed.errors.name = errorMessage(err);
      } else {
        ed.error = errorMessage(err);
      }
    } finally {
      ed.saving = false;
    }
  }

  async function toggle(m: PaymentMethod) {
    busyId = m.id;
    notice = loadError = '';
    try {
      await api.setActive(m.id, !m.active);
      notice = t(m.active ? 'catalog.archived' : 'catalog.restored', { name: m.name });
      await load();
    } catch (err) {
      loadError = errorMessage(err);
    } finally {
      busyId = null;
    }
  }

  const inputClass = 'w-full field-control';
  const labelClass = 'text-[11.5px] font-semibold uppercase tracking-wide mb-1.5 block text-[var(--text-tertiary)]';
</script>

<svelte:head><title>{t('catalog.paymentMethods.docTitle')}</title></svelte:head>

<div class="px-4 lg:px-6 py-3 border-b border-[var(--border-subtle)] bg-[var(--surface-sunken)]">
  <div class="flex flex-wrap items-center justify-between gap-2 max-w-[1600px] mx-auto">
    <h2 class="font-display font-bold text-[13px] tracking-wide uppercase">{t('catalog.paymentMethods.title')}</h2>
    <div class="flex items-center gap-1.5 text-[12px] font-medium">
      <a href="/dashboard" class="text-[var(--color-primary-600)]">{t('nav.dashboard')}</a>
      <span class="text-[var(--text-tertiary)]">/</span>
      <span class="text-[var(--text-tertiary)]">{t('catalog.paymentMethods.title')}</span>
    </div>
  </div>
</div>

<main class="p-4 lg:p-6 space-y-4 max-w-full mx-auto w-full">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="font-display font-bold text-[19px]">{t('catalog.paymentMethods.title')}</h1>
      <p class="text-[12px] mt-0.5 text-[var(--text-tertiary)]">{t('catalog.paymentMethods.subtitle')}</p>
    </div>
    {#if can('payment_methods', 'create')}
      <button type="button" class="btn btn-primary !text-[12.5px]" onclick={openNew}><i class="icon-plus text-[13px]"></i>{t('catalog.paymentMethods.add')}</button>
    {/if}
  </div>

  {#if era?.server_ready && can('payment_methods', 'update')}
    <section class="surface-card !p-0 overflow-hidden" aria-labelledby="era-title">
      <header class="flex flex-wrap items-center gap-3 px-4 py-3.5 border-b border-[var(--border-subtle)]">
        <span class="grid place-items-center size-10 shrink-0 rounded-lg bg-[color-mix(in_oklab,var(--color-primary-500)_14%,transparent)] text-[var(--color-primary-600)]">
          <i class="icon-qr-code text-[20px]"></i>
        </span>
        <div class="min-w-0 grow">
          <h2 id="era-title" class="font-display font-bold text-[15px] leading-tight">{t('catalog.paymentMethods.era.title')}</h2>
          <p class="text-[12px] mt-0.5 text-[var(--text-tertiary)]">{t('catalog.paymentMethods.era.desc')}</p>
        </div>
        {#if era.configured}
          <div class="flex items-center gap-2">
            <span class="badge-soft badge-success"><i class="icon-circle-check me-1 text-[12px]"></i>{t('catalog.paymentMethods.era.installed')}</span>
            <span class="font-mono text-[12px] text-[var(--text-secondary)]" title={t('catalog.paymentMethods.era.keyLabel')}>epk_…{era.key_hint}</span>
            {#if era.environment}<span class="badge-soft {era.environment === 'production' ? 'badge-info' : 'badge-warning'}">{t(`catalog.paymentMethods.era.env.${era.environment}` as 'catalog.paymentMethods.era.env.production')}</span>{/if}
          </div>
        {:else}
          <span class="badge-soft badge-neutral">{t('catalog.paymentMethods.era.none')}</span>
        {/if}
      </header>
      <form class="px-4 py-4 space-y-2" onsubmit={eraSave}>
        <label for="era-key" class={labelClass}>{t('catalog.paymentMethods.era.keyLabel')}</label>
        <div class="flex flex-wrap items-stretch gap-2">
          <div class="relative grow basis-72">
            <i class="icon-key-round text-[15px] absolute start-3 top-1/2 -translate-y-1/2 text-[var(--text-tertiary)] pointer-events-none" aria-hidden="true"></i>
            <input id="era-key" type="password" class="{inputClass} font-mono" style="padding-inline-start: 2.5rem" bind:value={eraKey} placeholder="epk_prd_xxxxxxxx_…" autocomplete="off" spellcheck="false" maxlength="120" />
          </div>
          <button type="submit" class="btn btn-primary !text-[12.5px] whitespace-nowrap" disabled={eraBusy || !eraKey.trim()}>
            <i class="icon-shield-check text-[14px]"></i>{eraBusy ? t('catalog.saving') : era.configured ? t('catalog.paymentMethods.era.replace') : t('catalog.paymentMethods.era.save')}
          </button>
          {#if era.configured}
            <button type="button" class="btn !text-[12.5px] whitespace-nowrap text-[var(--color-danger-600)]" onclick={eraRemove} disabled={eraBusy}>
              <i class="icon-trash-2 text-[14px]"></i>{t('catalog.paymentMethods.era.remove')}
            </button>
          {/if}
        </div>
        <p class="flex items-start gap-1.5 text-[12px] text-[var(--text-tertiary)]">
          <i class="icon-lock text-[13px] mt-px shrink-0"></i><span>{t('catalog.paymentMethods.era.help')}</span>
        </p>
        {#if eraError}
          <ErrorAlert message={eraError} />
        {/if}
      </form>
      {#if era.configured && whUrl}
        <div class="px-4 pb-4 pt-3 space-y-2 border-t border-[var(--border-subtle)]">
          <span class={labelClass}>{t('catalog.paymentMethods.era.whLabel')}</span>
          <p class="text-[12px] text-[var(--text-tertiary)]">{t('catalog.paymentMethods.era.whHelp')}</p>
          <div class="flex flex-wrap items-stretch gap-2">
            <input class="{inputClass} font-mono grow basis-72 !text-[12px]" readonly value={whUrl} onfocus={(e) => e.currentTarget.select()} aria-label={t('catalog.paymentMethods.era.whUrl')} />
            <button type="button" class="btn !text-[12.5px] whitespace-nowrap" onclick={whCopy}>
              <i class="icon-copy text-[14px]"></i>{whCopied ? t('catalog.paymentMethods.era.whCopied') : t('catalog.paymentMethods.era.whCopy')}
            </button>
          </div>
          {#if era.webhook_hint}
            <p class="text-[12.5px] font-semibold text-[var(--color-success-600)]"><i class="icon-circle-check me-1"></i>{t('catalog.paymentMethods.era.whSet')} ····{era.webhook_hint}</p>
          {/if}
          <form class="flex flex-wrap items-stretch gap-2" onsubmit={whSave}>
            <input type="password" class="{inputClass} font-mono grow basis-72" bind:value={whSecret} placeholder={t('catalog.paymentMethods.era.whPlaceholder')} autocomplete="off" spellcheck="false" maxlength="200" aria-label={t('catalog.paymentMethods.era.whPlaceholder')} />
            <button type="submit" class="btn btn-primary !text-[12.5px] whitespace-nowrap" disabled={eraBusy || !whSecret.trim()}>
              <i class="icon-shield-check text-[14px]"></i>{eraBusy ? t('catalog.saving') : t('catalog.paymentMethods.era.whSave')}
            </button>
            {#if era.webhook_hint}
              <button type="button" class="btn !text-[12.5px] whitespace-nowrap text-[var(--color-danger-600)]" onclick={whRemove} disabled={eraBusy}>
                <i class="icon-trash-2 text-[14px]"></i>{t('catalog.paymentMethods.era.whRemove')}
              </button>
            {/if}
          </form>
        </div>
      {/if}
    </section>
  {/if}

  {#if notice}
    <div role="status" class="flex items-center gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-success">
      <i class="icon-circle-check text-[14px] shrink-0"></i><span>{notice}</span>
      <button type="button" class="ms-auto" aria-label={t('catalog.close')} onclick={() => (notice = '')}><i class="icon-x text-[13px]"></i></button>
    </div>
  {/if}
  {#if loadError}
    <ErrorAlert message={`${t('catalog.loadFailed')} ${loadError}`} />
  {/if}

  <div class="surface-card !p-0 overflow-hidden">
    <div class="flex flex-wrap items-center gap-2 p-3 border-b border-[var(--border-subtle)]">
      <div class="relative grow sm:grow-0 sm:w-72">
        <i class="icon-search text-[13px] absolute start-3 top-1/2 -translate-y-1/2 text-[var(--text-tertiary)]"></i>
        <input type="search" class="{inputClass} !ps-8" placeholder={t('catalog.paymentMethods.search')} aria-label={t('catalog.paymentMethods.search')} bind:value={q} maxlength="60" />
      </div>
      <Select class="!w-auto min-w-40" ariaLabel={t('catalog.status')} bind:value={filter} options={[{ value: 'all', label: t('catalog.filter.all') }, { value: 'active', label: t('catalog.filter.active') }, { value: 'inactive', label: t('catalog.filter.inactive') }]} />
    </div>

    <div class="overflow-x-auto scroll-thin">
      <table class="w-full text-[12.5px] min-w-[760px]">
        <thead>
          <tr class="text-[11.5px] uppercase tracking-wide text-[var(--text-tertiary)]">
            <th class="p-3 text-start" scope="col">{t('catalog.name')}</th>
            <th class="p-3 text-start" scope="col">{t('catalog.paymentMethods.kind')}</th>
            <th class="p-3 text-start" scope="col">{t('catalog.paymentMethods.account')}</th>
            <th class="p-3 text-end" scope="col">{t('catalog.paymentMethods.fee')}</th>
            <th class="p-3 text-start" scope="col">{t('catalog.status')}</th>
            <th class="p-3 text-end" scope="col"></th>
          </tr>
        </thead>
        <tbody>
          {#each rows as m (m.id)}
            <tr class="border-t border-[var(--border-subtle)] hover:bg-[var(--surface-sunken)]">
              <td class="p-3 font-semibold">
                {m.name}
                {#if m.is_system}<span class="badge-soft badge-info ms-1.5">{t('catalog.paymentMethods.system')}</span>{/if}
              </td>
              <td class="p-3">{kindLabel(m.kind)}</td>
              <td class="p-3">{#if m.account}<span class="tabular-nums text-[var(--text-secondary)]">{m.account.code}</span> {m.account.name}{:else}<span class="text-[var(--text-tertiary)]">—</span>{/if}</td>
              <td class="p-3 text-end tabular-nums">{feeText(m)}{#if m.fee_locked}<span class="badge-soft badge-info ms-1.5" title={t('catalog.paymentMethods.feeLockedHint')}>{t('catalog.paymentMethods.feeEraPay')}</span>{/if}</td>
              <td class="p-3"><span class="badge-soft {m.active ? 'badge-success' : 'badge-danger'}">{m.active ? t('catalog.active') : t('catalog.inactive')}</span></td>
              <td class="p-3 text-end whitespace-nowrap">
                <button type="button" class="header-icon-btn !size-8" aria-label={canWrite(m) ? t('catalog.edit') : t('catalog.view')} onclick={() => openMethod(m)}>
                  <i class="{canWrite(m) ? 'icon-pencil' : 'icon-eye'} text-[13px]"></i>
                </button>
                {#if can('payment_methods', 'update') && !m.is_system}
                  <button
                    type="button"
                    class="header-icon-btn !size-8"
                    aria-label={m.active ? t('catalog.archive') : t('catalog.restore')}
                    title={m.active ? t('catalog.archive') : t('catalog.restore')}
                    disabled={busyId === m.id}
                    onclick={() => toggle(m)}
                  >
                    <i class="{m.active ? 'icon-archive' : 'icon-rotate-ccw'} text-[13px]"></i>
                  </button>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="6" class="p-6 text-center text-[var(--text-tertiary)]">{loading ? '…' : q.trim() || filter !== 'all' ? t('catalog.emptySearch') : t('catalog.empty')}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>

    {#if total > 0}
      <div class="flex flex-wrap items-center justify-between gap-2 p-3 border-t border-[var(--border-subtle)] text-[12px] text-[var(--text-tertiary)]">
        <span>{t('catalog.range', { from: offset + 1, to: Math.min(offset + PAGE, total), total })}</span>
        <div class="flex gap-1.5">
          <button type="button" class="btn !text-[12px]" disabled={offset === 0 || loading} onclick={() => go(offset - PAGE)}>{t('catalog.prev')}</button>
          <button type="button" class="btn !text-[12px]" disabled={offset + PAGE >= total || loading} onclick={() => go(offset + PAGE)}>{t('catalog.next')}</button>
        </div>
      </div>
    {/if}
  </div>
  <p class="text-[11.5px] text-[var(--text-tertiary)]">{t('catalog.archiveHint')}</p>
</main>

{#if editor}
  {@const ed = editor}
  {@const ro = ed.id !== null && !can('payment_methods', 'update')}
  <Modal title={ed.id ? t('catalog.paymentMethods.edit') : t('catalog.paymentMethods.add')} onclose={() => (editor = null)}>
    <form class="space-y-3.5" onsubmit={save} novalidate>
      {#if ed.error}
        <ErrorAlert message={ed.error} />
      {/if}

      {#if !ed.id}
        <div>
          <span class={labelClass}>{t('catalog.paymentMethods.presets')}</span>
          <div class="flex flex-wrap gap-1.5">
            {#each PRESETS as p (p.name)}
              <button type="button" class="btn !text-[11.5px] !py-1" onclick={() => { ed.name = p.name; ed.kind = p.kind; }}>{p.name}</button>
            {/each}
          </div>
        </div>
      {/if}
      <div>
        <label for="pm-name" class={labelClass}>{t('catalog.name')}</label>
        <input id="pm-name" class={inputClass} bind:value={ed.name} maxlength="60" disabled={ro} aria-invalid={!!ed.errors.name} use:focusOnMount />
        {#if ed.errors.name}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{ed.errors.name}</p>{:else}<p class="text-[11px] mt-1 text-[var(--text-tertiary)]">{t('catalog.paymentMethods.nameHint')}</p>{/if}
      </div>
      <div>
        <label for="pm-kind" class={labelClass}>{t('catalog.paymentMethods.kind')}</label>
        {#if ed.id && (ed.kind === 'cash' || isWalletKind(ed.kind))}
          <input id="pm-kind" class={inputClass} value={kindLabel(ed.kind)} disabled />
          <p class="text-[11px] mt-1 text-[var(--text-tertiary)]">{t(isWalletKind(ed.kind) ? 'catalog.paymentMethods.walletHint' : 'catalog.paymentMethods.systemHint')}</p>
        {:else}
          <Select id="pm-kind" ariaLabel={t('catalog.paymentMethods.kind')} bind:value={ed.kind} options={NEW_KINDS.map((k) => ({ value: k, label: kindLabel(k) }))} />
          <p class="text-[11px] mt-1 text-[var(--text-tertiary)]">{t('catalog.paymentMethods.kindHint')} {t('catalog.paymentMethods.kindCashHint')}</p>
        {/if}
        {#if ed.errors.kind}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{ed.errors.kind}</p>{/if}
      </div>

      {#if ed.kind !== 'cash' && !isWalletKind(ed.kind)}
        <div>
          <span class={labelClass}>{t('catalog.paymentMethods.fee')}</span>
          <div class="grid gap-3 sm:grid-cols-2">
            <div>
              <label for="pm-fee-pct" class="text-[11.5px] mb-1 block text-[var(--text-secondary)]">{t('catalog.paymentMethods.feePct')}</label>
              <input id="pm-fee-pct" inputmode="decimal" class={inputClass} bind:value={ed.feePct} maxlength="6" placeholder="0" disabled={ro || ed.locked} aria-invalid={!!ed.errors.fee_pct} />
              {#if ed.errors.fee_pct}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{ed.errors.fee_pct}</p>{/if}
            </div>
            <div>
              <label for="pm-fee-flat" class="text-[11.5px] mb-1 block text-[var(--text-secondary)]">{t('catalog.paymentMethods.feeFlat')}</label>
              <input id="pm-fee-flat" inputmode="decimal" class={inputClass} bind:value={ed.feeFlat} maxlength="12" placeholder="0" disabled={ro || ed.locked} aria-invalid={!!ed.errors.fee_flat} />
              {#if ed.errors.fee_flat}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{ed.errors.fee_flat}</p>{/if}
            </div>
          </div>
          <p class="text-[11px] mt-1 text-[var(--text-tertiary)]">{t(ed.locked ? 'catalog.paymentMethods.feeLockedHint' : 'catalog.paymentMethods.feeHint')}</p>
          <div class="mt-3 rounded-lg border border-[var(--border)] bg-[var(--surface-muted,transparent)] p-3">
            <label class="flex items-start gap-2 text-[13px] font-semibold">
              <input type="checkbox" class="mt-1" bind:checked={ed.smallOn} disabled={ro || ed.locked} />
              <span>{t('catalog.paymentMethods.smallTx')}<span class="block text-[11.5px] font-normal text-[var(--text-tertiary)]">{t('catalog.paymentMethods.smallTxHint')}</span></span>
            </label>
            {#if ed.smallOn}
              <div class="grid gap-3 sm:grid-cols-2 mt-3">
                <div>
                  <label for="pm-small-limit" class="text-[11.5px] mb-1 block text-[var(--text-secondary)]">{t('catalog.paymentMethods.smallTxLimit')}</label>
                  <input id="pm-small-limit" inputmode="decimal" class={inputClass} bind:value={ed.smallLimit} maxlength="12" placeholder="100000" disabled={ro || ed.locked} aria-invalid={!!ed.errors.small_tx_limit} />
                  {#if ed.errors.small_tx_limit}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{ed.errors.small_tx_limit}</p>{/if}
                </div>
                <div>
                  <label for="pm-small-flat" class="text-[11.5px] mb-1 block text-[var(--text-secondary)]">{t('catalog.paymentMethods.smallTxFlat')}</label>
                  <input id="pm-small-flat" inputmode="decimal" class={inputClass} bind:value={ed.smallFlat} maxlength="12" placeholder="500" disabled={ro || ed.locked} aria-invalid={!!ed.errors.small_tx_flat} />
                  {#if ed.errors.small_tx_flat}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{ed.errors.small_tx_flat}</p>{/if}
                </div>
              </div>
            {/if}
          </div>
          <div class="mt-3">
            <label for="pm-bearer" class="text-[11.5px] mb-1 block text-[var(--text-secondary)]">{t('catalog.paymentMethods.bearer')}</label>
            <Select id="pm-bearer" ariaLabel={t('catalog.paymentMethods.bearer')} bind:value={ed.bearer} disabled={ro} options={[{ value: 'store', label: t('catalog.paymentMethods.bearerStore') }, { value: 'customer', label: t('catalog.paymentMethods.bearerCustomer') }]} />
            <p class="text-[11px] mt-1 text-[var(--text-tertiary)]">{t(ed.bearer === 'customer' ? 'catalog.paymentMethods.bearerCustomerHint' : 'catalog.paymentMethods.bearerStoreHint')}</p>
            {#if ed.errors.fee_bearer}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{ed.errors.fee_bearer}</p>{/if}
          </div>
        </div>
      {:else}
        <p class="text-[11.5px] text-[var(--text-tertiary)]">{t('catalog.paymentMethods.feeCash')}</p>
      {/if}

      {#if can('accounts', 'view') && accounts.length}
        <div>
          <label for="pm-account" class={labelClass}>{t('catalog.paymentMethods.account')}</label>
          <Select id="pm-account" ariaLabel={t('catalog.paymentMethods.account')} bind:value={ed.accountId} disabled={ro} options={accountOptions(ed)} />
          <p class="text-[11px] mt-1 text-[var(--text-tertiary)]">{t('catalog.paymentMethods.accountHint')}</p>
          {#if ed.errors.account_id}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{ed.errors.account_id}</p>{/if}
        </div>
      {/if}

      <div class="flex justify-end gap-2 pt-1">
        <button type="button" class="btn !text-[12.5px]" onclick={() => (editor = null)}>{ro ? t('catalog.close') : t('catalog.cancel')}</button>
        {#if !ro}
          <button type="submit" class="btn btn-primary !text-[12.5px]" disabled={ed.saving}>{ed.saving ? t('catalog.saving') : t('catalog.save')}</button>
        {/if}
      </div>
    </form>
  </Modal>
{/if}
