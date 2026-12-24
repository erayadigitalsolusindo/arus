<script lang="ts">
  // Grafik Chart.js (dimuat lazy): batang bertumpuk / garis, tooltip semua seri + total, legenda bisa diklik.
  import { onMount } from 'svelte';
  import { t } from '#lib/i18n/index.ts';
  import type { Chart as ChartT } from 'chart.js';

  type Set = { label: string; data: number[]; color: string };
  let { labels, sets, fmt = (n: number) => String(n), stacked = true, height = 260 }: {
    labels: string[]; sets: Set[]; fmt?: (n: number) => string; stacked?: boolean; height?: number;
  } = $props();

  let canvas: HTMLCanvasElement;
  let chart: ChartT | null = null;
  let kind = $state<'bar' | 'line'>('bar');
  let cssVar = (n: string) => getComputedStyle(document.documentElement).getPropertyValue(n).trim() || '#64748b';

  const build = () => ({
    labels,
    datasets: sets.map((s) => ({
      label: s.label, data: s.data, backgroundColor: kind === 'bar' ? s.color : s.color + '33', borderColor: s.color,
      borderWidth: kind === 'bar' ? 0 : 2, fill: kind === 'line', tension: 0.3, pointRadius: 0, pointHoverRadius: 4, borderRadius: 0, maxBarThickness: 28
    }))
  });

  async function draw() {
    const m = await import('chart.js');
    m.Chart.register(m.BarController, m.BarElement, m.LineController, m.LineElement, m.PointElement, m.CategoryScale, m.LinearScale, m.Tooltip, m.Legend, m.Filler);
    chart?.destroy();
    const txt = cssVar('--text-tertiary'), grid = cssVar('--border-subtle');
    chart = new m.Chart(canvas, {
      type: kind,
      data: build(),
      options: {
        responsive: true, maintainAspectRatio: false, interaction: { mode: 'index', intersect: false },
        animation: { duration: matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 700 },
        scales: {
          x: { stacked, grid: { display: false }, ticks: { color: txt, maxRotation: 0, autoSkipPadding: 14, font: { size: 10.5 } } },
          y: { stacked, beginAtZero: true, grid: { color: grid }, ticks: { color: txt, font: { size: 10.5 }, callback: (v) => fmt(Number(v)) } }
        },
        plugins: {
          legend: { position: 'bottom', labels: { color: txt, boxWidth: 10, boxHeight: 10, usePointStyle: true, font: { size: 11 } } },
          tooltip: {
            itemSort: (a, b) => (b.parsed.y ?? 0) - (a.parsed.y ?? 0),
            callbacks: {
              label: (c) => ` ${c.dataset.label}: ${fmt(c.parsed.y ?? 0)}`,
              footer: (items) => (stacked && items.length > 1 ? 'Total: ' + fmt(items.reduce((a, i) => a + (i.parsed.y ?? 0), 0)) : '')
            }
          }
        }
      }
    });
  }

  onMount(() => { void draw(); return () => chart?.destroy(); });
  // Data/tipe berubah: gambar ulang (jumlah seri bisa berubah, jadi bukan sekadar update).
  $effect(() => { labels; sets; kind; stacked; fmt; if (canvas && chart) void draw(); });
</script>

<div>
  <div class="flex justify-end mb-2">
    <div class="inline-flex p-0.5 rounded-lg bg-[var(--surface-sunken)]" role="group">
      {#each [['bar', 'platform.reports.chartBar'], ['line', 'platform.reports.chartLine']] as const as [k, label] (k)}
        <button type="button" aria-pressed={kind === k} onclick={() => (kind = k)}
          class="h-6 px-2.5 rounded-md text-[11.5px] font-medium {kind === k ? 'bg-[var(--surface-card)] shadow-sm text-[var(--color-primary-700)] font-semibold' : 'text-[var(--text-secondary)]'}">{t(label)}</button>
      {/each}
    </div>
  </div>
  <div style="height:{height}px"><canvas bind:this={canvas}></canvas></div>
</div>
