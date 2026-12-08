// Klien API master pendukung katalog (satuan, kategori, brand, principal, supplier).
import { api } from '#lib/api/client.ts';

/** Id master sederhana = segmen URL = id modul izin. */
export type SimpleKind = 'units' | 'categories' | 'brands' | 'principals';

export type Entry = { id: string; name: string; active: boolean; created_at: string };

export type Supplier = {
  id: string;
  code: string;
  name: string;
  contact_name: string;
  phone: string;
  email: string;
  address: string;
  note: string;
  active: boolean;
  created_at: string;
};

export type SupplierInput = Omit<Supplier, 'id' | 'active' | 'created_at'>;

export type ListQuery = {
  q?: string;
  /** undefined = semua. */
  active?: boolean;
  limit?: number;
  offset?: number;
};

export type Page<T> = { data: T[]; total: number };

function qs(p: ListQuery): string {
  const s = new URLSearchParams();
  if (p.q) s.set('q', p.q);
  if (p.active !== undefined) s.set('active', String(p.active));
  if (p.limit) s.set('limit', String(p.limit));
  if (p.offset) s.set('offset', String(p.offset));
  const out = s.toString();
  return out ? `?${out}` : '';
}

const json = (body: unknown) => JSON.stringify(body);

/** Master sederhana: hanya nama + status. */
export const simple = (kind: SimpleKind) => ({
  list: (p: ListQuery = {}, signal?: AbortSignal) => api<Page<Entry>>(`/catalog/${kind}/${qs(p)}`, { signal }),
  create: (name: string) => api<Entry>(`/catalog/${kind}/`, { method: 'POST', body: json({ name }) }),
  rename: (id: string, name: string) => api<Entry>(`/catalog/${kind}/${id}`, { method: 'PUT', body: json({ name }) }),
  setActive: (id: string, active: boolean) => api<Entry>(`/catalog/${kind}/${id}/active`, { method: 'PUT', body: json({ active }) })
});

/** Pilihan master untuk combobox di form lain (mis. item): hanya id + nama, aktif saja. */
export type LookupKind = SimpleKind | 'suppliers' | 'item-owners';

export const lookup = (kind: LookupKind) => ({
  search: (q: string, limit = 20) =>
    api<Page<Pick<Entry, 'id' | 'name'>>>(`/catalog/lookup/${kind}/${qs({ q, active: true, limit })}`).then((r) => r.data)
});

export const suppliers = {
  list: (p: ListQuery = {}, signal?: AbortSignal) => api<Page<Supplier>>(`/catalog/suppliers/${qs(p)}`, { signal }),
  create: (input: SupplierInput) => api<Supplier>('/catalog/suppliers/', { method: 'POST', body: json(input) }),
  update: (id: string, input: SupplierInput) => api<Supplier>(`/catalog/suppliers/${id}`, { method: 'PUT', body: json(input) }),
  setActive: (id: string, active: boolean) => api<Supplier>(`/catalog/suppliers/${id}/active`, { method: 'PUT', body: json({ active }) })
};

/** Pemilik barang titipan (konsinyasi): master, bukan akun login. commission_pct = bagian toko dari harga jual. */
export type ItemOwner = { id: string; name: string; phone: string; note: string; commission_pct: string; active: boolean; created_at: string };
export type ItemOwnerInput = { name: string; phone: string; note: string; commission_pct?: string };

export const itemOwners = {
  list: (p: ListQuery = {}, signal?: AbortSignal) => api<Page<ItemOwner>>(`/catalog/item-owners/${qs(p)}`, { signal }),
  create: (input: ItemOwnerInput) => api<ItemOwner>('/catalog/item-owners/', { method: 'POST', body: json(input) }),
  update: (id: string, input: ItemOwnerInput) => api<ItemOwner>(`/catalog/item-owners/${id}`, { method: 'PUT', body: json(input) }),
  setActive: (id: string, active: boolean) => api<ItemOwner>(`/catalog/item-owners/${id}/active`, { method: 'PUT', body: json({ active }) })
};

/** Salesman: label nota (bukan akun login). commission_pct hanya disimpan; belum dihitung. */
export type Salesperson = {
  id: string;
  code: string;
  name: string;
  phone: string;
  note: string;
  commission_pct: string;
  active: boolean;
  created_at: string;
};

export type SalespersonInput = { code: string; name: string; phone: string; note: string; commission_pct?: string };

export const salespeople = {
  list: (p: ListQuery = {}, signal?: AbortSignal) => api<Page<Salesperson>>(`/catalog/salespeople/${qs(p)}`, { signal }),
  create: (input: SalespersonInput) => api<Salesperson>('/catalog/salespeople/', { method: 'POST', body: json(input) }),
  update: (id: string, input: SalespersonInput) => api<Salesperson>(`/catalog/salespeople/${id}`, { method: 'PUT', body: json(input) }),
  setActive: (id: string, active: boolean) => api<Salesperson>(`/catalog/salespeople/${id}/active`, { method: 'PUT', body: json({ active }) })
};

/** Pilihan salesman di kasir (id + nama, aktif saja); cukup izin kasir, tanpa izin halaman master. */
export const salespeopleLookup = {
  search: (q: string, limit = 20) => api<Page<Pick<Entry, 'id' | 'name'>>>(`/catalog/lookup/salespeople/${qs({ q, active: true, limit })}`).then((r) => r.data)
};

/** Penanggung biaya: toko (dipotong dari uang masuk) atau pelanggan (ditagihkan di atas total nota). */
export type FeeBearer = 'store' | 'customer';
export type PaymentKind = 'cash' | 'transfer' | 'debit' | 'credit_card' | 'ewallet' | 'deposit' | 'supplier_credit';
/** Jenis saldo titipan: satu metode sistem per tenant, tanpa biaya, tak bisa dibuat/diganti jenisnya. */
export const isWalletKind = (k: PaymentKind) => k === 'deposit' || k === 'supplier_credit';
/** Konteks lookup: menentukan apakah Deposit Member / Kredit Pemasok ikut tampil (kosong = hanya metode biasa). */
export type LookupFor = 'sale' | 'receivable' | 'sale_return' | 'payable' | 'purchase_return' | 'wallet';
/** fee_pct (%) + fee_flat (Rp per transaksi) = biaya metode (MDR) yang ditanggung toko; "0.00" = tanpa biaya.
 *  Aturan transaksi kecil: bila small_tx_limit > 0 dan jumlah <= batas, biaya = small_tx_flat (menggantikan persen + nominal). */
export type PaymentMethod = { id: string; name: string; kind: PaymentKind; is_system: boolean; active: boolean; fee_pct: string; fee_flat: string; fee_bearer: FeeBearer; small_tx_limit: string; small_tx_flat: string; fee_locked?: boolean; created_at: string; account?: { id: string; code: string; name: string } };
export type PaymentMethodInput = { name: string; kind: PaymentKind; fee_pct?: string; fee_flat?: string; fee_bearer?: FeeBearer; small_tx_limit?: string; small_tx_flat?: string; account_id?: string };

export const paymentMethods = {
  list: (p: ListQuery = {}, signal?: AbortSignal) => api<Page<PaymentMethod>>(`/payment-methods/${qs(p)}`, { signal }),
  create: (input: PaymentMethodInput) => api<PaymentMethod>('/payment-methods/', { method: 'POST', body: json(input) }),
  update: (id: string, input: PaymentMethodInput) => api<PaymentMethod>(`/payment-methods/${id}`, { method: 'PUT', body: json(input) }),
  setActive: (id: string, active: boolean) => api<PaymentMethod>(`/payment-methods/${id}/active`, { method: 'PUT', body: json({ active }) })
};

/** Metode aktif untuk layar bayar kasir (Tunai lebih dulu); cukup izin kasir, tanpa izin halaman master. */
export const paymentMethodsLookup = {
  all: (forCtx?: LookupFor) => api<{ data: PaymentMethod[] }>(`/payment-methods/lookup${forCtx ? `?for=${forCtx}` : ''}`).then((r) => r.data)
};
