// Penjualan langsung hari ini (lihat feed.svelte.ts).
import { api } from '#lib/api/client.ts';
import { LiveFeed } from './feed.svelte.ts';

export type LiveTotals = { count: number; total: string };
export type LiveSummary = {
  date: string;
  timezone: string;
  as_of: string;
  sales: LiveTotals;
  average: string;
  returns: LiveTotals;
  net: string;
  yesterday: LiveTotals;
  hours: { hour: number; count: number; total: string }[];
  // method/items: tidak ada bila API belum diperbarui
  recent: { id: string; doc_no: string; created_at: string; cashier: string; member?: string; line_count: number; total: string; method?: string; items?: { name: string; qty: string }[] }[];
  top_items?: { name: string; unit: string; qty: string }[];
  top_items_at?: string; // boleh lebih tua dari as_of: server memakai ulang hitungannya sebentar
  methods?: { name: string; total: string }[];
  receivable?: string;
};

const TOP_TTL_MS = 15_000; // samakan dengan topTTL di server

export class LiveSales extends LiveFeed<LiveSummary> {
  #topTimer: ReturnType<typeof setTimeout> | undefined;

  constructor() {
    super({ stream: '/live/sales/stream', event: 'sales', fallbackMs: 5 * 60_000, maxDelayMs: 30_000 });
  }

  protected fetch() {
    return api<LiveSummary>('/live/sales/today');
  }

  // Barang terlaris masih hitungan lama: ambil sekali lagi setelah masanya habis, supaya nota terakhir ikut terhitung.
  protected loaded(res: LiveSummary) {
    clearTimeout(this.#topTimer);
    const age = res.top_items_at ? Date.parse(res.as_of) - Date.parse(res.top_items_at) : 0;
    if (age > 0) this.#topTimer = setTimeout(() => void this.reload(), Math.max(1000, TOP_TTL_MS - age + 500));
  }

  protected paused() {
    clearTimeout(this.#topTimer);
  }
}
