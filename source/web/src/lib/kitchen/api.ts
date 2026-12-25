// Klien API dapur Mode Restoran (FR-RES-03/04). Tiket = satu kiriman pesanan; harga tidak pernah ikut.
import { api } from '#lib/api/client.ts';
import type { ServiceType } from '#lib/orders/api.ts';

export type LineStatus = 'new' | 'cooking' | 'ready' | 'served';
/** station_id null = belum diarahkan ke stasiun mana pun: tampil di semua layar. */
export type TicketLine = { id: string; name: string; unit: string; qty: string; options: string[]; note: string; status: LineStatus; station_id: string | null; ready_at?: string; /** Seluruh baris dibatalkan. */ cancelled: boolean; /** Batal sebagian; qty = yang tetap dimasak. */ cancelled_qty?: string };
export type Ticket = { order_id: string; batch_no: number; queue_no: number; service_type: ServiceType; table_name: string; label: string; sent_at: string; /** Pesanan atau notanya dibatalkan: berhenti memasak. */ cancelled: boolean; lines: TicketLine[] };
export type Board = { now: string; tickets: Ticket[]; /** id barang yang ditandai habis di outlet ini */ sold_out: string[] };
export type MenuItem = { id: string; name: string; sold_out: boolean };
export type Station = { id: string; name: string; active: boolean };
export type StationRoute = { category_id: string; name: string; station_id: string | null };

export const ticketKey = (x: Ticket) => `${x.order_id}:${x.batch_no}`;

export const kitchen = {
  board: () => api<Board>('/kitchen/tickets'),
  /** Baris yang statusnya sudah bukan `from` dilewati server, jadi aman ditekan berulang atau dari dua layar. `cancelled` = pembatalan sudah dilihat. */
  setStatus: (line_ids: string[], from: LineStatus | '', to: LineStatus | 'cancelled') => api<{ changed: number }>('/kitchen/lines/status', { method: 'POST', body: JSON.stringify({ line_ids, from, to }) }),
  /** Yang habis di depan, maksimal 100. */
  menus: (q: string) => api<{ data: MenuItem[] }>(`/kitchen/menus?${new URLSearchParams({ q })}`).then((r) => r.data),
  setSoldOut: (itemId: string, sold_out: boolean) => api<void>(`/kitchen/sold-out/${itemId}`, { method: 'PUT', body: JSON.stringify({ sold_out }) }),
  stations: () => api<{ stations: Station[]; routes: StationRoute[] }>('/kitchen/stations'),
  saveStation: (id: string | null, input: { name: string; active: boolean }) => api<Station>(id ? `/kitchen/stations/${id}` : '/kitchen/stations', { method: id ? 'PUT' : 'POST', body: JSON.stringify(input) }),
  setRoute: (categoryId: string, stationId: string | null) => api<void>(`/kitchen/routes/${categoryId}`, { method: 'PUT', body: JSON.stringify({ station_id: stationId }) })
};
