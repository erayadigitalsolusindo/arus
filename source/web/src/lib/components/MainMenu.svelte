<script lang="ts">
  // Menu utama: card selebar layar berisi seluruh menu tenant per grup, dengan pencarian; dibuka dari kapsul aksi header.
  import { page } from '$app/state';
  import { session, can, isLocked } from '#lib/auth/session.svelte.ts';
  import { showLockPrompt } from '#lib/subscription/lock.svelte.ts';
  import { visibleNav, type NavChild } from '#lib/nav.ts';
  import { t, tryT, type MessageKey } from '#lib/i18n/index.ts';
  import { focusOnMount } from '#lib/focus.ts';
  import Modal from '#lib/components/Modal.svelte';
  import OutletSwitcher from '#lib/components/OutletSwitcher.svelte';

  let { onclose }: { onclose: () => void } = $props();

  type Entry = { labelKey: MessageKey; label: string; desc: string; href?: string; locked?: boolean; icon: string; path: string };

  const GROUP_ICON: Partial<Record<MessageKey, string>> = {
    'nav.group.main': 'layout-dashboard',
    'nav.group.masterData': 'database',
    'nav.group.sales': 'shopping-cart',
    'nav.group.purchasing': 'truck',
    'nav.group.adjustments': 'clipboard-check',
    'nav.group.reports': 'file-bar-chart',
    'nav.group.system': 'settings'
  };

  // Menu disaring menurut izin pengguna (penegakan sebenarnya di server).
  const allowed = (m: string) => can(m) || (m === 'price_override' && can('outlet_switch'));

  function toEntry(item: NavChild, icon: string, path: string): Entry {
    const { labelKey, href, locked } = item;
    return { labelKey, label: t(labelKey), desc: tryT(labelKey.replace('nav.', 'nav.desc.')) ?? '', href, locked, icon, path };
  }

  // Menu tunggal tampil sebagai kotak, menu bersubmenu sebagai kartu berisi daftar tautannya.
  const groups = $derived(
    visibleNav(allowed, undefined, isLocked).map((g) => {
      const title = t(g.titleKey);
      const single = g.items.filter((i) => !i.children).map((i) => toEntry(i, i.icon, title));
      const nested = g.items
        .filter((i) => i.children)
        .map((i) => ({ id: i.id, icon: i.icon, label: t(i.labelKey), entries: i.children!.map((c) => toEntry(c, i.icon, `${title} › ${t(i.labelKey)}`)) }));
      return { key: g.titleKey, title, icon: GROUP_ICON[g.titleKey] ?? 'layout-grid', single, nested, count: single.length + nested.reduce((n, c) => n + c.entries.length, 0) };
    })
  );
  const total = $derived(groups.reduce((n, g) => n + g.count, 0));

  let selected = $state<MessageKey | null>(null); // null = semua grup
  const shown = $derived(selected ? groups.filter((g) => g.key === selected) : groups);

  let query = $state('');
  let input = $state<HTMLInputElement>();
  let list = $state<HTMLElement>();
  const words = $derived(query.toLowerCase().split(/\s+/).filter(Boolean));

  // Semua kata harus cocok pada nama, keterangan, atau letak menu; yang cocok di nama tampil lebih dulu.
  const results = $derived.by(() => {
    if (!words.length) return [];
    const rank = (e: Entry) => {
      const label = e.label.toLowerCase();
      if (label.startsWith(words[0])) return 0;
      return words.every((w) => label.includes(w)) ? 1 : 2;
    };
    return groups
      .flatMap((g) => [...g.single, ...g.nested.flatMap((c) => c.entries)])
      .filter((e) => {
        const text = `${e.label} ${e.desc} ${e.path}`.toLowerCase();
        return words.every((w) => text.includes(w));
      })
      .sort((a, b) => rank(a) - rank(b));
  });

  /** Memecah teks menjadi potongan; indeks ganjil = bagian yang cocok dengan pencarian. */
  function pieces(text: string): string[] {
    if (!words.length) return [text];
    const pattern = words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|');
    return text.split(new RegExp(`(${pattern})`, 'gi'));
  }

  function locked(labelKey: MessageKey) {
    onclose();
    showLockPrompt(labelKey);
  }

  function clear() {
    query = '';
    input?.focus();
  }

  function pickGroup(key: MessageKey | null) {
    selected = key;
    query = '';
    toTop();
  }

  // Isi berganti (grup lain atau pencarian): mulai lagi dari atas.
  function toTop() {
    input?.closest('[role="dialog"]')?.scrollTo(0, 0);
  }

  // Kotak cari: Enter membuka hasil teratas, Esc mengosongkan dulu sebelum menutup menu.
  function onSearchKey(e: KeyboardEvent) {
    if (e.key === 'Escape' && query) {
      e.preventDefault();
      query = '';
    } else if (e.key === 'Enter' && !e.isComposing) {
      e.preventDefault();
      list?.querySelector<HTMLElement>('.entry')?.click();
    } else if (e.key === 'ArrowDown' && results.length) {
      e.preventDefault();
      list?.querySelector<HTMLElement>('.entry')?.focus();
    }
  }

  // Panah atas/bawah berpindah antar hasil pencarian.
  function onListKey(e: KeyboardEvent) {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    e.preventDefault();
    const items = [...(list?.querySelectorAll<HTMLElement>('.entry') ?? [])];
    const next = items.indexOf(document.activeElement as HTMLElement) + (e.key === 'ArrowDown' ? 1 : -1);
    if (next < 0) input?.focus();
    else items[next]?.focus();
  }

  // Di layar sentuh kotak cari tidak difokus otomatis agar papan ketik tidak menutupi menu.
  function autofocus(node: HTMLElement) {
    if (matchMedia('(pointer: fine)').matches) return focusOnMount(node);
  }
</script>

{#snippet marked(text: string)}
  {#each pieces(text) as piece, i (i)}{#if i % 2}<mark>{piece}</mark>{:else}{piece}{/if}{/each}
{/snippet}

{#snippet body(e: Entry, chip: boolean, path: boolean)}
  {#if chip}<span class="chip"><i class="icon-{e.icon}" aria-hidden="true"></i></span>{/if}
  <span class="text">
    <span class="label">{@render marked(e.label)}</span>
    {#if e.desc}<span class="desc">{@render marked(e.desc)}</span>{/if}
    {#if path}<span class="path">{e.path}</span>{/if}
  </span>
  {#if e.locked}
    <i class="icon-lock end" aria-hidden="true"></i><span class="sr-only">{t('subscription.lock.badge')}</span>
  {:else}
    <i class="icon-chevron-right end arrow" aria-hidden="true"></i>
  {/if}
{/snippet}

{#snippet entry(e: Entry, chip: boolean, path = false)}
  {#if e.locked}
    <button type="button" class={['entry', 'is-locked', chip && 'is-tile']} onclick={() => locked(e.labelKey)}>{@render body(e, chip, path)}</button>
  {:else}
    <a href={e.href ?? '#'} class={['entry', chip && 'is-tile']} aria-current={e.href && page.url.pathname === e.href ? 'page' : undefined} onclick={onclose}>{@render body(e, chip, path)}</a>
  {/if}
{/snippet}

{#snippet railItem(key: MessageKey | null, icon: string, label: string, count: number)}
  <button type="button" class="rail-item" aria-pressed={!words.length && selected === key} onclick={() => pickGroup(key)}>
    <i class="icon-{icon}" aria-hidden="true"></i><span>{label}</span><span class="count">{count}</span>
  </button>
{/snippet}

<Modal title={t('shell.menu.title')} full {onclose}>
  {#snippet header()}
    <div class="search">
      <i class="icon-search" aria-hidden="true"></i>
      <input
        bind:this={input}
        bind:value={query}
        use:autofocus
        type="text"
        role="searchbox"
        maxlength="64"
        autocomplete="off"
        spellcheck="false"
        enterkeyhint="go"
        placeholder={t('shell.menu.search')}
        aria-label={t('shell.menu.search')}
        oninput={toTop}
        onkeydown={onSearchKey}
      />
      {#if query}
        <button type="button" aria-label={t('shell.menu.clear')} onclick={clear}><i class="icon-x" aria-hidden="true"></i></button>
      {/if}
    </div>
  {/snippet}

  <!-- Di layar lebar pemilih outlet ada di header. -->
  {#if !session.impersonating}<div class="lg:hidden mb-4"><OutletSwitcher /></div>{/if}

  <div class="layout">
    <div class="rail scroll-thin" role="group" aria-label={t('shell.menu.title')}>
      {@render railItem(null, 'layout-grid', t('shell.menu.all'), total)}
      {#each groups as g (g.key)}{@render railItem(g.key, g.icon, g.title, g.count)}{/each}
    </div>

    <nav class="min-w-0" aria-label={t('shell.mainNav')}>
      <p class={words.length ? 'found' : 'sr-only'} role="status">{words.length ? t('shell.menu.found', { count: results.length }) : ''}</p>
      {#if words.length}
        {#if results.length}
          <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
          <ul class="tiles" bind:this={list} onkeydown={onListKey}>
            {#each results as e (e.href ?? e.labelKey)}<li>{@render entry(e, true, true)}</li>{/each}
          </ul>
        {:else}
          <div class="empty">
            <i class="icon-search-x" aria-hidden="true"></i>
            <p class="label">{t('shell.menu.empty')}</p>
            <p class="desc">{t('shell.menu.emptyHint')}</p>
          </div>
        {/if}
      {:else}
        {#each shown as g (g.key)}
          <section class="group" aria-labelledby="menu-{g.key}">
            <h3 id="menu-{g.key}" class="group-title font-display">{g.title}</h3>
            {#if g.single.length}
              <ul class="tiles">
                {#each g.single as e (e.labelKey)}<li>{@render entry(e, true)}</li>{/each}
              </ul>
            {/if}
            {#if g.nested.length}
              <div class="cards">
                {#each g.nested as card (card.id)}
                  <div class="card">
                    <h4 class="card-title"><i class="icon-{card.icon}" aria-hidden="true"></i>{card.label}</h4>
                    <ul>
                      {#each card.entries as e (e.labelKey)}<li>{@render entry(e, false)}</li>{/each}
                    </ul>
                  </div>
                {/each}
              </div>
            {/if}
          </section>
        {/each}
      {/if}
    </nav>
  </div>
</Modal>

<style>
  .layout,
  .search {
    --accent: var(--color-primary-600);
    --tint: color-mix(in oklab, var(--color-primary-500) 12%, transparent);
  }
  :global(:root[data-theme='dark']) :is(.layout, .search) {
    --accent: var(--color-primary-300);
    --tint: color-mix(in oklab, var(--color-primary-400) 20%, transparent);
  }

  /* ---- Pencarian ---- */
  .search {
    position: relative;
    flex: 1;
    max-width: 34rem;
    margin-inline: auto;
  }
  .search > i {
    position: absolute;
    inset-inline-start: 0.875rem;
    top: 50%;
    translate: 0 -50%;
    font-size: 15px;
    color: var(--text-tertiary);
    pointer-events: none;
  }
  .search input {
    width: 100%;
    height: 2.5rem;
    padding-inline: 2.5rem;
    border: 1px solid var(--border-default);
    border-radius: 8px;
    background: var(--surface-sunken);
    color: var(--text-primary);
    font-size: 13.5px;
    outline: none;
  }
  .search input:focus {
    border-color: var(--color-primary-500);
    box-shadow: 0 0 0 3px var(--tint);
  }
  .search button {
    position: absolute;
    inset-inline-end: 0.375rem;
    top: 50%;
    translate: 0 -50%;
    display: grid;
    place-items: center;
    width: 1.875rem;
    height: 1.875rem;
    border-radius: 6px;
    color: var(--text-secondary);
  }

  /* ---- Daftar grup: baris geser di ponsel, kolom kiri di layar lebar ---- */
  .rail {
    display: flex;
    gap: 0.375rem;
    overflow-x: auto;
    margin-bottom: 1rem;
    padding-bottom: 0.375rem;
  }
  .rail-item {
    display: flex;
    flex: none;
    align-items: center;
    gap: 0.625rem;
    padding: 0.5rem 0.75rem;
    border-radius: 8px;
    font-size: 13px;
    font-weight: 500;
    color: var(--text-secondary);
    white-space: nowrap;
  }
  .rail-item i {
    font-size: 15px;
  }
  .rail-item:hover {
    background: var(--surface-sunken);
  }
  .rail-item[aria-pressed='true'] {
    background: var(--tint);
    color: var(--accent);
    font-weight: 700;
  }
  .count {
    margin-inline-start: auto;
    font-size: 11.5px;
    font-weight: 500;
    color: var(--text-tertiary);
    font-variant-numeric: tabular-nums;
  }
  @media (min-width: 64rem) {
    .layout {
      display: grid;
      grid-template-columns: 12.5rem minmax(0, 1fr);
      gap: 1.75rem;
    }
    .rail {
      position: sticky;
      top: 4rem;
      flex-direction: column;
      align-self: start;
      margin: 0;
      padding: 0;
    }
  }

  /* ---- Isi ---- */
  .group + .group {
    margin-top: 1.75rem;
  }
  .group-title {
    margin-bottom: 0.75rem;
    font-size: 16px;
    font-weight: 700;
    color: var(--text-primary);
  }
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 16rem), 1fr));
    gap: 0.75rem;
  }
  .tiles + .cards {
    margin-top: 0.75rem;
  }
  /* Kolom, bukan grid: tinggi kartu berbeda-beda sehingga grid menyisakan ruang kosong. */
  .cards {
    columns: 16rem;
    column-gap: 0.75rem;
    margin-bottom: -0.75rem;
  }
  .card {
    break-inside: avoid;
    margin-bottom: 0.75rem;
    padding: 0.375rem;
    border: 1px solid var(--border-subtle);
    border-radius: 10px;
  }
  .card-title {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 0.25rem;
    padding: 0.5rem 0.625rem;
    border-bottom: 1px solid var(--border-subtle);
    font-size: 12.5px;
    font-weight: 700;
    color: var(--accent);
  }
  .card-title i {
    font-size: 15px;
  }
  /* Template memberi margin bawah pada setiap li. */
  li {
    margin-bottom: 0;
  }

  .entry {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    width: 100%;
    padding: 0.4375rem 0.625rem;
    border-radius: 7px;
    text-align: start;
    transition: background-color 0.12s ease;
  }
  .entry.is-tile {
    height: 100%;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: 10px;
  }
  .tiles li {
    height: 100%;
  }
  .chip {
    display: grid;
    flex: none;
    place-items: center;
    width: 2.25rem;
    height: 2.25rem;
    border-radius: 8px;
    background: var(--tint);
    color: var(--accent);
    font-size: 17px;
  }
  .text {
    display: grid;
    flex: 1;
    min-width: 0;
    gap: 1px;
  }
  .label {
    font-size: 13.5px;
    font-weight: 600;
    line-height: 1.35;
    color: var(--text-primary);
  }
  .desc {
    font-size: 12px;
    font-weight: 400;
    line-height: 1.4;
    color: var(--text-secondary);
  }
  .path {
    margin-top: 3px;
    font-size: 11.5px;
    color: var(--accent);
  }
  mark {
    border-radius: 2px;
    background: color-mix(in oklab, var(--color-warning-500) 35%, transparent);
    color: inherit;
  }
  .end {
    flex: none;
    font-size: 13px;
    color: var(--text-tertiary);
  }
  .arrow {
    opacity: 0;
  }
  .is-locked :is(.chip, .text) {
    opacity: 0.6;
  }
  .entry:hover {
    background: var(--surface-sunken);
  }
  .entry:is(:hover, :focus-visible) .arrow {
    opacity: 1;
  }
  .entry[aria-current='page'] {
    background: var(--tint);
  }
  :is(.entry, .rail-item, .search button):focus-visible {
    outline: 2px solid var(--color-primary-500);
    outline-offset: -2px;
  }
  .found {
    margin-bottom: 0.75rem;
    font-size: 12.5px;
    color: var(--text-secondary);
  }
  .empty {
    display: grid;
    justify-items: center;
    gap: 0.375rem;
    padding: 4rem 1rem;
    text-align: center;
  }
  .empty i {
    margin-bottom: 0.25rem;
    font-size: 30px;
    color: var(--text-tertiary);
  }
</style>
