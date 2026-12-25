<script lang="ts">
  // Status dapur untuk kasir/pelayan: yang siap diantar di depan, ditandai tersaji setelah sampai ke tamu (FR-RES-04).
  import Modal from '#lib/components/Modal.svelte';
  import { t, formatDateTime, formatNumber } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';
  import { kitchen, ticketKey, type Ticket } from '#lib/kitchen/api.ts';
  import type { KitchenBoard } from '#lib/kitchen/board.svelte.ts';

  let { board, onclose }: { board: KitchenBoard; onclose: () => void } = $props();

  let error = $state('');
  let saving = $state(false);
  const readyOf = (x: Ticket) => x.lines.filter((l) => l.status === 'ready' && !l.cancelled);
  const tickets = $derived((board.data?.tickets ?? []).filter((x) => !x.cancelled && x.lines.some((l) => !l.cancelled)).toSorted((a, b) => Number(readyOf(b).length > 0) - Number(readyOf(a).length > 0)));

  async function served(ids: string[]) {
    if (saving) return;
    saving = true;
    error = '';
    try {
      await kitchen.setStatus(ids, 'ready', 'served');
    } catch (e) {
      error = errorMessage(e);
    }
    await board.reload();
    saving = false;
  }
</script>

<Modal title={t('kitchen.order')} wide {onclose}>
  <p class="mb-3 text-[12px] text-[var(--text-tertiary)]">{t('kitchen.orderHint')}</p>
  {#if board.status === 'offline' || board.failed}<p role="alert" class="mb-3 text-[13px] text-[var(--color-danger-600)]">{t('kitchen.offline')}</p>{/if}
  {#if error}<p role="alert" class="mb-3 text-[13px] text-[var(--color-danger-600)]">{error}</p>{/if}
  <ul class="space-y-2">
    {#each tickets as x (ticketKey(x))}
      {@const ready = readyOf(x)}
      <li class="rounded-lg border-2 p-3 {ready.length ? 'border-[var(--color-success-600)]' : 'border-[var(--border-subtle)]'}">
        <div class="flex items-center gap-3">
          <span class="grid h-11 min-w-[2.75rem] shrink-0 place-items-center rounded-md bg-[var(--color-primary-600)] px-2 text-[17px] font-extrabold tabular-nums text-white">{x.queue_no}</span>
          <div class="min-w-0 grow leading-tight">
            <div class="truncate text-[14px] font-bold">{[x.table_name || t(`pos.orders.${x.service_type}`), x.label].filter(Boolean).join(' · ')}</div>
            <div class="text-[12px] text-[var(--text-secondary)]">{formatDateTime(new Date(x.sent_at), { timeStyle: 'short' })}</div>
          </div>
          {#if ready.length}<button type="button" class="btn !bg-[var(--color-success-600)] !text-white !h-[2.75rem] shrink-0" disabled={saving} onclick={() => served(ready.map((l) => l.id))}>{t('kitchen.act.ready')}</button>{/if}
        </div>
        <ul class="mt-2 space-y-1 text-[13px]">
          {#each x.lines.filter((l) => !l.cancelled) as l (l.id)}
            <li class="flex items-baseline gap-2">
              <span class="min-w-0 grow">{formatNumber(Number(l.qty))}× {l.name}{#if l.options.length}<span class="text-[var(--text-secondary)]"> · {l.options.join(', ')}</span>{/if}</span>
              <span class="shrink-0 font-semibold {l.status === 'ready' ? 'text-[var(--color-success-600)]' : 'text-[var(--text-secondary)]'}">{t(`kitchen.status.${l.status}`)}</span>
            </li>
          {/each}
        </ul>
      </li>
    {:else}
      <li class="py-8 text-center text-[13px] text-[var(--text-tertiary)]">{t(board.data ? 'kitchen.orderEmpty' : 'kitchen.loading')}</li>
    {/each}
  </ul>
</Modal>
