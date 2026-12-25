<script lang="ts">
  // Stasiun dapur outlet aktif (Mode Restoran) dan kategori barang yang masuk ke tiap stasiun.
  import { ApiError } from '#lib/api/client.ts';
  import { can, session } from '#lib/auth/session.svelte.ts';
  import { kitchen, type Station, type StationRoute } from '#lib/kitchen/api.ts';
  import { accessibleOutlets, activeFnbService } from '#lib/outlets/store.svelte.ts';
  import { t } from '#lib/i18n/index.ts';
  import { errorMessage, fieldMessage } from '#lib/i18n/errors.ts';
  import { focusOnMount } from '#lib/focus.ts';
  import ErrorAlert from '#lib/components/ErrorAlert.svelte';
  import Modal from '#lib/components/Modal.svelte';
  import Select from '#lib/components/Select.svelte';

  let stations = $state.raw<Station[]>([]);
  let routes = $state.raw<StationRoute[]>([]);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  let saving = $state(false);
  let name = $state('');
  let editing = $state<{ station: Station; name: string } | null>(null);

  const canEdit = $derived(can('outlets', 'update'));
  const options = $derived([{ value: '', label: t('kitchen.station.noRoute') }, ...stations.filter((s) => s.active).map((s) => ({ value: s.id, label: s.name }))]);

  async function load() {
    try {
      ({ stations, routes } = await kitchen.stations());
    } catch (e) {
      error = `${t('kitchen.station.loadFailed')} ${errorMessage(e)}`;
    } finally {
      loading = false;
    }
  }
  $effect(() => {
    void session.outlet?.id; // pindah outlet = stasiun lain
    error = notice = '';
    void load();
  });

  async function run(fn: () => Promise<unknown>, saved = ''): Promise<boolean> {
    if (saving) return false;
    saving = true;
    error = notice = '';
    let failed = '';
    try {
      await fn();
      notice = saved;
    } catch (e) {
      failed = (e instanceof ApiError && fieldMessage(e.fields.name ?? '')) || errorMessage(e);
    }
    await load();
    error = failed || error;
    saving = false;
    return !failed;
  }
  const save = (id: string | null, input: { name: string; active: boolean }) => run(() => kitchen.saveStation(id, input), t('kitchen.station.saved', { name: input.name.trim() }));

  async function add(e: SubmitEvent) {
    e.preventDefault();
    if (await save(null, { name, active: true })) name = '';
  }
  async function saveEdit(e: SubmitEvent) {
    e.preventDefault();
    if (editing && (await save(editing.station.id, { name: editing.name, active: editing.station.active }))) editing = null;
  }

  const labelClass = 'text-[11.5px] font-semibold uppercase tracking-wide mb-1.5 block text-[var(--text-tertiary)]';
</script>

<svelte:head><title>{t('kitchen.station.docTitle')}</title></svelte:head>

<main class="p-4 lg:p-6 space-y-4 max-w-4xl mx-auto w-full">
  <div class="flex flex-wrap items-start justify-between gap-3">
    <div>
      <h1 class="font-display font-bold text-[19px]">{t('kitchen.station.title')}</h1>
      <p class="text-[12px] mt-0.5 text-[var(--text-tertiary)]">{t('kitchen.station.subtitle', { outlet: session.outlet?.name ?? '' })}</p>
    </div>
    {#if can('kitchen')}<a href="/kitchen" class="btn !text-[12.5px]"><i class="icon-chef-hat text-[13px]"></i>{t('kitchen.station.open')}</a>{/if}
  </div>

  {#if accessibleOutlets.items.length && !activeFnbService()}
    <p class="rounded-lg border border-[var(--color-warning-500)] px-3 py-2.5 text-[12.5px]">{t('kitchen.modeOff')} <a href="/outlets" class="font-semibold text-[var(--color-primary-600)] underline">{t('outlets.tables.modeLink')}</a></p>
  {/if}
  {#if error && !editing}<ErrorAlert message={error} />{/if}

  {#if canEdit}
    <form class="surface-card !p-4 grid items-end gap-3 sm:grid-cols-[1fr_auto]" onsubmit={add}>
      <div>
        <label for="st-name" class={labelClass}>{t('kitchen.station.name')}</label>
        <input id="st-name" class="w-full field-control" bind:value={name} maxlength="30" required autocomplete="off" placeholder={t('kitchen.station.namePh')} />
      </div>
      <button type="submit" class="btn btn-primary !text-[12.5px]" disabled={saving}><i class="icon-plus text-[13px]"></i>{t('kitchen.station.add')}</button>
    </form>
  {/if}
  {#if notice}<p role="status" class="rounded-lg px-3 py-2.5 text-[12.5px] badge-success"><i class="icon-circle-check me-1.5 text-[14px]"></i>{notice}</p>{/if}

  <ul class="surface-card !p-0 divide-y divide-[var(--border-subtle)] text-[13px]">
    {#each stations as s (s.id)}
      <li class="flex items-center gap-3 px-3 py-2">
        <div class="min-w-0 grow">
          <span class="font-semibold {s.active ? '' : 'text-[var(--text-tertiary)]'}">{s.name}</span>
          {#if !s.active}<span class="badge-soft badge-danger ms-2">{t('kitchen.station.archived')}</span>{/if}
        </div>
        {#if canEdit}
          <button type="button" class="header-icon-btn shrink-0" aria-label={`${t('kitchen.station.edit')}: ${s.name}`} title={t('kitchen.station.edit')} disabled={saving} onclick={() => ((error = ''), (editing = { station: s, name: s.name }))}><i class="icon-pencil text-[14px]"></i></button>
          <button type="button" class="header-icon-btn shrink-0" aria-label={`${t(s.active ? 'kitchen.station.archive' : 'kitchen.station.restore')}: ${s.name}`} title={t(s.active ? 'kitchen.station.archive' : 'kitchen.station.restore')} disabled={saving} onclick={() => save(s.id, { name: s.name, active: !s.active })}><i class="{s.active ? 'icon-archive' : 'icon-rotate-ccw'} text-[14px]"></i></button>
        {/if}
      </li>
    {:else}
      <li class="p-6 text-center text-[var(--text-tertiary)]">{loading ? '…' : t('kitchen.station.empty')}</li>
    {/each}
  </ul>

  {#if options.length > 1}
    <section class="surface-card !p-4 space-y-3">
      <div>
        <h2 class="font-display font-bold text-[15px]">{t('kitchen.station.routes')}</h2>
        <p class="text-[12px] mt-0.5 text-[var(--text-tertiary)]">{t('kitchen.station.routesHint')}</p>
      </div>
      <ul class="divide-y divide-[var(--border-subtle)] text-[13px]">
        {#each routes as r (r.category_id)}
          <li class="flex items-center gap-3 py-2">
            <span class="min-w-0 grow truncate font-semibold">{r.name}</span>
            <div class="w-44 shrink-0 sm:w-56">
              <!-- Fungsi binding: gagal menyimpan = pilihan kembali ke isi server. -->
              <Select bind:value={() => (options.some((o) => o.value === r.station_id) ? r.station_id! : ''), (v) => void run(() => kitchen.setRoute(r.category_id, v || null))} {options} ariaLabel={`${t('kitchen.station.routes')}: ${r.name}`} disabled={!canEdit || saving} />
            </div>
          </li>
        {:else}
          <li class="py-4 text-center text-[var(--text-tertiary)]">{t('kitchen.station.noCategories')}</li>
        {/each}
      </ul>
    </section>
  {/if}
</main>

{#if editing}
  <Modal title={t('kitchen.station.edit')} onclose={() => (editing = null)}>
    <form class="space-y-3.5" onsubmit={saveEdit}>
      {#if error}<ErrorAlert message={error} />{/if}
      <div>
        <label for="se-name" class={labelClass}>{t('kitchen.station.name')}</label>
        <input id="se-name" class="w-full field-control" bind:value={editing.name} maxlength="30" required autocomplete="off" use:focusOnMount />
      </div>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn !text-[12.5px]" onclick={() => (editing = null)}>{t('outlets.cancel')}</button>
        <button type="submit" class="btn btn-primary !text-[12.5px]" disabled={saving}>{t(saving ? 'outlets.saving' : 'outlets.save')}</button>
      </div>
    </form>
  </Modal>
{/if}
