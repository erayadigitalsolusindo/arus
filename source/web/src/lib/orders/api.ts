// Klien API pesanan terbuka Mode Restoran (FR-RES-02/06). Isi dan total pesanan selalu dari server.
import { api } from '#lib/api/client.ts';
import type { Quote, Sale, SaleInput, SaleLineInput } from '#lib/sales/api.ts';

export type ServiceType = 'dine_in' | 'takeaway';
export type Order = {
  id: string;
  /** Nomor antrean, mulai lagi dari 1 tiap hari per outlet. */
  queue_no: number;
  day: string;
  service_type: ServiceType;
  label: string;
  status: 'open' | 'paid' | 'cancelled';
  created_at: string;
  line_count: number;
  /** Hanya pada satu pesanan yang masih terbuka. Baris yang belum dikirim di depan, disusul isi pesanan. */
  quote?: Quote;
};

const post = <T>(path: string, body: unknown, key?: string) => api<T>(path, { method: 'POST', ...(key ? { headers: { 'Idempotency-Key': key } } : {}), body: JSON.stringify(body) });

export const orders = {
  list: () => api<{ data: Order[] }>('/orders').then((r) => r.data),
  get: (id: string) => api<Order>(`/orders/${id}`),
  create: (input: { service_type: ServiceType; label: string; lines: SaleLineInput[] }, key: string) => post<Order>('/orders', input, key),
  add: (id: string, lines: SaleLineInput[], key: string) => post<Order>(`/orders/${id}/items`, { lines }, key),
  /** `lines` = item yang belum dikirim; tidak menyimpan apa pun. */
  quote: (id: string, input: Omit<SaleInput, 'payments'>) => post<Order>(`/orders/${id}/quote`, input),
  /** Item diambil server dari pesanan, jadi `lines` harus kosong. */
  pay: (id: string, input: SaleInput, key: string) => post<Sale>(`/orders/${id}/pay`, input, key),
  cancel: (id: string, reason: string) => post<Order>(`/orders/${id}/cancel`, { reason })
};
