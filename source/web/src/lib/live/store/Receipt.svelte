<script lang="ts">
  // Struk keluar dari printer dengan semua barangnya. Bila lebih tinggi dari ruang yang ada, ujung atas kertas
  // menggulung selama sisanya terus tercetak, sehingga Total selalu terlihat di akhir.
  import { t, formatNumber, formatDateTime } from '#lib/i18n/index.ts';
  import type { SceneSale } from './types.ts';

  let { sale, duration, timezone, hideTotal = false }: { sale: SceneSale; duration: number; timezone?: string; hideTotal?: boolean } = $props();

  let room = $state(0);
  let height = $state(0);

  const items = $derived(sale.items ?? []);
  const more = $derived(sale.items ? sale.line_count - items.length : 0);
  const rolled = $derived(room > 0 && height > room);
  const rollAt = $derived(rolled ? (duration * room) / height : 0); // saat ujung kertas mencapai batas atas

  const shortNo = $derived(sale.doc_no.match(/0*(\d+)(?:-R\d+)?$/)?.[1] ?? sale.doc_no);
  const clock = $derived(formatDateTime(sale.created_at, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: timezone }));
</script>

<div class="receipt" style:--print="{duration}ms" style:--roll-at="{rollAt}ms" style:--roll-for="{duration - rollAt}ms">
  <div class="slot" bind:clientHeight={room}>
    <div class="paper" bind:offsetHeight={height} style:animation-timing-function="steps({14 + items.length * 3})">
      {#if sale.items}
        <p class="row strong"><span class="cut">#{shortNo} {sale.method ?? ''}</span><span>{clock}</span></p>
      {:else}
        <p class="strong cut doc">{sale.doc_no}</p>
        <p class="row doc"><b>= {t('dashboard.live.lines', { count: sale.line_count })}</b><span>{clock}</span></p>
      {/if}
      {#each items as it, i (i)}
        <p class="row"><span class="cut">{it.name}</span><span>x{formatNumber(Number(it.qty), { maximumFractionDigits: 3 })}</span></p>
      {/each}
      {#if more > 0}<p>{t('dashboard.live.moreItems', { count: more })}</p>{/if}
      <p class="row strong sum"><span>{t('dashboard.live.total')}</span><span>{hideTotal ? '•••••' : formatNumber(Number(sale.total), { maximumFractionDigits: 0 })}</span></p>
    </div>
  </div>
  {#if rolled}
    <div class="roll">
      <div class="tube" style:animation-iteration-count={Math.ceil((duration - rollAt) / 220)}></div>
      <svg class="curl" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10.5" fill="#fff" stroke="#1d1a26" stroke-width="2.4" /><path d="M12 12q2-3 4 0t-4 5-7-5 7-8" fill="none" stroke="#1d1a26" stroke-width="1.8" stroke-linecap="round" /></svg>
    </div>
  {/if}
</div>

<style>
  .receipt {
    position: absolute;
    left: 0.3em;
    right: 0.3em;
    bottom: calc(100% - 0.35em);
    height: 8.6em;
  }
  .slot {
    height: 100%;
    overflow: hidden;
    display: flex;
    flex-direction: column;
    justify-content: flex-end;
  }
  .paper {
    flex: none;
    background: #fff;
    border: 2px solid #1d1a26;
    border-bottom: 0;
    border-radius: 3px 3px 0 0;
    padding: 0.5em 0.6em 0.8em;
    font-size: 0.62em;
    line-height: 1.45;
    animation: print var(--print) both;
  }
  .row {
    display: flex;
    justify-content: space-between;
    gap: 0.4em;
    white-space: nowrap;
  }
  .cut {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .doc {
    white-space: nowrap;
    letter-spacing: -0.03em;
  }
  .strong {
    font-weight: 800;
  }
  .sum {
    border-top: 1px dashed #1d1a26;
    margin-top: 0.25em;
    padding-top: 0.25em;
  }

  /* Gulungan membesar mengikuti panjang kertas yang sudah lewat. */
  .roll {
    position: absolute;
    left: -0.25em;
    right: -0.25em;
    top: -0.65em;
    height: 1.25em;
    transform-origin: 50% 60%;
    animation: grow var(--roll-for) var(--roll-at) ease-out both;
  }
  .tube {
    position: absolute;
    inset: 0;
    border: 2px solid #1d1a26;
    border-radius: 0.65em;
    background:
      linear-gradient(#ffffff00 45%, #1d1a2638),
      repeating-linear-gradient(#fff 0 0.32em, #dcd7e2 0.32em 0.4em);
    background-size: 100% 100%, 100% 0.4em;
    animation: feed 0.22s linear var(--roll-at) infinite;
  }
  .curl {
    position: absolute;
    right: -0.1em;
    top: 0;
    width: 1.25em;
    height: 1.25em;
    animation: spin var(--roll-for) var(--roll-at) linear both;
  }
  @container (max-width: 760px) {
    .paper {
      font-size: 0.75em;
    }
    .doc {
      font-size: 0.84em;
    }
  }
  @keyframes print {
    from {
      transform: translateY(100%);
    }
    to {
      transform: none;
    }
  }
  @keyframes grow {
    from {
      opacity: 0;
      transform: scale(0.96, 0.3);
    }
    12% {
      opacity: 1;
      transform: scale(0.98, 0.55);
    }
    to {
      opacity: 1;
      transform: none;
    }
  }
  @keyframes feed {
    to {
      background-position:
        0 0,
        0 0.4em;
    }
  }
  @keyframes spin {
    to {
      transform: rotate(-900deg);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .paper,
    .roll,
    .tube,
    .curl {
      animation: none;
    }
  }
</style>
