package sales

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"aciraba/internal/authz"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/shift"
)

// Pelayan lewat HTTP: melayani meja sampai tagihan sementara tanpa shift, tetapi tidak menerima uang dan tidak memberi potongan.
func TestWaiterServesWithoutPaying(t *testing.T) {
	e, _, geprek, teh := fnbEnv(t)
	waiter, cashier := e.person(t, "Pelayan", `{"waiter":["view"]}`, true), e.person(t, "Kasir", `{"sales_orders":["view","create"]}`, true)
	e.exec(t, `INSERT INTO vouchers (tenant_id, code, name, kind, value) VALUES ($1, 'HEMAT', 'Hemat', 'percent', 50)`, e.tenant)
	tokens := pauth.NewTokenIssuer("rahasia-uji-rahasia-uji-rahasia-uji-123")
	h, r := NewHandler(e.svc.WithShiftGuard(shift.Guard), authz.NewResolver(e.app), tokens, slog.New(slog.NewTextHandler(io.Discard, nil))), chi.NewRouter()
	h.Routes(r)
	h.ReturnRoutes(r)
	h.OrderRoutes(r)
	call := func(a authz.Actor, method, path string, body any, want int, out any) {
		t.Helper()
		tok, err := tokens.Issue(a.UserID.String(), e.tenant.String(), e.outlet.String(), a.Name, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key())
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s oleh %s: %d %s, ingin %d", method, path, a.Name, rec.Code, rec.Body, want)
		}
		if strings.Contains(rec.Body.String(), "cost\":\"1000") || strings.Contains(rec.Body.String(), "profit") {
			t.Errorf("%s %s membocorkan modal: %s", method, path, rec.Body)
		}
		if out != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}

	type m = map[string]any
	items := func(l LineIn) []m { return []m{{"item_id": l.ItemID, "qty": l.Qty}} }
	split := func(s Split, names []string, discount string) m {
		return m{"version": s.Version, "names": names, "discount": discount}
	}
	paid := func(amount string) m { return m{"payments": []m{{"method": "cash", "amount": amount}}} }
	var o, o2 Order
	call(waiter, "POST", "/orders/", m{"service_type": "dine_in", "lines": items(line(geprek, "2"))}, 201, &o)
	call(waiter, "POST", "/orders/"+o.ID.String()+"/items", m{"lines": items(line(teh, "1"))}, 201, &o)
	if o.Quote.Total != "58000.00" {
		t.Fatalf("total %s", o.Quote.Total)
	}
	call(waiter, "POST", "/orders/", m{"service_type": "dine_in", "lines": items(line(teh, "1"))}, 201, &o2)
	call(waiter, "POST", "/orders/"+o2.ID.String()+"/merge", m{"into": o.ID}, 200, &o)
	id := "/orders/" + o.ID.String()

	// Kupon hanya milik kasir: tagihan pelayan tetap penuh.
	offer := m{"voucher_codes": []string{"HEMAT"}}
	var bill Receipt
	call(waiter, "POST", id+"/bill", offer, 200, &bill)
	if bill.Sale.Total != "66000.00" {
		t.Errorf("tagihan pelayan %s", bill.Sale.Total)
	}
	call(waiter, "POST", id+"/quote", offer, 200, &o)
	if o.Quote.Total != "66000.00" {
		t.Errorf("quote pelayan %s", o.Quote.Total)
	}
	call(cashier, "POST", id+"/bill", offer, 200, &bill)
	if bill.Sale.Total != "33000.00" {
		t.Errorf("tagihan kasir %s", bill.Sale.Total)
	}

	var s Split
	call(waiter, "GET", id+"/split", nil, 200, &s)
	call(waiter, "PUT", id+"/split", split(s, []string{"Ani", "Budi"}, "0"), 200, &s)
	call(waiter, "PUT", id+"/split", split(s, s.Names, "1000"), 422, nil)
	call(cashier, "PUT", id+"/split", split(s, s.Names, "1000"), 200, &s)
	call(waiter, "PUT", id+"/split", split(s, []string{"Ani"}, s.Discount), 200, &s) // potongan yang dipasang kasir tetap
	if s.Discount != "1000.00" {
		t.Errorf("potongan kasir hilang: %s", s.Discount)
	}

	// Semua jalur uang.
	call(waiter, "POST", id+"/pay", paid("66000"), 403, nil)
	call(waiter, "POST", id+"/split/pay", m{"rev": s.Bills[0].Rev, "payments": paid("65000")["payments"]}, 403, nil)
	call(waiter, "POST", id+"/cancel", m{"reason": "salah meja"}, 403, nil)
	call(waiter, "POST", "/sales/", m{"lines": items(line(teh, "1")), "payments": paid("8000")["payments"]}, 403, nil)
	call(cashier, "POST", id+"/pay", paid("66000"), 409, nil) // kasir tetap butuh shift
	e.exec(t, `INSERT INTO cash_shifts (tenant_id, outlet_id, user_id, doc_no, opening_cash, opened_at) VALUES ($1, $2, $3, 'SHF-UJI', 0, now())`, e.tenant, e.outlet, cashier.UserID)
	var sale Sale
	call(cashier, "POST", id+"/pay", paid("66000"), 201, &sale)
	sid := "/sales/" + sale.ID.String()
	for _, c := range [][2]string{{"GET", sid}, {"GET", sid + "/receipt"}, {"GET", sid + "/detail"}, {"GET", "/sales/"}, {"GET", "/sales/all"}, {"PUT", sid}, {"POST", sid + "/void"},
		{"POST", sid + "/erapay/confirm"}, {"POST", "/sales-returns/"}, {"POST", "/sales-returns/quote"}} {
		call(waiter, c[0], c[1], m{}, 403, nil)
	}
	if e.count(t, "sales") != 1 {
		t.Errorf("nota %d", e.count(t, "sales"))
	}
}
