<script lang="ts">
  // Grafik garis SVG ringan: garis tergambar & area memudar masuk (CSS saja). `compact` = sparkline tanpa sumbu.
  let { values, labels = [], color = 'var(--color-primary-500)', compact = false, fmt = (n: number) => String(n) }: {
    values: number[]; labels?: string[]; color?: string; compact?: boolean; fmt?: (n: number) => string;
  } = $props();

  const W = $derived(compact ? 100 : 640);
  const H = $derived(compact ? 28 : 200);
  const padT = 8, padB = $derived(compact ? 3 : 22), padX = $derived(compact ? 1 : 4);
  const max = $derived(Math.max(1, ...values));
  const px = (i: number) => padX + (values.length < 2 ? 0 : (i / (values.length - 1)) * (W - padX * 2));
  const py = (v: number) => padT + (1 - v / max) * (H - padT - padB);
  const line = $derived(values.map((v, i) => `${i ? 'L' : 'M'}${px(i).toFixed(1)} ${py(v).toFixed(1)}`).join(''));
  const area = $derived(values.length ? `${line}L${px(values.length - 1).toFixed(1)} ${H - padB}L${px(0).toFixed(1)} ${H - padB}Z` : '');
  let hover = $state<number | null>(null);

  function move(e: PointerEvent) {
    const r = (e.currentTarget as SVGElement).getBoundingClientRect();
    hover = Math.max(0, Math.min(values.length - 1, Math.round(((e.clientX - r.left) / r.width) * (values.length - 1))));
  }
</script>

<div class="relative {compact ? '' : 'w-full'}">
  <svg viewBox="0 0 {W} {H}" preserveAspectRatio="none" class="block w-full overflow-visible" style="height:{compact ? 28 : 200}px" role="img"
    onpointermove={compact ? undefined : move} onpointerleave={() => (hover = null)}>
    {#if !compact}
      {#each [0, 0.5, 1] as f (f)}
        <line x1="0" x2={W} y1={py(max * f)} y2={py(max * f)} stroke="var(--border-subtle)" stroke-width="1" vector-effect="non-scaling-stroke" />
      {/each}
    {/if}
    {#if values.length > 1}
      <defs><linearGradient id="g{color.replace(/\W/g, '')}{compact}" x1="0" x2="0" y1="0" y2="1"><stop offset="0" stop-color={color} stop-opacity="0.28" /><stop offset="1" stop-color={color} stop-opacity="0" /></linearGradient></defs>
      <path d={area} fill="url(#g{color.replace(/\W/g, '')}{compact})" class="area" />
      <path d={line} fill="none" stroke={color} stroke-width={compact ? 1.5 : 2.25} stroke-linejoin="round" stroke-linecap="round" pathLength="1" class="ln" vector-effect="non-scaling-stroke" />
    {/if}
    {#if hover !== null}
      <line x1={px(hover)} x2={px(hover)} y1={padT} y2={H - padB} stroke={color} stroke-opacity="0.4" vector-effect="non-scaling-stroke" />
      <circle cx={px(hover)} cy={py(values[hover])} r="4" fill={color} stroke="#fff" stroke-width="2" vector-effect="non-scaling-stroke" />
    {/if}
  </svg>
  {#if !compact}
    <div class="flex justify-between text-[10.5px] text-[var(--text-tertiary)] tabular-nums mt-1"><span>{labels[0] ?? ''}</span><span>{fmt(max)}</span><span>{labels[labels.length - 1] ?? ''}</span></div>
    {#if hover !== null}
      <div class="absolute top-0 -translate-x-1/2 pointer-events-none rounded-md bg-[var(--surface-card)] border border-[var(--border-default)] shadow px-2 py-1 text-[11.5px] tabular-nums whitespace-nowrap"
        style="left:{Math.min(88, Math.max(12, (px(hover) / W) * 100))}%"><b>{fmt(values[hover])}</b> <span class="text-[var(--text-tertiary)]">{labels[hover] ?? ''}</span></div>
    {/if}
  {/if}
</div>

<style>
  .ln { stroke-dasharray: 1; stroke-dashoffset: 1; animation: draw 1.1s ease-out forwards; }
  .area { opacity: 0; animation: fade 0.8s 0.5s ease-out forwards; }
  @keyframes draw { to { stroke-dashoffset: 0; } }
  @keyframes fade { to { opacity: 1; } }
  @media (prefers-reduced-motion: reduce) { .ln { animation: none; stroke-dashoffset: 0; } .area { animation: none; opacity: 1; } }
</style>
