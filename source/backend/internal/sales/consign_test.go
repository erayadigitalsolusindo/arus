package sales

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"aciraba/internal/consign"
	rs "aciraba/internal/reports/sales"
)

func ownerRow(t *testing.T, cs *consign.Service, e *env, owner uuid.UUID) consign.ReportRow {
	t.Helper()
	from, to := time.Now().AddDate(0, 0, -2).Format("2006-01-02"), time.Now().AddDate(0, 0, 2).Format("2006-01-02")
	rows, err := cs.Report(context.Background(), e.actor(e.tenant), from, to)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.OwnerID == owner {
			return r
		}
	}
	t.Fatalf("pemilik %s tidak ada di laporan", owner)
	return consign.ReportRow{}
}

func wantRow(t *testing.T, step string, r consign.ReportRow, gross, commission, share, retShare, paid, balance string) {
	t.Helper()
	if r.Gross != gross || r.Commission != commission || r.Share != share || r.ReturnShare != retShare || r.Paid != paid || r.Balance != balance {
		t.Errorf("%s: gross=%s komisi=%s bagian=%s retur=%s setoran=%s saldo=%s; mau %s/%s/%s/%s/%s/%s", step,
			r.Gross, r.Commission, r.Share, r.ReturnShare, r.Paid, r.Balance, gross, commission, share, retShare, paid, balance)
	}
}

// Ringkasan per pemilik mengikuti nota, retur, dan batal nota; setoran menurunkan saldo dan tidak boleh melebihinya.
func TestOwnerSummaryReportAndPayout(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a := e.actor(e.tenant)
	a.Outlets = map[uuid.UUID]bool{e.outlet: true}
	_, editAp := e.editor(t)
	cs := consign.NewService(e.app)
	item := e.item(t, "goods", "100000", "0", 20, false)
	owner := uuid.New()
	e.exec(t, `INSERT INTO item_owners (id, tenant_id, name, commission_pct) VALUES ($1, $2, 'B', 20)`, owner, e.tenant)
	e.exec(t, `UPDATE items SET owner_id = $1 WHERE id = $2`, owner, item)
	cash := saleRefundMethod(t, e, "cash")

	sale, _, err := e.svc.Create(ctx, a, key(), Request{Lines: []LineIn{line(item, "2")}, Payments: []PaymentIn{pay("cash", "200000")}})
	if err != nil {
		t.Fatal(err)
	}
	wantRow(t, "setelah nota", ownerRow(t, cs, e, owner), "200000.00", "40000.00", "160000.00", "0.00", "0.00", "160000.00")

	_, _, err = e.svc.CreateSaleReturn(ctx, a, key(), saleReturnRequest(sale.ID, 1, "1", &cash))
	if err != nil {
		t.Fatal(err)
	}
	wantRow(t, "setelah retur", ownerRow(t, cs, e, owner), "200000.00", "40000.00", "160000.00", "80000.00", "0.00", "80000.00")

	pk := key()
	in := consign.PayoutInput{Amount: "50000", MethodID: cash, Note: "setoran 1"}
	p, replayed, err := cs.CreatePayout(ctx, a, owner, pk, in)
	if err != nil || replayed || p.BalanceLeft != "30000.00" {
		t.Fatalf("setoran: %+v replay=%v err=%v", p, replayed, err)
	}
	p2, replayed, err := cs.CreatePayout(ctx, a, owner, pk, in)
	if err != nil || !replayed || p2.ID != p.ID {
		t.Fatalf("replay setoran: %+v replay=%v err=%v", p2, replayed, err)
	}
	if _, _, err := cs.CreatePayout(ctx, a, owner, pk, consign.PayoutInput{Amount: "1", MethodID: cash}); !errors.Is(err, consign.ErrKeyMismatch) {
		t.Errorf("isi beda, kunci sama: err = %v, mau ErrKeyMismatch", err)
	}
	var fe consign.FieldErrors
	if _, _, err := cs.CreatePayout(ctx, a, owner, key(), consign.PayoutInput{Amount: "30000.01", MethodID: cash}); !errors.As(err, &fe) || fe["amount"] != "BALANCE_INSUFFICIENT" {
		t.Errorf("melebihi saldo: err = %v", err)
	}
	wantRow(t, "setelah setoran", ownerRow(t, cs, e, owner), "200000.00", "40000.00", "160000.00", "80000.00", "50000.00", "30000.00")
	if list, more, err := cs.Payouts(ctx, a, owner, 0, 10); err != nil || more || len(list) != 1 || list[0].DocNo != p.DocNo {
		t.Errorf("riwayat setoran: %+v more=%v err=%v", list, more, err)
	}

	// Nota kedua tanpa retur: menambah angka, lalu batal membalikkannya (nota beretur tidak boleh dibatalkan).
	sale2, _, err := e.svc.Create(ctx, a, key(), Request{Lines: []LineIn{line(item, "1")}, Payments: []PaymentIn{pay("cash", "100000")}})
	if err != nil {
		t.Fatal(err)
	}
	wantRow(t, "nota kedua", ownerRow(t, cs, e, owner), "300000.00", "60000.00", "240000.00", "80000.00", "50000.00", "110000.00")
	if _, err := e.svc.Void(ctx, a, sale2.ID, VoidInput{Reason: "salah nota", Approval: editAp}); err != nil {
		t.Fatal(err)
	}
	wantRow(t, "setelah batal nota kedua", ownerRow(t, cs, e, owner), "200000.00", "40000.00", "160000.00", "80000.00", "50000.00", "30000.00")
}

// Pemilik milik tenant lain tidak terlihat, tidak bisa disetori, dan tidak bisa dirujuk barang tenant ini (FK komposit).
func TestOwnerTenantIsolation(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a := e.actor(e.tenant)
	cs := consign.NewService(e.app)
	foreign := uuid.New()
	e.exec(t, `INSERT INTO item_owners (id, tenant_id, name, commission_pct) VALUES ($1, $2, 'Asing', 10)`, foreign, e.other)
	cash := saleRefundMethod(t, e, "cash")

	if _, _, err := cs.CreatePayout(ctx, a, foreign, key(), consign.PayoutInput{Amount: "1", MethodID: cash}); !errors.Is(err, consign.ErrNotFound) {
		t.Errorf("setoran ke pemilik tenant lain: err = %v, mau ErrNotFound", err)
	}
	if _, _, err := cs.Payouts(ctx, a, foreign, 0, 10); !errors.Is(err, consign.ErrNotFound) {
		t.Errorf("riwayat pemilik tenant lain: err = %v, mau ErrNotFound", err)
	}
	from, to := time.Now().AddDate(0, 0, -2).Format("2006-01-02"), time.Now().AddDate(0, 0, 2).Format("2006-01-02")
	rows, err := cs.Report(ctx, a, from, to)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.OwnerID == foreign {
			t.Errorf("laporan memuat pemilik tenant lain: %+v", r)
		}
	}
	item := e.item(t, "goods", "1000", "500", 5, false)
	if _, err := e.admin.Exec(ctx, `UPDATE items SET owner_id = $1 WHERE id = $2`, foreign, item); err == nil {
		t.Error("barang tenant ini menunjuk pemilik tenant lain: FK komposit harus menolak")
	}
}

// Filter pemilik pada laporan penjualan (per tanggal, detail, per barang) hanya memuat nota/baris milik pemilik itu.
func TestSalesReportsOwnerFilter(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a := e.actor(e.tenant)
	a.Outlets = map[uuid.UUID]bool{e.outlet: true}
	owned := e.item(t, "goods", "100000", "0", 20, false)
	own := e.item(t, "goods", "50000", "0", 20, false)
	owner := uuid.New()
	e.exec(t, `INSERT INTO item_owners (id, tenant_id, name, commission_pct) VALUES ($1, $2, 'B', 20)`, owner, e.tenant)
	e.exec(t, `UPDATE items SET owner_id = $1 WHERE id = $2`, owner, owned)
	for _, it := range []uuid.UUID{owned, own} {
		if _, _, err := e.svc.Create(ctx, a, key(), Request{Lines: []LineIn{line(it, "1")}, Payments: []PaymentIn{pay("cash", "100000")}}); err != nil {
			t.Fatal(err)
		}
	}
	svc := rs.NewService(e.app)
	from, to := time.Now().AddDate(0, 0, -1).Format("2006-01-02"), time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	for _, filter := range []string{"", owner.String()} {
		want := 2
		if filter != "" {
			want = 1
		}
		day, err := svc.ByDate(ctx, a, rs.ByDateParams{From: from, To: to, OwnerID: filter})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, d := range day.Data {
			n += d.SaleCount
		}
		det, err := svc.Detail(ctx, a, rs.DetailParams{From: from, To: to, OwnerID: filter})
		if err != nil {
			t.Fatal(err)
		}
		itm, err := svc.Items(ctx, a, rs.ItemParams{From: from, To: to, OwnerID: filter})
		if err != nil {
			t.Fatal(err)
		}
		inv, err := svc.Invoices(ctx, a, rs.InvoiceParams{From: from, To: to, OwnerID: filter})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Customers(ctx, a, rs.CustomerParams{From: from, To: to, OwnerID: filter}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CustomerInvoices(ctx, a, rs.CustInvParams{From: from, To: to, OwnerID: filter, ForExport: true}); err != nil {
			t.Fatal(err)
		}
		if n != want || det.Summary.SaleCount != want || inv.Summary.SaleCount != want || len(inv.Data) != want || len(itm.Data) != want {
			t.Errorf("filter %q: per tanggal=%d detail=%d faktur=%d/%d barang=%d; mau %d", filter, n, det.Summary.SaleCount, inv.Summary.SaleCount, len(inv.Data), len(itm.Data), want)
		}
	}
	if _, err := svc.Items(ctx, a, rs.ItemParams{From: from, To: to, OwnerID: "bukan-uuid"}); err == nil {
		t.Error("owner_id tak valid harus ditolak")
	}
}
