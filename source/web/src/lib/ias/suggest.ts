// Rekomendasi akun dasar untuk pemula: nama akun di bagan bawaan IAS, urut prioritas. Dicocokkan persis (tanpa beda huruf
// besar/kecil) supaya tidak salah tebak pada bagan buatan sendiri; yang tidak ketemu dibiarkan kosong.
import type { IasAccount, MapItem } from './api.ts';

const ROLE: Record<string, string[]> = {
  sales_revenue: ['Penjualan Barang', 'Penjualan'],
  other_income: ['Pendapatan Lain-lain', 'Pendapatan Lain'],
  service_income: ['Pendapatan Jasa', 'Pendapatan Lain-lain', 'Pendapatan Lain'],
  receivable: ['Piutang Usaha'],
  cogs: ['HPP Barang Dagang', 'Harga Pokok Penjualan'],
  inventory: ['Persediaan Barang', 'Persediaan Barang Dagang'],
  payable: ['Utang Usaha', 'Hutang Usaha'],
  tax_in: ['PPN Masukan'],
  stock_variance: ['Selisih Persediaan'],
  tax_out: ['PPN Keluaran'],
  fee_expense: ['Beban Bunga & Administrasi Bank', 'Beban Administrasi Bank'],
  consignment_payable: ['Utang Konsinyasi', 'Utang Usaha'],
  commission_income: ['Pendapatan Komisi', 'Pendapatan Jasa', 'Pendapatan Lain-lain']
};

const METHOD: Record<string, string[]> = { cash: ['Kas'], deposit: ['Uang Muka Diterima'], reservation: ['Uang Muka Diterima'], supplier_credit: ['Uang Muka Pembelian', 'Uang Muka Dibayar'] };

/** Kode akun yang disarankan untuk satu peran atau metode bayar; '' bila tidak ada yang cocok. */
export function suggestAccount(m: MapItem, accounts: IasAccount[]): string {
  const names = m.kind ? (METHOD[m.kind] ?? ['Bank']) : (ROLE[m.key] ?? []);
  for (const n of names) {
    const hit = accounts.find((a) => a.name.trim().toLowerCase() === n.toLowerCase());
    if (hit) return hit.code;
  }
  return '';
}
