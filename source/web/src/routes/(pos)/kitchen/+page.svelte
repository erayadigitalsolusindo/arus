<script lang="ts">
  // Layar dapur/bar (FR-RES-03/04): dibaca dari jauh dan ditekan dengan jari. Terlama di depan.
  // Ketuk satu item = maju satu langkah; tombol besar = semua item yang paling tertinggal di tiket itu.
  import { SvelteSet } from 'svelte/reactivity';
  import SoldOutModal from '#lib/components/SoldOutModal.svelte';
  import { can, homePath, session } from '#lib/auth/session.svelte.ts';
  import { t, formatNumber } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';
  import { kitchen, ticketKey, type Board, type LineStatus, type Station, type Ticket, type TicketLine } from '#lib/kitchen/api.ts';
  import { KitchenBoard } from '#lib/kitchen/board.svelte.ts';
  import { accessibleOutlets, activeFnbService, refreshOutlets } from '#lib/outlets/store.svelte.ts';
  import { payChime } from '#lib/pos/chime.ts';

  const STEPS: LineStatus[] = ['new', 'cooking', 'ready', 'served'];
  const STATION_KEY = 'arus.kitchen.station';
  const SOUND_KEY = 'arus.kitchen.sound';
  const read = (k: string) => {
    try {
      return localStorage.getItem(k) ?? '';
    } catch {
      return '';
    }
  };
  const write = (k: string, v: string) => {
    try {
      localStorage.setItem(k, v);
    } catch {
      /* penyimpanan diblokir: pilihan berlaku sampai halaman ditutup */
    }
  };

  let stations = $state.raw<Station[]>([]);
  let picked = $state(read(STATION_KEY));
  let sound = $state(read(SOUND_KEY) !== 'off');
  let touched = $state(navigator.userActivation?.hasBeenActive ?? true); // peramban menahan bunyi sampai layar disentuh
  let now = $state(Date.now());
  let error = $state('');
  let soldOutOpen = $state(false);
  let undo = $state.raw<{ ids: string[]; from: LineStatus; to: LineStatus } | null>(null);
  const busy = new SvelteSet<string>();

  const canCook = $derived(can('kitchen', 'update'));
  // Stasiun yang diarsipkan (atau milik outlet lain) = tampilkan semua, bukan layar kosong.
  const station = $derived(stations.some((s) => s.id === picked) ? picked : '');

  /** Tiket dengan item untuk stasiun ini; item tanpa stasiun tampil di semua layar. Semua itemnya batal = tiketnya batal. */
  const mine = (b: Board): Ticket[] => b.tickets.map((x) => ({ ...x, lines: x.lines.filter((l) => !station || !l.station_id || l.station_id === station) })).filter((x) => x.lines.length).map((x) => ({ ...x, cancelled: x.cancelled || x.lines.every((l) => l.cancelled) }));
  /** Yang harus terdengar bila muncul: kiriman baru, pembatalan tiket, dan pembatalan item (juga yang hanya sebagian). */
  const marks = (b: Board) => mine(b).flatMap((x) => [ticketKey(x) + x.cancelled, ...x.lines.filter((l) => l.cancelled || l.cancelled_qty).map((l) => `${l.id}:${l.cancelled_qty ?? 'all'}`)]);

  const board = new KitchenBoard((next, prev) => {
    now = Date.now();
    const known = new Set(marks(prev));
    if (sound && marks(next).some((m) => !known.has(m))) payChime([659, 880, 1175]);
  });

  const tickets = $derived(board.data ? mine(board.data) : []);
  const done = (x: Ticket) => !x.cancelled && x.lines.every((l) => l.status === 'ready' && !l.cancelled);
  const cooking = $derived(tickets.filter((x) => !done(x)));
  const pickup = $derived(tickets.filter(done));

  $effect(() => {
    void session.outlet?.id;
    undo = null;
    board.restart();
    void loadStations();
    void refreshOutlets();
    return () => board.stop();
  });
  $effect(() => {
    const timer = setInterval(() => (now = Date.now()), 10_000);
    return () => clearInterval(timer);
  });

  async function loadStations() {
    try {
      stations = (await kitchen.stations()).stations.filter((s) => s.active);
    } catch (e) {
      stations = []; // semua pesanan tetap tampil
      error = errorMessage(e);
    }
  }

  async function send(ids: string[], from: LineStatus | '', to: LineStatus | 'cancelled') {
    ids = ids.filter((id) => !busy.has(id));
    if (!ids.length) return;
    error = '';
    ids.forEach((id) => busy.add(id));
    try {
      await kitchen.setStatus(ids, from, to);
      undo = from && to !== 'cancelled' ? { ids, from, to } : null;
    } catch (e) {
      error = errorMessage(e);
    }
    await board.reload();
    ids.forEach((id) => busy.delete(id));
  }
  const next = (s: LineStatus) => STEPS[STEPS.indexOf(s) + 1] ?? s;
  /** Item yang paling tertinggal di tiket ini; yang dibatalkan tidak dihitung. */
  const lowest = (x: Ticket) => STEPS.find((s) => x.lines.some((l) => l.status === s && !l.cancelled)) ?? 'new';
  function advance(x: Ticket) {
    const from = lowest(x);
    void send(x.lines.filter((l) => l.status === from && !l.cancelled).map((l) => l.id), from, next(from));
  }
  function takeBack() {
    if (!undo) return;
    const { ids, from, to } = undo;
    undo = null;
    void send(ids, to, from).then(() => (undo = null));
  }

  const minutes = (x: Ticket) => Math.max(0, Math.floor((now + board.skew - Date.parse(x.sent_at)) / 60_000));
  const waited = (n: number) => (n < 60 ? t('kitchen.minutes', { n }) : t('kitchen.hours', { h: Math.floor(n / 60), n: n % 60 }));
  const waitTone = (n: number) => (n >= 20 ? 'bg-[var(--color-danger-600)] text-white' : n >= 10 ? 'bg-[var(--color-warning-500)]' : 'bg-[var(--surface-sunken)]');
  const lineTone: Record<LineStatus, string> = {
    new: 'border-[var(--border-default)]',
    cooking: 'border-[var(--color-warning-500)] bg-[color-mix(in_oklab,var(--color-warning-500)_16%,transparent)]',
    ready: 'border-[var(--color-success-600)] bg-[color-mix(in_oklab,var(--color-success-500)_16%,transparent)]',
    served: ''
  };

  function pick(id: string) {
    picked = id;
    write(STATION_KEY, id);
  }
  function toggleSound() {
    sound = !(sound && touched); // ketukan pertama hanya membuka izin bunyi peramban
    write(SOUND_KEY, sound ? 'on' : 'off');
    if (sound) payChime([659, 880, 1175]);
  }
  function toggleFullscreen() {
    if (document.fullscreenElement) void document.exitFullscreen();
    else void document.documentElement.requestFullscreen?.();
  }
</script>

<svelte:head><title>{t('kitchen.docTitle')}</title></svelte:head>
<svelte:window onclick={() => (touched = true)} />

{#snippet heading(x: Ticket)}
  {@const n = minutes(x)}
  <div class="flex items-start gap-3">
    <span class="grid h-16 min-w-[4rem] shrink-0 place-items-center rounded-lg bg-[var(--color-primary-600)] px-2 text-[38px] font-extrabold leading-none tabular-nums text-white">{x.queue_no}</span>
    <div class="min-w-0 grow leading-tight">
      <div class="break-words text-[24px] font-extrabold">{x.table_name || t(`pos.orders.${x.service_type}`)}</div>
      <div class="break-words text-[16px] text-[var(--text-secondary)]">{[x.table_name && t(`pos.orders.${x.service_type}`), x.label, x.batch_no > 1 && t('kitchen.extra')].filter(Boolean).join(' · ')}</div>
    </div>
    <span class="shrink-0 rounded-md px-2 py-1 text-[18px] font-bold tabular-nums {waitTone(n)}">{waited(n)}</span>
  </div>
{/snippet}

{#snippet lineBody(l: TicketLine)}
  <span class="shrink-0 text-[26px] font-extrabold leading-tight tabular-nums">{formatNumber(Number(l.qty))}×</span>
  <span class="min-w-0 grow text-start leading-tight">
    <span class="block break-words text-[22px] font-bold">{l.name}</span>
    {#each l.options as o, i (i)}<span class="block break-words text-[17px]">+ {o}</span>{/each}
    {#if l.cancelled_qty && !l.cancelled}<span class="mt-1 block w-fit rounded bg-[var(--color-danger-600)] px-2 text-[18px] font-bold text-white">{t('kitchen.cancelledQty', { n: formatNumber(Number(l.cancelled_qty)) })}</span>{/if}
    {#if l.note}<span class="mt-1 block w-fit break-words rounded bg-[var(--color-warning-500)] px-2 text-[18px] font-bold">{l.note}</span>{/if}
    {#if station && !l.station_id}<span class="mt-0.5 block text-[13px] text-[var(--text-tertiary)]">{t('kitchen.unrouted')}</span>{/if}
  </span>
{/snippet}

<div class="flex h-dvh flex-col overflow-hidden bg-[var(--surface-sunken)] text-[var(--text-primary)]">
  <header class="flex shrink-0 flex-wrap items-center gap-2 border-b border-[var(--border-subtle)] bg-[var(--surface-card)] px-3 py-2">
    <a href={homePath()} class="header-icon-btn !size-[2.75rem]" aria-label={t('kitchen.back')} title={t('kitchen.back')}><i class="icon-arrow-left text-[20px]"></i></a>
    <h1 class="me-2 font-display text-[18px] font-extrabold">{t('kitchen.title')}<span class="ms-2 text-[14px] font-semibold text-[var(--text-secondary)]">{session.outlet?.name}</span></h1>
    {#if stations.length}
      <div class="flex flex-wrap gap-1.5" role="group" aria-label={t('kitchen.station.title')}>
        {#each [{ id: '', name: t('kitchen.all') }, ...stations] as s (s.id)}
          <button type="button" class="h-11 rounded-md border-2 px-4 text-[15px] font-bold {station === s.id ? 'border-[var(--color-primary-600)] bg-[var(--color-primary-600)] text-white' : 'border-[var(--border-default)]'}" aria-pressed={station === s.id} onclick={() => pick(s.id)}>{s.name}</button>
        {/each}
      </div>
    {/if}
    <span class="grow"></span>
    {#if undo}<button type="button" class="btn !h-[2.75rem] !text-[15px]" onclick={takeBack}><i class="icon-undo-2 me-1"></i>{t('kitchen.undo')}</button>{/if}
    {#if canCook && activeFnbService()}<button type="button" class="btn !h-[2.75rem] !text-[14px]" onclick={() => (soldOutOpen = true)}><i class="icon-ban me-1 text-[18px]"></i>{t('kitchen.soldOut.title')}{board.data?.sold_out.length ? ` (${board.data.sold_out.length})` : ''}</button>{/if}
    <button type="button" class="btn !h-[2.75rem] !text-[14px]" aria-pressed={sound} onclick={toggleSound}><i class="{sound && touched ? 'icon-volume-2' : 'icon-volume-x'} me-1 text-[18px]"></i>{t(!sound ? 'kitchen.soundOff' : touched ? 'kitchen.soundOn' : 'kitchen.soundTap')}</button>
    <button type="button" class="header-icon-btn !size-[2.75rem]" aria-label={t('pos.fullscreen')} title={t('pos.fullscreen')} onclick={toggleFullscreen}><i class="icon-maximize text-[18px]"></i></button>
  </header>

  {#if board.status === 'offline' || board.failed}
    <p role="alert" class="shrink-0 bg-[var(--color-danger-600)] px-4 py-2 text-[17px] font-bold text-white"><i class="icon-wifi-off me-2"></i>{t('kitchen.offline')}</p>
  {/if}
  {#if error}<p role="alert" class="shrink-0 bg-[var(--color-warning-500)] px-4 py-2 text-[16px] font-bold">{error}</p>{/if}

  <main class="min-h-0 grow overflow-y-auto p-3">
    {#if accessibleOutlets.items.length && !activeFnbService()}
      <p class="py-16 text-center text-[18px]">{t('kitchen.modeOff')}</p>
    {:else if !board.data}
      <p class="py-16 text-center text-[20px] text-[var(--text-secondary)]">{t('kitchen.loading')}</p>
    {:else}
      {#if pickup.length}
        <section class="mb-4">
          <h2 class="mb-2 text-[18px] font-extrabold text-[var(--color-success-600)]"><i class="icon-concierge-bell me-1"></i>{t('kitchen.pickup')} ({pickup.length})</h2>
          <div class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,300px),1fr))] items-start gap-2">
            {#each pickup as x (ticketKey(x))}
              <article class="flex items-center gap-3 rounded-lg border-2 border-[var(--color-success-600)] bg-[var(--surface-card)] p-2">
                <span class="text-[28px] font-extrabold tabular-nums">{x.queue_no}</span>
                <div class="min-w-0 grow leading-tight">
                  <div class="break-words text-[17px] font-bold">{x.table_name || t(`pos.orders.${x.service_type}`)}{x.label ? ` · ${x.label}` : ''}</div>
                  <div class="break-words text-[14px] text-[var(--text-secondary)]">{x.lines.map((l) => `${formatNumber(Number(l.qty))}× ${l.name}`).join(', ')}</div>
                </div>
                {#if canCook}<button type="button" class="btn !bg-[var(--color-success-600)] !text-white !h-[3.5rem] shrink-0 !px-4 !text-[16px] font-bold" disabled={x.lines.some((l) => busy.has(l.id))} onclick={() => advance(x)}>{t('kitchen.act.ready')}</button>{/if}
              </article>
            {/each}
          </div>
        </section>
      {/if}
      <div class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,340px),1fr))] items-start gap-3">
        {#each cooking as x (ticketKey(x))}
          {@const from = lowest(x)}
          <article class="flex flex-col gap-3 rounded-xl border-2 bg-[var(--surface-card)] p-3 {x.cancelled ? 'border-[var(--color-danger-600)]' : from === 'new' ? 'border-[var(--color-primary-500)]' : 'border-[var(--border-default)]'}">
            {@render heading(x)}
            {#if x.cancelled}<p class="rounded-md bg-[var(--color-danger-600)] py-1.5 text-center text-[24px] font-extrabold tracking-wide text-white">{t('kitchen.cancelled')}</p>{/if}
            <ul class="space-y-2 {x.cancelled ? 'line-through opacity-70' : ''}">
              {#each x.lines as l (l.id)}
                <li>
                  {#if l.cancelled && !x.cancelled}
                    <div class="rounded-lg border-2 border-[var(--color-danger-600)] px-3 py-2">
                      <p class="mb-1 rounded bg-[var(--color-danger-600)] text-center text-[18px] font-extrabold tracking-wide text-white">{t('kitchen.cancelled')}</p>
                      <div class="flex items-start gap-3 line-through opacity-70">{@render lineBody(l)}</div>
                      {#if canCook}<button type="button" class="btn btn-danger mt-2 !h-[3rem] w-full !text-[17px] font-bold" disabled={busy.has(l.id)} onclick={() => send([l.id], '', 'cancelled')}>{t('kitchen.seen')}</button>{/if}
                    </div>
                  {:else if canCook && !x.cancelled}
                    <button type="button" class="flex min-h-[3.5rem] w-full items-start gap-3 rounded-lg border-2 px-3 py-2 disabled:opacity-50 {lineTone[l.status]}" disabled={busy.has(l.id)} onclick={() => send([l.id], l.status, next(l.status))}>
                      {@render lineBody(l)}
                      <span class="shrink-0 pt-1.5 text-[14px] font-bold">{t(`kitchen.status.${l.status}`)}</span>
                    </button>
                  {:else}
                    <div class="flex min-h-[3.5rem] items-start gap-3 rounded-lg border-2 px-3 py-2 {lineTone[l.status]}">{@render lineBody(l)}</div>
                  {/if}
                </li>
              {/each}
            </ul>
            {#if canCook}
              {@const waiting = x.lines.some((l) => busy.has(l.id))}
              {#if x.cancelled}
                <button type="button" class="btn btn-danger !h-[4rem] w-full !text-[20px] font-bold" disabled={waiting} onclick={() => send(x.lines.map((l) => l.id), '', 'cancelled')}>{t('kitchen.seen')}</button>
              {:else}
                <button type="button" class="btn {from === 'new' ? 'btn-primary' : '!bg-[var(--color-success-600)] !text-white'} !h-[4rem] w-full !text-[20px] font-bold" disabled={waiting} onclick={() => advance(x)}>{t(`kitchen.act.${from === 'served' ? 'ready' : from}`)}</button>
              {/if}
            {/if}
          </article>
        {:else}
          {#if !pickup.length}<p class="col-span-full py-16 text-center text-[22px] text-[var(--text-secondary)]">{t('kitchen.empty')}</p>{/if}
        {/each}
      </div>
    {/if}
  </main>
</div>

{#if soldOutOpen}<SoldOutModal {board} onclose={() => (soldOutOpen = false)} />{/if}
