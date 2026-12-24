<script lang="ts">
  import type { Look } from './looks.ts';
  let { look }: { look: Look } = $props();
</script>

{#snippet figure()}
  <path d="M40 30q-9 1-9 11v17h17V41q0-10-8-11z" fill={look.shirt} />
  <path d="M34 55h19l5 15h-9l-3-7H34z" fill="#2b2740" />
  <circle cx="42" cy="19" r="11" fill={look.skin} />
  <path d="M29 20q-1-15 13-15 13 0 13 12l-9 1-4 9H32q-3-3-3-7z" fill="#d9632b" />
  <path d="M44 37l18 6-1 5-19-3z" fill={look.shirt} />
  <rect x="2" y="29" width="26" height="25" rx="3" fill="#ee5a36" />
  <path d="M8 70q0-14 14-14h20l4 14h16L56 42h8l9 30q-2 4-8 4H16q-8 0-8-6z" fill="#d9632b" />
  <path d="M55 41h10" fill="none" />
  <circle cx="20" cy="78" r="8.5" fill="#2b2740" /><circle cx="72" cy="78" r="8.5" fill="#2b2740" />
{/snippet}

<svg viewBox="-2 0 90 90" aria-hidden="true">
  <g class="halo">{@render figure()}</g>
  <g class="ink">
    {@render figure()}
    <g stroke="none">
      <circle cx="20" cy="78" r="3.5" fill="#ffd84a" /><circle cx="72" cy="78" r="3.5" fill="#ffd84a" />
      <circle cx="47" cy="20" r="1.6" fill="#1d1a26" /><circle cx="67" cy="49" r="3.2" fill="#ffd84a" />
      <path d="M8 43q0-6 7-6t7 6z" fill="#fff6e4" /><rect x="8" y="44.500" width="14" height="2" fill="#fff6e4" />
    </g>
  </g>
</svg>

<style>
  svg {
    display: block;
    width: 100%;
    height: 100%;
    overflow: visible;
    stroke-linejoin: round;
    stroke-linecap: round;
    animation: hum 0.18s ease-in-out infinite alternate;
  }
  .ink {
    stroke: #1d1a26;
    stroke-width: 2;
  }
  .halo :global(*) {
    stroke: #fff;
    stroke-width: 8;
  }
  @keyframes hum {
    to {
      transform: translateY(-1px);
    }
  }
</style>
