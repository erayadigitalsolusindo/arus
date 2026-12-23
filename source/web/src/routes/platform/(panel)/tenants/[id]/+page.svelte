<script lang="ts">
  import { onMount } from 'svelte';
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { API_URL } from '#lib/api/client.ts';
  import { platformApi, type DeleteSchedule, type TenantDetail, type TenantAuditItem, type TenantPlan, type PlanRow } from '#lib/platform/api.ts';
  import Select from '#lib/components/Select.svelte';
  import DatePicker from '#lib/components/DatePicker.svelte';
  import ErrorAlert from '#lib/components/ErrorAlert.svelte';
  import { startImpersonation } from '#lib/auth/session.svelte.ts';
  import { t, tryT, formatDate, formatDateTime, formatNumber } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';
  import Avatar from '#lib/platform/Avatar.svelte';
  import StatCard from '#lib/platform/StatCard.svelte';
  import DeviceList from '#lib/platform/DeviceList.svelte';
  import StatusPill from '#lib/platform/StatusPill.svelte';
  import { relativeTime } from '#lib/platform/relative.ts';
  import { canPlatform } from '#lib/platform/session.svelte.ts';

  const id = $derived(page.params.id ?? '');

  let tenant = $state<TenantDetail | null>(null);
  let loading = $state(true);
  let error = $state('');
  let busy = $state(false);
  let audit = $state<TenantAuditItem[]>([]);
  let auditCursor = $state('');
  let auditLoading = $state(false);
  let windowDays = $state('0');
  let savingWindow = $state(false);
  let windowSaved = $state(false);

  let idName = $state('');
  let idCode = $state('');
  let savingId = $state(false);
  let idSaved = $state(false);
  const idValid = $derived(idName.trim().length >= 1 && idName.trim().length <= 100 && /^[a-z0-9][a-z0-9_-]{1,31}$/.test(idCode.trim().toLowerCase()));
  const idDirty = $derived(!!tenant && (idName.trim() !== tenant.name || idCode.trim().toLowerCase() !== tenant.code));
  async function saveIdentity() {
    if (!tenant || !idValid || !idDirty || savingId) return;
    savingId = true;
    error = '';
    idSaved = false;
    try {
      await platformApi.renameTenant(id, idName.trim(), idCode.trim().toLowerCase());
      await Promise.all([load(), loadAudit()]);
      idSaved = true;
    } catch (err) {
      error = errorMessage(err);
    } finally {
      savingId = false;
    }
  }

  // Jenis & lokasi tenant (penanda opsional untuk operator)
  let tType = $state('');
  let tLoc = $state('');
  let knownTypes = $state<string[]>([]);
  let savingProfile = $state(false);
  let profileSaved = $state(false);
  const profileDirty = $derived(!!tenant && (tType.trim() !== tenant.tenant_type || tLoc.trim() !== tenant.location));
  async function saveProfile() {
    if (!tenant || !profileDirty || savingProfile) return;
    savingProfile = true;
    error = '';
    profileSaved = false;
    try {
      await platformApi.setTenantProfile(id, tType.trim(), tLoc.trim());
      await Promise.all([load(), loadAudit()]);
      profileSaved = true;
    } catch (err) {
      error = errorMessage(err);
    } finally {
      savingProfile = false;
    }
  }

  // ---- ERAPAY ----
  let eraActive = $state<boolean | null>(null); // null = belum diketahui / ERAPAY tak terjangkau
  let eraAgreed = $state(false);
  let eraBusy = $state(false);
  let eraDone = $state(false);
  let eraMerchant = $state(''); // status merchant di ERAPAY; selain 'approved' = form ACC tarif muncul
  // Tarif ACC (input teks: persen untuk bps, rupiah untuk nominal). Tanpa nilai bawaan: keputusan bisnis.
  let feeMdrPct = $state('');
  let feePlatPct = $state('');
  let feeMdrFix = $state('');
  let feePlatFix = $state('');
  let feeFlatUpTo = $state('');
  let feeFlatFee = $state('');
  const num = (v: string) => (v.trim() === '' ? 0 : Number(v.replace(',', '.')));
  const needApprove = $derived(eraMerchant !== '' && eraMerchant !== 'approved');
  const feesOk = $derived.by(() => {
    const [a, b, c, d, e, f] = [feeMdrPct, feePlatPct, feeMdrFix, feePlatFix, feeFlatUpTo, feeFlatFee].map(num);
    return [a, b, c, d, e, f].every((n) => Number.isFinite(n) && n >= 0) && [c, d, e, f].every(Number.isInteger) && feeMdrPct + feeMdrFix !== '' && feePlatPct + feePlatFix !== '' && (e > 0) === (f > 0);
  });
  let eraKeyHint = $state(''); // '' = key belum dipasang
  // Webhook EraPay -> ARUS: URL penerima (didaftarkan di EraPay) + rahasia whsec_… yang ditempel di sini.
  let eraWhPath = $state('');
  let eraWhHint = $state(''); // '' = rahasia belum dipasang
  let eraWhSecret = $state('');
  let eraWhBusy = $state(false);
  let eraWhCopied = $state(false);
  const eraWhUrl = $derived(eraWhPath ? `${API_URL || location.origin}${eraWhPath}` : '');
  async function copyWhUrl() {
    try {
      await navigator.clipboard.writeText(eraWhUrl);
      eraWhCopied = true;
      setTimeout(() => (eraWhCopied = false), 2000);
    } catch {
      /* clipboard tidak tersedia: URL tetap tampil untuk disalin manual */
    }
  }
  async function autoWebhook() {
    if (eraWhBusy || !eraStepOk) return;
    eraWhBusy = true;
    error = '';
    try {
      eraWhHint = (await platformApi.erapayWebhookRegister(id, eraPass, eraCode.trim())).webhook_hint;
      await loadAudit();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      eraPass = '';
      eraCode = '';
      eraWhBusy = false;
    }
  }
  async function saveWebhook(remove: boolean) {
    if (eraWhBusy || !eraStepOk || (!remove && !eraWhSecret.trim())) return;
    eraWhBusy = true;
    error = '';
    try {
      if (remove) {
        await platformApi.erapayWebhookRemove(id, eraPass, eraCode.trim());
        eraWhHint = '';
      } else {
        eraWhHint = (await platformApi.erapayWebhookSave(id, eraWhSecret.trim(), eraPass, eraCode.trim())).webhook_hint;
        eraWhSecret = '';
      }
      await loadAudit();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      eraPass = '';
      eraCode = '';
      eraWhBusy = false;
    }
  }
  let eraKey = $state('');
  let eraKeyBusy = $state(false);
  let eraKeySaved = $state(false);
  let eraPartner = $state(false); // tombol PARTNER PAYMENT (checkout hosted) di kasir tenant
  let eraPartnerBusy = $state(false);
  async function togglePartner() {
    if (eraPartnerBusy) return;
    eraPartnerBusy = true;
    error = '';
    try {
      eraPartner = (await platformApi.erapayPartner(id, !eraPartner)).partner_payment;
      await loadAudit();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      eraPartnerBusy = false;
    }
  }
  async function loadEra() {
    try {
      const st = await platformApi.erapayStatus(id);
      eraActive = st.active;
      eraMerchant = st.merchant_status ?? '';
      eraKeyHint = st.key_configured ? st.key_hint : '';
      eraPartner = st.partner_payment === true;
      eraWhPath = st.webhook_path ?? '';
      eraWhHint = st.webhook_hint ?? '';
    } catch {
      eraActive = null;
    }
  }
  let eraPass = $state('');
  let eraCode = $state('');
  const eraStepOk = $derived(eraPass.length > 0 && /^\d{6}$/.test(eraCode.trim()));
  const feeBody = () => ({ mdr_bps: Math.round(num(feeMdrPct) * 100), platform_bps: Math.round(num(feePlatPct) * 100), mdr_fixed: num(feeMdrFix), platform_fixed: num(feePlatFix), mdr_flat_up_to: num(feeFlatUpTo), mdr_flat_fee: num(feeFlatFee) });
  // Satu jalur untuk key otomatis (apiKey kosong) dan key manual; password + TOTP baru diminta server.
  async function saveEraKey(auto: boolean) {
    if (eraKeyBusy || !eraStepOk || (!auto && !eraKey.trim()) || (auto && needApprove && !feesOk)) return;
    eraKeyBusy = true;
    error = '';
    eraKeySaved = false;
    try {
      const r = auto ? await platformApi.erapayIssueKey(id, eraPass, eraCode.trim(), needApprove ? feeBody() : undefined) : await platformApi.erapaySaveKey(id, eraKey.trim(), eraPass, eraCode.trim());
      eraKeyHint = r.key_hint;
      if (auto) eraMerchant = 'approved';
      eraKey = '';
      eraKeySaved = true;
      await loadAudit();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      eraPass = '';
      eraCode = '';
      eraKeyBusy = false;
    }
  }
  async function quickstartEra() {
    if (eraKeyBusy || !eraAgreed || !eraStepOk) return;
    eraKeyBusy = true;
    error = '';
    try {
      const r = await platformApi.erapayQuickstart(id, eraPass, eraCode.trim());
      eraActive = r.active;
      eraMerchant = 'approved';
      eraKeyHint = r.key_hint;
      eraWhHint = r.webhook_hint ?? eraWhHint;
      eraDone = true;
      await loadAudit();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      eraPass = '';
      eraCode = '';
      eraKeyBusy = false;
    }
  }
  async function activateEra() {
    if (!eraAgreed || eraBusy) return;
    eraBusy = true;
    error = '';
    try {
      eraActive = (await platformApi.erapayActivate(id)).active;
      eraDone = true;
      await loadAudit();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      eraBusy = false;
    }
  }

  // ---- Ubah email pengguna ----
  let emailUser = $state<string | null>(null);
  let emailValue = $state('');
  let savingEmail = $state(false);
  let emailSaved = $state('');
  const emailShapeOk = $derived(/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(emailValue.trim()));
  function startEmail(u: TenantDetail['users'][number]) {
    emailUser = u.id;
    emailValue = u.email;
    emailSaved = '';
    error = '';
  }
  async function saveEmail(u: TenantDetail['users'][number]) {
    const next = emailValue.trim();
    if (savingEmail || !emailShapeOk || next.toLowerCase() === u.email.toLowerCase()) return;
    savingEmail = true;
    error = '';
    try {
      await platformApi.changeUserEmail(id, u.id, next);
      emailUser = null;
      emailSaved = u.id;
      await Promise.all([load(), loadAudit()]);
    } catch (err) {
      error = errorMessage(err);
    } finally {
      savingEmail = false;
    }
  }

  type Tab = 'overview' | 'users' | 'plan' | 'erapay' | 'activity' | 'danger';
  let eraSub = $state<'key' | 'webhook'>('key');
  let tab = $state<Tab>('overview');
  const tabs = $derived<{ key: Tab; label: string; icon: string; badge?: number }[]>([
    { key: 'overview', label: t('platform.tenant.tabOverview'), icon: 'layout-dashboard' },
    { key: 'users', label: t('platform.tenant.users'), icon: 'users', badge: tenant?.users.length },
    { key: 'plan', label: t('platform.tenant.tabPlan'), icon: 'badge-dollar-sign' },
    { key: 'erapay', label: t('platform.tenant.erapayTitle'), icon: 'wallet' },
    { key: 'activity', label: t('platform.tenant.auditTitle'), icon: 'history' },
    { key: 'danger', label: t('platform.tenant.tabDanger'), icon: 'triangle-alert' }
  ]);

  async function load() {
    loading = true;
    error = '';
    try {
      tenant = await platformApi.tenant(id);
      windowDays = String(tenant.sale_edit_window_days);
      idName = tenant.name;
      idCode = tenant.code;
      tType = tenant.tenant_type;
      tLoc = tenant.location;
      void loadEra();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      loading = false;
    }
  }

  async function loadAudit(more = false) {
    auditLoading = true;
    try {
      const res = await platformApi.tenantAudit(id, more ? auditCursor : '');
      audit = more ? [...audit, ...res.items] : res.items;
      auditCursor = res.next_cursor;
    } catch (err) {
      error = errorMessage(err);
    } finally {
      auditLoading = false;
    }
  }

  // ---- Paket langganan ----
  let tplan = $state<TenantPlan | null>(null);
  let planList = $state<PlanRow[]>([]);
  let planChoice = $state(''); // '' = paket default (tanpa langganan manual)
  let planExpires = $state(''); // datetime-local; kosong = tanpa kedaluwarsa
  let planTx = $state('');
  let planUsers = $state('');
  let planItems = $state('');
  let planNote = $state('');
  let savingPlan = $state(false);
  let planSaved = $state(false);

  const pad2 = (n: number) => String(n).padStart(2, '0');
  const ymd = (d: Date) => `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
  const toLocal = (iso: string | null) => (iso ? ymd(new Date(iso)) : '');
  const inDays = (n: number) => ymd(new Date(Date.now() + n * 86_400_000));
  async function loadPlan() {
    try {
      const [tp, pl] = await Promise.all([platformApi.tenantPlan(id), platformApi.plans()]);
      tplan = tp;
      planList = pl.items;
      const sub = tp.subscription;
      planChoice = sub ? sub.plan_id : '';
      planExpires = toLocal(sub?.expires_at ?? null);
      planTx = sub?.override_max_tx_per_day == null ? '' : String(sub.override_max_tx_per_day);
      planUsers = sub?.override_max_users == null ? '' : String(sub.override_max_users);
      planItems = sub?.override_max_items == null ? '' : String(sub.override_max_items);
      planNote = sub?.note ?? '';
    } catch (err) {
      error = errorMessage(err);
    }
  }
  const planOptions = $derived([
    { value: '', label: t('platform.tenantPlan.useDefault') },
    ...planList.map((p) => ({ value: p.id, label: p.name + (p.active ? '' : ' (' + t('platform.plans.inactive') + ')') }))
  ]);
  const limitText = (n: number | null) => (n === null ? t('platform.tenantPlan.unlimited') : formatNumber(n));
  async function savePlan() {
    if (savingPlan) return;
    savingPlan = true;
    error = '';
    planSaved = false;
    const num = (v: string) => (v.trim() === '' ? null : Number(v));
    try {
      await platformApi.setTenantPlan(id, {
        plan_id: planChoice || null,
        expires_at: planChoice && planExpires ? new Date(`${planExpires}T23:59:59`).toISOString() : null,
        override_max_tx_per_day: planChoice ? num(planTx) : null,
        override_max_users: planChoice ? num(planUsers) : null,
        override_max_items: planChoice ? num(planItems) : null,
        note: planChoice ? planNote.trim() : ''
      });
      await Promise.all([loadPlan(), loadAudit()]);
      planSaved = true;
    } catch (err) {
      error = errorMessage(err);
    } finally {
      savingPlan = false;
    }
  }

  onMount(() => {
    platformApi.tenantTypes().then((r) => (knownTypes = r.map((x) => x.type))).catch(() => {});
    void load();
    void loadPlan();
    void loadAudit();
    void loadDeletion();
  });

  async function enter(outletId = '') {
    busy = true;
    error = '';
    try {
      const res = await platformApi.impersonate(id, outletId);
      startImpersonation(res, id);
      await goto('/dashboard');
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function toggleActive() {
    if (!tenant) return;
    const next = !tenant.active;
    if (!confirm(t(next ? 'platform.tenant.enableConfirm' : 'platform.tenant.disableConfirm', { name: tenant.name }))) return;
    busy = true;
    error = '';
    try {
      await platformApi.setTenantActive(id, next);
      await Promise.all([load(), loadAudit(), loadDeletion()]);
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  // ---- Hapus tenant permanen ----
  let delSchedule = $state<DeleteSchedule | null>(null);
  let delDays = $state('30');
  let delConfirm = $state('');
  let delBusy = $state(false);

  async function loadDeletion() {
    try {
      delSchedule = (await platformApi.deleteSchedule(id)).schedule;
    } catch (err) {
      error = errorMessage(err);
    }
  }
  const delDaysValid = $derived(/^[0-9]{1,3}$/.test(delDays.trim()) && Number(delDays) <= 365);
  async function scheduleDelete() {
    if (!delDaysValid || delBusy) return;
    delBusy = true;
    error = '';
    try {
      await platformApi.scheduleDelete(id, Number(delDays));
      await Promise.all([loadDeletion(), loadAudit()]);
    } catch (err) {
      error = errorMessage(err);
    } finally {
      delBusy = false;
    }
  }
  async function cancelDelete() {
    if (delBusy) return;
    delBusy = true;
    error = '';
    try {
      await platformApi.cancelDelete(id);
      await Promise.all([loadDeletion(), loadAudit()]);
    } catch (err) {
      error = errorMessage(err);
    } finally {
      delBusy = false;
    }
  }
  async function purgeNow() {
    if (!tenant || delBusy || delConfirm.trim() !== tenant.name) return;
    delBusy = true;
    error = '';
    try {
      await platformApi.purgeTenant(id, delConfirm.trim());
      await goto('/platform/tenants');
    } catch (err) {
      error = errorMessage(err);
      delBusy = false;
    }
  }

  // ---- Hapus outlet permanen ----
  let outletDel = $state('');
  let outletDelConfirm = $state('');
  let outletDelBusy = $state(false);
  let outletDelDone = $state('');
  const outletDelOptions = $derived(tenant?.outlets.filter((o) => !o.active).map((o) => ({ value: o.id, label: `${o.name} (${o.code})` })) ?? []);
  const outletDelName = $derived(tenant?.outlets.find((o) => o.id === outletDel)?.name.trim() ?? '');
  async function purgeOutlet() {
    const name = outletDelName;
    if (!name || outletDelBusy || outletDelConfirm.trim() !== name) return;
    outletDelBusy = true;
    error = '';
    outletDelDone = '';
    try {
      await platformApi.purgeOutlet(id, outletDel, name);
      outletDel = '';
      outletDelConfirm = '';
      outletDelDone = name;
      await Promise.all([load(), loadAudit()]);
    } catch (err) {
      error = errorMessage(err);
    } finally {
      outletDelBusy = false;
    }
  }

  const windowValid = $derived(/^[0-9]{1,4}$/.test(windowDays.trim()) && Number(windowDays) <= 3650);
  const windowDirty = $derived(!!tenant && windowValid && Number(windowDays) !== tenant.sale_edit_window_days);
  async function saveWindow() {
    if (!tenant || !windowValid || savingWindow) return;
    savingWindow = true;
    error = '';
    windowSaved = false;
    try {
      await platformApi.setSaleEditWindow(id, Number(windowDays));
      await Promise.all([load(), loadAudit()]);
      windowSaved = true;
    } catch (err) {
      error = errorMessage(err);
    } finally {
      savingWindow = false;
    }
  }

  const actionLabel = (a: string) => tryT(`audit.actions.${a.replace('.', '_')}`) ?? a;
  const activeOutlets = $derived(tenant?.outlets.filter((o) => o.active) ?? []);
  const owner = $derived(tenant?.users.find((u) => u.role_name === 'Owner') ?? tenant?.users[0]);
  const lastLogin = $derived(
    tenant?.users.reduce<string | null>((best, u) => (u.last_login_at && (!best || u.last_login_at > best) ? u.last_login_at : best), null) ?? null
  );
</script>

<a href="/platform/tenants" class="inline-flex items-center gap-1.5 text-[12.5px] font-semibold text-[var(--text-tertiary)] hover:text-[var(--color-primary-600)]"><i class="icon-arrow-left text-[13px]"></i>{t('platform.tenant.back')}</a>

{#if error}
  <ErrorAlert message={error} />
{/if}

{#snippet usageRow(label: string, used: number, limit: number | null)}
  <div>
    <div class="flex items-baseline justify-between gap-2 text-[12px]">
      <span class="text-[var(--text-tertiary)]">{label}</span>
      <span class="tabular-nums font-semibold">{t('platform.tenantPlan.usedOf', { used: formatNumber(used), limit: limitText(limit) })}</span>
    </div>
    <div class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-[var(--surface-sunken)]" role="progressbar" aria-valuemin="0" aria-valuemax={limit ?? undefined} aria-valuenow={used} aria-label={label}>
      <div class="h-full rounded-full transition-all {limit !== null && used / limit >= 0.9 ? 'bg-[var(--color-danger-500)]' : limit !== null && used / limit >= 0.7 ? 'bg-[var(--color-warning-500)]' : 'bg-[var(--color-primary-500)]'}" style="width:{limit === null ? 8 : Math.min(100, limit === 0 ? 100 : (used / limit) * 100)}%"></div>
    </div>
  </div>
{/snippet}

{#snippet timeline(items: TenantAuditItem[])}
  <ol class="px-5 pb-2">
    {#each items as it, i (it.id)}
      <li class="relative flex gap-3 pb-4">
        {#if i < items.length - 1}<span class="absolute start-[13px] top-7 bottom-0 w-px bg-[var(--border-subtle)]"></span>{/if}
        <span class="relative z-10 grid size-7 shrink-0 place-items-center rounded-full bg-[var(--color-primary-50)] text-[var(--color-primary-600)]"><i class="icon-activity text-[13px]"></i></span>
        <div class="min-w-0 flex-1">
          <p class="text-[12.5px] font-semibold">{actionLabel(it.action)}</p>
          <p class="text-[11.5px] text-[var(--text-tertiary)]">{it.actor_name || '—'} · {formatDateTime(it.created_at, { dateStyle: 'medium', timeStyle: 'short' })}{#if it.ip} · <span class="font-mono">{it.ip}</span>{/if}</p>
        </div>
      </li>
    {/each}
  </ol>
{/snippet}

{#snippet cardHead(icon: string, title: string, count?: number)}
  <h2 class="font-display font-bold text-[14px] px-5 py-4 flex items-center gap-2.5 border-b border-[var(--border-subtle)]">
    <span class="grid size-7 place-items-center rounded-lg bg-[var(--surface-sunken)] text-[var(--text-tertiary)]"><i class="icon-{icon} text-[15px]"></i></span>
    {title}
    {#if count !== undefined}<span class="rounded-full bg-[var(--surface-sunken)] px-2 py-0.5 text-[11px] font-semibold">{count}</span>{/if}
  </h2>
{/snippet}

{#if tenant}
  <!-- Hero + tab -->
  <section class="surface-card !p-0 overflow-hidden">
    <div class="px-5 py-5 flex flex-wrap items-end justify-between gap-4">
      <div class="flex items-end gap-4 min-w-0">
        <div class="shrink-0 rounded-2xl ring-4 ring-[var(--surface-card,#fff)] shadow-lg"><Avatar name={tenant.name} size={80} square /></div>
        <div class="min-w-0 pb-1">
          <h1 class="font-display font-bold text-[21px] tracking-tight flex flex-wrap items-center gap-2.5">
            <span class="truncate">{tenant.name}</span>
            <StatusPill ok={tenant.active} label={tenant.active ? t('platform.tenants.active') : t('platform.tenants.inactive')} />
          </h1>
          <div class="mt-1.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-[12px] text-[var(--text-tertiary)]">
            <span class="inline-flex items-center gap-1.5"><i class="icon-hash text-[13px]"></i>{t('platform.tenant.code')} <span class="font-mono font-semibold text-[var(--text-primary,inherit)]">{tenant.code}</span></span>
            {#if owner}<span class="inline-flex items-center gap-1.5"><i class="icon-mail text-[13px]"></i>{owner.email}</span>{/if}
            <span class="inline-flex items-center gap-1.5"><i class="icon-calendar text-[13px]"></i>{t('platform.tenant.registered')} {formatDate(tenant.created_at, { dateStyle: 'medium' })}</span>
            {#if tplan}<span class="inline-flex items-center gap-1.5 rounded-full bg-[var(--color-primary-50)] px-2.5 py-0.5 font-semibold text-[var(--color-primary-700)]"><i class="icon-badge-dollar-sign text-[13px]"></i>{tplan.effective.name}</span>{/if}
          </div>
        </div>
      </div>
      <div class="flex flex-wrap gap-2 pb-1">
        {#if activeOutlets.length > 0}
          <button type="button" class="btn btn-primary !text-[12.5px] disabled:opacity-60" disabled={busy} onclick={() => enter()}>
            <i class={busy ? 'icon-loader-circle animate-spin text-[13px]' : 'icon-log-in text-[13px]'}></i>{busy ? t('platform.tenant.entering') : t('platform.tenant.enterAll')}
          </button>
        {/if}
        <button type="button" class="btn btn-outline !text-[12.5px] disabled:opacity-60 {tenant.active ? '!text-[var(--color-danger-600)]' : ''}" disabled={busy} onclick={toggleActive}>
          <i class="{tenant.active ? 'icon-ban' : 'icon-circle-check'} text-[13px]"></i>{tenant.active ? t('platform.tenant.disable') : t('platform.tenant.enable')}
        </button>
      </div>
    </div>
    <div class="flex gap-1 overflow-x-auto scroll-thin border-t border-[var(--border-subtle)] px-3" role="tablist" aria-label={tenant.name}>
      {#each tabs as tb (tb.key)}
        <button
          type="button"
          role="tab"
          aria-selected={tab === tb.key}
          class="relative inline-flex shrink-0 items-center gap-2 px-3.5 py-3 text-[12.5px] font-semibold transition-colors {tab === tb.key ? 'text-[var(--color-primary-600)]' : 'text-[var(--text-tertiary)] hover:text-[var(--text-primary,inherit)]'} {tb.key === 'danger' && tab !== tb.key ? 'hover:!text-[var(--color-danger-600)]' : ''}"
          onclick={() => (tab = tb.key)}
        >
          <i class="icon-{tb.icon} text-[14px]"></i>{tb.label}
          {#if tb.badge !== undefined}<span class="rounded-full bg-[var(--surface-sunken)] px-1.5 py-0.5 text-[10.5px] tabular-nums">{tb.badge}</span>{/if}
          {#if tab === tb.key}<span class="absolute inset-x-2 bottom-0 h-0.5 rounded-full {tb.key === 'danger' ? 'bg-[var(--color-danger-500)]' : 'bg-[var(--color-primary-600)]'}"></span>{/if}
        </button>
      {/each}
    </div>
  </section>

  {#if tab === 'overview'}
    <div class="grid grid-cols-2 xl:grid-cols-4 gap-3">
      <StatCard label={t('platform.tenant.outlets')} value={formatNumber(tenant.outlets.length)} icon="map-pin" tone="info" hint="{activeOutlets.length} {t('platform.tenants.active').toLowerCase()}" />
      <StatCard label={t('platform.tenant.users')} value={formatNumber(tenant.users.length)} icon="users" tone="primary" hint="{tenant.users.filter((u) => u.active).length} {t('platform.tenants.active').toLowerCase()}" />
      <StatCard label={t('platform.tenants.lastLogin')} value={lastLogin ? relativeTime(lastLogin) : t('platform.tenants.never')} icon="clock" tone="success" />
      <StatCard label={t('platform.tenant.editWindow')} value={tenant.sale_edit_window_days === 0 ? t('platform.tenant.sameDayShort') : t('platform.tenant.daysShort', { days: tenant.sale_edit_window_days })} icon="file-pen-line" tone="warning" />
    </div>

    {#if canPlatform('mobile_apk', 'view')}
      <DeviceList tenantId={id} />
    {/if}

    <div class="grid lg:grid-cols-3 gap-4 items-start">
      <div class="lg:col-span-2 space-y-4">
        <!-- Pemakaian paket -->
        <section class="surface-card !p-0 overflow-hidden">
          {@render cardHead('badge-dollar-sign', t('platform.tenantPlan.title'))}
          {#if tplan}
            <div class="p-5 space-y-4">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <p class="text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenantPlan.effective')}</p>
                  <p class="font-display text-[18px] font-bold">{tplan.effective.name}</p>
                </div>
                <button type="button" class="btn btn-outline !text-[12px]" onclick={() => (tab = 'plan')}><i class="icon-pencil text-[13px]"></i>{t('platform.tenant.manage')}</button>
              </div>
              <div class="grid gap-4 sm:grid-cols-3">
                {@render usageRow(t('platform.tenantPlan.txToday'), tplan.usage.tx_today, tplan.effective.max_tx_per_day)}
                {@render usageRow(t('platform.tenantPlan.activeUsers'), tplan.usage.users, tplan.effective.max_users)}
                {@render usageRow(t('platform.tenantPlan.activeItems'), tplan.usage.items, tplan.effective.max_items)}
              </div>
              <p class="rounded-lg bg-[var(--surface-sunken)] px-3 py-2 text-[12px] text-[var(--text-tertiary)]">
                {#if tplan.subscription?.expired}{t('platform.tenantPlan.expiredNote')}
                {:else if tplan.effective.is_default}{t('platform.tenantPlan.defaultNote')}
                {:else if tplan.effective.expires_at}{t('platform.tenantPlan.expiresOn', { date: formatDateTime(tplan.effective.expires_at, { dateStyle: 'medium', timeStyle: 'short' }) })}
                {:else}{t('platform.tenantPlan.noExpiry')}{/if}
              </p>
            </div>
          {:else}
            <div class="h-32 animate-pulse bg-[var(--surface-sunken)]/50"></div>
          {/if}
        </section>

        <!-- Aktivitas terbaru -->
        <section class="surface-card !p-0 overflow-hidden">
          {@render cardHead('history', t('platform.tenant.auditTitle'))}
          {#if audit.length === 0}
            <p class="px-5 py-8 text-center text-[12.5px] text-[var(--text-tertiary)]">{t('platform.tenant.auditEmpty')}</p>
          {:else}
            <div class="pt-4">{@render timeline(audit.slice(0, 5))}</div>
            <div class="border-t border-[var(--border-subtle)] p-3 text-center">
              <button type="button" class="text-[12.5px] font-semibold text-[var(--color-primary-600)] hover:underline" onclick={() => (tab = 'activity')}>{t('platform.tenant.viewAll')}</button>
            </div>
          {/if}
        </section>
      </div>

      <div class="space-y-4">
      <!-- Outlet -->
      <section class="surface-card !p-0 overflow-hidden">
        {@render cardHead('map-pin', t('platform.tenant.outlets'), tenant.outlets.length)}
        <ul>
          {#each tenant.outlets as o (o.id)}
            <li class="flex items-center justify-between gap-2 px-5 py-3 border-t border-[var(--border-subtle)] first:border-t-0 text-[12.5px]">
              <div class="min-w-0">
                <span class="block font-semibold truncate">{o.name}</span>
                <span class="font-mono text-[11px] text-[var(--text-tertiary)]">{o.code}</span>
              </div>
              <div class="flex items-center gap-2 shrink-0">
                <StatusPill ok={o.active} label={o.active ? t('platform.tenants.active') : t('platform.tenants.inactive')} />
                {#if o.active && activeOutlets.length > 1}
                  <button type="button" class="header-icon-btn !size-8 disabled:opacity-60" disabled={busy} title={t('platform.tenant.enterOutlet', { outlet: o.name })} aria-label={t('platform.tenant.enterOutlet', { outlet: o.name })} onclick={() => enter(o.id)}>
                    <i class="icon-log-in text-[14px]"></i>
                  </button>
                {/if}
              </div>
            </li>
          {:else}
            <li class="px-5 py-6 text-[12.5px] text-[var(--text-tertiary)]">{t('platform.tenant.noOutlets')}</li>
          {/each}
        </ul>
        {#if activeOutlets.length === 0 && tenant.outlets.length > 0}
          <p class="px-5 py-3 border-t border-[var(--border-subtle)] text-[12px] text-[var(--text-tertiary)]">{t('platform.tenant.noActiveOutlet')}</p>
        {/if}
        <p class="border-t border-[var(--border-subtle)] bg-[var(--surface-sunken)]/50 px-5 py-3 text-[11.5px] text-[var(--text-tertiary)]"><i class="icon-info me-1"></i>{t('platform.tenant.enterAsHelp')}</p>
      </section>

      <section class="surface-card !p-0 overflow-hidden">
        {@render cardHead('store', t('platform.tenant.identityTitle'))}
        <form
          class="p-5 space-y-3"
          onsubmit={(e) => {
            e.preventDefault();
            void saveIdentity();
          }}
        >
          <p class="text-[12px] text-[var(--text-tertiary)]">{t('platform.tenant.identityHelp')}</p>
          <label class="block">
            <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenant.identityName')}</span>
            <input class="field-control w-full" maxlength="100" bind:value={idName} oninput={() => (idSaved = false)} />
          </label>
          <label class="block">
            <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenant.identityCode')}</span>
            <input class="field-control w-full font-mono" maxlength="32" autocapitalize="off" bind:value={idCode} oninput={() => (idSaved = false)} aria-invalid={!idValid} />
            <span class="mt-1 block text-[11px] text-[var(--text-tertiary)]">{t('platform.tenant.identityCodeHint')}</span>
          </label>
          {#if !idValid}<p class="text-[12px] text-[var(--color-danger-600)]">{t('platform.tenant.identityInvalid')}</p>{/if}
          <div class="flex flex-wrap items-center gap-3">
            <button type="submit" class="btn btn-primary !text-[12.5px] disabled:opacity-60" disabled={!idValid || !idDirty || savingId}>{savingId ? t('platform.tenant.identitySaving') : t('platform.tenant.identitySave')}</button>
            {#if idSaved}<p class="text-[12px] font-semibold text-[var(--color-success-600)]"><i class="icon-circle-check me-1"></i>{t('platform.tenant.identitySaved')}</p>{/if}
          </div>
        </form>
      </section>

      <section class="surface-card !p-0 overflow-hidden">
        {@render cardHead('map-pin', t('platform.access.profileTitle'))}
        <form
          class="p-5 space-y-3"
          onsubmit={(e) => {
            e.preventDefault();
            void saveProfile();
          }}
        >
          <p class="text-[12px] text-[var(--text-tertiary)]">{t('platform.access.profileHelp')}</p>
          <label class="block">
            <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.access.tenantType')}</span>
            <input class="field-control w-full" maxlength="50" list="tenant-type-list" placeholder={t('platform.access.typePlaceholder')} bind:value={tType} oninput={() => (profileSaved = false)} />
            <datalist id="tenant-type-list">{#each knownTypes as ty (ty)}<option value={ty}></option>{/each}</datalist>
          </label>
          <label class="block">
            <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.access.tenantLocation')}</span>
            <input class="field-control w-full" maxlength="100" placeholder={t('platform.access.locationPlaceholder')} bind:value={tLoc} oninput={() => (profileSaved = false)} />
          </label>
          <div class="flex flex-wrap items-center gap-3">
            <button type="submit" class="btn btn-primary !text-[12.5px] disabled:opacity-60" disabled={!profileDirty || savingProfile || !canPlatform('tenants', 'update')}>{savingProfile ? t('platform.tenant.identitySaving') : t('platform.access.profileSave')}</button>
            {#if profileSaved}<p class="text-[12px] font-semibold text-[var(--color-success-600)]"><i class="icon-circle-check me-1"></i>{t('platform.tenant.identitySaved')}</p>{/if}
          </div>
        </form>
      </section>

      </div>
    </div>
  {:else if tab === 'erapay'}
      <section class="surface-card !p-0 overflow-hidden">
        {@render cardHead('wallet', t('platform.tenant.erapayTitle'))}
    <div class="space-y-2 border-b border-[var(--border-subtle)] bg-[var(--surface-sunken)]/40 px-5 py-4">
      <p class="text-[12px] text-[var(--text-tertiary)]">{t('platform.tenant.erapayStepHelp')}</p>
      <div class="grid gap-2 sm:grid-cols-2">
        <input class="field-control" type="password" autocomplete="current-password" placeholder={t('platform.tenant.erapayPassword')} bind:value={eraPass} />
        <input class="field-control font-mono" inputmode="numeric" maxlength="6" autocomplete="one-time-code" placeholder={t('platform.tenant.erapayTotp')} bind:value={eraCode} />
      </div>
    </div>
    <div class="flex gap-1 overflow-x-auto scroll-thin border-b border-[var(--border-subtle)] px-3" role="tablist">
      {#each ([['key', 'erapayKeyLabel'], ['webhook', 'erapayWebhookLabel']] as const) as [k, lbl] (k)}
        <button type="button" role="tab" aria-selected={eraSub === k} class="relative shrink-0 px-3.5 py-3 text-[12.5px] font-semibold {eraSub === k ? 'text-[var(--color-primary-600)]' : 'text-[var(--text-tertiary)] hover:text-[var(--text-primary,inherit)]'}" onclick={() => (eraSub = k)}>
          {k === 'key' ? '1. ' : '2. '}{t(`platform.tenant.${lbl}`)}
          {#if eraSub === k}<span class="absolute inset-x-2 bottom-0 h-0.5 rounded-full bg-[var(--color-primary-600)]"></span>{/if}
        </button>
      {/each}
    </div>
    <div class="p-5 space-y-3">
          <p class="text-[12px] text-[var(--text-tertiary)]">{t('platform.tenant.erapayHelp')}</p>
      {#if eraSub === 'key'}
          {#if !eraActive || !eraKeyHint}
            <div class="space-y-2 rounded-lg border border-[var(--border-subtle)] p-3">
              <p class="text-[12px] font-semibold text-[var(--text-secondary)]">{t('platform.tenant.erapayQuick')}</p>
              <p class="text-[11.5px] text-[var(--text-tertiary)]">{t('platform.tenant.erapayQuickHelp')}</p>
              <label class="flex items-start gap-2 text-[12.5px]">
                <input type="checkbox" class="mt-0.5" bind:checked={eraAgreed} />
                <span>{t('platform.tenant.erapayAgree')}</span>
              </label>
              <button type="button" class="btn btn-primary !text-[12.5px] disabled:opacity-60" disabled={!eraAgreed || !eraStepOk || eraKeyBusy} onclick={quickstartEra}>{eraKeyBusy ? t('platform.tenant.erapayBusy') : t('platform.tenant.erapayQuick')}</button>
            </div>
          {/if}
          {#if eraActive}
            <p class="text-[12.5px] font-semibold text-[var(--color-success-600)]"><i class="icon-circle-check me-1"></i>{eraDone ? t('platform.tenant.erapayDone') : t('platform.tenant.erapayOn')}</p>
          {:else}
            <p class="text-[12.5px] font-semibold text-[var(--text-secondary)]">{t('platform.tenant.erapayOff')}</p>
            <label class="flex items-start gap-2 text-[12.5px]">
              <input type="checkbox" class="mt-0.5" bind:checked={eraAgreed} />
              <span>{t('platform.tenant.erapayAgree')}</span>
            </label>
            <button type="button" class="btn btn-primary !text-[12.5px] disabled:opacity-60" disabled={!eraAgreed || eraBusy} onclick={activateEra}>{eraBusy ? t('platform.tenant.erapayBusy') : t('platform.tenant.erapayButton')}</button>
          {/if}
            <span class="block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenant.erapayKeyLabel')}</span>
            {#if eraKeyHint}<p class="text-[12.5px] font-semibold text-[var(--color-success-600)]"><i class="icon-circle-check me-1"></i>{t('platform.tenant.erapayKeySet')} ····{eraKeyHint}</p>{/if}
            {#if needApprove}
              <div class="space-y-2 rounded-lg border border-[var(--border-subtle)] p-3">
                <p class="text-[12px] font-semibold text-[var(--text-secondary)]">{t('platform.tenant.erapayFeesTitle')}</p>
                <p class="text-[11.5px] text-[var(--text-tertiary)]">{t('platform.tenant.erapayFeesHelp')}</p>
                <div class="grid grid-cols-2 gap-2">
                  <input class="field-control" inputmode="decimal" placeholder={t('platform.tenant.erapayFeeMdrPct')} bind:value={feeMdrPct} />
                  <input class="field-control" inputmode="numeric" placeholder={t('platform.tenant.erapayFeeMdrFix')} bind:value={feeMdrFix} />
                  <input class="field-control" inputmode="decimal" placeholder={t('platform.tenant.erapayFeePlatPct')} bind:value={feePlatPct} />
                  <input class="field-control" inputmode="numeric" placeholder={t('platform.tenant.erapayFeePlatFix')} bind:value={feePlatFix} />
                  <input class="field-control" inputmode="numeric" placeholder={t('platform.tenant.erapayFeeFlatUpTo')} bind:value={feeFlatUpTo} />
                  <input class="field-control" inputmode="numeric" placeholder={t('platform.tenant.erapayFeeFlatFee')} bind:value={feeFlatFee} />
                </div>
              </div>
            {/if}
            <button type="button" class="btn btn-primary !text-[12.5px] disabled:opacity-60" disabled={!eraStepOk || eraKeyBusy || (needApprove && !feesOk)} onclick={() => saveEraKey(true)}>{eraKeyBusy ? t('platform.tenant.erapayBusy') : needApprove ? t('platform.tenant.erapayApproveAndKey') : t('platform.tenant.erapayKeyAuto')}</button>
            <p class="text-[11.5px] text-[var(--text-tertiary)]">{t('platform.tenant.erapayKeyAutoHint')}</p>
            <form class="flex flex-wrap gap-2" onsubmit={(e) => { e.preventDefault(); void saveEraKey(false); }}>
              <input class="field-control min-w-0 flex-1 font-mono" type="password" autocomplete="off" placeholder={t('platform.tenant.erapayKeyPlaceholder')} bind:value={eraKey} oninput={() => (eraKeySaved = false)} />
              <button type="submit" class="btn !text-[12.5px] disabled:opacity-60" disabled={!eraKey.trim() || !eraStepOk || eraKeyBusy}>{t('platform.tenant.erapayKeySave')}</button>
            </form>
            {#if eraKeySaved}<p class="text-[12px] font-semibold text-[var(--color-success-600)]"><i class="icon-circle-check me-1"></i>{t('platform.tenant.erapayKeyDone')}</p>{/if}
            {#if eraKeyHint}
              <label class="flex items-start gap-2 pt-2 text-[12.5px]">
                <input type="checkbox" class="mt-0.5" checked={eraPartner} disabled={eraPartnerBusy} onchange={togglePartner} />
                <span><b>{t('platform.tenant.erapayPartner')}</b><br /><span class="text-[11.5px] text-[var(--text-tertiary)]">{t('platform.tenant.erapayPartnerHelp')}</span></span>
              </label>
            {/if}
      {:else if eraKeyHint && eraWhPath}
              <div class="space-y-2">
                <span class="block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenant.erapayWebhookLabel')}</span>
                <p class="text-[12px] text-[var(--text-tertiary)]">{t('platform.tenant.erapayWebhookHelp')}</p>
                {#if eraWhHint}<p class="text-[12.5px] font-semibold text-[var(--color-success-600)]"><i class="icon-circle-check me-1"></i>{t('platform.tenant.erapayWebhookSet')} ····{eraWhHint}</p>{/if}
                <button type="button" class="btn !text-[12.5px] disabled:opacity-60" disabled={!eraStepOk || eraWhBusy} onclick={() => void autoWebhook()}>{eraWhBusy ? t('platform.tenant.erapayBusy') : eraWhHint ? t('platform.tenant.erapayWebhookAutoAgain') : t('platform.tenant.erapayWebhookAuto')}</button>
                <details class="text-[12px]">
                  <summary class="cursor-pointer text-[var(--text-tertiary)]">{t('platform.tenant.erapayWebhookManual')}</summary>
                  <div class="mt-2 space-y-2">
                    <div class="flex gap-2">
                      <input class="field-control min-w-0 flex-1 font-mono !text-[11.5px]" readonly value={eraWhUrl} onfocus={(e) => e.currentTarget.select()} aria-label={t('platform.tenant.erapayWebhookUrl')} />
                      <button type="button" class="btn !text-[12.5px]" onclick={copyWhUrl}>{eraWhCopied ? t('platform.tenant.erapayWebhookCopied') : t('platform.tenant.erapayWebhookCopy')}</button>
                    </div>
                    <form class="flex gap-2" onsubmit={(e) => { e.preventDefault(); void saveWebhook(false); }}>
                      <input class="field-control min-w-0 flex-1 font-mono" type="password" autocomplete="off" placeholder={t('platform.tenant.erapayWebhookPlaceholder')} bind:value={eraWhSecret} />
                      <button type="submit" class="btn !text-[12.5px] disabled:opacity-60" disabled={!eraWhSecret.trim() || !eraStepOk || eraWhBusy}>{eraWhBusy ? t('platform.tenant.erapayBusy') : t('platform.tenant.erapayWebhookSave')}</button>
                    </form>
                  </div>
                </details>
                {#if eraWhHint}
                  <button type="button" class="text-[12px] text-[var(--color-danger-600)] hover:underline disabled:opacity-50" disabled={!eraStepOk || eraWhBusy} onclick={() => void saveWebhook(true)}>{t('platform.tenant.erapayWebhookRemove')}</button>
                {/if}
              </div>
      {:else}
        <p class="text-[12px] text-[var(--text-tertiary)]">{t('platform.tenant.erapayWebhookNeedKey')}</p>
      {/if}
    </div>
  </section>
  {:else if tab === 'users'}
    <section class="surface-card !p-0 overflow-hidden">
      {@render cardHead('users', t('platform.tenant.users'), tenant.users.length)}
      <div class="overflow-x-auto scroll-thin">
        <table class="w-full text-[12.5px] min-w-[560px]">
          <thead>
            <tr class="text-[11px] uppercase tracking-wider text-[var(--text-tertiary)] bg-[var(--surface-sunken)]">
              <th class="px-5 py-2.5 text-start font-semibold" scope="col">{t('platform.tenant.userName')}</th>
              <th class="px-5 py-2.5 text-start font-semibold" scope="col">{t('platform.tenant.role')}</th>
              <th class="px-5 py-2.5 text-start font-semibold" scope="col">{t('platform.tenants.lastLogin')}</th>
              <th class="px-5 py-2.5 text-start font-semibold" scope="col">{t('platform.tenants.status')}</th>
              <th class="px-5 py-2.5" scope="col"><span class="sr-only">{t('platform.tenant.userEmailEdit')}</span></th>
            </tr>
          </thead>
          <tbody>
            {#each tenant.users as u (u.id)}
              <tr class="border-t border-[var(--border-subtle)] hover:bg-[var(--surface-sunken)]">
                <td class="px-5 py-3">
                  <div class="flex items-center gap-3">
                    <Avatar name={u.name} size={34} />
                    <div class="min-w-0">
                      <span class="block font-semibold truncate">{u.name}</span>
                      <span class="flex items-center gap-1.5 text-[11px] text-[var(--text-tertiary)]">
                        <span class="truncate">{u.email}</span>
                        <i class="{u.email_verified ? 'icon-badge-check text-[var(--color-success-600)]' : 'icon-circle-alert text-[var(--color-warning-600)]'} text-[13px] shrink-0" title={u.email_verified ? t('platform.tenant.verified') : t('platform.tenant.unverified')}></i>
                      </span>
                    </div>
                  </div>
                </td>
                <td class="px-5 py-3"><span class="rounded-md bg-[var(--surface-sunken)] px-2 py-1 text-[11.5px] font-semibold">{u.role_name}</span></td>
                <td class="px-5 py-3 whitespace-nowrap">
                  {#if u.last_login_at}<span title={formatDateTime(u.last_login_at, { dateStyle: 'medium', timeStyle: 'short' })}>{relativeTime(u.last_login_at)}</span>{:else}<span class="text-[var(--text-tertiary)]">{t('platform.tenants.never')}</span>{/if}
                </td>
                <td class="px-5 py-3"><StatusPill ok={u.active} label={u.active ? t('platform.tenants.active') : t('platform.tenants.inactive')} /></td>
                <td class="px-5 py-3 text-end whitespace-nowrap">
                  {#if emailSaved === u.id}<span class="me-2 text-[12px] font-semibold text-[var(--color-success-600)]"><i class="icon-circle-check me-1"></i>{t('platform.tenant.userEmailSaved')}</span>{/if}
                  <button type="button" class="btn btn-secondary !text-[12px]" onclick={() => startEmail(u)}>{t('platform.tenant.userEmailEdit')}</button>
                </td>
              </tr>
              {#if emailUser === u.id}
                <tr class="border-t border-[var(--border-subtle)] bg-[var(--surface-sunken)]">
                  <td colspan="5" class="px-5 py-4">
                    <form
                      class="max-w-xl space-y-2"
                      onsubmit={(e) => {
                        e.preventDefault();
                        void saveEmail(u);
                      }}
                    >
                      <p class="text-[12.5px] font-semibold">{t('platform.tenant.userEmailTitle')}</p>
                      <p class="text-[12px] text-[var(--text-tertiary)]">{t('platform.tenant.userEmailHelp')}</p>
                      <p class="text-[12px] text-[var(--color-warning-600)]">{t('platform.tenant.userEmailWarn')}</p>
                      <label class="block">
                        <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenant.userEmailLabel')}</span>
                        <input type="email" class="field-control w-full" maxlength="254" autocapitalize="off" autocomplete="off" bind:value={emailValue} aria-invalid={!emailShapeOk} />
                      </label>
                      {#if !emailShapeOk || emailValue.trim().toLowerCase() === u.email.toLowerCase()}<p class="text-[12px] text-[var(--color-danger-600)]">{t('platform.tenant.userEmailInvalid')}</p>{/if}
                      <div class="flex flex-wrap items-center gap-2">
                        <button type="submit" class="btn btn-primary !text-[12.5px] disabled:opacity-60" disabled={savingEmail || !emailShapeOk || emailValue.trim().toLowerCase() === u.email.toLowerCase()}>{savingEmail ? t('platform.tenant.userEmailSaving') : t('platform.tenant.userEmailSave')}</button>
                        <button type="button" class="btn btn-secondary !text-[12.5px]" onclick={() => (emailUser = null)}>{t('platform.tenant.userEmailCancel')}</button>
                      </div>
                    </form>
                  </td>
                </tr>
              {/if}
            {:else}
              <tr><td colspan="5" class="p-8 text-center text-[var(--text-tertiary)]">{t('platform.tenant.noUsers')}</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    </section>
  {:else if tab === 'plan'}
    <div class="grid lg:grid-cols-2 gap-4 items-start">
      <!-- Paket langganan -->
      <section class="surface-card !p-0 overflow-hidden">
        {@render cardHead('badge-dollar-sign', t('platform.tenantPlan.title'))}
        <div class="p-5 space-y-4">
          <p class="text-[12px] text-[var(--text-tertiary)]">{t('platform.tenantPlan.subtitle')}</p>
          {#if tplan}
            <form
              class="space-y-4"
              onsubmit={(e) => {
                e.preventDefault();
                void savePlan();
              }}
            >
              <div>
                <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenantPlan.plan')}</span>
                <Select bind:value={planChoice} options={planOptions} ariaLabel={t('platform.tenantPlan.plan')} onchange={() => (planSaved = false)} />
              </div>
              {#if planChoice}
                <label class="block">
                  <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenantPlan.expires')}</span>
                  <DatePicker bind:value={planExpires} min={inDays(1)} placeholder={t('platform.tenantPlan.noExpiry')} />
                  <div class="mt-2 flex flex-wrap gap-1.5">
                    {#each [30, 90, 365] as d (d)}
                      <button type="button" class="rounded-full border border-[var(--border-subtle)] px-2.5 py-0.5 text-[11.5px] font-semibold text-[var(--text-secondary)] hover:border-[var(--color-primary-400)] hover:text-[var(--color-primary-600)] {planExpires === inDays(d) ? '!bg-[var(--color-primary-600)] !border-[var(--color-primary-600)] !text-white' : ''}" onclick={() => { planExpires = inDays(d); planSaved = false; }}>{t('platform.plans.days', { count: d })}</button>
                    {/each}
                  </div>
                  <span class="mt-1 block text-[11px] text-[var(--text-tertiary)]">{t('platform.tenantPlan.expiresHelp')}</span>
                </label>
                <div class="grid grid-cols-3 gap-2">
                  <label class="block">
                    <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenantPlan.overrideTx')}</span>
                    <input class="field-control w-full text-end tabular-nums" inputmode="numeric" bind:value={planTx} oninput={() => (planSaved = false)} />
                  </label>
                  <label class="block">
                    <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenantPlan.overrideUsers')}</span>
                    <input class="field-control w-full text-end tabular-nums" inputmode="numeric" bind:value={planUsers} oninput={() => (planSaved = false)} />
                  </label>
                  <label class="block">
                    <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenantPlan.overrideItems')}</span>
                    <input class="field-control w-full text-end tabular-nums" inputmode="numeric" bind:value={planItems} oninput={() => (planSaved = false)} />
                  </label>
                </div>
                <p class="-mt-2 text-[11px] text-[var(--text-tertiary)]">{t('platform.tenantPlan.overrideHelp')}</p>
                <label class="block">
                  <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenantPlan.note')}</span>
                  <input class="field-control w-full" maxlength="300" bind:value={planNote} oninput={() => (planSaved = false)} />
                </label>
              {/if}
              <div class="flex flex-wrap items-center gap-3 border-t border-[var(--border-subtle)] pt-4">
                <button type="submit" class="btn btn-primary !text-[12.5px] disabled:opacity-60" disabled={savingPlan}>{savingPlan ? t('platform.tenantPlan.saving') : t('platform.tenantPlan.save')}</button>
                {#if planSaved}<p class="text-[12px] font-semibold text-[var(--color-success-600)]"><i class="icon-circle-check me-1"></i>{t('platform.tenantPlan.saved')}</p>{/if}
              </div>
            </form>
          {:else}
            <div class="h-32 animate-pulse rounded-lg bg-[var(--surface-sunken)]/50"></div>
          {/if}
        </div>
      </section>

      <div class="space-y-4">
        {#if tplan}
          <section class="surface-card !p-0 overflow-hidden">
            {@render cardHead('gauge', t('platform.tenantPlan.effective'))}
            <div class="p-5 space-y-4">
              <p class="font-display text-[18px] font-bold">{tplan.effective.name}</p>
              {@render usageRow(t('platform.tenantPlan.txToday'), tplan.usage.tx_today, tplan.effective.max_tx_per_day)}
              {@render usageRow(t('platform.tenantPlan.activeUsers'), tplan.usage.users, tplan.effective.max_users)}
              {@render usageRow(t('platform.tenantPlan.activeItems'), tplan.usage.items, tplan.effective.max_items)}
            </div>
          </section>
        {/if}

        <!-- Batas edit nota -->
        <section class="surface-card !p-0 overflow-hidden">
          {@render cardHead('file-pen-line', t('platform.tenant.editWindow'))}
          <div class="p-5 space-y-4">
            <p class="text-[12px] text-[var(--text-tertiary)]">{t('platform.tenant.editWindowHelp')}</p>
            <form
              class="flex flex-wrap items-end gap-3"
              onsubmit={(e) => {
                e.preventDefault();
                void saveWindow();
              }}
            >
              <label class="block">
                <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenant.editWindowDays')}</span>
                <input class="field-control w-32 text-end tabular-nums" inputmode="numeric" maxlength="4" bind:value={windowDays} oninput={() => (windowSaved = false)} aria-invalid={!windowValid} />
              </label>
              <button type="submit" class="btn btn-primary !text-[12.5px] disabled:opacity-60" disabled={!windowDirty || savingWindow}>{savingWindow ? t('platform.tenant.editWindowSaving') : t('platform.tenant.editWindowSave')}</button>
            </form>
            {#if windowSaved}<p class="text-[12px] font-semibold text-[var(--color-success-600)]"><i class="icon-circle-check me-1"></i>{t('platform.tenant.editWindowSaved')}</p>{/if}
            {#if !windowValid}<p class="text-[12px] text-[var(--color-danger-600)]">{t('platform.tenant.editWindowInvalid')}</p>{/if}
            <p class="rounded-lg bg-[var(--surface-sunken)] px-3 py-2 text-[11.5px] text-[var(--text-tertiary)]">{Number(windowDays) === 0 ? t('platform.tenant.editWindowSameDay') : t('platform.tenant.editWindowDaysHint', { days: windowDays })}</p>
          </div>
        </section>
      </div>
    </div>
  {:else if tab === 'activity'}
    <section class="surface-card !p-0 overflow-hidden">
      {@render cardHead('history', t('platform.tenant.auditTitle'))}
      {#if audit.length === 0}
        <p class="px-5 py-10 text-center text-[12.5px] text-[var(--text-tertiary)]">{t('platform.tenant.auditEmpty')}</p>
      {:else}
        <div class="pt-5">{@render timeline(audit)}</div>
      {/if}
      {#if auditCursor}
        <div class="text-center p-3 border-t border-[var(--border-subtle)]">
          <button type="button" class="btn btn-outline !text-[12.5px] disabled:opacity-60" disabled={auditLoading} onclick={() => loadAudit(true)}>{t('platform.tenant.loadMore')}</button>
        </div>
      {/if}
    </section>
  {:else}
    <!-- Zona berbahaya: hapus outlet permanen -->
    {#if canPlatform('tenants', 'delete')}
      <section class="mb-4 rounded-2xl border border-[var(--color-danger-500)]/40 bg-[var(--surface-base)]">
        <div class="flex items-start gap-3 rounded-t-2xl border-b border-[var(--color-danger-500)]/25 bg-[var(--color-danger-500)]/8 px-5 py-4">
          <span class="grid size-9 shrink-0 place-items-center rounded-lg bg-[var(--color-danger-500)] text-white"><i class="icon-map-pin text-[17px]"></i></span>
          <div>
            <h2 class="font-display font-bold text-[15px] text-[var(--color-danger-600)]">{t('platform.tenant.outletDeleteTitle')}</h2>
            <p class="mt-1 text-[12.5px] text-[var(--text-secondary,inherit)]">{t('platform.tenant.outletDeleteHelp')}</p>
          </div>
        </div>
        <div class="space-y-3 p-5">
          {#if outletDelDone}<p role="status" class="text-[12.5px] font-semibold text-[var(--color-success-600)]">{t('platform.tenant.outletDeleteDone', { name: outletDelDone })}</p>{/if}
          {#if tenant.outlets.length < 2}
            <p class="text-[12.5px] text-[var(--text-tertiary)]">{t('platform.tenant.outletDeleteOnlyOne')}</p>
          {:else if outletDelOptions.length === 0}
            <p class="text-[12.5px] text-[var(--text-tertiary)]">{t('platform.tenant.outletDeleteNeedInactive')}</p>
          {:else}
            <form
              class="max-w-md space-y-3"
              onsubmit={(e) => {
                e.preventDefault();
                void purgeOutlet();
              }}
            >
              <div>
                <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenant.outletDeletePick')}</span>
                <Select bind:value={outletDel} options={outletDelOptions} placeholder={t('platform.tenant.outletDeletePickHint')} ariaLabel={t('platform.tenant.outletDeletePick')} disabled={outletDelBusy} onchange={() => (outletDelConfirm = '')} />
              </div>
              {#if outletDelName}
                <label class="block">
                  <span class="mb-1 block text-[12px] text-[var(--text-secondary,inherit)]">{t('platform.tenant.outletDeleteConfirmName', { name: outletDelName })}</span>
                  <input class="field-control w-full" bind:value={outletDelConfirm} autocomplete="off" disabled={outletDelBusy} />
                </label>
                <button type="submit" class="btn btn-primary !text-[12.5px] disabled:opacity-60" style="background: var(--color-danger-600)" disabled={outletDelBusy || outletDelConfirm.trim() !== outletDelName}>
                  <i class="icon-trash-2 text-[13px]"></i>{outletDelBusy ? t('platform.tenant.outletDeleting') : t('platform.tenant.outletDeleteNow')}
                </button>
              {/if}
            </form>
          {/if}
        </div>
      </section>
    {/if}

    <!-- Zona berbahaya: hapus tenant permanen -->
    <section class="overflow-hidden rounded-2xl border border-[var(--color-danger-500)]/40 bg-[var(--surface-base)]">
      <div class="flex items-start gap-3 border-b border-[var(--color-danger-500)]/25 bg-[var(--color-danger-500)]/8 px-5 py-4">
        <span class="grid size-9 shrink-0 place-items-center rounded-lg bg-[var(--color-danger-500)] text-white"><i class="icon-triangle-alert text-[17px]"></i></span>
        <div>
          <h2 class="font-display font-bold text-[15px] text-[var(--color-danger-600)]">{t('platform.tenant.deleteTitle')}</h2>
          <p class="mt-1 text-[12.5px] text-[var(--text-secondary,inherit)]">{t('platform.tenant.deleteHelp')}</p>
        </div>
      </div>

      <div class="space-y-5 p-5">
        <!-- Langkah 1: nonaktifkan -->
        <div class="flex items-start gap-3">
          <span class="grid size-6 shrink-0 place-items-center rounded-full text-[11px] font-bold {tenant.active ? 'bg-[var(--surface-sunken)] text-[var(--text-tertiary)]' : 'bg-[var(--color-success-500)] text-white'}">{#if tenant.active}1{:else}<i class="icon-check text-[12px]"></i>{/if}</span>
          <div class="min-w-0 flex-1">
            <p class="text-[12.5px] font-semibold">{t('platform.tenant.deleteStep1')}</p>
            {#if tenant.active}
              <p class="mt-0.5 text-[12px] text-[var(--text-tertiary)]">{t('platform.tenant.deleteNeedInactive')}</p>
              <button type="button" class="btn btn-outline mt-2 !text-[12px] !text-[var(--color-danger-600)] disabled:opacity-60" disabled={busy} onclick={toggleActive}><i class="icon-ban text-[13px]"></i>{t('platform.tenant.disable')}</button>
            {:else}
              <p class="mt-0.5 text-[12px] text-[var(--color-success-600)]">{t('platform.tenant.deleteStep1Done')}</p>
            {/if}
          </div>
        </div>

        {#if !tenant.active}
          <!-- Langkah 2: jadwalkan -->
          <div class="flex items-start gap-3">
            <span class="grid size-6 shrink-0 place-items-center rounded-full text-[11px] font-bold {delSchedule ? 'bg-[var(--color-success-500)] text-white' : 'bg-[var(--surface-sunken)] text-[var(--text-tertiary)]'}">{#if delSchedule}<i class="icon-check text-[12px]"></i>{:else}2{/if}</span>
            <div class="min-w-0 flex-1">
              <p class="text-[12.5px] font-semibold">{t('platform.tenant.deleteStep2')}</p>
              {#if delSchedule}
                <p class="mt-0.5 text-[12.5px] font-semibold text-[var(--color-danger-600)]">
                  {delSchedule.due ? t('platform.tenant.deleteDueNow') : t('platform.tenant.deleteScheduledOn', { date: formatDateTime(delSchedule.delete_at, { dateStyle: 'medium', timeStyle: 'short' }) })}
                </p>
              {/if}
              <form
                class="mt-2 flex flex-wrap items-end gap-2"
                onsubmit={(e) => {
                  e.preventDefault();
                  void scheduleDelete();
                }}
              >
                <label class="block">
                  <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.tenant.deleteDaysLabel')}</span>
                  <input class="field-control w-28 text-end tabular-nums" inputmode="numeric" maxlength="3" bind:value={delDays} aria-invalid={!delDaysValid} />
                </label>
                <button type="submit" class="btn btn-outline !text-[12.5px] disabled:opacity-60" disabled={!delDaysValid || delBusy}>{delSchedule ? t('platform.tenant.deleteReschedule') : t('platform.tenant.deleteSchedule')}</button>
                {#if delSchedule}
                  <button type="button" class="btn btn-outline !text-[12.5px] disabled:opacity-60" disabled={delBusy} onclick={cancelDelete}>{t('platform.tenant.deleteCancel')}</button>
                {/if}
              </form>
              <p class="mt-1.5 text-[11.5px] text-[var(--text-tertiary)]">{t('platform.tenant.deleteDaysHint')}</p>
            </div>
          </div>

          <!-- Langkah 3: hapus permanen -->
          {#if delSchedule?.due}
            <div class="flex items-start gap-3">
              <span class="grid size-6 shrink-0 place-items-center rounded-full bg-[var(--color-danger-500)] text-[11px] font-bold text-white">3</span>
              <form
                class="min-w-0 flex-1 space-y-2"
                onsubmit={(e) => {
                  e.preventDefault();
                  void purgeNow();
                }}
              >
                <p class="text-[12.5px] font-semibold">{t('platform.tenant.deleteNow')}</p>
                <label class="block">
                  <span class="mb-1 block text-[12px] text-[var(--text-secondary,inherit)]">{t('platform.tenant.deleteConfirmName', { name: tenant.name })}</span>
                  <input class="field-control w-full max-w-md" bind:value={delConfirm} autocomplete="off" />
                </label>
                <button type="submit" class="btn btn-primary !text-[12.5px] disabled:opacity-60" style="background: var(--color-danger-600)" disabled={delBusy || delConfirm.trim() !== tenant.name}>
                  <i class="icon-trash-2 text-[13px]"></i>{t('platform.tenant.deleteNow')}
                </button>
              </form>
            </div>
          {/if}
        {/if}
      </div>
    </section>
  {/if}
{:else if loading}
  <div class="space-y-4" aria-busy="true">
    <div class="h-48 rounded-2xl bg-[var(--surface-base)] animate-pulse"></div>
    <div class="grid grid-cols-2 xl:grid-cols-4 gap-3">{#each [0, 1, 2, 3] as i (i)}<div class="h-20 rounded-2xl bg-[var(--surface-base)] animate-pulse"></div>{/each}</div>
  </div>
{/if}
