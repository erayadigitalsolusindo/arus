// Klien API outlet. Pemilih outlet memakai /outlets/accessible (semua pengguna); halaman kelola memakai izin `outlets`.
import { api } from '#lib/api/client.ts';
import type { ReceiptStyle } from '#lib/pos/receiptStyle.ts';

/** Pola layanan Mode Restoran: makan dulu bayar nanti, atau bayar dulu. */
export type FnbService = 'pay_later' | 'pay_first';

export type Outlet = {
  id: string;
  code: string;
  name: string;
  /** Persen sebagai string desimal dari server (mis. "11"). */
  tax_store_pct: string;
  tax_gov_pct: string;
  timezone: string;
  active: boolean;
  created_at: string;
  /** Data struk: dicetak di kepala/kaki struk; kosong = tidak dicetak. */
  address: string;
  phone: string;
  receipt_header: string;
  receipt_footer: string;
  /** Lokasi GPS; null = belum diisi. */
  latitude: number | null;
  longitude: number | null;
  /** Mode Restoran (F&B); `fnb_service` hanya berlaku saat aktif. */
  fnb_enabled: boolean;
  fnb_service: FnbService;
  /** Biaya layanan makan di tempat, dan bawa pulang bila `service_takeaway`; hanya berlaku saat Mode Restoran aktif. */
  service_pct: string;
  service_taxable: boolean;
  service_takeaway: boolean;
  /** Nasib DP reservasi bila tamu batal atau tidak datang. */
  fnb_dp_policy: 'refund' | 'forfeit';
};

export type OutletInput = {
  code?: string; // hanya saat membuat
  name: string;
  timezone: string;
  tax_store_pct: number;
  tax_gov_pct: number;
  active?: boolean; // hanya saat mengubah
  address: string;
  phone: string;
  receipt_header: string;
  receipt_footer: string;
  latitude: number | null;
  longitude: number | null;
  /** Tidak dikirim = tidak diubah. */
  fnb_enabled?: boolean;
  fnb_service?: FnbService;
  service_pct?: number;
  service_taxable?: boolean;
  service_takeaway?: boolean;
  fnb_dp_policy?: Outlet['fnb_dp_policy'];
};

/** Desain struk outlet: gaya + logo 1-bit ("LEBARxTINGGI:base64", kosong = tanpa logo). */
export type ReceiptDesign = { style: ReceiptStyle; logo: string; /** Template bertag (lib/pos/receiptTemplate.ts); kosong = desain blok. */ template: string };

/** Meja outlet aktif (Mode Restoran). Kosong/terisi diturunkan dari pesanan terbuka, lihat orders/api.ts. */
export type FnbTable = { id: string; name: string; area: string; active: boolean };

const byAreaAndName = (a: FnbTable, b: FnbTable) => a.area.localeCompare(b.area, undefined, { numeric: true }) || a.name.localeCompare(b.name, undefined, { numeric: true });

export const outlets = {
  /** Semua meja termasuk arsip, urut area lalu nama (Meja 2 sebelum Meja 10). */
  tables: () => api<{ data: FnbTable[] }>('/outlets/current/tables').then((r) => r.data.sort(byAreaAndName)),
  saveTable: (id: string | null, input: { name: string; area: string; active: boolean }) =>
    api<FnbTable>(id ? `/outlets/current/tables/${id}` : '/outlets/current/tables', { method: id ? 'PUT' : 'POST', body: JSON.stringify(input) }),
  list: () => api<{ outlets: Outlet[] }>('/outlets/').then((r) => r.outlets),
  accessible: () => api<{ outlets: Outlet[]; current_id: string }>('/outlets/accessible'),
  create: (input: OutletInput) => api<Outlet>('/outlets/', { method: 'POST', body: JSON.stringify(input) }),
  update: (id: string, input: OutletInput) => api<Outlet>(`/outlets/${id}`, { method: 'PUT', body: JSON.stringify(input) }),
  receiptDesign: (id: string) => api<ReceiptDesign>(`/outlets/${id}/receipt-design`),
  saveReceiptDesign: (id: string, d: ReceiptDesign) => api<ReceiptDesign>(`/outlets/${id}/receipt-design`, { method: 'PUT', body: JSON.stringify(d) })
};
