<script lang="ts">
  // Membagi item ke nama pembayar: pilih nama, ketuk item. Dipakai split bill pesanan dan struk per nama nota yang sudah lunas.
  import { t, formatCurrency, formatNumber } from '#lib/i18n/index.ts';
  import type { Division } from '#lib/orders/api.ts';

  type Item = { key: string; name: string; detail: string; qty: string; amount: string };
  let { items, value, hint, onchange }: { items: Item[]; value: Division; /** ditampilkan selama belum ada nama */ hint: string; onchange: (next: Division) => void } = $props();

  let picked = $state<number | 'all'>(0);
  let name = $state('');
  const active = $derived(picked === 'all' || picked < value.names.length ? picked : 0); // nama terpilih bisa hilang setelah tagihannya dibayar
  const everyone = $derived(value.names.map((_, i) => i));
  const taken = $derived(new Set(value.names.map((n) => n.toLowerCase())));
  const guest = $derived.by(() => {
    let n = value.names.length + 1;
    while (taken.has(t('pos.split.guest', { n }).toLowerCase())) n++;
    return t('pos.split.guest', { n });
  });

  function add(e: SubmitEvent) {
    e.preventDefault();
    const clean = name.trim().replace(/\s+/g, ' ') || guest;
    const at = value.names.findIndex((n) => n.toLowerCase() === clean.toLowerCase());
    name = '';
    picked = at < 0 ? value.names.length : at;
    if (at < 0) onchange({ ...value, names: [...value.names, clean] });
  }
  function drop(i: number) {
    const shift = (list: number[]) => list.filter((x) => x !== i).map((x) => (x > i ? x - 1 : x));
    picked = 0;
    onchange({
      names: value.names.filter((_, x) => x !== i),
      bills: value.bills.map(shift).filter((b) => b.length),
      payers: Object.fromEntries(Object.entries(value.payers).map(([k, p]) => [k, shift(p)]))
    });
  }
  const assign = (key: string, payers: number[]) => onchange({ ...value, payers: { ...value.payers, [key]: payers } });
  function tap(it: Item) {
    const now = value.payers[it.key] ?? [];
    if (active === 'all') return assign(it.key, now.length === everyone.length && new Set(now).size === now.length ? [] : everyone);
    const mine = now.filter((x) => x === active).length;
    // Jumlah 1: pasang/lepas. Lebih dari 1: tiap ketukan menambah satu porsi, lalu kembali ke nol.
    assign(it.key, mine > 0 && mine >= Math.floor(Number(it.qty)) ? now.filter((x) => x !== active) : [...now, active]);
  }
  /** Bagian tiap nama di satu item. */
  function portions(it: Item) {
    const p = value.payers[it.key] ?? [];
    return [...new Set(p)].sort((a, b) => a - b).map((i) => ({ i, name: value.names[i] ?? '', qty: (Number(it.qty) * p.filter((x) => x === i).length) / p.length }));
  }
</script>

{#snippet chip(id: number | 'all', label: string)}
  <button
    type="button"
    aria-pressed={active === id}
    class="min-h-11 max-w-48 truncate rounded-full border-2 px-4 text-[13.5px] font-bold {active === id ? 'border-[var(--color-primary-600)] bg-[var(--color-primary-600)] text-white' : 'border-[var(--border-default)]'}"
    onclick={() => (picked = id)}>{label}</button
  >
{/snippet}

<div class="space-y-3">
  <form class="flex gap-2" onsubmit={add}>
    <input
      bind:value={name}
      maxlength="40"
      autocomplete="off"
      aria-label={t('pos.split.name')}
      placeholder={t('pos.split.namePh', { guest })}
      class="h-11 min-w-0 grow rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-3 text-[14px] outline-none focus:border-[var(--color-primary-500)]"
    />
    <button class="btn btn-primary min-h-11 shrink-0" disabled={value.names.length >= 30}><i class="icon-plus me-1"></i>{t('pos.split.add')}</button>
  </form>

  {#if value.names.length}
    <div class="sticky top-[34px] z-[5] -mx-1 space-y-2 bg-[var(--surface-raised)] px-1 py-2">
      <div class="flex flex-wrap items-center gap-2" role="group" aria-label={t('pos.split.name')}>
        {#each value.names as n, i (n)}{@render chip(i, n)}{/each}
        {#if value.names.length > 1}{@render chip('all', t('pos.split.all'))}{/if}
      </div>
      <div class="flex flex-wrap gap-2">
        <button type="button" class="btn btn-sm min-h-9" onclick={() => onchange({ ...value, payers: Object.fromEntries(items.map((it) => [it.key, everyone])) })}><i class="icon-divide me-1"></i>{t('pos.split.equal')}</button>
        {#if active !== 'all'}
          <button type="button" class="btn btn-sm min-h-9 text-[var(--color-danger-600)]" onclick={() => drop(active)}><i class="icon-x me-1"></i>{t('pos.split.remove', { name: value.names[active] ?? '' })}</button>
        {/if}
      </div>
    </div>
    <p class="text-[12px] text-[var(--text-tertiary)]">{t('pos.split.hint')}</p>
  {:else}
    <p class="rounded-md border border-dashed border-[var(--border-default)] p-3 text-[13px] text-[var(--text-secondary)]">{hint}</p>
  {/if}

  <ul class="divide-y divide-[var(--border-subtle)] rounded-lg border border-[var(--border-subtle)]">
    {#each items as it (it.key)}
      {@const who = portions(it)}
      <li class={who.length ? '' : 'bg-[color-mix(in_oklab,var(--color-warning-500)_8%,transparent)]'}>
        <button type="button" class="flex min-h-[52px] w-full items-center gap-3 px-3 py-2 text-start enabled:hover:bg-[var(--surface-sunken)]" disabled={!value.names.length} onclick={() => tap(it)}>
          <span class="min-w-0 grow">
            <span class="block break-words text-[14px] font-semibold">{formatNumber(Number(it.qty), { maximumFractionDigits: 3 })}× {it.name}</span>
            {#if it.detail}<span class="block text-[12px] text-[var(--text-secondary)]">{it.detail}</span>{/if}
          </span>
          <span class="shrink-0 text-[13.5px] font-semibold tabular-nums">{formatCurrency(Number(it.amount), 'IDR', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}</span>
        </button>
        <div class="flex flex-wrap gap-1.5 px-3 pb-2">
          {#each who as p (p.i)}
            <button type="button" class="inline-flex min-h-9 max-w-full items-center gap-1.5 rounded-full bg-[color-mix(in_oklab,var(--color-primary-500)_14%,transparent)] px-3 text-[12.5px] font-semibold" aria-label={t('pos.split.removeFrom', { name: p.name, item: it.name })} onclick={() => assign(it.key, (value.payers[it.key] ?? []).filter((x) => x !== p.i))}>
              <span class="shrink-0 tabular-nums text-[var(--text-secondary)]">{formatNumber(p.qty, { maximumFractionDigits: 2 })}×</span><span class="truncate">{p.name}</span><i class="icon-x text-[12px]"></i>
            </button>
          {:else}
            <span class="text-[12px] text-[var(--color-warning-600)]">{t('pos.split.unassigned')}</span>
          {/each}
        </div>
      </li>
    {/each}
  </ul>
</div>
