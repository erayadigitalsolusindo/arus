package sales

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"aciraba/internal/consign"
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
