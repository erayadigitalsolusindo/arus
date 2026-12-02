<script lang="ts">
  import { onMount } from 'svelte';
  import { API_URL } from '#lib/api/client.ts';
  import { platformApi, type ApkInfo, type MobileDevice, type MobileDeviceSummary } from '#lib/platform/api.ts';
  import { t, formatDateTime, formatNumber } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';

  const MAX_BYTES = 150 * 1024 * 1024;

  let info = $state<ApkInfo | null>(null);
  let error = $state('');
  let notice = $state('');
  let busy = $state(false);
  let pct = $state(0);
  let file = $state<File | null>(null);
  let version = $state('');
  let input = $state<HTMLInputElement>();

  const size = (n: number) => (n >= 1024 * 1024 ? `${(n / 1024 / 1024).toFixed(1)} MB` : `${Math.ceil(n / 1024)} KB`);

  async function load() {
    try {
      info = await platformApi.apkInfo();
    } catch (err) {
      error = errorMessage(err);
    }
  }

  let summary = $state<MobileDeviceSummary | null>(null);
  let devices = $state<MobileDevice[]>([]);
  let next = $state<{ at: string; id: string } | null>(null);
  let tenantId = $state('');
  let tenantName = $state('');
  let minVersion = $state('');

  async function loadSummary() {
    try {
      summary = await platformApi.mobileDeviceSummary();
      minVersion = summary.min_version;
    } catch (err) {
      error = errorMessage(err);
    }
  }
  async function loadDevices(more = false) {
    try {
      const p = await platformApi.mobileDevices(tenantId, more && next ? next : undefined);
      devices = more ? [...devices, ...p.items] : p.items;
      next = p.next_at && p.next_id ? { at: p.next_at, id: p.next_id } : null;
    } catch (err) {
      error = errorMessage(err);
    }
  }
  function filterTenant(d: MobileDevice | null) {
    tenantId = d?.tenant_id ?? '';
    tenantName = d?.tenant_name ?? '';
    loadDevices();
  }
  async function saveMin() {
    error = notice = '';
    try {
      const v = minVersion.trim();
      await platformApi.setMobileMinVersion(v);
      notice = t(v ? 'platform.mobile.minSaved' : 'platform.mobile.minCleared');
      await loadSummary();
    } catch (err) {
      error = errorMessage(err);
    }
  }
  async function toggleRevoke(d: MobileDevice) {
    const revoke = !d.revoked_at;
    if (revoke && !confirm(t('platform.mobile.revokeConfirm'))) return;
    error = notice = '';
    try {
      await platformApi.revokeMobileDevice(d.id, revoke);
      notice = t(revoke ? 'platform.mobile.revoked' : 'platform.mobile.restored');
      await Promise.all([loadDevices(), loadSummary()]);
    } catch (err) {
      error = errorMessage(err);
    }
  }
  const outdated = (v: string) => !!summary?.latest && (!v || v.split('+')[0] !== summary.latest.split('+')[0]);

  onMount(() => {
    load();
    loadSummary();
    loadDevices();
  });

  function pick(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0] ?? null;
    error = notice = '';
    if (f && f.size > MAX_BYTES) {
      error = t('errors.FILE_TOO_LARGE');
      file = null;
      if (input) input.value = '';
      return;
    }
    file = f;
  }

  async function upload() {
    if (!file) return;
    busy = true;
    pct = 0;
    error = notice = '';
    try {
      info = await platformApi.uploadApk(file, version.trim(), (p) => (pct = p));
      notice = t('platform.mobile.uploaded');
      file = null;
      version = '';
      if (input) input.value = '';
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function remove() {
    if (!confirm(t('platform.mobile.removeConfirm'))) return;
    busy = true;
    error = notice = '';
    try {
      await platformApi.deleteApk();
      info = { available: false };
      notice = t('platform.mobile.removed');
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head><title>{t('platform.mobile.title')} · {t('platform.docTitle')}</title></svelte:head>

<div class="space-y-5 max-w-5xl">
  <div>
    <h1 class="font-display font-bold text-[19px]">{t('platform.mobile.title')}</h1>
    <p class="text-[12px] mt-0.5 text-[var(--text-tertiary)]">{t('platform.mobile.subtitle')}</p>
  </div>

  {#if error}
    <div role="alert" class="flex items-center gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-danger"><i class="icon-circle-alert text-[14px] shrink-0"></i><span>{error}</span></div>
  {/if}
  {#if notice}
    <div role="status" class="flex items-center gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-success"><i class="icon-check text-[14px] shrink-0"></i><span>{notice}</span></div>
  {/if}

  <section class="surface-card p-4 space-y-3">
    <h2 class="font-display font-bold text-[14px]">{t('platform.mobile.current')}</h2>
    {#if info?.available}
      <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-[13px]">
        <dt class="text-[var(--text-tertiary)]">{t('platform.mobile.version')}</dt>
        <dd class="font-semibold">{info.version || '–'}</dd>
        <dt class="text-[var(--text-tertiary)]">{t('platform.mobile.size')}</dt>
        <dd class="font-semibold">{size(info.size ?? 0)}</dd>
        <dt class="text-[var(--text-tertiary)]">{t('platform.mobile.uploadedAt')}</dt>
        <dd class="font-semibold">{info.uploaded_at ? formatDateTime(info.uploaded_at) : '–'}</dd>
        <dt class="text-[var(--text-tertiary)]">{t('platform.mobile.checksum')}</dt>
        <dd class="font-mono text-[11.5px] break-all">{info.sha256}</dd>
      </dl>
      <div class="flex flex-wrap gap-2">
        <a class="btn btn-outline !text-[12.5px]" href="{API_URL}/public/mobile/apk" download><i class="icon-download text-[14px]"></i>{t('platform.mobile.download')}</a>
        <button type="button" class="btn btn-outline !text-[12.5px] !text-[var(--danger)]" disabled={busy} onclick={remove}><i class="icon-trash-2 text-[14px]"></i>{t('platform.mobile.remove')}</button>
      </div>
    {:else if info}
      <p class="text-[12.5px] text-[var(--text-tertiary)]">{t('platform.mobile.none')}</p>
    {/if}
  </section>

  <section class="surface-card p-4 space-y-3">
    <h2 class="font-display font-bold text-[14px]">{t('platform.mobile.uploadTitle')}</h2>
    <p class="text-[12.5px] text-[var(--text-tertiary)]">{t('platform.mobile.uploadHelp')}</p>

    <label class="block text-[12.5px] font-semibold">
      {t('platform.mobile.versionLabel')}
      <input class="block w-full max-w-[220px] mt-1 px-3 py-2.5 rounded-lg text-[12.5px] outline-none bg-sunken-bordered" maxlength="32" placeholder={t('platform.mobile.versionHint')} bind:value={version} disabled={busy} />
    </label>

    <label class="block text-[12.5px] font-semibold">
      {t('platform.mobile.choose')}
      <input
        bind:this={input}
        type="file"
        accept=".apk,application/vnd.android.package-archive"
        class="block w-full mt-1 px-3 py-2 rounded-lg text-[12.5px] bg-sunken-bordered"
        disabled={busy}
        onchange={pick}
      />
    </label>
    {#if file}<p class="text-[12px] text-[var(--text-tertiary)]">{file.name} · {size(file.size)}</p>{/if}

    <button type="button" class="btn btn-primary !text-[13px]" disabled={busy || !file} onclick={upload}>
      <i class={busy ? 'icon-loader-circle animate-spin text-[14px]' : 'icon-upload text-[14px]'}></i>{busy ? `${t('platform.mobile.uploading')} ${pct}%` : t('platform.mobile.upload')}
    </button>
    {#if busy}
      <div class="h-2 rounded-full overflow-hidden bg-sunken-bordered" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow={pct}>
        <div class="h-full bg-primary transition-[width] duration-150" style="width:{pct}%"></div>
      </div>
    {/if}
  </section>

  <section class="surface-card p-4 space-y-3">
    <h2 class="font-display font-bold text-[14px]">{t('platform.mobile.versionsTitle')}</h2>
    {#if summary}
      <div class="flex flex-wrap gap-2">
        {#each summary.versions as v (v.app_version)}
          <div class="rounded-lg px-3 py-2 text-[12.5px] bg-sunken-bordered">
            <div class="font-semibold flex items-center gap-1.5">
              {v.app_version || t('platform.mobile.unknownVersion')}
              {#if summary.latest && !outdated(v.app_version)}<span class="badge-success rounded px-1.5 text-[10.5px]">{t('platform.mobile.latest')}</span>{:else if summary.latest}<span class="badge-danger rounded px-1.5 text-[10.5px]">{t('platform.mobile.outdated')}</span>{/if}
            </div>
            <div class="text-[11.5px] text-[var(--text-tertiary)]">{t('platform.mobile.deviceCount', { n: formatNumber(v.devices), tenants: formatNumber(v.tenants) })}</div>
          </div>
        {:else}
          <p class="text-[12.5px] text-[var(--text-tertiary)]">{t('platform.mobile.noDevices')}</p>
        {/each}
      </div>
    {/if}

    <div class="pt-2 border-t border-[var(--border)]">
      <h3 class="font-semibold text-[13px]">{t('platform.mobile.minTitle')}</h3>
      <p class="text-[12px] text-[var(--text-tertiary)] mb-2">{t('platform.mobile.minHelp')}</p>
      <div class="flex flex-wrap gap-2">
        <input class="px-3 py-2.5 rounded-lg text-[12.5px] outline-none bg-sunken-bordered w-[200px]" maxlength="32" placeholder={t('platform.mobile.minHint')} bind:value={minVersion} />
        <button type="button" class="btn btn-primary !text-[12.5px]" onclick={saveMin}>{t('platform.mobile.minSave')}</button>
      </div>
    </div>
  </section>

  <section class="surface-card p-4 space-y-3">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div>
        <h2 class="font-display font-bold text-[14px]">{t('platform.mobile.devicesTitle')}</h2>
        <p class="text-[12px] text-[var(--text-tertiary)]">{t('platform.mobile.devicesHelp')}</p>
      </div>
      {#if tenantId}
        <button type="button" class="btn btn-outline !text-[12px]" onclick={() => filterTenant(null)}>
          <i class="icon-x text-[13px]"></i>{t('platform.mobile.filterTenant', { name: tenantName })} · {t('platform.mobile.clearFilter')}
        </button>
      {/if}
    </div>
    <div class="overflow-x-auto">
      <table class="w-full text-[12.5px]">
        <thead>
          <tr class="text-left text-[var(--text-tertiary)]">
            <th class="py-1.5 pr-3 font-semibold">{t('platform.mobile.colDevice')}</th>
            <th class="py-1.5 pr-3 font-semibold">{t('platform.mobile.colTenant')}</th>
            <th class="py-1.5 pr-3 font-semibold">{t('platform.mobile.colVersion')}</th>
            <th class="py-1.5 pr-3 font-semibold">{t('platform.mobile.colSeen')}</th>
            <th class="py-1.5"></th>
          </tr>
        </thead>
        <tbody>
          {#each devices as d (d.id)}
            <tr class="border-t border-[var(--border)] align-top {d.revoked_at ? 'opacity-60' : ''}">
              <td class="py-2 pr-3">
                <div class="font-semibold">{d.model || '–'}</div>
                <div class="text-[11.5px] text-[var(--text-tertiary)]">{d.os} · <span class="font-mono">{d.device_id.slice(0, 8)}</span> · {d.last_ip}</div>
              </td>
              <td class="py-2 pr-3">
                <button type="button" class="font-semibold hover:underline text-left" onclick={() => filterTenant(d)}>{d.tenant_name}</button>
                <div class="text-[11.5px] text-[var(--text-tertiary)]">{d.user_name}</div>
              </td>
              <td class="py-2 pr-3">
                {d.app_version || '–'}
                {#if outdated(d.app_version)}<span class="badge-danger rounded px-1.5 text-[10.5px] ml-1">{t('platform.mobile.outdated')}</span>{/if}
              </td>
              <td class="py-2 pr-3">
                {formatDateTime(d.last_seen)}
                <div class="text-[11.5px] text-[var(--text-tertiary)]">{t('platform.mobile.colFirst')}: {formatDateTime(d.first_seen)}</div>
              </td>
              <td class="py-2 text-right whitespace-nowrap">
                <span class="rounded px-1.5 text-[10.5px] mr-2 {d.revoked_at ? 'badge-danger' : 'badge-success'}">{d.revoked_at ? t('platform.mobile.statusRevoked') : t('platform.mobile.statusActive')}</span>
                <button type="button" class="btn btn-outline !text-[12px]" onclick={() => toggleRevoke(d)}>{d.revoked_at ? t('platform.mobile.restore') : t('platform.mobile.revoke')}</button>
              </td>
            </tr>
          {:else}
            <tr><td colspan="5" class="py-3 text-[var(--text-tertiary)]">{t('platform.mobile.noDevices')}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if next}
      <button type="button" class="btn btn-outline !text-[12.5px]" onclick={() => loadDevices(true)}>{t('platform.mobile.loadMore')}</button>
    {/if}
  </section>
</div>
