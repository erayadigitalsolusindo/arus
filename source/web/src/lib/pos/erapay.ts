// Klien API pembayaran QRIS EraPay di kasir. Nota hanya bisa disimpan setelah charge lunas (server memeriksa ulang saat simpan).
import { api } from '#lib/api/client.ts';

export type EraPayConfig = {
  /** Kasir bisa memakai QRIS (server siap + key terpasang + metode aktif). */
  enabled: boolean;
  method_id?: string;
  /** Alamat EraPay sudah diatur di server. */
  server_ready: boolean;
  /** Toko ini sudah memasang API key. */
  configured: boolean;
  key_hint?: string;
  environment?: 'sandbox' | 'production';
  /** Path penerima webhook EraPay→ARUS untuk toko ini (ada bila key terpasang) dan 4 karakter terakhir rahasianya ('' = belum dipasang). */
  webhook_path?: string;
  webhook_hint?: string;
  /** Rincian tarif (tampilan saja): MDR bank vs markup EraPay, mis. "0.7" + "0.3". Belum ada sebelum tarif pernah disinkron. */
  mdr_fee_pct?: string;
  platform_fee_pct?: string;
};
export type EraPayStatus = 'pending' | 'succeeded' | 'failed' | 'expired' | 'cancelled' | 'unknown';
export type EraPayCharge = { id: string; status: EraPayStatus; amount: string; qr_value?: string; expires_at?: string; /** Nominal yang dibayar pelanggan bila beda dari amount (QRISGate: + kode unik). */ pay_amount?: string; /** Waktu QR dibuat di kasir (ms); batas tunggu bayar di latar belakang dihitung darinya. */ started?: number };

export const erapay = {
  config: () => api<EraPayConfig>('/payments/erapay/config'),
  /** Pasang/ganti API key EraPay toko ini (diverifikasi ke EraPay) dan siapkan metode "EraPay QRIS". */
  saveKey: (apiKey: string) => api<EraPayConfig>('/payments/erapay/key', { method: 'PUT', body: JSON.stringify({ api_key: apiKey }) }),
  removeKey: () => api<void>('/payments/erapay/key', { method: 'DELETE' }),
  /** Pasang rahasia webhook (`whsec_…` dari endpoint webhook yang didaftarkan di EraPay). */
  saveWebhookSecret: (secret: string) => api<EraPayConfig>('/payments/erapay/webhook-secret', { method: 'PUT', body: JSON.stringify({ secret }) }),
  removeWebhookSecret: () => api<void>('/payments/erapay/webhook-secret', { method: 'DELETE' }),
  /** Buat tagihan QRIS; kunci yang sama mengembalikan tagihan yang sama. */
  create: (amount: string, idempotencyKey: string) =>
    api<EraPayCharge>('/payments/erapay/charges', { method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify({ amount }) }),
  get: (id: string) => api<EraPayCharge>(`/payments/erapay/charges/${id}`)
};

/** Status akhir yang tidak akan berubah lagi (polling berhenti). */
export const eraFinal = (s: EraPayStatus) => s === 'succeeded' || s === 'failed' || s === 'expired' || s === 'cancelled';
