<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { ApiError } from '#lib/api/client.ts';
  import { can } from '#lib/auth/session.svelte.ts';
  import { items } from '#lib/items/api.ts';
  import { optionGroups, type OptionGroup, type OptionItem } from '#lib/items/options.ts';
  import { t, formatCurrency } from '#lib/i18n/index.ts';
  import { errorMessage, fieldMessage } from '#lib/i18n/errors.ts';
  import { focusOnMount } from '#lib/focus.ts';
  import Modal from '#lib/components/Modal.svelte';
  import ErrorAlert from '#lib/components/ErrorAlert.svelte';
  import MoneyInput from '#lib/components/MoneyInput.svelte';
  import Switch from '#lib/components/Switch.svelte';
  import Combobox from '#lib/components/Combobox.svelte';

  type Choice = { key: string; id?: string; name: string; price: string; active: boolean };
  type Editor = { id: string | null; name: string; min: number; max: number; choices: Choice[]; items: OptionItem[]; saving: boolean; error: string; fields: Record<string, string> };

  let rows = $state.raw<OptionGroup[]>([]);
  let loading = $state(true);
  let loadError = $state('');
  let notice = $state('');
  let editor = $state<Editor | null>(null);
  let busyId = $state<string | null>(null);

  const canEdit = $derived(can('items', 'update'));

  async function load() {
    loading = true;
    loadError = '';
    try {
      rows = await optionGroups.list();
    } catch (err) {
      loadError = errorMessage(err);
    } finally {
      loading = false;
    }
  }
  onMount(load);

  const newChoice = (): Choice => ({ key: crypto.randomUUID(), name: '', price: '', active: true });
  const openNew = () => (editor = { id: null, name: '', min: 0, max: 1, choices: [newChoice()], items: [], saving: false, error: '', fields: {} });
  /** Menu pemakai dimuat dulu: simpan mengganti seluruh daftar menu, jadi daftar yang gagal dimuat tidak boleh terkirim kosong. */
  async function openGroup(g: OptionGroup) {
    busyId = g.id;
    loadError = '';
    try {
      const used = await optionGroups.items(g.id);
      editor = { id: g.id, name: g.name, min: g.min_select, max: g.max_select, choices: g.choices.map((c) => ({ key: c.id, ...c })), items: used, saving: false, error: '', fields: {} };
    } catch (err) {
      loadError = errorMessage(err);
    } finally {
      busyId = null;
    }
  }

  let found: OptionItem[] = []; // hasil cari terakhir: sumber nama & kode saat menu dipilih
  async function searchItems(q: string) {
    const res = await items.search(q);
    const seen = new Set(res.exact.map((r) => r.id));
    found = [...res.exact, ...res.data.filter((r) => !seen.has(r.id))];
    return found;
  }
  let picks = $state(0); // naik setiap menu dipilih: kotak pencari dipasang ulang supaya kosong lagi
  function addItem(id: string) {
    const it = found.find((x) => x.id === id);
    if (editor && it && !editor.items.some((x) => x.id === id)) editor.items.push({ id: it.id, sku: it.sku, name: it.name });
    picks++;
    void tick().then(() => document.getElementById('og-items')?.focus());
  }

  const msg = (code: string | undefined) => (code === 'DUPLICATE' ? t('catalog.optionGroups.duplicate') : fieldMessage(code));

  async function save(ev: SubmitEvent) {
    ev.preventDefault();
    if (!editor) return;
    const ed = editor;
    ed.error = '';
    ed.fields = {};
    ed.saving = true;
    try {
      await optionGroups.save(ed.id, {
        name: ed.name.trim(),
        min_select: ed.min ?? 0,
        max_select: ed.max ?? 0,
        choices: ed.choices.map(({ key: _, ...c }) => ({ ...c, name: c.name.trim() })),
        item_ids: ed.items.map((x) => x.id)
      });
      notice = t(ed.id ? 'catalog.saved' : 'catalog.created');
      editor = null;
      await load();
    } catch (err) {
      if (err instanceof ApiError && err.code === 'VALIDATION') ed.fields = err.fields;
      else if (err instanceof ApiError && err.code === 'NAME_TAKEN') ed.fields = { name: 'NAME_TAKEN' };
      else ed.error = errorMessage(err);
    } finally {
      ed.saving = false;
    }
  }

  async function toggle(g: OptionGroup) {
    busyId = g.id;
    notice = loadError = '';
    try {
      await optionGroups.setActive(g.id, !g.active);
      notice = t(g.active ? 'catalog.archived' : 'catalog.restored', { name: g.name });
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

{#snippet fieldError(field: string)}
  {#if editor?.fields[field]}<p role="alert" class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{editor.fields[field] === 'NAME_TAKEN' ? t('errors.NAME_TAKEN') : msg(editor.fields[field])}</p>{/if}
{/snippet}

<svelte:head><title>{t('catalog.optionGroups.docTitle')}</title></svelte:head>

<div class="px-4 lg:px-6 py-3 border-b border-[var(--border-subtle)] bg-[var(--surface-sunken)]">
  <div class="flex flex-wrap items-center justify-between gap-2 max-w-[1600px] mx-auto">
    <h2 class="font-display font-bold text-[13px] tracking-wide uppercase">{t('catalog.optionGroups.title')}</h2>
    <div class="flex items-center gap-1.5 text-[12px] font-medium">
      <a href="/dashboard" class="text-[var(--color-primary-600)]">{t('nav.dashboard')}</a>
      <span class="text-[var(--text-tertiary)]">/</span>
      <span class="text-[var(--text-tertiary)]">{t('catalog.optionGroups.title')}</span>
    </div>
  </div>
</div>

<main class="p-4 lg:p-6 space-y-4 max-w-full mx-auto w-full">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h1 class="font-display font-bold text-[19px]">{t('catalog.optionGroups.title')}</h1>
      <p class="text-[12px] mt-0.5 text-[var(--text-tertiary)]">{t('catalog.optionGroups.subtitle')}</p>
    </div>
    {#if canEdit}
      <button type="button" class="btn btn-primary !text-[12.5px]" onclick={openNew}><i class="icon-plus text-[13px]"></i>{t('catalog.optionGroups.add')}</button>
    {/if}
  </div>

  {#if notice}
    <div role="status" class="flex items-center gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-success">
      <i class="icon-circle-check text-[14px] shrink-0"></i><span>{notice}</span>
      <button type="button" class="ms-auto" aria-label={t('catalog.close')} onclick={() => (notice = '')}><i class="icon-x text-[13px]"></i></button>
    </div>
  {/if}
  {#if loadError}
    <ErrorAlert message={`${t('catalog.loadFailed')} ${loadError}`} />
  {/if}

  <div class="surface-card !p-0 overflow-x-auto scroll-thin">
    <table class="w-full text-[12.5px] min-w-[640px]">
      <thead>
        <tr class="text-[11.5px] uppercase tracking-wide text-[var(--text-tertiary)]">
          <th class="p-3 text-start" scope="col">{t('catalog.name')}</th>
          <th class="p-3 text-start" scope="col">{t('catalog.optionGroups.rule')}</th>
          <th class="p-3 text-start" scope="col">{t('catalog.optionGroups.choices')}</th>
          <th class="p-3 text-end" scope="col">{t('catalog.optionGroups.items')}</th>
          <th class="p-3 text-start" scope="col">{t('catalog.status')}</th>
          <th class="p-3 text-end" scope="col"></th>
        </tr>
      </thead>
      <tbody>
        {#each rows as g (g.id)}
          <tr class="border-t border-[var(--border-subtle)] hover:bg-[var(--surface-sunken)]">
            <td class="p-3 font-semibold">{g.name}</td>
            <td class="p-3 whitespace-nowrap">{g.min_select > 0 ? t('catalog.optionGroups.required') : t('catalog.optionGroups.optional')} · {g.min_select}–{g.max_select}</td>
            <td class="p-3">
              {#each g.choices as c, i (c.id)}{i ? ', ' : ''}<span class={c.active ? '' : 'line-through text-[var(--text-tertiary)]'}>{c.name}{Number(c.price) > 0 ? ` +${formatCurrency(Number(c.price))}` : ''}</span>{/each}
            </td>
            <td class="p-3 text-end tabular-nums">{g.item_count}</td>
            <td class="p-3"><span class="badge-soft {g.active ? 'badge-success' : 'badge-danger'}">{g.active ? t('catalog.active') : t('catalog.inactive')}</span></td>
            <td class="p-3 text-end whitespace-nowrap">
              <button type="button" class="header-icon-btn !size-8" aria-label={`${t(canEdit ? 'catalog.edit' : 'catalog.view')}: ${g.name}`} disabled={busyId === g.id} onclick={() => openGroup(g)}>
                <i class="{canEdit ? 'icon-pencil' : 'icon-eye'} text-[13px]"></i>
              </button>
              {#if canEdit}
                <button type="button" class="header-icon-btn !size-8" aria-label={`${t(g.active ? 'catalog.archive' : 'catalog.restore')}: ${g.name}`} title={t(g.active ? 'catalog.archive' : 'catalog.restore')} disabled={busyId === g.id} onclick={() => toggle(g)}>
                  <i class="{g.active ? 'icon-archive' : 'icon-rotate-ccw'} text-[13px]"></i>
                </button>
              {/if}
            </td>
          </tr>
        {:else}
          <tr><td colspan="6" class="p-6 text-center text-[var(--text-tertiary)]">{loading ? '…' : t('catalog.empty')}</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
  <p class="text-[11.5px] text-[var(--text-tertiary)]">{t('catalog.optionGroups.hint')}</p>
</main>

{#if editor}
  {@const ed = editor}
  <Modal title={ed.id ? t(canEdit ? 'catalog.optionGroups.edit' : 'catalog.view') : t('catalog.optionGroups.add')} onclose={() => (editor = null)} wide>
    <form onsubmit={save} novalidate>
      <fieldset class="space-y-4" disabled={!canEdit}>
        {#if ed.error}<ErrorAlert message={ed.error} />{/if}
        <div class="grid gap-3 sm:grid-cols-[1fr_8rem_8rem]">
          <div>
            <label for="og-name" class={labelClass}>{t('catalog.name')}</label>
            <input id="og-name" class={inputClass} bind:value={ed.name} maxlength="60" placeholder={t('catalog.optionGroups.namePlaceholder')} aria-invalid={!!ed.fields.name} use:focusOnMount />
            {@render fieldError('name')}
          </div>
          <div>
            <label for="og-min" class={labelClass}>{t('catalog.optionGroups.min')}</label>
            <input id="og-min" type="number" min="0" max="50" class={inputClass} bind:value={ed.min} aria-invalid={!!ed.fields.min_select} />
            {@render fieldError('min_select')}
          </div>
          <div>
            <label for="og-max" class={labelClass}>{t('catalog.optionGroups.max')}</label>
            <input id="og-max" type="number" min="1" max="50" class={inputClass} bind:value={ed.max} aria-invalid={!!ed.fields.max_select} />
            {@render fieldError('max_select')}
          </div>
        </div>
        <p class="text-[11.5px] text-[var(--text-tertiary)]">{t('catalog.optionGroups.ruleHint')}</p>

        <div>
          <span class={labelClass}>{t('catalog.optionGroups.choices')}</span>
          <ul class="space-y-2">
            {#each ed.choices as c, i (c.key)}
              <li>
                <div class="flex items-center gap-2">
                  <input class="{inputClass} min-w-0 grow" bind:value={c.name} maxlength="60" placeholder={t('catalog.optionGroups.choiceName')} aria-label={`${t('catalog.optionGroups.choiceName')} ${i + 1}`} aria-invalid={!!ed.fields[`choices.${i}.name`]} />
                  <MoneyInput class="field-control !w-32 shrink-0 text-end tabular-nums" bind:value={c.price} placeholder="0" aria-label={`${t('catalog.optionGroups.price')} ${i + 1}`} aria-invalid={!!ed.fields[`choices.${i}.price`]} />
                  <Switch bind:checked={c.active} label={`${t('catalog.active')} ${i + 1}`} disabled={!canEdit} />
                  <button type="button" class="header-icon-btn !size-8 shrink-0" aria-label={`${t('catalog.optionGroups.remove')} ${i + 1}`} disabled={ed.choices.length === 1} onclick={() => ed.choices.splice(i, 1)}><i class="icon-trash-2 text-[13px]"></i></button>
                </div>
                {@render fieldError(`choices.${i}.name`)}
                {@render fieldError(`choices.${i}.price`)}
              </li>
            {/each}
          </ul>
          {@render fieldError('choices')}
          <button type="button" class="btn !text-[12px] mt-2" disabled={ed.choices.length >= 50} onclick={() => ed.choices.push(newChoice())}><i class="icon-plus text-[12px]"></i>{t('catalog.optionGroups.addChoice')}</button>
          <p class="mt-2 text-[11.5px] text-[var(--text-tertiary)]">{t('catalog.optionGroups.priceHint')}</p>
        </div>

        <div>
          <label for="og-items" class={labelClass}>{t('catalog.optionGroups.items')} ({ed.items.length})</label>
          {#if canEdit}
            {#key picks}
              <Combobox id="og-items" search={searchItems} bind:value={() => '', addItem} placeholder={t('catalog.optionGroups.addItem')} />
            {/key}
          {/if}
          {@render fieldError('item_ids')}
          <ul class="mt-2 flex flex-wrap gap-1.5 max-h-48 overflow-y-auto scroll-thin">
            {#each ed.items as it (it.id)}
              <li class="inline-flex items-center gap-1.5 rounded-md bg-[var(--surface-sunken)] ps-2.5 pe-1 py-1 text-[12px]">
                {it.name}
                <button type="button" class="header-icon-btn !size-6" aria-label={`${t('catalog.optionGroups.remove')} ${it.name}`} onclick={() => (ed.items = ed.items.filter((x) => x.id !== it.id))}><i class="icon-x text-[11px]"></i></button>
              </li>
            {/each}
          </ul>
        </div>
      </fieldset>
      <div class="flex justify-end gap-2 pt-4">
        <button type="button" class="btn !text-[12.5px]" onclick={() => (editor = null)}>{t(canEdit ? 'catalog.cancel' : 'catalog.close')}</button>
        {#if canEdit}
          <button type="submit" class="btn btn-primary !text-[12.5px]" disabled={ed.saving}>{ed.saving ? t('catalog.saving') : t('catalog.save')}</button>
        {/if}
      </div>
    </form>
  </Modal>
{/if}
