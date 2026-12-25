package sales

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"aciraba/internal/authz"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/testdb"
	"aciraba/internal/shift"
)

func splitInput(s Split) SplitInput {
	in := SplitInput{Version: s.Version, Names: s.Names, Discount: json.Number(s.Discount), ApplyTax: s.ApplyTax}
	for _, b := range s.Bills {
		if len(b.Members) > 0 {
			in.Bills = append(in.Bills, b.Members)
		}
	}
	for _, l := range s.Lines {
		in.Lines = append(in.Lines, SplitLineInput{LineID: *l.LineID, Qty: json.Number(l.Qty), Payers: l.Payers})
	}
	return in
}

// split membaca pembagian, mengubahnya lewat fn, lalu menyimpannya.
func (e *env) split(t *testing.T, a authz.Actor, id uuid.UUID, fn func(*SplitInput)) Split {
	t.Helper()
	s, err := e.svc.GetSplit(context.Background(), a, id)
	if err != nil {
		t.Fatal(err)
	}
	in := splitInput(s)
	fn(&in)
	if s, err = e.svc.SaveSplit(context.Background(), a, id, in); err != nil {
		t.Fatalf("simpan pembagian: %v", err)
	}
	return s
}

// even membagi semua item rata ke names, masing-masing satu tagihan.
func even(names ...string) func(*SplitInput) {
	return func(in *SplitInput) {
		in.Names, in.Bills = names, nil
		for i := range in.Lines {
			in.Lines[i].Payers = seq(len(names))
		}
	}
}

func billOf(t *testing.T, s Split, name string) SplitBillView {
	t.Helper()
	i := slices.IndexFunc(s.Bills, func(b SplitBillView) bool { return b.Total.Name == name })
	if i < 0 {
		t.Fatalf("tagihan %q tidak ada: %+v", name, s.Bills)
	}
	return s.Bills[i]
}

func payRev(rev, amount string) SplitPayInput { return SplitPayInput{Request: cash(amount), Rev: rev} }

func (e *env) payBill(t *testing.T, a authz.Actor, id uuid.UUID, name string) Sale {
	t.Helper()
	s, err := e.svc.GetSplit(context.Background(), a, id)
	if err != nil {
		t.Fatal(err)
	}
	b := billOf(t, s, name)
	sale, _, err := e.svc.PaySplit(context.Background(), a, id, key(), payRev(b.Rev, b.Total.Total))
	if err != nil {
		t.Fatalf("bayar %q: %v", name, err)
	}
	if sale.Total != b.Total.Total || sale.Change != "0.00" {
		t.Fatalf("nota %q = %s, tagihannya %s", name, sale.Total, b.Total.Total)
	}
	return sale
}

func (e *env) scalar(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var v decimal.Decimal
	if err := e.admin.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v.String()
}

func (e *env) salesTotal(t *testing.T) string {
	return e.scalar(t, `SELECT coalesce(sum(total), 0) FROM sales WHERE tenant_id = $1 AND status = 'completed'`, e.tenant)
}

func whole(s string) string { return strings.TrimSuffix(s, ".00") }

// Kasus R05–R08 dibaca langsung dari berkas spec yang disetujui.
func TestSplitBillSpec(t *testing.T) {
	raw, err := os.ReadFile("../../../tests/spec/restaurant_bill.yaml")
	if err != nil {
		t.Fatal(err)
	}
	spec := strings.ReplaceAll(string(raw), "\r\n", "\n")
	all := func(pattern, s string) [][]string { return regexp.MustCompile(pattern).FindAllStringSubmatch(s, -1) }
	names := func(s string) []string {
		if s == "" {
			return nil
		}
		return strings.Split(s, ", ")
	}
	item := `\{ name: ([^,\n]+), qty: (\d+), unit_price: "(\d+)"(?:, payers: \[([^\]]+)\])? \}`
	ran := map[string]bool{}
	for _, block := range strings.Split(spec, "\n  - id: ")[1:] {
		id := block[:3]
		if id < "R05" || id > "R08" {
			continue
		}
		ran[id] = true
		t.Run(id, func(t *testing.T) {
			e, a, _, _ := serviceEnv(t)
			ctx := context.Background()
			o := all(all(`outlet: (\w+)`, block)[0][1]+`:\s+\{ service_pct: "(\d+)", tax_pct: "(\d+)", service_taxable: (\w+)`, spec)[0]
			e.exec(t, `UPDATE outlets SET service_pct = $2, tax_store_pct = $3, service_taxable = $4 WHERE id = $1`, e.outlet, o[1], o[2], o[3] == "true")
			var order Order
			add := func(ms [][]string) (payers [][]string) {
				var lines []LineIn
				for _, m := range ms {
					lines = append(lines, line(e.item(t, "goods", m[3], "1", 50, false), m[2]))
					payers = append(payers, names(m[4]))
				}
				if order.ID == uuid.Nil {
					order = e.order(t, a, lines...)
				} else if err := second(e.svc.AddOrderLines(ctx, a, order.ID, key(), lines)); err != nil {
					t.Fatal(err)
				}
				return payers
			}
			// assign memberi nama ke baris yang belum dibagi, berurutan.
			assign := func(payers [][]string, discount string) Split {
				return e.split(t, a, order.ID, func(in *SplitInput) {
					in.ApplyTax = true
					if discount != "" {
						in.Discount = json.Number(discount)
					}
					for i := range in.Lines {
						if len(in.Lines[i].Payers) > 0 {
							continue
						}
						for _, p := range payers[0] {
							if !slices.Contains(in.Names, p) {
								in.Names = append(in.Names, p)
							}
							in.Lines[i].Payers = append(in.Lines[i].Payers, slices.Index(in.Names, p))
						}
						payers = payers[1:]
					}
				})
			}
			if id == "R08" {
				steps := all(`(?m)^      - \{ (add|pay): (.*)$`, block)
				if len(steps) != 4 {
					t.Fatalf("langkah terbaca %d", len(steps))
				}
				for _, st := range steps {
					if st[1] == "add" {
						assign(add(all(item, st[2])), "")
					} else {
						x := all(`(\w+), expect_sale_total: "(\d+)"`, st[2])[0]
						if s := e.payBill(t, a, order.ID, x[1]); whole(s.Total) != x[2] {
							t.Errorf("nota %s = %s, spec %s", x[1], s.Total, x[2])
						}
					}
					want := all(`expect_remaining: "(\d+)"`, st[2])[0][1]
					s, err := e.svc.GetSplit(ctx, a, order.ID)
					if want == "0" {
						if !errors.Is(err, ErrOrderClosed) {
							t.Errorf("sisa nol: pesanan belum selesai (%v)", err)
						}
					} else if err != nil || whole(s.Remaining) != want {
						t.Errorf("sisa %s, spec %s (%v)", s.Remaining, want, err)
					}
				}
				return
			}
			payers := add(all(item, block[:strings.Index(block, "expect:")]))
			var received []PaymentIn
			pays := all(`\{ payer: (\w+), method: (\w+), received: "(\d+)", expect_share: "(\d+)", expect_change: "(\d+)" \}`, block)
			for _, p := range pays {
				kind := p[2]
				if kind == "qris" {
					kind = "ewallet"
				}
				x := pay(kind, p[3])
				x.Payer = p[1]
				received = append(received, x)
				payers[0] = append(payers[0], p[1]) // bagi rata
			}
			discount := ""
			if d := all(`\n    discount: "(\d+)"`, block); d != nil {
				discount = d[0][1]
			}
			s := assign(payers, discount)
			x := all(`expect: \{ subtotal: "(\d+)", discount: "(\d+)", service: "(\d+)", tax: "(\d+)", total: "(\d+)"`, block)[0]
			if whole(s.Total) != x[5] || whole(s.Remaining) != x[5] {
				t.Errorf("total %s sisa %s, spec %s", s.Total, s.Remaining, x[5])
			}
			shares := all(`\{ payer: (\w+), subtotal: "(\d+)", discount: "(\d+)", service: "(\d+)", tax: "(\d+)", total: "(\d+)" \}`, block)
			same := func(what string, w []string, got ...string) {
				t.Helper()
				for i, g := range got {
					if whole(g) != w[i+2] {
						t.Errorf("%s %s kolom %d = %s, spec %s", what, w[1], i, g, w[i+2])
					}
				}
			}
			for _, w := range shares {
				g := billOf(t, s, w[1]).Total
				same("bagian", w, g.Subtotal, g.Discount, g.Service, g.TaxStore, g.Total)
			}
			merge := func(group ...string) string {
				e.split(t, a, order.ID, func(in *SplitInput) {
					var b []int
					for _, n := range group {
						b = append(b, slices.Index(in.Names, n))
					}
					in.Bills = [][]int{b}
				})
				return strings.Join(group, ", ")
			}
			switch id {
			case "R05": // tiap orang membayar sendiri: angkanya tidak bergeser setelah orang lain membayar
				for _, w := range shares {
					g := e.payBill(t, a, order.ID, w[1])
					same("nota", w, g.Subtotal, g.Discount, g.ServiceCharge, g.TaxStore, g.Total)
				}
				if e.salesTotal(t) != x[5] {
					t.Errorf("jumlah nota %s, spec %s", e.salesTotal(t), x[5])
				}
			case "R06": // satu nota, tiga pembayar, dua di antaranya sama-sama tunai
				shifts := shift.NewService(e.app, nil)
				if _, err := shifts.Open(ctx, a, shift.OpenInput{OpeningCash: "0"}); err != nil {
					t.Fatal(err)
				}
				group := []string{}
				for _, p := range pays {
					if got := billOf(t, s, p[1]).Total.Total; whole(got) != p[4] || money(t, p[3]).Sub(money(t, got)).String() != p[5] {
						t.Errorf("%s: bagian %s, spec %s", p[1], got, p[4])
					}
					group = append(group, p[1])
				}
				all3 := merge(group...)
				if s, err = e.svc.GetSplit(ctx, a, order.ID); err != nil {
					t.Fatal(err)
				}
				sale, _, err := e.svc.PaySplit(ctx, a, order.ID, key(), SplitPayInput{Request: Request{Payments: received}, Rev: billOf(t, s, all3).Rev})
				if err != nil || whole(sale.Total) != x[5] || len(sale.Payments) != 3 || sale.Payments[1].Payer != "Sari" {
					t.Fatalf("nota: %v %+v", err, sale)
				}
				cur, err := shifts.Current(ctx, a)
				if err != nil {
					t.Fatal(err)
				}
				w := all(`expect_shift: \{ cash: "(\d+)", qris: "(\d+)" \}`, block)[0]
				for _, c := range cur.Counts {
					if (c.Kind == "cash" && whole(c.Sales) != w[1]) || (c.Kind == "ewallet" && whole(c.Sales) != w[2]) {
						t.Errorf("shift %s = %s, spec %v", c.Kind, c.Sales, w[1:])
					}
				}
				rs, err := e.svc.SplitReceipts(ctx, a, sale.ID, SplitReceiptInput{})
				if err != nil || len(rs) != 3 {
					t.Fatalf("struk per nama: %v %d", err, len(rs))
				}
				for i, p := range pays {
					if r := rs[i]; r.Payer != p[1] || whole(r.Sale.Total) != p[4] || whole(r.Sale.Change) != p[5] || whole(r.Sale.Paid) != p[3] || r.Sale.DocNo != sale.DocNo {
						t.Errorf("struk %s: %+v", p[1], r.Sale)
					}
				}
			case "R07":
				for _, g := range all(`\{ payers: \[([^\]]+)\], total: "(\d+)" \}`, block) {
					who := names(g[1])
					sale := e.payBill(t, a, order.ID, merge(who...))
					if whole(sale.Total) != g[2] {
						t.Errorf("nota %s = %s, spec %s", g[1], sale.Total, g[2])
					}
					rs, err := e.svc.SplitReceipts(ctx, a, sale.ID, SplitReceiptInput{})
					if err != nil || len(rs) != len(who) {
						t.Fatalf("struk per nama: %v %d", err, len(rs))
					}
					for i, r := range rs {
						w := shares[slices.IndexFunc(shares, func(w []string) bool { return w[1] == who[i] })]
						same("struk", w, r.Sale.Subtotal, r.Sale.Discount, r.Sale.ServiceCharge, r.Sale.TaxStore, r.Sale.Total)
						if r.Payer != who[i] || r.Sale.DocNo != sale.DocNo {
							t.Errorf("kepala struk: %+v", r)
						}
					}
				}
			}
		})
	}
	if len(ran) != 4 {
		t.Fatalf("kasus spec terbaca %v", ran)
	}
}

// Pembagian acak dengan harga ber-sen: jumlah bagian tepat sama dengan totalnya, tidak ada bagian minus, dan hanya bagian terakhir
// yang memuat sen.
func TestAllocateIsExact(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 5000 {
		n := 1 + r.IntN(6)
		subs, sum := make([]dec, n), decimal.Zero
		for i := range subs {
			if r.IntN(5) > 0 {
				subs[i] = decimal.New(int64(r.IntN(9_000_00)), 0)
			}
			if i == n-1 {
				subs[i] = decimal.New(int64(r.IntN(9_000_00)), -2)
			}
			sum = sum.Add(subs[i])
		}
		tt := totals{subtotal: sum, discount: sum.Mul(decimal.New(int64(r.IntN(101)), -2)).Round(2), servicePct: decimal.NewFromInt(5), serviceTaxable: r.IntN(2) == 0, taxStorePct: decimal.NewFromInt(10), taxGovPct: decimal.NewFromInt(1)}
		base := sum.Sub(tt.discount)
		tt.service = base.Mul(tt.servicePct).Div(hundred).Round(2)
		taxed := base
		if tt.serviceTaxable {
			taxed = base.Add(tt.service)
		}
		tt.taxStore, tt.taxGov = taxed.Div(decimal.NewFromInt(10)).Round(2), taxed.Div(hundred).Round(2)
		tt.total = base.Add(tt.service).Add(tt.taxStore).Add(tt.taxGov)
		var all share
		for _, s := range splitTotals(subs, tt) {
			all = all.add(s)
			for _, v := range []dec{s.discount, s.service, s.taxStore, s.taxGov, s.total, s.subtotal.Sub(s.discount)} {
				if v.IsNegative() {
					t.Fatalf("bagian minus: %+v dari %v", s, subs)
				}
			}
		}
		if !all.total.Equal(tt.total) || !all.discount.Equal(tt.discount) || !all.service.Equal(tt.service) || !all.taxStore.Equal(tt.taxStore) {
			t.Fatalf("jumlah %+v, ingin %+v (%v)", all, tt, subs)
		}
	}
	for _, c := range []struct {
		qty, factor string
		w           []int
		want        string
	}{{"1", "1", []int{1, 1, 1}, "[0.333 0.333 0.334]"}, {"10", "1", []int{7, 3}, "[7 3]"}, {"1", "0.5", []int{1, 1, 1}, "[0.332 0.332 0.336]"}, {"0.001", "1", []int{1, 1}, "[]"}, {"2", "12", []int{1, 0, 2}, "[0.666 0 1.334]"}} {
		if got, _ := splitQty(money(t, c.qty), money(t, c.factor), c.w); fmt.Sprint(got) != c.want {
			t.Errorf("%s dibagi %v = %v, ingin %s", c.qty, c.w, got, c.want)
		}
	}
}

// Dua item dimakan bersama, harga ber-sen, dibayar satu per satu di waktu berbeda: total nota, stok, dan HPP tepat seperti satu nota.
func TestSplitSharedItemsAcrossSales(t *testing.T) {
	e, a, geprek, teh := serviceEnv(t)
	ctx := context.Background()
	odd := e.item(t, "goods", "3333.33", "1000", 50, false)
	o := e.order(t, a, line(geprek, "1"), line(teh, "2"), line(odd, "1"))
	want, err := e.svc.QuoteOrder(ctx, a, o.ID, Request{ApplyTax: true})
	if err != nil {
		t.Fatal(err)
	}
	e.split(t, a, o.ID, func(in *SplitInput) { even("Budi", "Sari", "Andi")(in); in.ApplyTax = true })
	first := e.payBill(t, a, o.ID, "Sari")
	if first.ServicePct != "5.00" || first.QueueNo != o.QueueNo || len(first.Lines) != 3 || first.Lines[0].Qty != "0.333" || first.Lines[0].UnitPrice != "25000.00" {
		t.Errorf("nota pertama: %+v", first)
	}
	// Harga, layanan, dan pajak outlet yang diubah di tengah jalan tidak menggeser sisa pesanan yang sudah dibayar sebagian.
	e.exec(t, `UPDATE items SET sell_price = 90000 WHERE id = $1`, geprek)
	e.exec(t, `UPDATE outlets SET service_pct = 20, tax_store_pct = 50 WHERE id = $1`, e.outlet)
	list, err := e.svc.OpenOrders(ctx, a)
	if err != nil || list[0].Total != want.Quote.Total || list[0].Paid != first.Total {
		t.Errorf("daftar: %v %+v, ingin total %s", err, list, want.Quote.Total)
	}
	rest, err := e.svc.GetOrder(ctx, a, o.ID)
	if err != nil || rest.Paid != first.Total || money(t, rest.Quote.Total).Add(money(t, first.Total)).StringFixed(2) != want.Quote.Total {
		t.Errorf("sisa: %v %+v", err, rest)
	}
	e.payBill(t, a, o.ID, "Budi")
	e.payBill(t, a, o.ID, "Andi")
	if e.salesTotal(t) != money(t, want.Quote.Total).String() {
		t.Errorf("jumlah nota %s, satu nota %s", e.salesTotal(t), want.Quote.Total)
	}
	if e.stockOf(t, geprek) != "49" || e.stockOf(t, teh) != "48" || e.stockOf(t, odd) != "49" {
		t.Errorf("stok %s %s %s", e.stockOf(t, geprek), e.stockOf(t, teh), e.stockOf(t, odd))
	}
	if got := e.scalar(t, `SELECT sum(qty * unit_cost) FROM sale_lines WHERE tenant_id = $1`, e.tenant); got != "15000" {
		t.Errorf("HPP %s, ingin 15000", got)
	}
	if got, err := e.svc.GetOrder(ctx, a, o.ID); err != nil || got.Status != "paid" || got.SaleID == nil || got.Paid != want.Quote.Total {
		t.Errorf("selesai: %v %+v", err, got)
	}
	if e.count(t, "fnb_order_lines") != 3 || e.count(t, "fnb_orders") != 1 {
		t.Error("bayar sebagian mengirim tiket dapur lagi")
	}
}

func TestSplitRules(t *testing.T) {
	e, a, geprek, teh := fnbEnv(t)
	ctx := context.Background()
	_, ap := e.editor(t)
	o := e.order(t, a, line(geprek, "2"), line(teh, "3"))
	save := func(fn func(*SplitInput)) error {
		s, err := e.svc.GetSplit(ctx, a, o.ID)
		if err != nil {
			t.Fatal(err)
		}
		in := splitInput(s)
		fn(&in)
		_, err = e.svc.SaveSplit(ctx, a, o.ID, in)
		return err
	}
	fieldErr(t, save(func(in *SplitInput) { in.Names = []string{"Budi", "budi"} }), "names.1", "DUPLICATE")
	fieldErr(t, save(func(in *SplitInput) { in.Names = []string{" "} }), "names.0", "REQUIRED")
	fieldErr(t, save(func(in *SplitInput) { in.Names = make([]string, 31) }), "names", "TOO_MANY")
	fieldErr(t, save(func(in *SplitInput) { in.Lines[0].Payers = []int{0} }), "lines.0.payers", "INVALID")
	fieldErr(t, save(func(in *SplitInput) { in.Names, in.Bills = []string{"A", "B"}, [][]int{{0, 1}, {1}} }), "bills.1", "INVALID")
	fieldErr(t, save(func(in *SplitInput) { in.Discount = "80000" }), "discount", codeDiscountOver)
	fieldErr(t, save(func(in *SplitInput) { in.Discount = "60000" }), "discount", codeBelowCost)
	for name, fn := range map[string]func(*SplitInput){
		"versi lama":  func(in *SplitInput) { in.Version = 7 },
		"qty berubah": func(in *SplitInput) { in.Names, in.Lines[0].Payers, in.Lines[0].Qty = []string{"A"}, []int{0}, "1" },
		"baris asing": func(in *SplitInput) {
			in.Names, in.Lines[0].Payers, in.Lines[0].LineID = []string{"A"}, []int{0}, uuid.New()
		},
	} {
		if err := save(fn); !errors.Is(err, ErrOrderChanged) {
			t.Errorf("%s: %v", name, err)
		}
	}

	// Gabung dan pisah lagi boleh berulang selama belum dibayar. Budi 1 geprek + 2 teh, Sari 1 geprek, Andi 1 teh.
	s := e.split(t, a, o.ID, func(in *SplitInput) {
		in.Names = []string{"Budi", "Sari", "Andi"}
		in.Lines[0].Payers, in.Lines[1].Payers = []int{0, 1}, []int{0, 0, 2}
	})
	for range 2 {
		s = e.split(t, a, o.ID, func(in *SplitInput) { in.Bills = [][]int{{2, 0}} })
		if len(s.Bills) != 2 || billOf(t, s, "Budi, Andi").Total.Total != "49000.00" || len(billOf(t, s, "Budi, Andi").Shares) != 2 {
			t.Fatalf("gabung: %+v", s.Bills)
		}
		s = e.split(t, a, o.ID, func(in *SplitInput) { in.Bills = nil })
		if len(s.Bills) != 3 || billOf(t, s, "Budi").Total.Total != "41000.00" || billOf(t, s, "Sari").Total.Total != "25000.00" {
			t.Fatalf("pisah: %+v", s.Bills)
		}
	}
	// Tagihan sementara per nama tidak menulis apa pun.
	bills, err := e.svc.SplitBill(ctx, a, o.ID, billOf(t, s, "Budi").Rev, true)
	if err != nil || len(bills) != 1 || !bills[0].Bill || bills[0].Payer != "Budi" || bills[0].Sale.Total != "41000.00" || bills[0].Sale.DocNo != "" || len(bills[0].Sale.Lines) != 2 {
		t.Errorf("tagihan sementara: %v %+v", err, bills)
	}

	rev := billOf(t, s, "Budi").Rev
	member := e.newMember(t, 0, true)
	for field, in := range map[string]Request{
		"discount": {Discount: "1"}, "member_id": {MemberID: &member}, "voucher_codes": {VoucherCodes: []string{"HEMAT"}},
		"other_costs": {OtherCosts: []CostIn{{Name: "Ongkir", Amount: "1"}}}, "lines": {Lines: []LineIn{line(teh, "1")}},
	} {
		in.Payments = []PaymentIn{pay("cash", "41000")}
		want := codeSplitUnsupported
		if field == "lines" {
			want = "INVALID"
		}
		fieldErr(t, second(e.svc.PaySplit(ctx, a, o.ID, key(), SplitPayInput{Request: in, Rev: rev})), field, want)
	}
	stranger := payRev(rev, "41000")
	stranger.Payments[0].Payer = "Sari"
	fieldErr(t, second(e.svc.PaySplit(ctx, a, o.ID, key(), stranger)), "payments.0.payer", "INVALID")
	fieldErr(t, second(e.svc.PaySplit(ctx, a, o.ID, key(), payRev(rev, "40999"))), "payments", codePaymentShort)
	for _, bad := range []string{"", "ngawur"} {
		if err := second(e.svc.PaySplit(ctx, a, o.ID, key(), payRev(bad, "41000"))); !errors.Is(err, ErrOrderChanged) {
			t.Errorf("rev %q: %v", bad, err)
		}
	}

	k := key()
	var sale Sale
	for i := range 2 { // kirim ulang tidak membayar dua kali
		got, replayed, err := e.svc.PaySplit(ctx, a, o.ID, k, payRev(rev, "50000"))
		if err != nil || replayed != (i == 1) || got.Total != "41000.00" || got.Change != "9000.00" || (i == 1 && got.ID != sale.ID) {
			t.Fatalf("bayar ke-%d: %v %+v", i, err, got)
		}
		sale = got
	}
	if err := second(e.svc.PaySplit(ctx, a, o.ID, k, payRev(rev, "41000"))); !errors.Is(err, ErrKeyMismatch) {
		t.Errorf("kunci sama isi beda: %v", err)
	}

	// Sudah dibayar sebagian: jalan yang bisa menagih dua kali atau melewatkan item ditolak.
	got, err := e.svc.GetOrder(ctx, a, o.ID)
	if err != nil || got.Paid != "41000.00" || got.Quote.Total != "33000.00" || got.Quote.Lines[0].Qty != "1" {
		t.Fatalf("sisa: %v %+v", err, got)
	}
	gl, tl := *got.Quote.Lines[0].LineID, *got.Quote.Lines[1].LineID
	fresh := e.order(t, a, line(teh, "1"))
	for name, err := range map[string]error{
		"bayar sekaligus": second(e.svc.PayOrder(ctx, a, o.ID, key(), cash("33000"))),
		"batal pesanan":   first(e.svc.CancelOrder(ctx, a, o.ID, VoidInput{Reason: "tamu pulang", Approval: ap})),
		"gabung ke lain":  first(e.svc.MergeOrder(ctx, a, o.ID, fresh.ID)),
	} {
		if !errors.Is(err, ErrOrderPartlyPaid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	fieldErr(t, save(func(in *SplitInput) { in.Discount = "1000" }), "discount", codeSplitLocked)
	fieldErr(t, save(func(in *SplitInput) { in.ApplyTax = true }), "discount", codeSplitLocked)
	fieldErr(t, first(e.svc.QuoteOrder(ctx, a, o.ID, Request{Discount: "1000"})), "discount", codeSplitUnsupported)
	if err := second(e.svc.Edit(ctx, a, sale.ID, key(), EditRequest{Request: Request{Lines: []LineIn{line(teh, "1")}, Payments: []PaymentIn{pay("cash", "8000")}, Approval: ap}, Reason: "salah hitung"})); !errors.Is(err, ErrSaleSplit) {
		t.Errorf("edit nota split: %v", err)
	}
	if err := second(e.svc.CancelItem(ctx, a, o.ID, key(), cancelIn(gl, "2", "2", ap))); !errors.Is(err, ErrOrderChanged) {
		t.Errorf("batal melebihi yang belum dibayar: %v", err)
	}
	// Pindah dan gabung masuk tetap boleh; pembagian yang sudah ada tidak hilang.
	m := e.table(t, a, "Meja 9")
	if _, err := e.svc.MoveOrder(ctx, a, o.ID, m); err != nil {
		t.Errorf("pindah meja: %v", err)
	}
	if got, err := e.svc.MergeOrder(ctx, a, fresh.ID, o.ID); err != nil || got.Quote.Total != "41000.00" || got.Paid != "41000.00" {
		t.Fatalf("gabung masuk: %v %+v", err, got)
	}
	if s, err = e.svc.GetSplit(ctx, a, o.ID); err != nil || billOf(t, s, "Sari").Total.Total != "25000.00" || billOf(t, s, "Andi").Total.Total != "8000.00" || billOf(t, s, "").Total.Total != "8000.00" || !slices.Equal(s.PaidSales[0].Names, []string{"Budi"}) {
		t.Fatalf("sesudah gabung: %v %+v", err, s)
	}
	// Batal item: hanya bagian yang belum dibayar. Item yang batal hilang dari tagihan pemiliknya.
	if got, _, err := e.svc.CancelItem(ctx, a, o.ID, key(), cancelIn(tl, "1", "1", ap)); err != nil || got.Quote.Total != "33000.00" {
		t.Fatalf("batal teh Andi: %v %+v", err, got)
	}
	if err := second(e.svc.CancelItem(ctx, a, o.ID, key(), cancelIn(tl, "1", "1", ap))); !errors.Is(err, ErrLinePaid) {
		t.Errorf("batal item lunas: %v", err)
	}
	e.payBill(t, a, o.ID, "")
	// Item terakhir yang belum dibayar batal: pesanan selesai sebagai lunas, bukan batal.
	if got, _, err := e.svc.CancelItem(ctx, a, o.ID, key(), cancelIn(gl, "1", "1", ap)); err != nil || got.Status != "paid" || got.SaleID == nil {
		t.Fatalf("batal item terakhir: %v %+v", err, got)
	}
	if e.salesTotal(t) != "49000" || e.stockOf(t, geprek) != "49" || e.stockOf(t, teh) != "47" {
		t.Errorf("akhir: %s, stok %s %s", e.salesTotal(t), e.stockOf(t, geprek), e.stockOf(t, teh))
	}
}

// Item bersama yang sebagian orangnya sudah membayar tidak bisa dibatalkan: harganya sudah terbagi.
func TestSplitSharedLineCannotBeCancelled(t *testing.T) {
	e, a, geprek, _ := fnbEnv(t)
	ctx := context.Background()
	_, ap := e.editor(t)
	o := e.order(t, a, line(geprek, "1"))
	e.split(t, a, o.ID, even("A", "B", "C"))
	e.payBill(t, a, o.ID, "A")
	l := *o.Quote.Lines[0].LineID
	if err := second(e.svc.CancelItem(ctx, a, o.ID, key(), cancelIn(l, "0.667", "0.667", ap))); !errors.Is(err, ErrLinePaid) {
		t.Errorf("batal sisa porsi bersama: %v", err)
	}
	// Orang yang tidak jadi bayar: bagiannya bisa dialihkan ke yang lain.
	s := e.split(t, a, o.ID, func(in *SplitInput) { in.Names, in.Bills, in.Lines[0].Payers = []string{"C"}, nil, []int{0} })
	if billOf(t, s, "C").Total.Total != "16667.00" {
		t.Errorf("dialihkan: %+v", s.Bills)
	}
	e.payBill(t, a, o.ID, "C")
	if e.salesTotal(t) != "25000" || e.stockOf(t, geprek) != "49" {
		t.Errorf("akhir: %s %s", e.salesTotal(t), e.stockOf(t, geprek))
	}
}

// Nota split bill dibatalkan: selama pesanan terbuka, itemnya kembali ke sisa; sesudah pesanan selesai, pesanan tetap tertutup.
func TestSplitVoidAndReturn(t *testing.T) {
	e, a, geprek, teh := serviceEnv(t)
	ctx := context.Background()
	_, ap := e.editor(t)
	o := e.order(t, a, line(geprek, "1"), line(teh, "3"))
	e.split(t, a, o.ID, func(in *SplitInput) { even("A", "B")(in); in.ApplyTax, in.Discount = true, "1000" })
	full, err := e.svc.GetSplit(ctx, a, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	s := e.payBill(t, a, o.ID, "A")
	if _, err := e.svc.Void(ctx, a, s.ID, VoidInput{Reason: "salah orang", Approval: ap}); err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.GetSplit(ctx, a, o.ID)
	if err != nil || got.Remaining != full.Total || got.Paid != "0.00" || got.Locked || e.stockOf(t, geprek) != "50" || len(got.Bills) != 2 || got.Bills[0].Rev != "" {
		t.Fatalf("setelah batal nota: %v %+v", err, got)
	}
	e.split(t, a, o.ID, even("A", "B"))
	s = e.payBill(t, a, o.ID, "A")

	// Retur satu nota tidak mengubah pesanan; jumlah retur sama dengan notanya.
	method := saleRefundMethod(t, e, "cash")
	r, _, err := e.svc.CreateSaleReturn(ctx, a, key(), saleReturnRequest(s.ID, 1, s.Lines[0].Qty, &method))
	if err != nil {
		t.Fatalf("retur: %v", err)
	}
	r2, _, err := e.svc.CreateSaleReturn(ctx, a, key(), saleReturnRequest(s.ID, 2, s.Lines[1].Qty, &method))
	if err != nil || !money(t, r.Total).Add(money(t, r2.Total)).Equal(money(t, s.Total)) {
		t.Errorf("jumlah retur %s + %s, nota %s (%v)", r.Total, r2.Total, s.Total, err)
	}
	last := e.payBill(t, a, o.ID, "B")
	if !money(t, last.Total).Add(money(t, s.Total)).Equal(money(t, full.Total)) {
		t.Errorf("jumlah nota %s + %s, pesanan %s", last.Total, s.Total, full.Total)
	}
	if _, err := e.svc.Void(ctx, a, last.ID, VoidInput{Reason: "salah orang", Approval: ap}); err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.GetOrder(ctx, a, o.ID); err != nil || got.Status != "paid" {
		t.Errorf("batal nota setelah pesanan selesai: %v %+v", err, got)
	}
}

// Struk per nama untuk nota biasa yang sudah lunas: hanya cetakan, nota tidak berubah.
func TestSplitReceiptsOfPlainSale(t *testing.T) {
	e, a, geprek, teh := serviceEnv(t)
	ctx := context.Background()
	_, ap := e.editor(t)
	s, _, err := e.svc.PayOrder(ctx, a, e.order(t, a, line(geprek, "1"), line(teh, "2")).ID, key(),
		Request{ApplyTax: true, Discount: "1000", OtherCosts: []CostIn{{Name: "Bungkus", Amount: "2500"}}, Payments: []PaymentIn{pay("cash", "100000")}})
	if err != nil {
		t.Fatal(err)
	}
	fieldErr(t, second2(e.svc.SplitReceipts(ctx, a, s.ID, SplitReceiptInput{})), "names", "REQUIRED")
	var in SplitReceiptInput
	if err := json.Unmarshal([]byte(`{"names":["Budi","Sari"],"lines":[{"position":1,"payers":[0,1]}]}`), &in); err != nil {
		t.Fatal(err)
	}
	rs, err := e.svc.SplitReceipts(ctx, a, s.ID, in)
	if err != nil || len(rs) != 3 || rs[0].Payer != "Budi" || rs[2].Payer != "" || rs[2].Sale.Subtotal != "16000.00" || rs[0].Sale.Subtotal != "12500.00" {
		t.Fatalf("struk: %v %+v", err, rs)
	}
	sum := decimal.Zero
	for _, r := range rs {
		sum = sum.Add(money(t, r.Sale.Total))
		if r.Sale.DocNo != s.DocNo || r.Sale.Paid != r.Sale.Total || len(r.Sale.Payments) != 0 {
			t.Errorf("struk %q: %+v", r.Payer, r.Sale)
		}
	}
	if after, err := e.svc.Get(ctx, a, s.ID); err != nil || sum.StringFixed(2) != s.Total || after.Total != s.Total || e.count(t, "sales") != 1 || e.count(t, "fnb_order_line_payments") != 0 {
		t.Errorf("jumlah struk %s, nota %s (%v)", sum, s.Total, err)
	}
	in.Lines[0].Payers = []int{5}
	fieldErr(t, second2(e.svc.SplitReceipts(ctx, a, s.ID, in)), "lines.0.payers", "INVALID")
	if _, err := e.svc.Void(ctx, a, s.ID, VoidInput{Reason: "salah orang", Approval: ap}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SplitReceipts(ctx, a, s.ID, SplitReceiptInput{Names: []string{"Budi"}}); !errors.Is(err, ErrNotEditable) {
		t.Errorf("nota batal: %v", err)
	}
}

func second2[T any](_ T, err error) error { return err }

func TestSplitRaces(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	_, ap := e.editor(t)
	e.exec(t, `UPDATE stock_balances SET qty = 1000 WHERE tenant_id = $1`, e.tenant)
	total, sold := decimal.Zero, 0 // seluruh nota dan teh yang seharusnya terjual
	only := func(name string, err error, ok ...error) {
		t.Helper()
		if err != nil && !slices.ContainsFunc(ok, func(x error) bool { return errors.Is(err, x) }) {
			t.Fatalf("%s: galat tak terduga: %v", name, err)
		}
	}
	// finish membayar semua yang tersisa; uang dan stok akhirnya harus sama dengan isi pesanan.
	finish := func(name string, id uuid.UUID, teas int) {
		t.Helper()
		for range 10 {
			s, err := e.svc.GetSplit(ctx, a, id)
			if errors.Is(err, ErrOrderClosed) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(s.Bills, func(b SplitBillView) bool { return b.Rev != "" })
			e.payBill(t, a, id, s.Bills[i].Total.Name)
		}
		total, sold = total.Add(decimal.NewFromInt(int64(8000*teas))), sold+teas
		if got := e.salesTotal(t); got != total.String() {
			t.Fatalf("%s: jumlah nota %s, ingin %s", name, got, total)
		}
		if got := e.stockOf(t, teh); got != fmt.Sprint(1000-sold) {
			t.Fatalf("%s: stok %s, ingin %d", name, got, 1000-sold)
		}
	}
	two := func() (Order, Split) { // A dan B masing-masing 1 teh + setengah teh bersama
		o := e.order(t, a, line(teh, "1"), line(teh, "1"), line(teh, "1"))
		return o, e.split(t, a, o.ID, func(in *SplitInput) {
			in.Names = []string{"A", "B"}
			in.Lines[0].Payers, in.Lines[1].Payers, in.Lines[2].Payers = []int{0}, []int{1}, []int{0, 1}
		})
	}
	payAs := func(o Order, s Split, name string) error {
		b := billOf(t, s, name)
		return second(e.svc.PaySplit(ctx, a, o.ID, key(), payRev(b.Rev, b.Total.Total)))
	}
	for range 5 {
		o, s := two()
		won := 0
		for _, err := range testdb.Race(4, func(int) error { return payAs(o, s, "A") }) {
			only("tagihan sama", err, ErrOrderChanged)
			if err == nil {
				won++
			}
		}
		if won != 1 {
			t.Fatalf("tagihan sama dibayar %d kali", won)
		}
		finish("tagihan sama", o.ID, 3)

		o, s = two()
		if err := errors.Join(testdb.Race(2, func(i int) error { return payAs(o, s, []string{"A", "B"}[i]) })...); err != nil {
			t.Fatalf("dua tagihan berbeda: %v", err)
		}
		if got, err := e.svc.GetOrder(ctx, a, o.ID); err != nil || got.Status != "paid" {
			t.Fatalf("dua tagihan berbeda: %v %+v", err, got)
		}
		finish("dua tagihan berbeda", o.ID, 3)

		o, s = two()
		errs := testdb.Race(2, func(i int) error {
			if i == 0 {
				return payAs(o, s, "A")
			}
			in := splitInput(s)
			in.Lines[0].Payers = []int{1}
			return second2(e.svc.SaveSplit(ctx, a, o.ID, in))
		})
		only("bayar vs ubah", errs[0], ErrOrderChanged)
		only("bayar vs ubah", errs[1], ErrOrderChanged)
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("bayar vs ubah pembagian: %v", errs)
		}
		finish("bayar vs ubah", o.ID, 3)

		o, s = two()
		errs = testdb.Race(2, func(i int) error {
			if i == 0 {
				return payAs(o, s, "A")
			}
			return second(e.svc.AddOrderLines(ctx, a, o.ID, key(), []LineIn{line(teh, "1")}))
		})
		only("bayar vs tambah", errs[0])
		only("bayar vs tambah", errs[1])
		finish("bayar vs tambah", o.ID, 4)

		o, s = two()
		errs = testdb.Race(2, func(i int) error {
			if i == 0 {
				return payAs(o, s, "A")
			}
			return second(e.svc.CancelItem(ctx, a, o.ID, key(), cancelIn(*s.Lines[0].LineID, "1", "1", ap)))
		})
		only("bayar vs batal", errs[0], ErrOrderChanged)
		only("bayar vs batal", errs[1], ErrLinePaid)
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("bayar vs batal item: %v", errs)
		}
		left := 3
		if errs[1] == nil {
			left = 2
		}
		finish("bayar vs batal", o.ID, left)

		o, _ = two()
		e.payBill(t, a, o.ID, "A")
		if s, err := e.svc.GetSplit(ctx, a, o.ID); err != nil {
			t.Fatal(err)
		} else {
			errs = testdb.Race(2, func(i int) error {
				if i == 0 {
					return payAs(o, s, "B")
				}
				return second(e.svc.AddOrderLines(ctx, a, o.ID, key(), []LineIn{line(teh, "1")}))
			})
		}
		only("bayar terakhir vs tambah", errs[0])
		only("bayar terakhir vs tambah", errs[1], ErrOrderClosed)
		left = 4
		if errs[1] != nil {
			left = 3
		}
		finish("bayar terakhir vs tambah", o.ID, left)

		// Batal nota vs bayar tagihan lain: itemnya kembali ke sisa, atau (bila pesanan sudah selesai lebih dulu) tetap tertutup.
		o, _ = two()
		paid := e.payBill(t, a, o.ID, "A")
		s, err := e.svc.GetSplit(ctx, a, o.ID)
		if err != nil {
			t.Fatal(err)
		}
		errs = testdb.Race(2, func(i int) error {
			if i == 0 {
				return payAs(o, s, "B")
			}
			return second2(e.svc.Void(ctx, a, paid.ID, VoidInput{Reason: "salah orang", Approval: ap}))
		})
		only("bayar vs batal nota", errs[0], ErrOrderChanged)
		only("bayar vs batal nota", errs[1])
		if got, err := e.svc.GetOrder(ctx, a, o.ID); err != nil {
			t.Fatal(err)
		} else if got.Status == "open" {
			finish("bayar vs batal nota", o.ID, 3)
		} else {
			total = total.Add(decimal.NewFromInt(12000)) // B saja; separuh teh bersama dan teh A kembali ke stok
			e.exec(t, `UPDATE stock_balances SET qty = $3 WHERE tenant_id = $1 AND item_id = $2`, e.tenant, teh, 1000-sold)
		}
	}
}

func TestSplitIsolationAndPurge(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	o := e.order(t, a, line(teh, "2"))
	s := e.split(t, a, o.ID, even("A", "B"))
	rev := billOf(t, s, "A").Rev
	foreign, branch := a, a
	foreign.TenantID = e.other
	branch.OutletID = uuid.New()
	e.exec(t, `INSERT INTO outlets (id, tenant_id, code, name, fnb_enabled) VALUES ($1, $2, 'cab', 'Cabang', true)`, branch.OutletID, e.tenant)
	for name, x := range map[string]authz.Actor{"tenant lain": foreign, "outlet lain": branch} {
		for op, err := range map[string]error{
			"baca":    second2(e.svc.GetSplit(ctx, x, o.ID)),
			"simpan":  second2(e.svc.SaveSplit(ctx, x, o.ID, splitInput(s))),
			"tagihan": second2(e.svc.SplitBill(ctx, x, o.ID, rev, false)),
			"bayar":   second(e.svc.PaySplit(ctx, x, o.ID, key(), payRev(rev, "8000"))),
		} {
			if !errors.Is(err, ErrNotFound) {
				t.Errorf("%s %s: %v", name, op, err)
			}
		}
	}
	sale := e.payBill(t, a, o.ID, "A")
	if _, err := e.svc.SplitReceipts(ctx, foreign, sale.ID, SplitReceiptInput{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("struk tenant lain: %v", err)
	}

	as := func(tenant uuid.UUID, sql string, args ...any) error {
		return db.WithTenant(ctx, e.app, tenant, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, sql, args...); return err })
	}
	for tenant, want := range map[uuid.UUID]int{e.tenant: 1, e.other: 0} {
		var n int
		if err := db.WithTenant(ctx, e.app, tenant, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM fnb_order_line_payments`).Scan(&n)
		}); err != nil || n != want {
			t.Errorf("terlihat %d, ingin %d (%v)", n, want, err)
		}
	}
	const ins = `INSERT INTO fnb_order_line_payments (tenant_id, order_id, line_id, sale_id, sale_position, payer, payer_no, qty, unit_price, amount, exact) VALUES ($1, $2, $3, $4, 1, 'X', 0, 1, 1, 1, 1)`
	l := *o.Quote.Lines[0].LineID
	for name, err := range map[string]error{
		"menulis untuk tenant lain": as(e.other, ins, e.tenant, o.ID, l, sale.ID),
		"menunjuk pesanan lain":     as(e.other, ins, e.other, o.ID, l, sale.ID),
		"mengubah":                  as(e.tenant, `UPDATE fnb_order_line_payments SET qty = 9`),
		"menghapus":                 as(e.tenant, `DELETE FROM fnb_order_line_payments`),
	} {
		if err == nil {
			t.Errorf("DB menerima: %s", name)
		}
	}

	// Hapus outlet dan tenant menyusun urutan dari katalog FK: jalankan intinya di transaksi yang dibatalkan.
	tx, err := e.admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	admin := uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO platform_admins (id, email, name, password_hash) VALUES ($1, $2, 'Uji', 'x')`, []any{admin, fmt.Sprintf("%s@pa.test", admin)}},
		{`UPDATE outlets SET active = false WHERE id = $1`, []any{e.outlet}},
		{`SAVEPOINT awal`, nil},
		{`SELECT platform_outlet_purge($1, $2, $3, 'Pusat')`, []any{admin, e.tenant, e.outlet}},
		{`ROLLBACK TO SAVEPOINT awal`, nil},
		{`SELECT tenant_purge_core($1)`, []any{e.tenant}},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.args...); err != nil {
			t.Errorf("%s: %v", q.sql, err)
			break
		}
	}
	_ = tx.Rollback(ctx)

	// Hapus transaksi menghapus nota beserta bagiannya: pesanan yang masih terbuka kembali belum dibayar sama sekali.
	if err := as(e.tenant, `SELECT danger_clear_sales($1)`, e.tenant); err != nil {
		t.Fatalf("danger_clear_sales: %v", err)
	}
	if got, err := e.svc.GetSplit(ctx, a, o.ID); err != nil || got.Paid != "0.00" || got.Remaining != "16000.00" || e.count(t, "fnb_order_line_payments") != 0 {
		t.Errorf("setelah hapus transaksi: %v %+v", err, got)
	}
}
