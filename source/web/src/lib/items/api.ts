// Klien API Daftar Item. Uang/berat dikirim dan diterima sebagai string desimal (tidak lewat float).
import { api, apiBlob } from '#lib/api/client.ts';
import type { Page } from '#lib/catalog/api.ts';

export type Ref = { id: string; name: string };
export type ItemKind = 'goods' | 'service';

/** Satu anak tangga harga grosir: mulai min_qty (satuan DASAR), harga per satuan = price. */
export type Tier = { min_qty: string; price: string };
export type OutletTiers = { outlet_id: string; outlet_name: string; tiers: Tier[] };
export type Wholesale = { default: Tier[]; outlets: OutletTiers[] };

/** Satuan tambahan: 1 satuan ini = factor satuan dasar. sell_price null = factor × harga satuan dasar. */
export type AltUnit = { unit_id: string; unit_name: string; factor: string; barcode: string; sell_price: string | null };

export type ItemImage = {
  id: string;
  is_main: boolean;
  position: number;
  width: number;
  height: number;
  bytes: number;
  thumb_bytes: number;
  created_at: string;
};

export type OutletPrice = { outlet_id: string; outlet_name: string; sell_price: string | number | null };

export type Item = {
  id: string;
  sku: string;
  barcode: string;
  origin: string;
  name: string;
  weight_grams: string;
  /** Batas stok minimum (satuan dasar); 0 = tidak dipantau. */
  min_stock: string;
  last_cost: string;
  avg_cost: string;
  sell_price: string;
  kind: ItemKind;
  allow_negative_stock: boolean;
  sell_below_cost: boolean;
  description: string;
  active: boolean;
  unit: Ref;
  category: Ref | null;
  brand: Ref | null;
  principal: Ref | null;
  supplier: Ref | null;
  /** Pemilik barang titipan; null = milik toko sendiri. */
  owner: Ref | null;
  outlet_prices: OutletPrice[];
  images: ItemImage[];
  wholesale: Wholesale;
  units: AltUnit[];
  created_at: string;
  updated_at: string;
};

export type Row = {
  id: string;
  sku: string;
  barcode: string;
  origin: string;
  name: string;
  kind: ItemKind;
  active: boolean;
  unit: string;
  category: string;
  brand: string;
  /** Nama pemilik barang titipan; kosong = milik toko. */
  owner: string;
  price: string;
  /** Hanya mode semua cabang: price = termurah, price_max = termahal. */
  price_max?: string;
  price_override: boolean;
  /** Rincian per cabang (hanya mode semua cabang). */
  outlets?: { outlet_id: string; code: string; name: string; price: string; avg_cost: string; last_cost: string; stock: StockQty }[];
  /** Harga rata (HPP rata-rata) dan harga beli akhir. */
  avg_cost: string;
  last_cost: string;
  main_image_id: string | null;
  stock: StockQty;
};

export type StockQty = { display: string; warehouse: string; returns: string; total: string };

export type ItemInput = {
  sku: string;
  barcode: string;
  /** Pembeda opsional (mis. negara asal) untuk barcode kembar. */
  origin: string;
  name: string;
  weight_grams: string;
  min_stock: string;
  /** HPP awal; hanya dipakai saat membuat. */
  cost?: string;
  sell_price: string;
  unit_id: string;
  category_id: string;
  brand_id: string;
  principal_id: string;
  supplier_id: string;
  /** Hilang = pemilik tidak diubah; "" = milik toko sendiri. */
  owner_id?: string;
  kind: ItemKind;
  allow_negative_stock: boolean;
  sell_below_cost: boolean;
  description: string;
  /** Hilang = harga cabang tidak diubah; daftar = menggantikan harga khusus cabang yang boleh diakses. */
  outlet_prices?: { outlet_id: string; sell_price: string }[];
  /** Hilang = grosir tidak diubah; ada = menggantikan set default + set cabang yang boleh diakses. */
  wholesale?: { default: Tier[]; outlets: { outlet_id: string; tiers: Tier[] }[] };
  /** Hilang = satuan tambahan tidak diubah; ada = menggantikan seluruhnya. sell_price kosong = dihitung otomatis. */
  units?: { unit_id: string; factor: string; barcode: string; sell_price: string }[];
};

/** Satu barang yang memakai barcode yang dicari: matched "item" = barcode barang, "unit" = barcode satuan tambahan. */
export type BarcodeMatch = {
  id: string;
  sku: string;
  name: string;
  origin: string;
  active: boolean;
  matched: 'item' | 'unit';
  unit_id: string;
  unit: string;
  factor: string;
  price: string;
};

export type ListQuery = { q?: string; active?: boolean; category_id?: string; /** uuid pemilik, atau 'none' = milik toko. */ owner_id?: string; allOutlets?: boolean; limit?: number; offset?: number };

function qs(p: ListQuery): string {
  const s = new URLSearchParams();
  if (p.q) s.set('q', p.q);
  if (p.active !== undefined) s.set('active', String(p.active));
  if (p.category_id) s.set('category_id', p.category_id);
  if (p.owner_id) s.set('owner_id', p.owner_id);
  if (p.allOutlets) s.set('outlet', 'all');
  if (p.limit) s.set('limit', String(p.limit));
  if (p.offset) s.set('offset', String(p.offset));
  const out = s.toString();
  return out ? `?${out}` : '';
}

// Angka desimal dikirim sebagai string desimal (server membacanya sebagai json.Number, tanpa float); kosong = 0.
const num = (s: string | undefined) => (s === undefined || s.trim() === '' ? '0' : s.trim());

function body(input: ItemInput): string {
  const { weight_grams, min_stock, cost, sell_price, outlet_prices, units, ...rest } = input;
  return JSON.stringify({
    ...rest,
    weight_grams: num(weight_grams),
    min_stock: num(min_stock),
    sell_price: num(sell_price),
    ...(cost !== undefined ? { cost: num(cost) } : {}),
    ...(outlet_prices ? { outlet_prices: outlet_prices.map((p) => ({ outlet_id: p.outlet_id, sell_price: num(p.sell_price) })) } : {}),
    // Harga satuan tambahan kosong = null di server (dihitung otomatis), jadi kuncinya dihilangkan, bukan "0".
    ...(units
      ? { units: units.map((u) => ({ unit_id: u.unit_id, factor: u.factor.trim(), barcode: u.barcode, ...(u.sell_price.trim() ? { sell_price: u.sell_price.trim() } : {}) })) }
      : {})
  });
}

/** Satu perubahan harga. outlet_id null = harga default semua cabang; before/after null = belum ada. */
export type PriceChange = { outlet_id: string | null; before: string | null; after: string | null };
export type PriceEvent = {
  id: number;
  at: string;
  actor_name: string;
  /** price = harga jual, wholesale = set tier grosir (nilai berupa teks tier), initial = harga saat item dibuat. */
  kind: 'price' | 'wholesale' | 'initial';
  changes: PriceChange[];
};
export type PriceHistory = { items: PriceEvent[]; next_cursor: string };

/** Laporan lintas item: kejadian + barang yang berubah (nama/kode saat kejadian). */
export type PriceReportEvent = PriceEvent & { item_id: string; sku: string; name: string };
export type PriceReport = { from: string; to: string; items: PriceReportEvent[]; next_cursor: string };
export type PriceReportQuery = { from?: string; to?: string; q?: string; outlet?: string; cursor?: string };

/** Hasil cari kasir: exact = kode/barcode persis (hanya halaman pertama, boleh juga ada di data). */
export type SearchPage = { data: Row[]; exact: Row[]; next_cursor: string };

/** Satu baris impor yang bermasalah. errors: kolom kanonik (sku, name, unit, …) → kode galat. */
export type ImportRow = { line: number; sku: string; name: string; errors: Record<string, string> };
export type ImportResult = { total: number; valid: number; invalid: number; created: number; errors: ImportRow[] };

function importCall(step: 'preview' | 'commit', file: File) {
  const form = new FormData();
  form.append('file', file);
  return api<ImportResult>(`/items/import/${step}`, { method: 'POST', body: form });
}

export const items = {
  priceReport: (p: PriceReportQuery = {}) => {
    const sp = new URLSearchParams({ limit: '50' });
    for (const [k, v] of Object.entries(p)) if (v) sp.set(k, v);
    return api<PriceReport>(`/items/price-history?${sp}`);
  },
  priceHistory: (id: string, cursor = '') => api<PriceHistory>(`/items/${id}/price-history?limit=20${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ''}`),
  list: (p: ListQuery = {}) => api<Page<Row>>(`/items/${qs(p)}`),
  /** Pencarian untuk katalog besar: barang aktif, semua kata wajib cocok (nama/kode/barcode), keyset tanpa total. */
  search: (q: string, cursor = '', limit = 30) => {
    const sp = new URLSearchParams({ limit: String(limit) });
    if (q) sp.set('q', q);
    if (cursor) sp.set('cursor', cursor);
    return api<SearchPage>(`/items/search?${sp}`);
  },
  get: (id: string) => api<Item>(`/items/${id}`),
  create: (input: ItemInput) => api<Item>('/items/', { method: 'POST', body: body(input) }),
  update: (id: string, input: ItemInput) => api<Item>(`/items/${id}`, { method: 'PUT', body: body(input) }),
  setActive: (id: string, active: boolean) => api<Item>(`/items/${id}/active`, { method: 'PUT', body: JSON.stringify({ active }) }),

  /** Barang yang memakai barcode ini (barcode boleh kembar). exclude = id item yang sedang diubah. */
  byBarcode: (code: string, exclude?: string) =>
    api<{ data: BarcodeMatch[] }>(`/items/by-barcode?code=${encodeURIComponent(code)}${exclude ? `&exclude_id=${exclude}` : ''}`).then((r) => r.data),

  /** Impor Excel/CSV: pratinjau memvalidasi tanpa menyimpan; simpan memasukkan baris valid (+ saldo awal stok). */
  importPreview: (file: File) => importCall('preview', file),
  importCommit: (file: File) => importCall('commit', file),
  importTemplate: (format: 'xlsx' | 'csv') => apiBlob(`/items/import/template?format=${format}`),

  /** Unggah satu gambar (multipart). Server memvalidasi isi, mengecilkan, dan mengubahnya menjadi JPG. */
  uploadImage: (id: string, file: File) => {
    const form = new FormData();
    form.append('file', file);
    return api<ItemImage>(`/items/${id}/images`, { method: 'POST', body: form });
  },
  setMainImage: (id: string, imageId: string) => api<null>(`/items/${id}/images/${imageId}/main`, { method: 'PUT' }),
  deleteImage: (id: string, imageId: string) => api<null>(`/items/${id}/images/${imageId}`, { method: 'DELETE' }),
  /** Berkas gambar sebagai Blob (butuh token, jadi tidak bisa lewat <img src> langsung). */
  imageBlob: (id: string, imageId: string, size: 'thumb' | 'full') => apiBlob(`/items/${id}/images/${imageId}/file?size=${size}`)
};

// Cache URL objek per gambar: id gambar tidak pernah berubah isinya, jadi satu unduhan cukup selama sesi halaman.
const urlCache = new Map<string, Promise<string>>();

export function imageUrl(itemId: string, imageId: string, size: 'thumb' | 'full'): Promise<string> {
  const key = `${imageId}:${size}`;
  let p = urlCache.get(key);
  if (!p) {
    p = items.imageBlob(itemId, imageId, size).then((b) => URL.createObjectURL(b));
    p.catch(() => urlCache.delete(key)); // gagal → boleh dicoba lagi
    urlCache.set(key, p);
  }
  return p;
}
