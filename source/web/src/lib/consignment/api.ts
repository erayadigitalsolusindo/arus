// Klien API konsinyasi: laporan per pemilik barang titipan + setoran ke pemilik. Uang sebagai string desimal;
// setoran memakai Idempotency-Key per percobaan simpan.
import { api } from '#lib/api/client.ts';

export type OwnerReportRow = {
  owner_id: string;
  name: string;
  active: boolean;
  commission_pct: string;
  gross: string;
  commission: string;
  share: string;
  return_share: string;
  return_commission: string;
  paid: string;
  /** Hutang toko ke pemilik saat ini (semua waktu). */
  balance: string;
};

export type Payout = {
  id: string;
  seq: number;
  doc_no: string;
  pay_date: string;
  amount: string;
  method_name: string;
  ref_no: string;
  note: string;
  created_at: string;
  balance_after?: string;
};

export type PayoutInput = { amount: string; method_id: string; ref_no?: string; note?: string };
export type PayoutPage = { data: Payout[]; has_more: boolean; next_before: number };

export const consignment = {
  report: (p: { from: string; to: string }) =>
    api<{ data: OwnerReportRow[] }>(`/consignment/report?${new URLSearchParams(p)}`).then((r) => r.data),
  payouts: (ownerId: string, before = 0) => api<PayoutPage>(`/consignment/owners/${ownerId}/payouts${before ? `?before=${before}` : ''}`),
  pay: (ownerId: string, input: PayoutInput, idempotencyKey: string) =>
    api<Payout>(`/consignment/owners/${ownerId}/payouts`, { method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify(input) })
};
