// Dasar layar langsung: SSE hanya membawa SINYAL "ada perubahan"; isinya selalu diambil lewat GET biasa. Setiap kali aliran
// tersambung (lagi) isi diambil ulang, jadi sinyal yang terlewat selama putus tidak berarti data yang terlewat.
import { apiStream } from '#lib/api/client.ts';

export type LiveStatus = 'connecting' | 'live' | 'offline';

const WATCHDOG_MS = 45_000; // server mengirim ping tiap 20 dtk
const REFRESH_GAP_MS = 800;
const RETRY_MS = 5_000;

type Options = {
  stream: string;
  event: string;
  /** Jaring pengaman: ambil ulang walau tidak ada sinyal. */
  fallbackMs: number;
  maxDelayMs: number;
  /** Tetap tersambung saat tab disembunyikan (layar yang memberi tahu dengan bunyi). */
  background?: boolean;
};

export abstract class LiveFeed<T> {
  data = $state.raw<T | null>(null);
  status = $state<LiveStatus>('connecting');
  failed = $state(false); // isi gagal dimuat (data lama tetap ditampilkan)

  #o: Options;
  #running = false;
  #gen = 0;
  #seq = 0;
  #applied = 0;
  #ctl: AbortController | null = null;
  #refreshTimer: ReturnType<typeof setTimeout> | undefined;
  #fallback: ReturnType<typeof setInterval> | undefined;
  #lastRefresh = 0;
  #onVisible = () => (document.hidden ? this.#pause() : this.#resume());

  constructor(o: Options) {
    this.#o = o;
  }

  protected abstract fetch(): Promise<T>;
  /** Dipanggil setelah `data` diganti. */
  protected loaded(_next: T, _prev: T | null): void {}
  protected paused(): void {}

  start() {
    if (this.#running) return;
    this.#running = true;
    if (!this.#o.background) document.addEventListener('visibilitychange', this.#onVisible);
    if (this.#o.background || !document.hidden) this.#resume();
  }

  stop() {
    this.#running = false;
    document.removeEventListener('visibilitychange', this.#onVisible);
    this.#pause();
  }

  /** Outlet berganti: isi outlet lama tidak boleh tampil sebagai outlet baru. */
  restart() {
    this.stop();
    this.data = null;
    this.start();
  }

  /** Muat ulang isinya sekarang. */
  async reload() {
    const gen = this.#gen;
    const seq = ++this.#seq;
    this.#lastRefresh = Date.now();
    try {
      const res = await this.fetch();
      // Outlet berganti selama menunggu, atau jawaban yang lebih baru sudah dipakai.
      if (gen !== this.#gen || seq < this.#applied) return;
      this.#applied = seq;
      const prev = this.data;
      this.data = res;
      this.failed = false;
      this.loaded(res, prev);
    } catch {
      if (gen !== this.#gen || seq < this.#applied) return;
      this.failed = true;
      this.#schedule(RETRY_MS);
    }
  }

  #resume() {
    this.#pause();
    const gen = ++this.#gen;
    this.#ctl = new AbortController();
    this.status = 'connecting';
    void this.reload();
    void this.#loop(gen, this.#ctl);
    this.#fallback = setInterval(() => void this.reload(), this.#o.fallbackMs);
  }

  #pause() {
    this.#gen++;
    this.#ctl?.abort();
    this.#ctl = null;
    clearTimeout(this.#refreshTimer);
    this.#refreshTimer = undefined;
    clearInterval(this.#fallback);
    this.paused();
  }

  #schedule(wait = Math.max(0, REFRESH_GAP_MS - (Date.now() - this.#lastRefresh))) {
    if (this.#refreshTimer) return; // sudah ada yang menunggu: sinyal beruntun menyatu
    this.#refreshTimer = setTimeout(() => {
      this.#refreshTimer = undefined;
      void this.reload();
    }, wait);
  }

  async #loop(gen: number, ctl: AbortController) {
    let delay = 1000;
    while (gen === this.#gen) {
      let dog: ReturnType<typeof setTimeout> | undefined;
      const feed = () => {
        clearTimeout(dog);
        dog = setTimeout(() => ctl.abort(), WATCHDOG_MS);
      };
      try {
        feed();
        const res = await apiStream(this.#o.stream, ctl.signal);
        const reader = res.body!.pipeThrough(new TextDecoderStream()).getReader();
        let buf = '';
        for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          feed();
          buf += value;
          let i: number;
          while ((i = buf.indexOf('\n\n')) >= 0) {
            const block = buf.slice(0, i);
            buf = buf.slice(i + 2);
            if (block.includes('event: ready')) {
              if (gen === this.#gen) this.status = 'live';
              delay = 1000;
              this.#schedule(); // sinyal yang terlewat sebelum tersambung
            } else if (block.includes(`event: ${this.#o.event}`)) {
              this.#schedule();
            }
          }
        }
        delay = 1000; // ditutup server (batas umur aliran): sambung lagi segera
      } catch {
        if (gen !== this.#gen) return;
        this.status = 'offline';
        await new Promise((r) => setTimeout(r, delay));
        delay = Math.min(delay * 2, this.#o.maxDelayMs);
      } finally {
        clearTimeout(dog);
      }
      // Watchdog memutus aliran → ctl lama sudah aborted; buat baru agar fetch berikutnya tidak langsung batal.
      if (gen === this.#gen && ctl.signal.aborted) {
        ctl = new AbortController();
        this.#ctl = ctl;
      }
    }
  }
}
