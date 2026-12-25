<script lang="ts">
  // Menu habis (FR-RES-07): sekali ketuk menandai atau membuka lagi, dari kasir maupun layar dapur. Berlaku untuk outlet aktif.
  import { SvelteSet } from 'svelte/reactivity';
  import Modal from '#lib/components/Modal.svelte';
  import { t } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';
  import { kitchen, type MenuItem } from '#lib/kitchen/api.ts';
  import type { KitchenBoard } from '#lib/kitchen/board.svelte.ts';

  let { board, onclose }: { board: KitchenBoard; onclose: () => void } = $props();

  let q = $state('');
  let list = $state.raw<MenuItem[] | null>(null);
  let error = $state('');
  const busy = new SvelteSet<string>();
  // Keadaan habis selalu dari papan yang tersambung, jadi perubahan perangkat lain langsung terlihat di sini.
  const soldOut = $derived(new Set(board.data?.sold_out));

  let seq = 0;
  $effect(() => {
    const term = q.trim();
    const mine = ++seq;
    const timer = setTimeout(async () => {
      try {
        const r = await kitchen.menus(term);
        if (mine === seq) ((list = r), (error = ''));
      } catch (e) {
        if (mine === seq) error = errorMessage(e);
      }
    }, 200);
    return () => clearTimeout(timer);
  });

  async function toggle(id: string) {
    if (busy.has(id)) return;
    busy.add(id);
    error = '';
    try {
      await kitchen.setSoldOut(id, !soldOut.has(id));
    } catch (e) {
      error = errorMessage(e);
    }
    await board.reload();
    busy.delete(id);
  }
</script>

<Modal title={t('kitchen.soldOut.title')} wide {onclose}>
  <p class="mb-3 text-[13px] text-[var(--text-secondary)]">{t('kitchen.soldOut.hint')}</p>
  <input type="search" bind:value={q} maxlength="100" autocomplete="off" placeholder={t('kitchen.soldOut.search')} aria-label={t('kitchen.soldOut.search')} class="mb-3 h-[2.75rem] w-full rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-3 text-[15px] outline-none focus:border-[var(--color-primary-500)]" />
  {#if board.status === 'offline' || board.failed}<p role="alert" class="mb-3 text-[13px] text-[var(--color-danger-600)]">{t('kitchen.offline')}</p>{/if}
  {#if error}<p role="alert" class="mb-3 text-[13px] text-[var(--color-danger-600)]">{error}</p>{/if}
  <ul class="space-y-1.5">
    {#each list ?? [] as x (x.id)}
      {@const out = soldOut.has(x.id)}
      <li class="flex items-center gap-3 rounded-lg border-2 px-3 py-2 {out ? 'border-[var(--color-danger-600)] bg-[color-mix(in_oklab,var(--color-danger-500)_8%,transparent)]' : 'border-[var(--border-subtle)]'}">
        <span class="min-w-0 grow break-words text-[15px] font-bold leading-tight">{x.name}{#if out}<span class="ms-2 whitespace-nowrap rounded bg-[var(--color-danger-600)] px-2 text-[12px] text-white">{t('pos.issue.soldOutShort')}</span>{/if}</span>
        <button type="button" class="btn {out ? 'btn-primary' : ''} !h-[2.75rem] shrink-0" disabled={busy.has(x.id)} onclick={() => toggle(x.id)}>{t(out ? 'kitchen.soldOut.reopen' : 'kitchen.soldOut.mark')}</button>
      </li>
    {:else}
      <li class="py-8 text-center text-[13px] text-[var(--text-tertiary)]">{t(list ? 'kitchen.soldOut.empty' : 'pos.loading')}</li>
    {/each}
  </ul>
</Modal>
