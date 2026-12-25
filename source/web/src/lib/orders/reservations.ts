// Reservasi meja dan DP-nya (FR-RES-02). Saldo DP dan nasibnya saat batal ditentukan server.
import { api } from '#lib/api/client.ts';
import { session } from '#lib/auth/session.svelte.ts';
import { formatDateTime, t } from '#lib/i18n/index.ts';
import { accessibleOutlets } from '#lib/outlets/store.svelte.ts';
import { toCents } from '#lib/pos/money.ts';
import { amt, center, loadReceiptSettings, lr, printLines, receiptCols, wrap, type ReceiptLine } from '#lib/pos/receipt.ts';

export type ReservationMove = { kind: 'RECEIVE' | 'USE' | 'RETURN' | 'REFUND' | 'FORFEIT'; amount: string; method?: string; ref_no?: string; actor: string; approver?: string; sale_doc_no?: string; at: string };
export type Reservation = {
  id: string;
  name: string;
  phone: string;
  guests: number;
  /** Waktu outlet, "YYYY-MM-DDTHH:MM". */
  at: string;
  table_id?: string;
  table_name?: string;
  note: string;
  status: 'booked' | 'arrived' | 'cancelled' | 'no_show';
  /** Mejanya sedang ditahan: pesanan tamu lain ditolak (TABLE_RESERVED). */
  held: boolean;
  order_id?: string;
  order_status?: 'open' | 'paid' | 'cancelled';
  /** Saldo DP yang belum dipakai, dikembalikan, atau hangus. */
  deposit: string;
  /** Nasib saldo bila diselesaikan sekarang; kosong = tidak ada saldo atau pesanannya masih terbuka. */
  settle?: 'refund' | 'forfeit';
  created_by: string;
  moves: ReservationMove[];
};
/** `unsettled` = dari hari-hari sebelumnya, DP-nya belum selesai. */
export type ReservationDay = { date: string; data: Reservation[]; unsettled: Reservation[] };
export type ReservationInput = { name: string; phone: string; guests: number; at: string; table_id: string | null; note: string };

const send = (path: string, body: unknown, key?: string, method = 'POST') => api<Reservation>(`/reservations${path}`, { method, ...(key ? { headers: { 'Idempotency-Key': key } } : {}), body: JSON.stringify(body) });

export const reservations = {
  /** Kosong = hari ini menurut outlet. */
  day: (date = '') => api<ReservationDay>(`/reservations/${date ? `?date=${date}` : ''}`),
  create: (input: ReservationInput, key: string) => send('/', input, key),
  update: (id: string, input: ReservationInput) => send(`/${id}`, input, undefined, 'PUT'),
  /** Membuka pesanan di mejanya (atau di `table`); aman diulang. */
  arrive: (id: string, table: string | null) => send(`/${id}/arrive`, { table_id: table }),
  deposit: (id: string, input: { amount: string; method_id: string; ref_no: string }, key: string) => send(`/${id}/deposit`, input, key),
  settle: (id: string, input: { outcome?: 'cancelled' | 'no_show'; method_id?: string; ref_no?: string; approval?: { user_id: string; pin: string } }, key: string) => send(`/${id}/settle`, input, key)
};

/** Bukti DP: semua gerak uang satu reservasi. Nomor telepon tamu tidak dicetak. */
export async function printDepositSlip(r: Reservation): Promise<void> {
  const settings = loadReceiptSettings();
  const w = receiptCols(settings.paper);
  const outlet = accessibleOutlets.items.find((o) => o.id === session.outlet?.id);
  const tenant = session.tenant?.name ?? '';
  const out: ReceiptLine[] = [];
  const mid = (s: string, bold = false) => s && wrap(s, w).forEach((l) => out.push({ text: center(l, w), bold }));
  const rule = () => out.push({ text: '-'.repeat(w) });
  mid(tenant, true);
  if (outlet && outlet.name !== tenant) mid(outlet.name);
  mid(outlet?.address ?? '');
  mid(outlet?.phone ?? '');
  rule();
  mid(t('pos.reserve.slip'), true);
  out.push({ text: lr(t('pos.reserve.name'), r.name, w) });
  out.push({ text: lr(t('pos.reserve.when'), formatDateTime(new Date(r.at), { dateStyle: 'short', timeStyle: 'short' }), w) });
  out.push({ text: lr(t('pos.reserve.guests'), String(r.guests), w) });
  if (r.table_name) out.push({ text: lr(t('pos.receipt.table'), r.table_name, w) });
  rule();
  for (const m of r.moves) {
    out.push({ text: lr(t(`pos.reserve.moves.${m.kind}`), (m.amount.startsWith('-') ? '-' : '') + amt(toCents(m.amount.replace('-', ''))), w) });
    wrap([formatDateTime(new Date(m.at), { dateStyle: 'short', timeStyle: 'short' }), m.method, m.ref_no, m.sale_doc_no, m.actor].filter(Boolean).join(', '), w - 2).forEach((l) => out.push({ text: `  ${l}` }));
  }
  rule();
  out.push({ text: lr(t('pos.reserve.balance'), amt(toCents(r.deposit)), w), bold: true });
  await printLines(out, settings);
}
