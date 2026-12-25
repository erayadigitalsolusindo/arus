<script lang="ts">
  // Meja outlet aktif (Mode Restoran). Kosong/terisi dilihat di kasir; di sini hanya daftar mejanya.
  import { ApiError } from '#lib/api/client.ts';
  import { can, session } from '#lib/auth/session.svelte.ts';
  import { outlets, type FnbTable } from '#lib/outlets/api.ts';
  import { accessibleOutlets, activeFnbService } from '#lib/outlets/store.svelte.ts';
  import { t } from '#lib/i18n/index.ts';
  import { errorMessage, fieldMessage } from '#lib/i18n/errors.ts';
  import { focusOnMount } from '#lib/focus.ts';
  import ErrorAlert from '#lib/components/ErrorAlert.svelte';
  import Modal from '#lib/components/Modal.svelte';

  type Form = { id: string | null; name: string; area: string; active: boolean; saving: boolean; error: string; fields: Record<string, string> };
  const blank = (area = ''): Form => ({ id: null, name: '', area, active: true, saving: false, error: '', fields: {} });

  let rows = $state.raw<FnbTable[]>([]);
  let loading = $state(true);
  let loadError = $state('');
  let notice = $state('');
  let adding = $state(blank());
  let editor = $state<Form | null>(null);
  let busyId = $state('');

  const canEdit = $derived(can('outlets', 'update'));
  const areas = $derived([...new Set(rows.map((x) => x.area).filter(Boolean))]);

  async function load() {
    loadError = '';
    try {
      rows = await outlets.tables();
    } catch (err) {
      loadError = `${t('outlets.tables.loadFailed')} ${errorMessage(err)}`;
    } finally {
      loading = false;
    }
  }
  $effect(() => {
    void session.outlet?.id; // pindah outlet = daftar meja lain
    void load();
  });

  async function save(f: Form): Promise<boolean> {
    f.error = notice = '';
    f.fields = {};
    f.saving = true;
    try {
      const x = await outlets.saveTable(f.id, { name: f.name, area: f.area, active: f.active });
      notice = t(f.id ? 'outlets.tables.saved' : 'outlets.tables.added', { name: x.name });
      await load();
      return true;
    } catch (err) {
      if (err instanceof ApiError && err.code === 'VALIDATION') f.fields = err.fields;
      else f.error = errorMessage(err);
      return false;
    } finally {
      f.saving = false;
    }
  }
  async function add(e: SubmitEvent) {
    e.preventDefault();
    if (adding.saving || !(await save(adding))) return;
    adding = blank(adding.area); // area tetap: meja biasanya diisi per area
    document.getElementById('tb-name')?.focus();
  }
  async function saveEdit(e: SubmitEvent) {
    e.preventDefault();
    if (editor && !editor.saving && (await save(editor))) editor = null;
  }
  async function toggle(x: FnbTable) {
    busyId = x.id;
    const f: Form = { ...blank(x.area), id: x.id, name: x.name, active: !x.active };
    await save(f);
    loadError = f.error || loadError;
    busyId = '';
  }

  const labelClass = 'text-[11.5px] font-semibold uppercase tracking-wide mb-1.5 block text-[var(--text-tertiary)]';
</script>

{#snippet fields(f: Form, prefix: string)}
  <div>
    <label for="{prefix}-name" class={labelClass}>{t('outlets.tables.name')}</label>
    <input id="{prefix}-name" class="w-full field-control" bind:value={f.name} maxlength="30" required autocomplete="off" placeholder={t('outlets.tables.namePh')} aria-invalid={!!f.fields.name} use:focusOnMount />
    {#if f.fields.name}<p role="alert" class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{fieldMessage(f.fields.name)}</p>{/if}
  </div>
  <div>
    <label for="{prefix}-area" class={labelClass}>{t('outlets.tables.area')}</label>
    <input id="{prefix}-area" class="w-full field-control" bind:value={f.area} maxlength="40" list="tb-areas" autocomplete="off" placeholder={t('outlets.tables.areaPh')} aria-invalid={!!f.fields.area} />
    {#if f.fields.area}<p role="alert" class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{fieldMessage(f.fields.area)}</p>{/if}
  </div>
{/snippet}

<svelte:head><title>{t('outlets.tables.docTitle')}</title></svelte:head>

<datalist id="tb-areas">
  {#each areas as a (a)}<option value={a}></option>{/each}
</datalist>

<main class="p-4 lg:p-6 space-y-4 max-w-4xl mx-auto w-full">
  <div>
    <h1 class="font-display font-bold text-[19px]">{t('outlets.tables.title')}</h1>
    <p class="text-[12px] mt-0.5 text-[var(--text-tertiary)]">{t('outlets.tables.subtitle', { outlet: session.outlet?.name ?? '' })}</p>
  </div>

  {#if accessibleOutlets.items.length && !activeFnbService()}
    <p class="rounded-lg border border-[var(--color-warning-500)] px-3 py-2.5 text-[12.5px]">{t('outlets.tables.modeOff')} <a href="/outlets" class="font-semibold text-[var(--color-primary-600)] underline">{t('outlets.tables.modeLink')}</a></p>
  {/if}
  {#if loadError}<ErrorAlert message={loadError} />{/if}

  {#if canEdit}
    <form class="surface-card !p-4" onsubmit={add}>
      {#if adding.error}<div class="mb-3"><ErrorAlert message={adding.error} /></div>{/if}
      <div class="grid items-start gap-3 sm:grid-cols-[1fr_1fr_auto]">
        {@render fields(adding, 'tb')}
        <button type="submit" class="btn btn-primary !text-[12.5px] sm:mt-[23px]" disabled={adding.saving}><i class="icon-plus text-[13px]"></i>{t('outlets.tables.add')}</button>
      </div>
    </form>
  {/if}
  {#if notice}<p role="status" class="rounded-lg px-3 py-2.5 text-[12.5px] badge-success"><i class="icon-circle-check me-1.5 text-[14px]"></i>{notice}</p>{/if}

  <ul class="surface-card !p-0 divide-y divide-[var(--border-subtle)] text-[13px]">
    {#each rows as x (x.id)}
      <li class="flex items-center gap-3 px-3 py-2">
        <div class="min-w-0 grow">
          <span class="font-semibold {x.active ? '' : 'text-[var(--text-tertiary)]'}">{x.name}</span>
          {#if !x.active}<span class="badge-soft badge-danger ms-2">{t('outlets.tables.archived')}</span>{/if}
          {#if x.area}<span class="block truncate text-[12px] text-[var(--text-secondary)]">{x.area}</span>{/if}
        </div>
        {#if canEdit}
          <button type="button" class="header-icon-btn shrink-0" aria-label={`${t('outlets.tables.edit')}: ${x.name}`} title={t('outlets.tables.edit')} disabled={busyId === x.id} onclick={() => (editor = { ...blank(x.area), id: x.id, name: x.name, active: x.active })}><i class="icon-pencil text-[14px]"></i></button>
          <button type="button" class="header-icon-btn shrink-0" aria-label={`${t(x.active ? 'outlets.tables.archive' : 'outlets.tables.restore')}: ${x.name}`} title={t(x.active ? 'outlets.tables.archive' : 'outlets.tables.restore')} disabled={busyId === x.id} onclick={() => toggle(x)}><i class="{x.active ? 'icon-archive' : 'icon-rotate-ccw'} text-[14px]"></i></button>
        {/if}
      </li>
    {:else}
      <li class="p-6 text-center text-[var(--text-tertiary)]">{loading ? '…' : t('outlets.tables.empty')}</li>
    {/each}
  </ul>
</main>

{#if editor}
  <Modal title={t('outlets.tables.edit')} onclose={() => (editor = null)}>
    <form class="space-y-3.5" onsubmit={saveEdit}>
      {#if editor.error}<ErrorAlert message={editor.error} />{/if}
      {@render fields(editor, 'te')}
      <div class="flex justify-end gap-2">
        <button type="button" class="btn !text-[12.5px]" onclick={() => (editor = null)}>{t('outlets.cancel')}</button>
        <button type="submit" class="btn btn-primary !text-[12.5px]" disabled={editor.saving}>{t(editor.saving ? 'outlets.saving' : 'outlets.save')}</button>
      </div>
    </form>
  </Modal>
{/if}
