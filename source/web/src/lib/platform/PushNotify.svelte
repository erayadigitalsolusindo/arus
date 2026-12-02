<script lang="ts">
  import { platformApi, type PushSeverity, type TenantRow } from '#lib/platform/api.ts';
  import { t } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';

  // Kirim notifikasi push (ALERT/WARNING/INFO) ke ARUS Mobile: semua perangkat atau tenant terpilih.
  const sevs: { v: PushSeverity; label: () => string; badge: string }[] = [
    { v: 'alert', label: () => t('platform.mobile.sevAlert'), badge: 'badge-danger' },
    { v: 'warning', label: () => t('platform.mobile.sevWarning'), badge: 'badge-warning' },
    { v: 'info', label: () => t('platform.mobile.sevInfo'), badge: 'badge-info' }
  ];

  let severity = $state<PushSeverity>('info');
  let title = $state('');
  let body = $state('');
  let audience = $state<'all' | 'picked'>('all');
  let picked = $state<{ id: string; name: string }[]>([]);
  let q = $state('');
  let found = $state<TenantRow[]>([]);
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');
  let timer: ReturnType<typeof setTimeout>;

  function search() {
    clearTimeout(timer);
    if (!q.trim()) {
      found = [];
      return;
    }
    timer = setTimeout(async () => {
      try {
        found = (await platformApi.tenants(q.trim(), 8, 0)).items.filter((x) => !picked.some((p) => p.id === x.id));
      } catch (err) {
        error = errorMessage(err);
      }
    }, 250);
  }
  const add = (x: TenantRow) => {
    picked = [...picked, { id: x.id, name: x.name }];
    q = '';
    found = [];
  };

  const ready = $derived(!!title.trim() && !!body.trim() && (audience === 'all' || picked.length > 0));

  async function send() {
    error = notice = '';
    if (audience === 'all' && !confirm(t('platform.mobile.pushConfirmAll'))) return;
    busy = true;
    try {
      const r = await platformApi.sendPush({
        severity,
        title: title.trim(),
        body: body.trim(),
        tenant_ids: audience === 'picked' ? picked.map((p) => p.id) : undefined
      });
      notice =
        r.targets === 0
          ? t('platform.mobile.pushNone')
          : t('platform.mobile.pushDone', { sent: r.sent, targets: r.targets, failed: r.failed ? t('platform.mobile.pushFailedSuffix', { failed: r.failed }) : '' });
      if (r.sent > 0) title = body = '';
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<section class="surface-card p-4 space-y-4 max-w-2xl">
  <div>
    <h2 class="font-display font-bold text-[14px]">{t('platform.mobile.pushTitle')}</h2>
    <p class="text-[12.5px] text-[var(--text-tertiary)]">{t('platform.mobile.pushHelp')}</p>
  </div>
  {#if error}
    <div role="alert" class="flex items-center gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-danger"><i class="icon-circle-alert text-[14px] shrink-0"></i><span>{error}</span></div>
  {/if}
  {#if notice}
    <div role="status" class="flex items-center gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-success"><i class="icon-check text-[14px] shrink-0"></i><span>{notice}</span></div>
  {/if}

  <div>
    <p class="text-[12.5px] font-semibold mb-1.5">{t('platform.mobile.pushSeverity')}</p>
    <div class="flex gap-2" role="radiogroup">
      {#each sevs as s (s.v)}
        <button
          type="button"
          role="radio"
          aria-checked={severity === s.v}
          class="px-3 py-1.5 rounded-lg text-[12px] font-bold border-2 {severity === s.v ? `${s.badge} border-current` : 'border-[var(--border)] text-[var(--text-tertiary)]'}"
          onclick={() => (severity = s.v)}>{s.label()}</button
        >
      {/each}
    </div>
  </div>

  <label class="block text-[12.5px] font-semibold">
    {t('platform.mobile.pushTitleLabel')}
    <input class="block w-full mt-1 px-3 py-2.5 rounded-lg text-[12.5px] outline-none bg-sunken-bordered" maxlength="80" bind:value={title} />
  </label>
  <label class="block text-[12.5px] font-semibold">
    {t('platform.mobile.pushBodyLabel')}
    <textarea class="block w-full mt-1 px-3 py-2.5 rounded-lg text-[12.5px] outline-none bg-sunken-bordered" rows="4" maxlength="500" bind:value={body}></textarea>
  </label>

  <div class="space-y-2">
    <p class="text-[12.5px] font-semibold">{t('platform.mobile.pushAudience')}</p>
    <label class="flex items-center gap-2 text-[12.5px]"><input type="radio" value="all" bind:group={audience} />{t('platform.mobile.pushAll')}</label>
    <label class="flex items-center gap-2 text-[12.5px]"><input type="radio" value="picked" bind:group={audience} />{t('platform.mobile.pushPicked')}</label>
    {#if audience === 'picked'}
      <div class="flex flex-wrap gap-1.5">
        {#each picked as p (p.id)}
          <span class="badge-info rounded-full ps-2.5 pe-1 py-0.5 text-[12px] flex items-center gap-1"
            >{p.name}
            <button type="button" class="px-1" aria-label="×" onclick={() => (picked = picked.filter((x) => x.id !== p.id))}>×</button></span
          >
        {/each}
      </div>
      <input class="w-full px-3 py-2.5 rounded-lg text-[12.5px] outline-none bg-sunken-bordered" placeholder={t('platform.mobile.pushSearch')} bind:value={q} oninput={search} />
      {#if found.length}
        <ul class="rounded-lg border border-[var(--border)] divide-y divide-[var(--border)]">
          {#each found as x (x.id)}
            <li>
              <button type="button" class="w-full text-start px-3 py-2 text-[12.5px] hover:bg-[var(--bg-sunken)]" onclick={() => add(x)}>{x.name} <span class="text-[var(--text-tertiary)]">· {x.code}</span></button>
            </li>
          {/each}
        </ul>
      {:else if picked.length === 0}
        <p class="text-[12px] text-[var(--text-tertiary)]">{t('platform.mobile.pushNoPick')}</p>
      {/if}
    {/if}
  </div>

  <button type="button" class="btn btn-primary !text-[13px]" disabled={busy || !ready} onclick={send}>
    <i class={busy ? 'icon-loader-circle animate-spin text-[14px]' : 'icon-send text-[14px]'}></i>{busy ? t('platform.mobile.pushSending') : t('platform.mobile.pushSend')}
  </button>
</section>
