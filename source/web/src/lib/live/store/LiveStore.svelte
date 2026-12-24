<script lang="ts">
  // Adegan toko untuk Penjualan Langsung: tiap nota BARU = satu pembeli berjalan ke toko; saat sampai, struk tercetak
  // dan omzet naik. Angka memakai data server dikurangi nota yang pembelinya masih di jalan, jadi selalu berakhir sama.
  import { onDestroy, untrack, type Snippet } from 'svelte';
  import { Tween } from 'svelte/motion';
  import { cubicOut } from 'svelte/easing';
  import { t, formatNumber, formatCurrency } from '#lib/i18n/index.ts';
  import type { SceneData, SceneSale as Sale } from './types.ts';
  import { lookFor, type Look } from './looks.ts';
  import Person from './Person.svelte';
  import Receipt from './Receipt.svelte';
  import Scooter from './Scooter.svelte';

  // `multi` = pantauan lintas tenant: papan toko mengikuti outlet nota yang sedang dilayani, tanpa kartu angka.
  // `limit` = panjang maksimum `data.recent`.
  // `name` mengubah nama outlet/tenant yang tampil, `hideTotal` menutupi total di struk (sensor Platform).
  type Props = { data: SceneData | null; outlet?: string; multi?: boolean; limit?: number; name?: (s: string) => string; hideTotal?: boolean; comparison?: Snippet; actions?: Snippet };
  let { data, outlet = '', multi = false, limit = 10, name = (s) => s, hideTotal = false, comparison, actions }: Props = $props();

  type Actor = { sale: Sale; look: Look; scooter: boolean; delay: number; print: number; arrived: boolean };

  const WALK_MS = 5000;
  const RIDE_MS = 8000;
  const RIDE_STOP = 0.55; // bagian perjalanan skuter saat berhenti di depan toko (samakan dengan @keyframes ride)
  const LEAVE_MS = 750; // masuk ke pintu setelah struknya selesai
  const READ_MS = 700; // jeda sebelum struk berikutnya, supaya Total sempat terbaca
  const BUSY = 3; // antrean lebih dari ini: struk dicetak cepat agar adegan tidak tertinggal dari kasir

  const MAX_QUEUE = 10; // lebih dari ini tidak diperankan, agar adegan tidak makin tertinggal saat sangat ramai

  const printTime = (s: Sale) => Math.min(6000, 900 + (s.items?.length ?? 0) * 260);

  let actors = $state<Actor[]>([]);
  let receipt = $state<Sale | null>(null);
  let printMs = $state(0);
  let served = $state<Sale | null>(null); // nota yang namanya tampil di papan (mode multi)

  const timers = new Set<ReturnType<typeof setTimeout>>();
  let seen: Set<string> | null = null; // null = data pertama belum datang
  let floor = 0; // nota yang lebih lama dari ini bukan nota baru
  let nextSlot = 0;

  function after(ms: number, fn: () => void) {
    const id = setTimeout(() => {
      timers.delete(id);
      fn();
    }, ms);
    timers.add(id);
  }

  function reset() {
    timers.forEach(clearTimeout);
    timers.clear();
    actors = [];
    receipt = served = null;
    seen = null;
    nextSlot = floor = 0;
  }

  function show(sale: Sale | null, ms = sale ? printTime(sale) : 0) {
    printMs = ms;
    receipt = served = sale;
  }

  function send(sale: Sale, busy: boolean) {
    const { scooter, ...look } = lookFor(sale.id);
    const travel = scooter ? RIDE_MS * RIDE_STOP : WALK_MS;
    const now = Date.now();
    const arrival = Math.max(now + travel, nextSlot);
    const print = busy ? Math.min(900, printTime(sale)) : printTime(sale);
    // Papan berganti begitu nota sebelumnya selesai, jadi pembeli berjalan ke toko yang benar.
    after(Math.max(0, nextSlot - READ_MS / 2 - now), () => (served = sale));
    nextSlot = arrival + print + READ_MS;
    actors.push({ sale, look, scooter, delay: arrival - now - travel, print, arrived: false });
    after(arrival - now, () => {
      const a = actors.find((x) => x.sale.id === sale.id);
      if (a) a.arrived = true;
      show(sale, print);
    });
    after(arrival - now + (scooter ? RIDE_MS * (1 - RIDE_STOP) : print + LEAVE_MS), () => {
      actors = actors.filter((x) => x.sale.id !== sale.id);
    });
  }

  function ingest(d: SceneData | null) {
    if (!d) return reset();
    const known = seen;
    if (!known) {
      show(d.recent[0] ?? null);
    } else {
      // Nota lama bisa masuk lagi ke daftar bila ada nota yang dibatalkan, dan revisi (-R2) bukan pembeli baru.
      const fresh = d.recent.filter((r) => !known.has(r.id) && Date.parse(r.created_at) > floor && !/-R\d+$/.test(r.doc_no)).reverse();
      if (matchMedia('(prefers-reduced-motion: reduce)').matches) show(fresh.at(-1) ?? receipt);
      else {
        const queued = actors.filter((a) => !a.arrived).length;
        const cast = fresh.slice(Math.max(0, fresh.length - Math.max(0, MAX_QUEUE - queued)));
        cast.forEach((sale) => send(sale, queued + cast.length > BUSY));
      }
    }
    seen = new Set([...(known ?? []), ...d.recent.map((r) => r.id)]);
    if (d.recent.length >= limit) floor = Math.max(floor, Date.parse(d.recent[d.recent.length - 1].created_at));
  }

  $effect(() => {
    const d = data;
    untrack(() => ingest(d));
  });
  onDestroy(reset);

  const pending = $derived(actors.filter((a) => !a.arrived));
  const count = $derived(Math.max(0, (data?.sales?.count ?? 0) - pending.length));
  const pendingTotal = $derived(pending.reduce((s, a) => s + Number(a.sale.total), 0));
  const total = $derived(Math.max(0, Number(data?.sales?.total ?? 0) - pendingTotal));
  const shown = new Tween(0, { duration: 600, easing: cubicOut });
  $effect(() => {
    void shown.set(total);
  });

  // Langit mengikuti jam di outlet.
  let now = $state(Date.now());
  $effect(() => {
    const id = setInterval(() => (now = Date.now()), 30_000);
    return () => clearInterval(id);
  });
  const sky = $derived.by(() => {
    const [h, m] = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23', timeZone: data?.timezone }).format(now).split(':').map(Number);
    const at = h * 60 + m;
    return at >= 360 && at < 930 ? 'day' : at >= 930 && at < 1080 ? 'dusk' : at >= 300 && at < 360 ? 'dusk' : 'night';
  });

  const rp = (n: number) => formatCurrency(n, { minimumFractionDigits: 0, maximumFractionDigits: 0 });

  const cashier: Look = { skin: '#d9986a', hair: 'hijab', hairColor: '#8f2f25', shirt: '#c4502c' };
  const helper: Look = { skin: '#d9986a', hair: 'short', hairColor: '#1d1a26', shirt: '#d9632b' };
  const far = [[0, 44, 30], [30, 62, 34], [64, 36, 40], [104, 74, 30], [134, 50, 44], [178, 84, 26], [204, 56, 40], [244, 40, 36], [280, 70, 34], [314, 48, 46], [360, 60, 40]];
  const near = [[0, 28, 52], [52, 40, 36], [88, 20, 60], [148, 44, 40], [188, 26, 56], [244, 50, 30], [274, 24, 58], [332, 38, 34], [366, 22, 34]];
  const lights = [[14, 78], [62, 72], [70, 84], [160, 70], [168, 82], [206, 86], [252, 66], [260, 78], [344, 74]];
</script>

<div class="scene {sky}">
  <div class="art" aria-hidden="true">
    <svg class="city">
      <defs>
        <pattern id="live-city" width="400" height="140" patternUnits="userSpaceOnUse">
          {#each far as [x, h, w] (x)}<rect class="far" {x} y={100 - h} width={w} height={h} />{/each}
          {#each near as [x, h, w] (x)}<rect class="near" {x} y={100 - h} width={w} height={h} />{/each}
          {#each lights as [x, y] (x)}<rect class="lights" {x} {y} width="4" height="6" />{/each}
        </pattern>
      </defs>
      <rect width="100%" height="100" fill="url(#live-city)" />
    </svg>
    {#each [1, 2, 3] as n (n)}
      <svg class="cloud cloud-{n}" viewBox="0 0 60 26"><path d="M8 23q-6 0-6-5t7-5q1-7 9-6 4-6 12-5 8 1 9 9 5-3 9 1 9-1 9 6 0 5-6 5z" fill="#fff3e0" stroke="#5b4a52" stroke-width="1.6" /></svg>
    {/each}
    <svg class="orb" viewBox="0 0 60 60">
      <g class="sun"><circle cx="31" cy="30" r="25" fill="#e8862c" stroke="#4a3420" stroke-width="2" /><circle cx="28" cy="30" r="23" fill="#ffd93b" /><circle cx="20" cy="21" r="5" fill="#fff" opacity=".65" /></g>
      <path class="moon" d="M36 6a25 25 0 1 0 18 36A22 22 0 0 1 36 6z" fill="#ffd93b" stroke="#1d1a26" stroke-width="2" />
    </svg>
    <div class="grass"></div>
    <div class="pavement"></div>
    <div class="road"></div>

    <div class="shop">
      <svg viewBox="0 0 160 136">
        <g fill="#fff" stroke="#fff" stroke-width="11" stroke-linejoin="round"><path d={multi ? 'M12 32V-6h136v38h6v30l-6 4v64H12V66l-6-4V32z' : 'M34 32V6h92v26h28v30l-6 4v64H12V66l-6-4V32z'} /></g>
        <g stroke="#1d1a26" stroke-width="2.6" stroke-linejoin="round">
          <rect x="12" y="50" width="136" height="80" rx="4" fill="#f2583a" />
          <path d="M13 118h134v8q0 4-4 4H17q-4 0-4-4z" fill="#c93f28" stroke="none" />
          <rect x="24" y="74" width="66" height="42" rx="6" fill="#f2583a" /><rect x="29" y="79" width="56" height="32" rx="2" class="glass" />
          <path d="M57 79v32M29 95h56" stroke="#fff" stroke-width="2.4" />
          <rect x="102" y="68" width="38" height="62" rx="4" fill="#a92f22" /><rect class="glass" x="107" y="73" width="28" height="37" rx="2" />
          <path d="M112 104l18-24M112 94l10-14" stroke="#fff" stroke-width="3" opacity=".3" /><circle cx="133" cy="118" r="2.6" fill="#ffd84a" stroke="none" />
          {#if multi}
            <rect x="12" y="-6" width="136" height="42" rx="5" fill="#d9632b" /><rect x="17" y="-1" width="126" height="32" rx="2" fill="#fff3dc" stroke-width="1.6" />
          {:else}
            <rect x="34" y="6" width="92" height="30" rx="5" fill="#d9632b" /><rect x="40" y="12" width="80" height="19" rx="2" fill="#fff3dc" stroke-width="1.6" />
          {/if}
          <path d="M10 33h140l4 27H6z" fill="#d9632b" />
          {#each [0, 1, 2, 3, 4, 5, 6, 7, 8] as i (i)}<path d="M{6 + i * 16.45} 42h16.45v19q0 7-8.200 7t-8.250-7z" fill={i % 2 ? '#d9632b' : '#fff3dc'} stroke-width="1.6" />{/each}
          <path d="M9 33h142l2 9H7z" fill="#b8481f" />
        </g>
      </svg>
      {#if multi}
        {#key served?.id}
          <div class="board"><b>{served?.outlet_name ? name(served.outlet_name) : 'ARUS'}</b>{#if served?.tenant_name}<span>{name(served.tenant_name)}</span>{/if}</div>
        {/key}
      {:else}
        <span class="sign" class:long={outlet.length > 11}>{outlet}</span>
      {/if}
    </div>

    <div class="staff staff-1"><Person look={cashier} outfit="vest" /></div>
    <div class="staff staff-2"><Person look={helper} outfit="apron" waving /></div>

    {#each actors as a (a.sale.id)}
      {#if a.scooter}
        <div class="track ride" style="animation-duration:{RIDE_MS}ms;animation-delay:{a.delay}ms"><div class="scooter"><Scooter look={a.look} /></div></div>
      {:else}
        <div class="track walk" style="animation-duration:{WALK_MS}ms;animation-delay:{a.delay}ms"><div class="buyer" class:arrived={a.arrived} style:--stay="{a.print}ms"><Person look={a.look} walking={!a.arrived} /></div></div>
      {/if}
    {/each}

    <div class="printer">
      {#key receipt?.id}
        {#if receipt}<Receipt sale={receipt} duration={printMs} timezone={data?.timezone} {hideTotal} />{/if}
      {/key}
      <svg viewBox="0 0 100 34"><path d="M3 36V12q0-9 9-9h76q9 0 9 9v24z" fill="#d9632b" stroke="#fff" stroke-width="6" /><path d="M3 36V12q0-9 9-9h76q9 0 9 9v24z" fill="#d9632b" stroke="#1d1a26" stroke-width="2.400" /><path d="M14 7h60" stroke="#f59a63" stroke-width="3" stroke-linecap="round" /><rect x="13" y="16" width="74" height="9" rx="4" fill="#1d1a26" /></svg>
    </div>
  </div>

  <div class="hud" class:bare={multi}>
    {#if !multi}
    <article class="card">
      <h3>{t('dashboard.live.sales')}</h3>
      <p class="font-display amount">{rp(Math.round(shown.current))}</p>
      <p class="meta"><b>{formatNumber(count)}</b> {t('dashboard.live.receiptsUnit')} &nbsp; <b>{rp(count ? total / count : 0)}</b> {t('dashboard.live.perReceipt')}</p>
      {@render comparison?.()}
    </article>
    <article class="card small">
      <h3>{t('dashboard.live.returns')}</h3>
      <p><b>{rp(Number(data?.returns?.total ?? 0))}</b></p>
      {#if data?.returns && data.returns.count > 0}<p class="meta">{t('dashboard.live.net', { amount: rp(Number(data.net) - pendingTotal) })}</p>{/if}
    </article>
    {/if}
    <div class="actions">{@render actions?.()}</div>
  </div>
</div>

<style>
  .scene {
    --sky: #b5e1f0;
    --far: #a5cfdf;
    --near: #93bccd;
    --grass: #4fc58b;
    --pave: #f7e3c0;
    --road: #41395c;
    --light: 0;
    --night: 0;
    position: relative;
    container-type: inline-size;
    overflow: hidden;
    border-radius: 16px;
    background: var(--sky);
    transition: background-color 3s;
  }
  .dusk {
    --sky: #ffb575;
    --far: #f0a669;
    --near: #dc955f;
  }
  .night {
    --sky: #29223f;
    --far: #221c35;
    --near: #1a1629;
    --grass: #255c4f;
    --pave: #857890;
    --road: #201a2d;
    --light: 1;
    --night: 1;
  }
  .art {
    position: absolute;
    inset: 0;
    font-size: 16px; /* semua ukuran gambar memakai em */
    color: #1d1a26;
    pointer-events: none;
  }
  .art > * {
    position: absolute;
  }
  .city {
    left: 0;
    bottom: 1.9em;
    width: 100%;
    height: 100px;
  }
  .far,
  .near {
    transition: fill 3s;
  }
  .far {
    fill: var(--far);
  }
  .near {
    fill: var(--near);
  }
  .lights {
    fill: #f2d14b;
    opacity: var(--light);
    transition: opacity 3s;
  }
  .grass,
  .pavement,
  .road {
    left: 0;
    right: 0;
    transition: background-color 3s;
  }
  .grass {
    bottom: 1.5em;
    height: 1.5em;
    background: var(--grass);
    border-radius: 100% 60% 0 0 / 60% 40% 0 0;
  }
  .pavement {
    bottom: 1.1em;
    height: 0.75em;
    background: var(--pave);
  }
  .road {
    bottom: 0;
    height: 1.1em;
    background: var(--road);
  }
  .road::after {
    content: '';
    position: absolute;
    inset: 45% 0 auto;
    height: 2px;
    background: repeating-linear-gradient(90deg, #ffffffa0 0 22px, transparent 22px 40px);
  }
  .cloud {
    width: 3em;
    animation: drift 26s ease-in-out infinite alternate;
  }
  .cloud-1 {
    left: 38%;
    top: 4.6em;
    width: 2.3em;
  }
  .cloud-2 {
    left: 46%;
    top: 2.6em;
    animation-duration: 34s;
  }
  .cloud-3 {
    right: 7%;
    top: 5em;
    width: 2.4em;
    animation-duration: 30s;
  }
  .orb {
    right: 11.6em;
    bottom: 7em;
    width: 2.9em;
    animation: float 4s ease-in-out infinite alternate;
  }
  .sun,
  .moon {
    transition: opacity 3s;
  }
  .sun {
    opacity: calc(1 - var(--night));
  }
  .moon {
    opacity: var(--night);
  }
  .shop {
    right: 17em;
    bottom: 1.35em;
    width: 10em;
  }
  .shop svg {
    display: block;
    overflow: visible;
  }
  .glass {
    fill: #332c4c;
    transition: fill 3s;
  }
  .night .glass {
    fill: #7a5a3a;
  }
  .sign {
    position: absolute;
    left: 25.5%;
    width: 49%;
    text-align: center;
    font-weight: 800;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.72em;
    top: 1.18em;
    height: 1.5em;
    line-height: 1.5em;
  }
  .sign.long {
    font-size: 0.55em;
    top: 1.55em;
    height: 1.95em;
    line-height: 1.95em;
  }
  .board {
    position: absolute;
    left: 11.5%;
    width: 77%;
    top: 0;
    height: 1.88em;
    display: flex;
    flex-direction: column;
    justify-content: center;
    text-align: center;
    line-height: 1.2;
    animation: flip 0.45s ease-out;
  }
  .board > * {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .board b {
    font-size: 0.72em;
    font-weight: 800;
  }
  .board span {
    font-size: 0.56em;
  }
  .staff {
    bottom: 1.2em;
    width: 3.55em;
    height: 5.8em;
  }
  .staff-1 {
    right: 13em;
  }
  .staff-2 {
    right: 9.6em;
  }
  .track {
    left: 0;
    bottom: 0.95em;
    height: 0;
    animation-fill-mode: both;
    animation-timing-function: linear;
    will-change: transform;
  }
  .walk {
    width: calc(100% - 17.3em);
    animation-name: walk;
  }
  .buyer {
    position: absolute;
    right: 0;
    bottom: 0;
    width: 3.4em;
    height: 5.55em;
  }
  .arrived {
    animation: enter 0.7s var(--stay) ease-in forwards;
  }
  .ride {
    width: 100%;
    animation-name: ride;
    animation-timing-function: ease-in-out;
  }
  .scooter {
    position: absolute;
    right: 0;
    bottom: -0.55em;
    width: 5.6em;
    height: 5.6em;
  }
  .printer {
    right: 1.2em;
    bottom: 0;
    width: 8em;
  }
  .printer > svg {
    display: block;
    overflow: visible;
  }
  .hud {
    position: relative;
    z-index: 1;
    display: flex;
    align-items: flex-start;
    gap: 8px;
    min-height: 240px;
    padding: 12px;
    pointer-events: none;
  }
  .hud > * {
    pointer-events: auto;
  }
  .card {
    background: #fff;
    color: #1d1a26;
    border-radius: 12px;
    padding: 12px 16px;
    font-size: 12px;
  }
  .card h3 {
    font-size: 11.5px;
    font-weight: 600;
    color: #5d586b;
  }
  .amount {
    font-size: 34px;
    font-weight: 800;
    line-height: 1.15;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .meta {
    color: #5d586b;
  }
  .meta b {
    color: #1d1a26;
  }
  .small {
    padding: 8px 12px;
  }
  .actions {
    margin-inline-start: auto;
    display: flex;
    gap: 6px;
  }

  /* Sempit: kartu di atas, adegan di bawahnya dengan gambar lebih kecil. */
  @container (max-width: 760px) {
    .art {
      font-size: 11px;
    }
    .hud {
      flex-wrap: wrap;
      min-height: 0;
      padding-bottom: 122px;
    }
    .bare {
      padding-bottom: 150px;
    }
    .city {
      height: 80px;
    }
    .orb {
      bottom: 6.4em;
    }
    .cloud {
      display: none;
    }
    .amount {
      font-size: 26px;
    }
  }
  @container (min-width: 1400px) {
    .art {
      font-size: 18px;
    }
    .hud {
      min-height: 270px;
    }
  }

  @keyframes walk {
    from {
      transform: translateX(-100%);
    }
    to {
      transform: none;
    }
  }
  @keyframes ride {
    from {
      transform: translateX(-100%);
    }
    55%,
    66% {
      transform: translateX(-16.5em);
    }
    to {
      transform: translateX(7em);
    }
  }
  @keyframes enter {
    to {
      opacity: 0;
      transform: translate(0.5em, -0.3em) scale(0.9);
    }
  }
  @keyframes flip {
    from {
      transform: rotateX(90deg);
    }
  }
  @keyframes drift {
    to {
      transform: translateX(4em);
    }
  }
  @keyframes float {
    to {
      transform: translateY(-0.4em);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .cloud,
    .orb,
    .board {
      animation: none;
    }
  }
</style>
