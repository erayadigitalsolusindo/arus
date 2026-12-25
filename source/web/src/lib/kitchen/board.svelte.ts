import { LiveFeed } from '#lib/live/feed.svelte.ts';
import { kitchen, type Board } from './api.ts';

/** Tiket dapur outlet aktif. `onchange` dipanggil setiap isi baru datang, kecuali pemuatan pertama. */
export class KitchenBoard extends LiveFeed<Board> {
  /** Selisih jam server dan perangkat (ms), untuk lama menunggu. */
  skew = 0;
  #onchange: (next: Board, prev: Board) => void;

  constructor(onchange: (next: Board, prev: Board) => void) {
    super({ stream: '/kitchen/stream', event: 'kitchen', fallbackMs: 20_000, maxDelayMs: 5_000, background: true });
    this.#onchange = onchange;
  }

  protected fetch() {
    return kitchen.board();
  }

  protected loaded(next: Board, prev: Board | null) {
    this.skew = Date.parse(next.now) - Date.now();
    if (prev) this.#onchange(next, prev);
  }
}
