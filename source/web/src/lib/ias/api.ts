// Klien API jurnal harian ke IAS (aplikasi akuntansi terpisah). Uang sebagai string desimal.
import { api, isCustomDomain } from '#lib/api/client.ts';

const IAS_URL = String(import.meta.env.VITE_IAS_URL ?? '').trim().replace(/\/+$/, '');
/** Masuk ke IAS lewat SSO Eraya (sesi SSO yang sama dengan login Eraya di ARUS). Kosong = tidak ditampilkan. */
export const IAS_SSO_URL = IAS_URL && !isCustomDomain ? `${IAS_URL}/auth/eraya/start` : '';

export type MapItem = { key: string; name?: string; /** jenis metode bayar; kosong = peran akun */ kind?: string; account_code: string };
/** Pemetaan akun satu jenis transaksi (satu akordeon); `sendable` = bisa dipilih pada kirim manual. */
export type MapGroup = { key: string; sendable: boolean; items: MapItem[] };

/** Satu perusahaan IAS (satu kunci API); `connected` false = kuncinya sudah dihapus. */
export type IasCompany = { id: string; name: string; key_id: string; connected: boolean; groups: MapGroup[] };
/** Perusahaan tujuan jurnal satu outlet; `from_date` null = berlaku untuk semua tanggal. */
export type IasOutlet = { id: string; name: string; company_id: string; from_date: string | null };

export type IasSettings = {
  /** Server punya alamat IAS; false = fitur mati. */
  enabled: boolean;
  /** Minimal satu perusahaan terhubung. */
  connected: boolean;
  active: boolean;
  /** Jam kirim otomatis HH:MM, waktu outlet. */
  run_time: string;
  start_date: string;
  running: boolean;
  last_run_at: string | null;
  error_code: string;
  error_detail: string;
  companies: IasCompany[];
  outlets: IasOutlet[];
};

export type IasAccount = { code: string; name: string; class: string };

export type IasJournal = {
  id: string;
  outlet_name: string;
  company_name: string;
  source: string;
  day: string;
  adjustment: boolean;
  status: 'draft' | 'posted' | 'removed';
  reversal_status: 'draft' | 'posted' | null;
  number: string | null;
  memo: string;
  total: string;
  doc_count: number;
  updated_at: string;
};

export type ScheduleInput = { active: boolean; run_time: string; start_date: string };

const json = (method: string, body: unknown) => ({ method, body: JSON.stringify(body) });

export const ias = {
  settings: () => api<IasSettings>('/ias/settings'),
  saveSchedule: (input: ScheduleInput) => api<IasSettings>('/ias/settings', json('PUT', input)),
  connect: (input: { key_id: string; secret: string }) => api<IasSettings>('/ias/companies', json('POST', input)),
  disconnect: (company: string) => api<IasSettings>(`/ias/companies/${company}`, { method: 'DELETE' }),
  accounts: (company: string) => api<{ data: IasAccount[]; company_name: string }>(`/ias/companies/${company}/accounts`),
  saveMap: (company: string, items: Record<string, string>) => api<IasSettings>(`/ias/companies/${company}/mappings`, json('PUT', { items })),
  setOutlet: (outlet: string, company: string) => api<IasSettings>(`/ias/outlets/${outlet}`, json('PUT', { company_id: company })),
  journals: (p: { from: string; to: string; cursor: string }) => api<{ data: IasJournal[]; next_cursor: string }>(`/ias/journals?${new URLSearchParams(p)}`),
  sync: (p: { group: string; from: string; to: string }) => api<{ running: boolean }>('/ias/sync', json('POST', p)),
  resend: (id: string) => api<{ action: string }>(`/ias/journals/${id}/resend`, { method: 'POST' })
};
