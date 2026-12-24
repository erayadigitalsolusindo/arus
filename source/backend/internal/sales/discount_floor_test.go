package sales

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

// PRD §7.4: nota yang setelah potongan jatuh di bawah HPP ditolak, kecuali barang boleh dijual di bawah HPP.
func TestManualDiscountCannotGoBelowCost(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a := e.actor(e.tenant)
	a.Outlets = map[uuid.UUID]bool{e.outlet: true}
	it := e.item(t, "goods", "100000", "80000", 20, false)
	free := e.item(t, "goods", "100000", "80000", 20, false)
	e.exec(t, `UPDATE items SET sell_below_cost = true WHERE id = $1`, free)
	req := func(item uuid.UUID, qty, discount, cash string) Request {
		return Request{Lines: []LineIn{line(item, qty)}, Discount: json.Number(discount), Payments: []PaymentIn{pay("cash", cash)}}
	}

	for _, c := range []struct {
		name, qty, discount, total string
		item                       uuid.UUID
		rejected                   bool
	}{
		{name: "potongan 99.000 menyisakan 1.000", item: it, qty: "1", discount: "99000", total: "1000.00", rejected: true},
		{name: "satu sen di bawah HPP", item: it, qty: "1", discount: "20000.01", total: "79999.99", rejected: true},
		{name: "tepat sebesar HPP", item: it, qty: "1", discount: "20000", total: "80000.00"},
		{name: "HPP dihitung per qty", item: it, qty: "3", discount: "60001", total: "239999.00", rejected: true},
		{name: "barang boleh di bawah HPP", item: free, qty: "1", discount: "99000", total: "1000.00"},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := req(c.item, c.qty, c.discount, "300000")
			q, qErr := e.svc.Quote(ctx, a, in)
			s, _, err := e.svc.Create(ctx, a, key(), in)
			if c.rejected {
				fieldErr(t, qErr, "discount", codeBelowCost)
				fieldErr(t, err, "discount", codeBelowCost)
				return
			}
			if qErr != nil || err != nil || q.Total != c.total || s.Total != c.total {
				t.Fatalf("quote %s (%v), nota %s (%v), want %s", q.Total, qErr, s.Total, err, c.total)
			}
		})
	}

	// Baris yang sudah di bawah HPP tetap ditandai per baris oleh quote, bukan diganti galat potongan nota.
	q, err := e.svc.Quote(ctx, a, Request{Lines: []LineIn{{ItemID: it, Qty: "1", Discount: "30000"}}, Discount: "1000"})
	if err != nil || q.Lines[0].Issue != codeBelowCost {
		t.Fatalf("quote baris di bawah HPP: %v %+v", err, q.Lines)
	}

	// Edit dan pratinjaunya memakai aturan yang sama, dengan HPP nota asli; nota lama tetap utuh saat ditolak.
	_, ap := e.editor(t)
	orig, _, err := e.svc.Create(ctx, a, key(), req(it, "1", "0", "100000"))
	if err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE items SET avg_cost = 10 WHERE id = $1`, it)
	bad := req(it, "1", "99000", "100000")
	_, err = e.svc.QuoteEdit(ctx, a, orig.ID, bad)
	fieldErr(t, err, "discount", codeBelowCost)
	bad.Approval = ap
	_, _, err = e.svc.Edit(ctx, a, orig.ID, key(), EditRequest{Request: bad, Reason: "potongan"})
	fieldErr(t, err, "discount", codeBelowCost)
	if st := e.saleStatus(t, orig.ID); st != "completed" {
		t.Fatalf("status nota lama = %s", st)
	}
	ok := req(it, "1", "20000", "100000")
	ok.Approval = ap
	if rev, _, err := e.svc.Edit(ctx, a, orig.ID, key(), EditRequest{Request: ok, Reason: "potongan"}); err != nil || rev.Total != "80000.00" {
		t.Fatalf("edit dalam batas: %v total=%s", err, rev.Total)
	}
}
