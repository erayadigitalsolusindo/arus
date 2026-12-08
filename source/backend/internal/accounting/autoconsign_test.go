package accounting_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"aciraba/internal/accounting"
)

// Nota campuran barang toko + barang titipan (komisi 20%): jurnal seimbang, penjualan toko hanya porsi barang toko,
// titipan masuk hutang konsinyasi + komisi, dan HPP/persediaan hanya dari barang toko. Retur titipan membalik proporsional.
func TestConsignmentDailyDraft(t *testing.T) {
	s := newSalesEnv(t)
	ctx := context.Background()
	const day = "2026-03-10"

	owner, item2 := uuid.New(), uuid.New()
	s.exec(t, `INSERT INTO item_owners (id, tenant_id, name, commission_pct) VALUES ($1, $2, 'B', 20)`, owner, s.other)
	s.exec(t, `INSERT INTO items (id, tenant_id, sku, name, unit_id, owner_id) VALUES ($1, $2, 'SKU-B', 'Titipan B', $3, $4)`, item2, s.other, s.unit, owner)
	t.Cleanup(func() { // berjalan sebelum cleanup salesEnv (LIFO): lepaskan rujukan ke pemilik sebelum barisnya dihapus
		_, _ = s.admin.Exec(ctx, `UPDATE sale_lines SET owner_id = NULL, commission = 0, owner_share = 0 WHERE tenant_id = $1`, s.other)
		_, _ = s.admin.Exec(ctx, `UPDATE items SET owner_id = NULL WHERE tenant_id = $1`, s.other)
		_, _ = s.admin.Exec(ctx, `DELETE FROM item_owners WHERE tenant_id = $1`, s.other)
	})

	saleID := s.sale(t, "2026-03-10 10:00+07", "completed", "30000", "0", "0", "0", "30000", "30000", "0", "0", "1", "4000", "",
		payRow{s.cash, "cash", "Tunai", "30000", "0", "store"})
	s.exec(t, `UPDATE sale_lines SET line_total = 10000 WHERE sale_id = $1`, saleID)
	s.exec(t, `INSERT INTO sale_lines (tenant_id, sale_id, position, item_id, sku, name, unit_id, unit_name, factor, qty, list_price, unit_price, unit_cost,
		line_total, owner_id, commission, owner_share) VALUES ($1, $2, 2, $3, 'SKU-B', 'Titipan B', $4, 'Pcs', 1, 2, 10000, 10000, 3000, 20000, $5, 4000, 16000)`,
		s.other, saleID, item2, s.unit, owner)

	res, err := s.svc.GenerateDrafts(ctx, s.otherOwner, accounting.GenerateInput{From: day, To: day, OutletID: s.outlet, Sources: []string{accounting.SourceSalesDaily}})
	if err != nil || res.Created != 1 {
		t.Fatalf("penjualan: %+v %v", res, err)
	}
	j, err := s.svc.Get(ctx, s.otherOwner, *res.Items[0].JournalID)
	if err != nil || j.TotalDebit != j.TotalCredit {
		t.Fatalf("jurnal tidak seimbang: %+v %v", j, err)
	}
	wantNet(t, net(t, j), map[string]string{"1110": "30000", "5100": "4000", "1310": "-4000", "4100": "-10000", "2160": "-16000", "4300": "-4000"})

	// Retur 1 dari 2 unit titipan: nilai 10000 -> komisi 2000, hak pemilik 8000; HPP tidak dibalik (bukan persediaan toko).
	retID := uuid.New()
	s.exec(t, `INSERT INTO sales_returns (id, tenant_id, outlet_id, sale_id, doc_no, idempotency_key, request_hash, return_date, subtotal, discount, tax_amount, total,
		refund, refund_method, refund_method_id, refund_method_name) VALUES ($1, $2, $3, $4, $5, $6, 'h', $7, 10000, 0, 0, 10000, 10000, 'cash', $8, 'Tunai')`,
		retID, s.other, s.outlet, saleID, "RJ-"+retID.String()[:8], "idem-"+retID.String(), day, s.cash)
	s.exec(t, `INSERT INTO sales_return_lines (tenant_id, return_id, position, sale_position, item_id, item_sku, item_name, unit_name, factor, qty, base_qty,
		value, discount, tax_amount, unit_cost) VALUES ($1, $2, 0, 2, $3, 'SKU-B', 'Titipan B', 'Pcs', 1, 1, 1, 10000, 0, 0, 3000)`, s.other, retID, item2)
	res, err = s.svc.GenerateDrafts(ctx, s.otherOwner, accounting.GenerateInput{From: day, To: day, OutletID: s.outlet, Sources: []string{accounting.SourceSalesReturnsDaily}})
	if err != nil || res.Created != 1 {
		t.Fatalf("retur: %+v %v", res, err)
	}
	r, err := s.svc.Get(ctx, s.otherOwner, *res.Items[0].JournalID)
	if err != nil || r.TotalDebit != r.TotalCredit {
		t.Fatalf("jurnal retur tidak seimbang: %+v %v", r, err)
	}
	wantNet(t, net(t, r), map[string]string{"2160": "8000", "4300": "2000", "1110": "-10000"})

	// Setoran ke pemilik: D hutang konsinyasi / K akun metode bayar (kas).
	s.exec(t, `INSERT INTO owner_payouts (tenant_id, outlet_id, owner_id, doc_no, idempotency_key, request_hash, pay_date, amount, method_id, method_name, created_at)
		VALUES ($1, $2, $3, 'SP-000001', 'idem-setoran-1', 'h', $4, 50000, $5, 'Tunai', $6::timestamptz)`, s.other, s.outlet, owner, day, s.cash, "2026-03-10 15:00+07")
	t.Cleanup(func() { _, _ = s.admin.Exec(ctx, `DELETE FROM owner_payouts WHERE tenant_id = $1`, s.other) })
	res, err = s.svc.GenerateDrafts(ctx, s.otherOwner, accounting.GenerateInput{From: day, To: day, OutletID: s.outlet, Sources: []string{accounting.SourceOwnerPayoutsDaily}})
	if err != nil || res.Created != 1 {
		t.Fatalf("setoran: %+v %v", res, err)
	}
	p, err := s.svc.Get(ctx, s.otherOwner, *res.Items[0].JournalID)
	if err != nil || p.TotalDebit != p.TotalCredit {
		t.Fatalf("jurnal setoran tidak seimbang: %+v %v", p, err)
	}
	wantNet(t, net(t, p), map[string]string{"2160": "50000", "1110": "-50000"})
}
