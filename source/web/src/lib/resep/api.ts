// Klien API kotak masuk resep (modul pharmext, paket SIMRS). Qty dikirim/diterima sebagai string desimal.
import { api, apiStream } from '#lib/api/client.ts';

export type ResepStatus = 'menunggu' | 'diserahkan' | 'ditolak';
export type ResepKelas = 'rawat_inap' | 'igd' | 'rawat_jalan';

export type ResepItem = { item_id: string; nama_obat: string; qty: string; dosis: string };
export type Resep = {
  id: string;
  status: ResepStatus;
  kelas: ResepKelas;
  bucket: string;
  pasien_nama: string;
  dokter_nama: string;
  catatan: string;
  dibuat_pada: string;
  items: ResepItem[];
};

export const resep = {
  list: (status: ResepStatus = 'menunggu') => api<{ data: Resep[]; jumlah: number }>(`/resep?status=${status}`),
  serahkan: (id: string) => api<{ id: string; status: string; issue_nomor: string }>(`/resep/${id}/serahkan`, { method: 'POST' }),
  tolak: (id: string, alasan?: string) =>
    api<{ id: string; status: string }>(`/resep/${id}/tolak`, { method: 'POST', body: JSON.stringify({ alasan: alasan ?? '' }) }),
  /** Aliran SSE sinyal "ada perubahan" (lihat #lib/live/sales.svelte.ts untuk pola lengkap dengan reconnect). */
  stream: (signal: AbortSignal) => apiStream('/resep/stream', signal)
};
