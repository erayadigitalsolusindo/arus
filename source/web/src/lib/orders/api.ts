// Klien API pesanan terbuka Mode Restoran (FR-RES-02/06). Isi dan total pesanan selalu dari server.
import { api } from '#lib/api/client.ts';
import { outlets, type FnbTable } from '#lib/outlets/api.ts';
import { reservations, type Reservation } from '#lib/orders/reservations.ts';
import type { Quote, Receipt, Sale, SaleInput, SaleLineInput, SalePaymentInput } from '#lib/sales/api.ts';

export type ServiceType = 'dine_in' | 'takeaway';
type Approval = { user_id: string; pin: string };
/** Item yang dibatalkan dari pesanan; tidak ikut quote. */
export type ItemCancel = { name: string; qty: string; reason: string; by: string; approved_by: string; at: string };
export type Order = {
  id: string;
  /** Nomor antrean, mulai lagi dari 1 tiap hari per outlet. */
  queue_no: number;
  day: string;
  service_type: ServiceType;
  label: string;
  status: 'open' | 'paid' | 'cancelled' | 'merged';
  created_at: string;
  line_count: number;
  table_id?: string;
  table_name?: string;
  /** Total berjalan sebelum isian kasir (pajak, member, dst.); hanya di daftar. */
  total?: string;
  /** Jumlah nota split bill yang sudah dibayar (termasuk di `total` daftar); quote hanya sisanya. Kosong = belum ada. */
  paid?: string;
  /** DP reservasi yang memotong tagihan berikutnya; tidak termasuk `paid`. Kosong = tidak ada. */
  deposit?: string;
  /** Hanya pada satu pesanan yang masih terbuka. Baris yang belum dikirim di depan, disusul isi pesanan. */
  quote?: Quote;
  cancels?: ItemCancel[];
};

/** Pembagian yang bisa diubah kasir. Angka = indeks `names`; di `payers` boleh berulang (porsi lebih banyak). */
export type Division = { names: string[]; bills: number[][]; payers: Record<string, number[]> };
export type SplitShare = { name: string; subtotal: string; discount: string; service: string; tax_store: string; tax_gov: string; total: string };
/** `rev` = penanda isi tagihan yang dilihat kasir; kosong = belum ada item. `members` kosong = item yang belum dibagi. */
export type SplitBill = { rev: string; members: number[]; total: SplitShare; shares: SplitShare[] };
/** Split bill satu pesanan terbuka (FR-RES-10). `lines` hanya sisa yang belum dibayar; semua nominal dari server. */
export type Split = {
  version: number;
  names: string[];
  discount: string;
  apply_tax: boolean;
  /** Sudah ada tagihan yang dibayar: diskon dan pajak tidak bisa diubah. */
  locked: boolean;
  lines: (Quote['lines'][number] & { line_id: string; payers: number[] })[];
  bills: SplitBill[];
  paid_sales: { sale_id: string; doc_no: string; names: string[]; total: string }[];
  total: string;
  paid: string;
  remaining: string;
  /** DP reservasi yang memotong tagihan yang dibayar berikutnya; tidak mengurangi `remaining`. */
  deposit?: string;
};

const post = <T>(path: string, body: unknown, key?: string) => api<T>(path, { method: 'POST', ...(key ? { headers: { 'Idempotency-Key': key } } : {}), body: JSON.stringify(body) });

export const orders = {
  list: () => api<{ data: Order[] }>('/orders').then((r) => r.data),
  get: (id: string) => api<Order>(`/orders/${id}`),
  create: (input: { service_type: ServiceType; label: string; table_id?: string; lines: SaleLineInput[] }, key: string) => post<Order>('/orders', input, key),
  add: (id: string, lines: SaleLineInput[], key: string) => post<Order>(`/orders/${id}/items`, { lines }, key),
  /** `lines` = item yang belum dikirim; tidak menyimpan apa pun. */
  quote: (id: string, input: Omit<SaleInput, 'payments'>) => post<Order>(`/orders/${id}/quote`, input),
  /** Isi tagihan sementara (belum dibayar); tidak menyimpan apa pun dan `lines` harus kosong. */
  bill: (id: string, input: Omit<SaleInput, 'payments'>) => post<Receipt>(`/orders/${id}/bill`, input),
  /** Item diambil server dari pesanan, jadi `lines` harus kosong. */
  pay: (id: string, input: SaleInput, key: string) => post<Sale>(`/orders/${id}/pay`, input, key),
  move: (id: string, tableId: string) => post<Order>(`/orders/${id}/move`, { table_id: tableId }),
  /** Item pesanan `id` masuk ke pesanan `into`; jawabannya pesanan `into`. */
  merge: (id: string, into: string) => post<Order>(`/orders/${id}/merge`, { into }),
  cancel: (id: string, input: { reason: string; approval: Approval }) => post<Order>(`/orders/${id}/cancel`, input),
  /** `from_qty` = jumlah yang dilihat kasir; beda dengan server = ORDER_CHANGED. Item terakhir yang batal ikut membatalkan pesanannya. */
  cancelItem: (id: string, input: { line_id: string; qty: string; from_qty: string; reason: string; approval: Approval }, key: string) => post<Order>(`/orders/${id}/items/cancel`, input, key),
  split: (id: string) => api<Split>(`/orders/${id}/split`),
  /** Item yang tidak disebut di `lines` menjadi belum dibagi; nama yang tidak disebut di `bills` ditagih sendiri. */
  saveSplit: (id: string, input: { version: number; names: string[]; bills: number[][]; lines: { line_id: string; qty: string; payers: number[] }[]; discount: string; apply_tax: boolean }) =>
    api<Split>(`/orders/${id}/split`, { method: 'PUT', body: JSON.stringify(input) }),
  /** Tagihan sementara satu tagihan; `each` = satu lembar per nama. */
  splitBill: (id: string, rev: string, each: boolean) => post<{ data: Receipt[] }>(`/orders/${id}/split/bill`, { rev, each }).then((r) => r.data),
  splitPay: (id: string, input: { rev: string; payments: SalePaymentInput[]; note?: string; salesperson_id?: string }, key: string) => post<Sale>(`/orders/${id}/split/pay`, input, key)
};

/**
 * Meja aktif per area, semua pesanan terbuka, dan reservasi terdekat tiap meja. Meja terisi = ada pesanan terbuka yang menunjuknya.
 * shortcut: hanya reservasi hari ini; yang tepat setelah tengah malam belum tampil malam sebelumnya (server tetap menolak mejanya).
 */
export async function loadFloor(): Promise<{ areas: [area: string, tables: FnbTable[]][]; orders: Order[]; booked: Map<string, Reservation> }> {
  const [tables, list, today] = await Promise.all([outlets.tables(), orders.list(), reservations.day()]);
  const areas = new Map<string, FnbTable[]>();
  for (const x of tables) if (x.active) areas.set(x.area, [...(areas.get(x.area) ?? []), x]);
  const booked = new Map<string, Reservation>();
  for (const r of today.data) {
    if (r.status !== 'booked' || !r.table_id || (!r.held && new Date(r.at) < new Date())) continue; // yang lewat tidak lagi menahan meja
    const old = booked.get(r.table_id);
    if (!old || (r.held && !old.held)) booked.set(r.table_id, r);
  }
  return { areas: [...areas], orders: list, booked };
}
