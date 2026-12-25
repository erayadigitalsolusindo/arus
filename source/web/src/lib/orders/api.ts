// Klien API pesanan terbuka Mode Restoran (FR-RES-02/06). Isi dan total pesanan selalu dari server.
import { api } from '#lib/api/client.ts';
import { outlets, type FnbTable } from '#lib/outlets/api.ts';
import type { Quote, Receipt, Sale, SaleInput, SaleLineInput } from '#lib/sales/api.ts';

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
  /** Hanya pada satu pesanan yang masih terbuka. Baris yang belum dikirim di depan, disusul isi pesanan. */
  quote?: Quote;
  cancels?: ItemCancel[];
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
  cancelItem: (id: string, input: { line_id: string; qty: string; from_qty: string; reason: string; approval: Approval }, key: string) => post<Order>(`/orders/${id}/items/cancel`, input, key)
};

/** Meja aktif per area dan semua pesanan terbuka. Meja terisi = ada pesanan terbuka yang menunjuknya. */
export async function loadFloor(): Promise<{ areas: [area: string, tables: FnbTable[]][]; orders: Order[] }> {
  const [tables, list] = await Promise.all([outlets.tables(), orders.list()]);
  const areas = new Map<string, FnbTable[]>();
  for (const x of tables) if (x.active) areas.set(x.area, [...(areas.get(x.area) ?? []), x]);
  return { areas: [...areas], orders: list };
}
