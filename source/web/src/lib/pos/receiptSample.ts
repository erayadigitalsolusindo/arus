// Nota contoh untuk pratinjau desain struk (tanpa data nyata). Hanya bidang yang dipakai receiptLines yang diisi.
import { t } from '#lib/i18n/index.ts';
import type { Receipt, ReceiptStore, Sale } from '#lib/sales/api.ts';

type L = [name: string, qty: string, unit: string, price: string, discount?: string];

const line = ([name, qty, unit, price, discount = '0']: L) => {
  const total = (Number(qty) * Number(price) - Number(discount)).toFixed(2);
  return { item_id: '', unit_id: '', sku: '', name, unit, qty, unit_price: Number(price).toFixed(2), discount: Number(discount).toFixed(2), line_total: total };
};

export function sampleReceipt(store: ReceiptStore, kind: 'normal' | 'long'): Receipt {
  const rows: L[] =
    kind === 'normal'
      ? [['Kopi Susu Gula Aren', '2', 'cup', '18000'], ['Roti Bakar Cokelat Keju', '1', 'pcs', '15000']]
      : [
          ['Kopi Susu Gula Aren Botol 1 Liter Kemasan Hemat', '2', 'btl', '85000', '5000'],
          ['Roti Bakar Cokelat Keju', '3', 'pcs', '15000'],
          ['Air Mineral', '6', 'btl', '3500'],
          ['Teh Tarik', '1', 'cup', '12000'],
          ['Nasi Goreng Spesial Telur Ceplok Ekstra Pedas', '1', 'porsi', '32000'],
          ['Kerupuk', '4', 'pcs', '2000']
        ];
  const lines = rows.map(line);
  const subtotal = lines.reduce((s, l) => s + Number(l.line_total), 0);
  const tax = Math.round(subtotal * 0.11);
  const total = subtotal + tax;
  const paid = Math.ceil(total / 50000) * 50000;
  const f = (n: number) => n.toFixed(2);
  const sale = {
    id: 'sample', doc_no: 'INV-0001', status: 'completed', cashier: 'Budi', created_at: '', outlet_id: '',
    note: kind === 'long' ? t('outlets.design.sampleNote') : '',
    lines, payments: [{ method_name: 'Tunai', amount: f(paid), ref_no: '', fee: '0', fee_bearer: 'store' }],
    surcharge: '0', receivable: '0', subtotal: f(subtotal), discount: '0', service_charge: '0', service_pct: '0', tax_store: '0', tax_gov: f(tax), tax_gov_pct: '11', tax_store_pct: '0',
    other_cost: '0', other_costs: [], total: f(total), paid: f(paid), change: f(paid - total), points_earned: 0, points_redeemed: 0, redeem_amount: '0', vouchers: []
  } as unknown as Sale;
  return { store, sale, local_time: '02/12/2026 10:15', reprints: 0 };
}
