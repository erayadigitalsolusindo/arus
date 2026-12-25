<script lang="ts">
  // Dialog kasir: varian & tambahan satu menu. Batas jumlah diperiksa di sini agar kasir langsung tahu; server memeriksa ulang.
  import Modal from '#lib/components/Modal.svelte';
  import { focusOnMount } from '#lib/focus.ts';
  import { t, formatCurrency } from '#lib/i18n/index.ts';
  import type { OptionChoice, OptionGroup } from '#lib/items/options.ts';

  let { name, groups, onpick, onclose }: { name: string; groups: OptionGroup[]; onpick: (choices: OptionChoice[]) => void; onclose: () => void } = $props();

  let picked = $state<string[]>([]);
  const count = (g: OptionGroup) => g.choices.filter((c) => picked.includes(c.id)).length;
  const valid = $derived(groups.every((g) => count(g) >= g.min_select && count(g) <= g.max_select));

  function toggle(g: OptionGroup, id: string) {
    if (picked.includes(id)) picked = picked.filter((x) => x !== id);
    // Hanya boleh satu: pilihan baru menggantikan yang lama.
    else picked = [...(g.max_select === 1 ? picked.filter((x) => !g.choices.some((c) => c.id === x)) : picked), id];
  }

  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (valid) onpick(groups.flatMap((g) => g.choices.filter((c) => picked.includes(c.id))));
  }
</script>

<Modal title={name} {onclose}>
  <form class="space-y-4" onsubmit={submit}>
    {#each groups as g, gi (g.id)}
      <fieldset>
        <legend class="mb-1.5 flex w-full items-baseline justify-between gap-2">
          <span class="text-[13px] font-bold">{g.name}</span>
          <span class="text-[11.5px] {count(g) < g.min_select ? 'font-semibold text-[var(--color-danger-600)]' : 'text-[var(--text-tertiary)]'}">{g.min_select > 0 ? t('pos.options.required', { n: g.min_select === g.max_select ? g.min_select : `${g.min_select}–${g.max_select}` }) : t('pos.options.optional', { max: g.max_select })}</span>
        </legend>
        <div class="grid gap-1.5 sm:grid-cols-2">
          {#each g.choices as c, ci (c.id)}
            {@const on = picked.includes(c.id)}
            {@const locked = !on && g.max_select > 1 && count(g) >= g.max_select}
            <label class="flex min-h-11 items-center gap-2 rounded-md border px-3 py-2 text-[13px] {locked ? 'opacity-50' : 'cursor-pointer'} {on ? 'border-[var(--color-primary-500)] bg-[color-mix(in_oklab,var(--color-primary-500)_9%,transparent)] font-semibold' : 'border-[var(--border-default)]'}">
              {#if gi === 0 && ci === 0}
                <input type="checkbox" checked={on} disabled={locked} onchange={() => toggle(g, c.id)} use:focusOnMount />
              {:else}
                <input type="checkbox" checked={on} disabled={locked} onchange={() => toggle(g, c.id)} />
              {/if}
              <span class="min-w-0 grow break-words">{c.name}</span>
              {#if Number(c.price) > 0}<span class="shrink-0 tabular-nums text-[12px] text-[var(--text-secondary)]">+{formatCurrency(Number(c.price))}</span>{/if}
            </label>
          {:else}
            <p class="text-[12.5px] text-[var(--text-tertiary)]">{t('pos.options.soldOut')}</p>
          {/each}
        </div>
      </fieldset>
    {/each}
    <div class="flex justify-end gap-2">
      <button type="button" class="btn" onclick={onclose}>{t('pos.payCancel')}</button>
      <button type="submit" class="btn btn-primary" disabled={!valid}>{t('pos.options.add')}</button>
    </div>
  </form>
</Modal>
