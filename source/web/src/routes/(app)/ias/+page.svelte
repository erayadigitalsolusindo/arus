<script lang="ts">
  import { onMount } from 'svelte';
  import Combobox from '#lib/components/Combobox.svelte';
  import DatePicker from '#lib/components/DatePicker.svelte';
  import DateRange from '#lib/components/DateRange.svelte';
  import ErrorAlert from '#lib/components/ErrorAlert.svelte';
  import Modal from '#lib/components/Modal.svelte';
  import Select from '#lib/components/Select.svelte';
  import { ApiError } from '#lib/api/client.ts';
  import { can } from '#lib/auth/session.svelte.ts';
  import { ias as api, type IasAccount, type IasCompany, type IasJournal, type IasOutlet, type IasSettings, type MapGroup, type MapItem } from '#lib/ias/api.ts';
  import { suggestAccount } from '#lib/ias/suggest.ts';
  import { t, tryT, formatCurrency, formatDate, formatDateTime } from '#lib/i18n/index.ts';
  import { errorMessage, fieldMessage } from '#lib/i18n/errors.ts';

  const canEdit = $derived(can('ias', 'update'));
  const ymd = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  const daysAgo = (n: number) => {
    const d = new Date();
    d.setDate(d.getDate() - n);
    return ymd(d);
  };

  let cfg = $state<IasSettings | null>(null);
  let error = $state('');
  let notice = $state('');

  // Pilihan akun dan jadwal yang belum disimpan tidak dibuang saat bagian lain disimpan.
  function apply(s: IasSettings) {
    cfg = s;
    group ||= s.companies[0]?.groups.find((g) => g.sendable)?.key ?? '';
    for (const c of s.companies) {
      const saved = c.groups.flatMap((g) => g.items).map((m) => [m.key, m.account_code]);
      picks[c.id] = { ...Object.fromEntries(saved), ...picks[c.id] };
    }
    if (!s.companies.some((c) => c.id === companyId && c.connected)) companyId = s.companies.find((c) => c.connected)?.id ?? '';
  }
  function applySchedule(s: IasSettings) {
    active = s.active;
    runTime = s.run_time;
    startDate = s.start_date;
  }

  onMount(() => {
    void (async () => {
      try {
        const s = await api.settings();
        applySchedule(s);
        apply(s);
        await loadAccounts();
        if (cfg?.running) void watch();
      } catch (e) {
        error = errorMessage(e);
      }
    })();
    return () => (alive = false);
  });

  // ---- Koneksi ----
  let keyId = $state('');
  let secret = $state('');
  let active = $state(true);
  let runTime = $state('');
  let startDate = $state('');
  let fields = $state<Record<string, string | undefined>>({});
  let saving = $state(false);
  let askDisconnect = $state<IasCompany | null>(null);
  const multi = $derived((cfg?.companies.length ?? 0) > 1);
  const companyName = (c: IasCompany) => c.name || c.key_id || t('ias.unnamed');

  async function submit(ev: SubmitEvent, work: () => Promise<void>) {
    ev.preventDefault();
    error = notice = '';
    fields = {};
    saving = true;
    try {
      await work();
    } catch (e) {
      if (e instanceof ApiError && e.code === 'VALIDATION') fields = Object.fromEntries(Object.entries(e.fields).map(([k, c]) => [k, fieldMessage(c)]));
      else error = errorMessage(e);
    } finally {
      saving = false;
    }
  }

  const connect = (ev: SubmitEvent) =>
    submit(ev, async () => {
      apply(await api.connect({ key_id: keyId.trim(), secret: secret.trim() }));
      keyId = secret = '';
      notice = t('ias.connected');
      await loadAccounts();
    });
  const saveSchedule = (ev: SubmitEvent) =>
    submit(ev, async () => {
      const s = await api.saveSchedule({ active, run_time: runTime, start_date: startDate });
      applySchedule(s);
      apply(s);
      notice = t('ias.scheduleSaved');
    });

  async function disconnect(c: IasCompany) {
    askDisconnect = null;
    error = notice = '';
    try {
      apply(await api.disconnect(c.id));
      await loadAccounts();
    } catch (e) {
      error = errorMessage(e);
    }
  }

  // ---- Arah outlet ----
  let moving = $state('');
  async function setOutlet(o: IasOutlet, company: string) {
    error = notice = '';
    moving = o.id;
    try {
      apply(await api.setOutlet(o.id, company));
      const from = cfg?.outlets.find((x) => x.id === o.id)?.from_date;
      notice = from ? t('ias.outletMovedFrom', { outlet: o.name, date: formatDate(from) }) : t('ias.outletMoved', { outlet: o.name });
    } catch (e) {
      error = errorMessage(e);
    } finally {
      moving = '';
    }
  }

  // ---- Pemetaan akun ----
  let companyId = $state(''); // perusahaan yang pemetaannya sedang dibuka
  const company = $derived(cfg?.companies.find((c) => c.id === companyId));
  let accountsOf = $state<Record<string, IasAccount[]>>({});
  const accounts = $derived(accountsOf[companyId] ?? []);
  let picks = $state<Record<string, Record<string, string>>>({});
  let savingMap = $state(false);

  async function loadAccounts() {
    const id = companyId;
    if (!id || accountsOf[id]) return;
    const res = await api.accounts(id);
    accountsOf[id] = res.data;
    const c = cfg?.companies.find((x) => x.id === id);
    if (c) c.name = res.company_name;
  }
  async function openCompany(id: string) {
    error = notice = '';
    companyId = id;
    try {
      await loadAccounts();
    } catch (e) {
      error = errorMessage(e);
    }
  }
  const accountLabel = (code: string) => {
    const a = accounts.find((x) => x.code === code);
    return a ? `${a.code} · ${a.name}` : code;
  };
  const searchAccount = async (q: string) => {
    const s = q.trim().toLowerCase();
    return accounts
      .filter((a) => !s || `${a.code} ${a.name}`.toLowerCase().includes(s))
      .slice(0, 50)
      .map((a) => ({ id: a.code, name: `${a.code} · ${a.name}` }));
  };
  const groupLabel = (key: string) => tryT(`ias.group.${key}`) ?? key;
  // service_income boleh kosong: server memasukkannya ke Pendapatan lain, jadi bukan penghalang kirim.
  const unmapped = (g: MapGroup) => g.items.filter((m) => m.key !== 'service_income' && !picks[companyId]?.[m.key]).length;

  // Hanya mengisi yang kosong; pilihan pengguna tidak ditimpa dan belum tersimpan sampai tombol simpan ditekan.
  let round = $state(0); // Combobox membaca label sekali saat dipasang: pasang ulang setelah diisi
  function recommend(g: MapGroup) {
    error = notice = '';
    let filled = 0;
    for (const m of g.items) {
      if (picks[companyId][m.key]) continue;
      picks[companyId][m.key] = suggestAccount(m, accounts);
      if (picks[companyId][m.key]) filled++;
    }
    round++;
    const left = unmapped(g);
    notice = t('ias.recommended', { count: filled }) + (left ? ' ' + t('ias.recommendLeft', { count: left }) : '');
  }

  async function saveMap() {
    error = notice = '';
    savingMap = true;
    try {
      apply(await api.saveMap(companyId, picks[companyId]));
      notice = t('ias.mapSaved');
    } catch (e) {
      error = errorMessage(e);
    } finally {
      savingMap = false;
    }
  }

  // Rincian galat memuat kunci peran (mis. "cogs"): tampilkan namanya.
  const lastError = $derived.by(() => {
    if (!cfg?.error_code) return '';
    const detail = cfg.error_detail
      .split(/(, |: )/)
      .map((p) => tryT(`ias.role.${p}`) ?? p)
      .join('');
    return (tryT(`errors.${cfg.error_code}`) ?? cfg.error_code) + (detail ? ` (${detail})` : '');
  });

  // ---- Jurnal terkirim ----
  let group = $state('');
  let from = $state(daysAgo(7));
  let to = $state(daysAgo(1));
  let list = $state<IasJournal[]>([]);
  let next = $state('');
  let loading = $state(false);
  let alive = true;
  let seq = 0;

  async function load(more = false) {
    const mine = ++seq;
    loading = true;
    try {
      const res = await api.journals({ from, to, cursor: more ? next : '' });
      if (mine !== seq) return;
      list = more ? [...list, ...res.data] : res.data;
      next = res.next_cursor;
    } catch (e) {
      if (mine === seq) error = errorMessage(e);
    } finally {
      if (mine === seq) loading = false;
    }
  }
  $effect(() => {
    if (from && to) void load();
  });

  async function watch() {
    while (alive && cfg?.running) {
      await new Promise((r) => setTimeout(r, 2000));
      if (!alive) return;
      const s = await api.settings().catch(() => null);
      if (s && cfg) Object.assign(cfg, { running: s.running, last_run_at: s.last_run_at, error_code: s.error_code, error_detail: s.error_detail });
    }
    if (alive) await load();
  }

  async function send() {
    error = notice = '';
    try {
      await api.sync({ group, from, to });
      if (cfg) Object.assign(cfg, { running: true, error_code: '' });
      await watch();
      if (cfg && !cfg.error_code) notice = t('ias.done', { group: groupLabel(group) });
    } catch (e) {
      error = e instanceof ApiError && e.code === 'VALIDATION' ? t('ias.rangeInvalid') : errorMessage(e);
    }
  }

  let resending = $state('');
  async function resend(j: IasJournal) {
    error = notice = '';
    resending = j.id;
    try {
      await api.resend(j.id);
      notice = t('ias.resent');
      await load();
    } catch (e) {
      error = errorMessage(e);
    } finally {
      resending = '';
    }
  }

  const statusOf = (j: IasJournal) => (j.reversal_status ? 'reversed' : j.status);
  const badge = { draft: 'badge-warning', posted: 'badge-success', removed: 'badge-danger', reversed: 'badge-danger' };
  const inputClass = 'w-full field-control';
  const labelClass = 'text-[11.5px] font-semibold uppercase tracking-wide mb-1.5 block text-[var(--text-tertiary)]';
</script>

<svelte:head><title>{t('ias.docTitle')}</title></svelte:head>

{#snippet mapping(items: MapItem[])}
    <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
      {#each items as m (m.key)}
        <div>
          <label for="{companyId}-{m.key}" class={labelClass}>{m.name ?? tryT(`ias.role.${m.key}`) ?? m.key}</label>
          <Combobox id="{companyId}-{m.key}" bind:value={picks[companyId][m.key]} label={accountLabel(picks[companyId][m.key])} search={searchAccount} placeholder={t('ias.pickAccount')} disabled={!canEdit} />
        </div>
      {/each}
    </div>
{/snippet}

<main class="p-4 lg:p-6 space-y-4 max-w-full mx-auto w-full">
  <div>
    <h1 class="font-display font-bold text-[19px]">{t('ias.title')}</h1>
    <p class="text-[12px] mt-0.5 text-[var(--text-tertiary)]">{t('ias.subtitle')}</p>
  </div>

  {#if notice}
    <div role="status" class="flex items-center gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-success">
      <i class="icon-circle-check text-[14px] shrink-0"></i><span>{notice}</span>
    </div>
  {/if}
  {#if error}<ErrorAlert message={error} />{/if}

  {#if cfg && !cfg.enabled}
    <ErrorAlert message={t('errors.IAS_DISABLED')} />
  {:else if cfg}
    <section class="surface-card p-4 space-y-3.5">
      <h2 class="font-semibold text-[13.5px]">{t('ias.companies')}</h2>
      {#if cfg.companies.length}
        <ul class="divide-y divide-[var(--border-subtle)]">
          {#each cfg.companies as c (c.id)}
            <li class="flex flex-wrap items-center gap-2 py-2.5 text-[12.5px]">
              <div class="me-auto min-w-0">
                <p class="font-semibold">{companyName(c)}</p>
                {#if c.key_id}<p class="font-mono text-[11.5px] break-all text-[var(--text-tertiary)]">{c.key_id}</p>{/if}
              </div>
              <span class="badge-soft {c.connected ? 'badge-success' : 'badge-danger'}">{c.connected ? t('ias.stateConnected') : t('ias.stateDisconnected')}</span>
              {#if canEdit && c.connected}<button type="button" class="btn !text-[12px]" onclick={() => (askDisconnect = c)} aria-label="{t('ias.disconnect')} {companyName(c)}">{t('ias.disconnect')}</button>{/if}
            </li>
          {/each}
        </ul>
      {/if}
      {#if canEdit}
      <form class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4 items-start" onsubmit={connect} novalidate>
        <div>
          <label for="ias-key" class={labelClass}>{t('ias.keyId')}</label>
          <input id="ias-key" class={inputClass} bind:value={keyId} maxlength="100" autocomplete="off" aria-invalid={!!fields.key_id} />
          {#if fields.key_id}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{fields.key_id}</p>{/if}
        </div>
        <div>
          <label for="ias-secret" class={labelClass}>{t('ias.secret')}</label>
          <input id="ias-secret" type="password" class={inputClass} bind:value={secret} maxlength="200" autocomplete="new-password" aria-invalid={!!fields.secret} />
          {#if fields.secret}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{fields.secret}</p>{/if}
        </div>
        <div class="sm:col-span-2 xl:col-span-4">
          <button type="submit" class="btn btn-primary !text-[12.5px]" disabled={saving}>{saving ? t('ias.checking') : cfg.companies.length ? t('ias.addCompany') : t('ias.connect')}</button>
        </div>
      </form>
      {/if}
      <p class="text-[11.5px] text-[var(--text-tertiary)]">{t('ias.connectionHint')}</p>
    </section>

    {#if multi}
      <section class="surface-card p-4 space-y-3.5">
        <div>
          <h2 class="font-semibold text-[13.5px]">{t('ias.outlets')}</h2>
          <p class="text-[11.5px] mt-0.5 text-[var(--text-tertiary)]">{t('ias.outletsHint')}</p>
        </div>
        <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {#each cfg.outlets as o (o.id)}
            <div>
              <p class={labelClass}>{o.name}</p>
              {#key o.company_id + moving}
                <Select value={o.company_id} ariaLabel={t('ias.outletCompany', { outlet: o.name })} disabled={!canEdit || !!moving || cfg.running} onchange={(v) => setOutlet(o, v)}
                  options={cfg.companies.filter((c) => c.connected || c.id === o.company_id).map((c) => ({ value: c.id, label: companyName(c) }))} />
              {/key}
              {#if o.from_date}<p class="text-[11px] mt-1 text-[var(--text-tertiary)]">{t('ias.outletFrom', { date: formatDate(o.from_date) })}</p>{/if}
            </div>
          {/each}
        </div>
      </section>
    {/if}

    {#if cfg.connected}
    <section class="surface-card p-4 space-y-3.5">
      <h2 class="font-semibold text-[13.5px]">{t('ias.schedule')}</h2>
      <form class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4 items-start" onsubmit={saveSchedule} novalidate>
        <div>
          <label for="ias-start" class={labelClass}>{t('ias.startDate')}</label>
          <DatePicker id="ias-start" bind:value={startDate} clearable={false} disabled={!canEdit} invalid={!!fields.start_date} />
          {#if fields.start_date}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{fields.start_date}</p>{/if}
        </div>
        <div>
          <label class="flex items-center gap-2 mb-1.5 text-[12.5px]">
            <input type="checkbox" class="size-4 rounded accent-[var(--color-primary-600)]" bind:checked={active} disabled={!canEdit} />
            {t('ias.auto')}
          </label>
          <input type="time" class={inputClass} bind:value={runTime} required disabled={!canEdit || !active} aria-label={t('ias.runTime')} aria-describedby="ias-time-hint" aria-invalid={!!fields.run_time} />
          {#if fields.run_time}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{fields.run_time}</p>{/if}
          <p id="ias-time-hint" class="text-[11px] mt-1 text-[var(--text-tertiary)]">{t('ias.runTimeHint')}</p>
        </div>
        {#if canEdit}
          <div class="sm:col-span-2 xl:col-span-4">
            <button type="submit" class="btn btn-primary !text-[12.5px]" disabled={saving}>{t('ias.save')}</button>
          </div>
        {/if}
      </form>
    </section>
    {/if}

    {#if multi && company}
      <div class="flex flex-wrap items-center gap-2">
        <span class="text-[12.5px] font-semibold">{t('ias.mappingFor')}</span>
        <Select class="!w-auto min-w-48" value={companyId} ariaLabel={t('ias.mappingFor')} onchange={openCompany} options={cfg.companies.filter((c) => c.connected).map((c) => ({ value: c.id, label: companyName(c) }))} />
      </div>
    {/if}
    {#if company && accounts.length}
      {#each company.groups.filter((g) => g.items.length) as g (`${company.id}-${g.key}`)}
        {@const left = unmapped(g)}
        <details class="surface-card !p-0 group" open={g.items.some((m) => !m.account_code)}>
          <summary class="flex flex-wrap items-center gap-2 p-4 cursor-pointer list-none">
            <i class="icon-chevron-right text-[14px] transition-transform group-open:rotate-90"></i>
            <h2 class="font-semibold text-[13.5px] me-auto">{t('ias.mapping', { group: groupLabel(g.key) })}</h2>
            <span class="badge-soft {left ? 'badge-warning' : 'badge-success'}">{left ? t('ias.unmapped', { count: left }) : t('ias.mapComplete')}</span>
          </summary>
          <div class="px-4 pb-4 space-y-4">
            {#if canEdit}
              <div class="flex flex-wrap items-center gap-3">
                <button type="button" class="btn btn-outline !text-[12.5px]" disabled={g.items.every((m) => picks[companyId]?.[m.key])} onclick={() => recommend(g)}><i class="icon-sparkles text-[13px]"></i>{t('ias.recommend')}</button>
                <p class="text-[11.5px] text-[var(--text-tertiary)]">{t('ias.recommendHint')}</p>
              </div>
            {/if}
            {#key round}
              {@render mapping(g.items)}
            {/key}
            {#if canEdit}<button type="button" class="btn btn-primary !text-[12.5px]" disabled={savingMap} onclick={saveMap}>{t('ias.saveMap')}</button>{/if}
          </div>
        </details>
      {/each}
    {/if}
  {/if}

  {#if cfg?.enabled}
    <section class="surface-card !p-0 overflow-hidden">
      <div class="flex flex-wrap items-center gap-2 p-3 border-b border-[var(--border-subtle)]">
        <h2 class="font-semibold text-[13.5px] me-auto">{t('ias.journals')}</h2>
        <DateRange bind:from bind:to ariaLabel={t('ias.period')} />
        {#if canEdit && cfg.connected}
          <Select class="!w-auto min-w-36" bind:value={group} ariaLabel={t('ias.kind')} options={(cfg.companies[0]?.groups ?? []).filter((g) => g.sendable).map((g) => ({ value: g.key, label: groupLabel(g.key) }))} />
          <button type="button" class="btn btn-primary !text-[12.5px]" disabled={cfg.running} onclick={send}>{cfg.running ? t('ias.sending') : t('ias.send')}</button>
        {/if}
      </div>
      {#if lastError}
        <div class="p-3"><ErrorAlert message={`${t('ias.lastFailed')} ${lastError}`} /></div>
      {/if}
      {#if cfg.last_run_at}
        <p class="px-3 pt-3 text-[11.5px] text-[var(--text-tertiary)]">{t('ias.lastRun', { time: formatDateTime(cfg.last_run_at) })}</p>
      {/if}
      <div class="overflow-x-auto scroll-thin">
        <table class="w-full text-[12.5px] min-w-[820px]">
          <thead>
            <tr class="text-[11.5px] uppercase tracking-wide text-[var(--text-tertiary)]">
              <th class="p-3 text-start" scope="col">{t('ias.date')}</th>
              <th class="p-3 text-start" scope="col">{t('ias.memo')}</th>
              <th class="p-3 text-end" scope="col">{t('ias.total')}</th>
              <th class="p-3 text-start" scope="col">{t('ias.status')}</th>
              <th class="p-3 text-start" scope="col">{t('ias.number')}</th>
              <th class="p-3" scope="col"></th>
            </tr>
          </thead>
          <tbody>
            {#each list as j (j.id)}
              <tr class="border-t border-[var(--border-subtle)]">
                <td class="p-3 whitespace-nowrap">{formatDate(j.day)}</td>
                <td class="p-3">{j.memo}{#if j.adjustment}<span class="badge-soft badge-warning ms-1.5">{t('ias.adjustment')}</span>{/if}{#if multi && j.company_name}<span class="block text-[11.5px] text-[var(--text-tertiary)]">{j.company_name}</span>{/if}</td>
                <td class="p-3 text-end tabular-nums">{formatCurrency(Number(j.total))}</td>
                <td class="p-3"><span class="badge-soft {badge[statusOf(j)]}">{t(`ias.state.${statusOf(j)}`)}</span></td>
                <td class="p-3 font-mono text-[12px]">{j.number ?? ''}</td>
                <td class="p-3 text-end">
                  {#if canEdit && cfg.connected && statusOf(j) !== 'posted'}
                    <button type="button" class="btn !text-[12px]" disabled={!!resending || cfg.running} onclick={() => resend(j)}>{t('ias.resend')}</button>
                  {/if}
                </td>
              </tr>
            {:else}
              <tr><td colspan="6" class="p-6 text-center text-[var(--text-tertiary)]">{loading ? '…' : t('ias.empty')}</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if next}
        <div class="flex justify-center p-3"><button type="button" class="btn !text-[12px]" disabled={loading} onclick={() => load(true)}>{t('ias.more')}</button></div>
      {/if}
    </section>
  {/if}
</main>

{#if askDisconnect}
  {@const target = askDisconnect}
  <Modal title="{t('ias.disconnect')} {companyName(target)}" onclose={() => (askDisconnect = null)}>
    <p class="text-[12.5px]">{t('ias.disconnectConfirm')}</p>
    <div class="flex justify-end gap-2 pt-4">
      <button type="button" class="btn !text-[12.5px]" onclick={() => (askDisconnect = null)}>{t('catalog.cancel')}</button>
      <button type="button" class="btn btn-primary !text-[12.5px]" onclick={() => disconnect(target)}>{t('ias.disconnect')}</button>
    </div>
  </Modal>
{/if}
