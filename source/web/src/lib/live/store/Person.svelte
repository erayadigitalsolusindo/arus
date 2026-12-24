<script lang="ts">
  import type { Look } from './looks.ts';

  let { look, outfit = 'plain', walking = false, waving = false }: { look: Look; outfit?: 'plain' | 'vest' | 'apron'; walking?: boolean; waving?: boolean } = $props();
</script>

<!-- Digambar dua kali: lapisan pertama jadi garis putih tebal di sekeliling (gaya stiker). -->
{#snippet figure()}
  <g class="leg leg-a"><rect x="21" y="66" width="10" height="23" rx="2" fill="#2b2740" /><path d="M19 94v-3q0-5 6-5h6v8z" fill={look.shirt} /></g>
  <g class="leg leg-b"><rect x="33" y="66" width="10" height="23" rx="2" fill="#2b2740" /><path d="M33 94v-8h6q6 0 6 5v3z" fill={look.shirt} /></g>
  <g class="torso">
    {#if look.hair === 'hijab'}<path d="M14 26q0-19 18-19t18 19q0 16 3 26H11q3-10 3-26z" fill={look.hairColor} />{/if}
    {#if look.hair === 'bob'}<path d="M14 24q0-18 18-18t18 18v16H14z" fill={look.hairColor} />{/if}
    <path d="M19 46q-7 2-7 11v8q0 4 4 4t4-4z" fill={look.shirt} />
    <circle cx="16" cy="69" r="3.6" fill={look.skin} />
    <path d="M18 52q0-10 9-10h10q9 0 9 10v13q0 6-6 6H24q-6 0-6-6z" fill={look.shirt} />
    <path class="plain" d="M46 50v15q0 6-6 6H25q14-2 21-21z" fill="#000" opacity=".14" stroke="none" />
    {#if outfit === 'vest'}
      <path d="M20 45q3-3 7-3l5 9 5-9q4 0 7 3v23q0 3-4 3H24q-4 0-4-3z" fill="#2b2740" />
      <path class="plain" d="M32 51v20" stroke="#f3a52c" stroke-width="1.8" />
      <rect class="plain" x="36" y="53" width="6" height="4" rx="1" fill="#fff" />
    {:else if outfit === 'apron'}
      <path d="M25 42v8h14v-8l3 1v25q0 3-4 3H26q-4 0-4-3V43z" fill="#fff6e4" />
      <rect class="plain" x="27" y="57" width="10" height="7" rx="1.5" fill="#d5402b" />
      <circle class="plain" cx="32" cy="60" r="1.4" fill="#ffd84a" />
    {/if}
    <g class="arm" class:waving>
      <path d="M43 46q5 9 8 8l3-9 5 2-4 13q-3 6-9 1l-5-6z" fill={outfit === 'vest' ? '#c4502c' : look.shirt} />
      <circle cx="57" cy="43" r="4" fill={look.skin} />
    </g>
    {#if look.hair === 'hijab'}<path d="M19 38h26l2 10q-15 7-30 0z" fill={look.hairColor} />{/if}
    <circle cx="32" cy="27" r="14" fill={look.skin} />
    {#if look.hair === 'short' || look.hair === 'curly'}
      <path d={look.hair === 'short' ? 'M16 27q-3-21 16-21 19 0 16 21l-4-9q-9 2-15-3-3 5-9 5z' : 'M17 28q-5-5-1-10 0-7 7-8 4-6 10-4 7-2 10 5 7 2 5 9 3 5-1 8l-3-9q-12 3-24 0z'} fill={look.hairColor} />
    {:else if look.hair === 'bob'}
      <path d="M17 29q-1-20 15-20t15 20q-3-10-14-13-6 9-16 13z" fill={look.hairColor} />
    {:else}
      <path d="M17 30q-3-22 15-22t15 22q-2-14-15-14T17 30z" fill={look.hairColor} />
    {/if}
    {#if outfit === 'apron'}
      <path d="M16 20q0-15 16-15t16 13l7 2v3H16z" fill="#d9632b" />
      <circle class="plain" cx="33" cy="13" r="2.6" fill="#ffd84a" />
    {/if}
    <g class="plain face">
      <circle cx="27" cy="28" r="1.7" fill="#1d1a26" /><circle cx="37" cy="28" r="1.7" fill="#1d1a26" />
      <path d="M28.5 33q3.5 3 7 0" fill="none" stroke="#1d1a26" stroke-width="1.5" />
      <circle cx="23.5" cy="32" r="2" fill="#f0705f" opacity=".5" /><circle cx="40.5" cy="32" r="2" fill="#f0705f" opacity=".5" />
    </g>
  </g>
{/snippet}

<svg viewBox="4 0 60 98" class:walking aria-hidden="true">
  <g class="halo">{@render figure()}</g>
  <g class="ink">{@render figure()}</g>
</svg>

<style>
  svg {
    display: block;
    width: 100%;
    height: 100%;
    overflow: visible;
    stroke-linejoin: round;
    stroke-linecap: round;
  }
  .ink {
    stroke: #1d1a26;
    stroke-width: 2;
  }
  .plain,
  .plain :global(*) {
    stroke-width: 1.5;
  }
  .ink circle.plain,
  .ink rect.plain,
  .face circle {
    stroke: none;
  }
  .halo :global(*) {
    stroke: #fff;
    stroke-width: 8;
  }
  .halo .plain {
    display: none;
  }
  .leg {
    transform-origin: 32px 66px;
  }
  .walking .leg {
    animation: step 0.52s ease-in-out infinite alternate;
  }
  .walking .leg-b {
    animation-direction: alternate-reverse;
  }
  .walking .torso {
    animation: bob 0.26s ease-in-out infinite alternate;
  }
  .arm {
    transform-origin: 45px 49px;
  }
  .waving {
    animation: wave 0.9s ease-in-out infinite alternate;
  }
  @keyframes step {
    from {
      transform: rotate(15deg);
    }
    to {
      transform: rotate(-15deg);
    }
  }
  @keyframes bob {
    to {
      transform: translateY(-2px);
    }
  }
  @keyframes wave {
    from {
      transform: rotate(-7deg);
    }
    to {
      transform: rotate(10deg);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .leg,
    .torso,
    .arm {
      animation: none !important;
    }
  }
</style>
