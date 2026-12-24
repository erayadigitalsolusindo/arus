<script lang="ts">
  import type { Snippet } from 'svelte';
  import { t } from '#lib/i18n/index.ts';

  let {
    title,
    onclose,
    wide = false,
    xl = false,
    full = false,
    header,
    children
  }: { title: string; onclose: () => void; wide?: boolean; xl?: boolean; /** hampir selebar dan setinggi layar */ full?: boolean; /** isi tambahan di baris judul; judul disembunyikan di ponsel agar muat */ header?: Snippet; children: Snippet } = $props();

  let dialog = $state<HTMLElement>();

  // Fokus ke dialog saat dibuka; Escape menutup; fokus dikembalikan ke pemicu saat ditutup.
  $effect(() => {
    const previous = document.activeElement as HTMLElement | null;
    dialog?.focus();
    return () => previous?.focus?.();
  });

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && !e.defaultPrevented) onclose();
  }
</script>

<svelte:window {onkeydown} />

<!-- Klik latar menutup; klik di dalam dialog tidak. -->
<div class="ui-modal is-open {full ? 'max-sm:!p-[8px]' : ''}" role="presentation" onmousedown={(e) => e.target === e.currentTarget && onclose()}>
  <div
    bind:this={dialog}
    class="ui-modal-dialog p-5 overflow-y-auto scroll-thin {full ? '!max-w-none h-[calc(100dvh-3rem)] max-sm:h-[calc(100dvh-16px)]' : 'max-h-[92vh]'} {full ? '' : xl ? '!max-w-[1040px]' : wide ? '!max-w-[860px]' : '!max-w-[460px]'}"
    role="dialog"
    aria-modal="true"
    aria-label={title}
    tabindex="-1"
  >
    <div class="flex items-center justify-between gap-3 mb-4 {full ? 'sticky top-[-20px] z-10 -mx-5 mt-[-20px] px-5 pt-4 pb-3 bg-[var(--surface-raised)] border-b border-[var(--border-subtle)]' : ''}">
      <h2 class="font-display font-bold text-[15px] {header ? 'max-sm:hidden shrink-0' : ''}">{title}</h2>
      {@render header?.()}
      <button type="button" class="header-icon-btn" onclick={onclose} aria-label={t('common.close')}><i class="icon-x text-[16px]"></i></button>
    </div>
    {@render children()}
  </div>
</div>
