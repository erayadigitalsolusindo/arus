<script lang="ts">
  import { onMount } from 'svelte';
  import { platformApi, type MobileDevice, type MobileDeviceSummary, type MobileDeviceFilter } from '#lib/platform/api.ts';
  import Select from '#lib/components/Select.svelte';
  import { t, formatDateTime, formatNumber } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';

  // Daftar perangkat ARUS Mobile + sebaran versi + filter lanjutan. tenantId terisi = dikunci ke satu tenant (halaman tenant).
  let { tenantId = '' }: { tenantId?: string } = $props();

  let summary = $state<MobileDeviceSummary | null>(null);
  let devices = $state<MobileDevice[]>([]);
  let next = $state<{ at: string; id: string } | null>(null);
  let error = $state('');
  let notice = $state('');
  let loading = $state(false);

  let q = $state('');
  let status = $state('');
  let version = $state('__all');
  let seen = $state('');
  let pickedTenant = $state<{ id: string; name: string } | null>(null);

  const activeTenant = $derived(tenantId || pickedTenant?.id || '');
  const hasFilter = $derived(!!(q || status || seen || version !== '__all' || pickedTenant));

  const filter = (): MobileDeviceFilter => ({
    tenant_id: activeTenant,
    q: q.trim(),
    status,
    seen,
    version: version === '__all' ? undefined : version === '__none' ? '' : version
  });

  const statusOpts = $derived([
    { value: '', label: t('platform.mobile.fAll') },
    { value: 'active', label: t('platform.mobile.statusActive') },
    { value: 'revoked', label: t('platform.mobile.statusRevoked') }
  ]);
  const seenOpts = $derived([
    { value: '', label: t('platform.mobile.fAny') },
    { value: '7d', label: t('platform.mobile.seen7d') },
    { value: '30d', label: t('platform.mobile.seen30d') },
    { value: 'stale', label: t('platform.mobile.seenStale') }
  ]);
  const versionOpts = $derived([
    { value: '__all', label: t('platform.mobile.fAll') },
    ...(summary?.versions ?? []).map((v) => ({ value: v.app_version || '__none', label: v.app_version || t('platform.mobile.unknownVersion') }))
  ]);

  async function loadSummary() {
    try {
      summary = await platformApi.mobileDeviceSummary(activeTenant);
    } catch (err) {
      error = errorMessage(err);
    }
  }
  async function load(more = false) {
    loading = true;
    try {
      const p = await platformApi.mobileDevices(filter(), more && next ? next : undefined);
      devices = more ? [...devices, ...p.items] : p.items;
      next = p.next_at && p.next_id ? { at: p.next_at, id: p.next_id } : null;
    } catch (err) {
      error = errorMessage(err);
    } finally {
      loading = false;
    }
  }
  function refresh() {
    void load();
    void loadSummary();
  }

  let timer: ReturnType<typeof setTimeout>;
  function typing() {
    clearTimeout(timer);
    timer = setTimeout(() => void load(), 300);
  }
  function reset() {
    q = status = seen = '';
    version = '__all';
    pickedTenant = null;
    refresh();
  }
  function pickTenant(d: MobileDevice) {
    if (tenantId) return;
    pickedTenant = { id: d.tenant_id, name: d.tenant_name };
    refresh();
  }
  async function toggleRevoke(d: MobileDevice) {
    const revoke = !d.revoked_at;
    if (revoke && !confirm(t('platform.mobile.revokeConfirm'))) return;
    error = notice = '';
    try {
      await platformApi.revokeMobileDevice(d.id, revoke);
      notice = t(revoke ? 'platform.mobile.revoked' : 'platform.mobile.restored');
      refresh();
    } catch (err) {
      error = errorMessage(err);
    }
  }
  // Ambang "tidak aktif" yang bisa diatur admin; server memeriksa ulang dengan angka yang sama.
  let staleDays = $state(30);
  const days = $derived(Math.min(3650, Math.max(1, Math.floor(Number(staleDays)) || 30)));
  const deletable = (d: MobileDevice) => !d.revoked_at && Date.now() - new Date(d.last_seen).getTime() > days * 86400000;
  async function remove(d: MobileDevice) {
    if (!confirm(t('platform.mobile.deleteConfirm'))) return;
    error = notice = '';
    try {
      await platformApi.deleteMobileDevice(d.id, days);
      notice = t('platform.mobile.deleted');
      refresh();
    } catch (err) {
      error = errorMessage(err);
    }
  }
  const outdated =(v: string) => !!summary?.latest && (!v || v.split('+')[0] !== summary.latest.split('+')[0]);

  onMount(refresh);
</script>

<div class="space-y-4">
  {#if error}
    <div role="alert" class="flex items-center gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-danger"><i class="icon-circle-alert text-[14px] shrink-0"></i><span>{error}</span></div>
  {/if}
  {#if notice}
    <div role="status" class="flex items-center gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-success"><i class="icon-check text-[14px] shrink-0"></i><span>{notice}</span></div>
  {/if}

  <section class="surface-card p-4 space-y-3">
    <h2 class="font-display font-bold text-[14px]">{t('platform.mobile.versionsTitle')}</h2>
    <div class="flex flex-wrap gap-2">
      {#each summary?.versions ?? [] as v (v.app_version)}
        <div class="rounded-lg px-3 py-2 text-[12.5px] bg-sunken-bordered">
          <div class="font-semibold flex items-center gap-1.5">
            {v.app_version || t('platform.mobile.unknownVersion')}
            {#if summary?.latest && !outdated(v.app_version)}<span class="badge-success rounded px-1.5 text-[10.5px]">{t('platform.mobile.latest')}</span>{:else if summary?.latest}<span class="badge-danger rounded px-1.5 text-[10.5px]">{t('platform.mobile.outdated')}</span>{/if}
          </div>
          <div class="text-[11.5px] text-[var(--text-tertiary)]">{t('platform.mobile.deviceCount', { n: formatNumber(v.devices), tenants: formatNumber(v.tenants) })}</div>
        </div>
      {:else}
        <p class="text-[12.5px] text-[var(--text-tertiary)]">{t('platform.mobile.noDevices')}</p>
      {/each}
    </div>
  </section>

  <section class="surface-card p-4 space-y-3">
    <div>
      <h2 class="font-display font-bold text-[14px]">{t('platform.mobile.devicesTitle')}</h2>
      <p class="text-[12px] text-[var(--text-tertiary)]">{t('platform.mobile.devicesHelp')}</p>
    </div>

    <div class="grid gap-2 sm:grid-cols-2 lg:grid-cols-[2fr_1fr_1fr_1fr_auto] items-end">
      <label class="block">
        <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.mobile.fSearch')}</span>
        <input class="field-control w-full" maxlength="100" placeholder={t('platform.mobile.fSearchHint')} bind:value={q} oninput={typing} />
      </label>
      <div>
        <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.mobile.fStatus')}</span>
        <Select bind:value={status} options={statusOpts} onchange={() => load()} />
      </div>
      <div>
        <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.mobile.colVersion')}</span>
        <Select bind:value={version} options={versionOpts} onchange={() => load()} />
      </div>
      <div>
        <span class="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t('platform.mobile.colSeen')}</span>
        <Select bind:value={seen} options={seenOpts} onchange={() => load()} />
      </div>
      <button type="button" class="btn btn-outline !text-[12px]" disabled={!hasFilter} onclick={reset}><i class="icon-x text-[13px]"></i>{t('platform.mobile.fReset')}</button>
    </div>
    {#if pickedTenant}
      <p class="text-[12px] text-[var(--text-secondary)]"><i class="icon-filter me-1"></i>{t('platform.mobile.filterTenant', { name: pickedTenant.name })}</p>
    {/if}

    <label class="flex items-center gap-2 text-[12px] text-[var(--text-secondary)]">
      <span>{t('platform.mobile.staleDays')}</span>
      <input type="number" min="1" max="3650" class="field-control !w-20" bind:value={staleDays} />
    </label>

    <div class="overflow-x-auto">
      <table class="w-full text-[12.5px]">
        <thead>
          <tr class="text-left text-[var(--text-tertiary)]">
            <th class="py-1.5 pr-3 font-semibold">{t('platform.mobile.colDevice')}</th>
            {#if !tenantId}<th class="py-1.5 pr-3 font-semibold">{t('platform.mobile.colTenant')}</th>{:else}<th class="py-1.5 pr-3 font-semibold">{t('platform.mobile.colUser')}</th>{/if}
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
                {#if !tenantId}
                  <button type="button" class="font-semibold hover:underline text-left" onclick={() => pickTenant(d)}>{d.tenant_name}</button>
                  <div class="text-[11.5px] text-[var(--text-tertiary)]">{d.user_name}</div>
                {:else}
                  <span class="font-semibold">{d.user_name}</span>
                {/if}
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
                {#if deletable(d)}
                  <button type="button" class="btn btn-outline !text-[12px] ml-1" onclick={() => remove(d)}>{t('platform.mobile.delete')}</button>
                {/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan="5" class="py-3 text-[var(--text-tertiary)]">{loading ? '…' : t('platform.mobile.noDevices')}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if next}
      <button type="button" class="btn btn-outline !text-[12.5px]" disabled={loading} onclick={() => load(true)}>{t('platform.mobile.loadMore')}</button>
    {/if}
  </section>
</div>
