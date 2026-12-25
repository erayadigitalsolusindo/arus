package sales

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"aciraba/internal/authz"
	"aciraba/internal/menuoption"
	"aciraba/internal/reports/returns"
	reportsales "aciraba/internal/reports/sales"
)

// serviceEnv = outlet Mode Restoran: layanan 5% kena pajak, pajak toko 10%.
func serviceEnv(t *testing.T) (e *env, a authz.Actor, geprek, teh uuid.UUID) {
	t.Helper()
	e, a, geprek, teh = fnbEnv(t)
	a.Outlets = map[uuid.UUID]bool{e.outlet: true}
	e.exec(t, `UPDATE outlets SET service_pct = 5, service_taxable = true, tax_store_pct = 10, tax_gov_pct = 0 WHERE id = $1`, e.outlet)
	return
}

func money(t *testing.T, s string) decimal.Decimal {
	t.Helper()
	d, err := decimal.NewFromString(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Kasus R01–R04 dibaca langsung dari berkas spec yang disetujui: pesanan, tagihan sementara, dan nota harus sama dengan angkanya.
func TestRestaurantBillSpec(t *testing.T) {
	raw, err := os.ReadFile("../../../tests/spec/restaurant_bill.yaml")
	if err != nil {
		t.Fatal(err)
	}
	spec := strings.ReplaceAll(string(raw), "\r\n", "\n")
	find := func(pattern, s string) []string { return regexp.MustCompile(pattern).FindStringSubmatch(s) }
	// shortcut: berkas dibaca dengan pola teks karena repo tidak punya parser YAML; pasang parser bila bentuk kasusnya makin rumit.
	entry := regexp.MustCompile(`(?s)name: [^,\n]+[,\s]+(?:qty: (\d+)[,\s]+unit_price: "(\d+)"|price: "(\d+)")`)
	ran := 0
	for _, block := range strings.Split(spec, "\n  - id: ")[1:] {
		id := block[:3]
		if id > "R04" {
			continue
		}
		ran++
		t.Run(id, func(t *testing.T) {
			e, a, _, _ := serviceEnv(t)
			ctx := context.Background()
			o := find(find(`outlet: (\w+)`, block)[1]+`:\s+\{ service_pct: "(\d+)", tax_pct: "(\d+)", service_taxable: (\w+)`, spec)
			e.exec(t, `UPDATE outlets SET service_pct = $2, tax_store_pct = $3, service_taxable = $4 WHERE id = $1`, e.outlet, o[1], o[2], o[3] == "true")
			var lines []LineIn
			opt := menuoption.NewService(e.app)
			for _, m := range entry.FindAllStringSubmatch(block[:strings.Index(block, "expect:")], -1) {
				if m[3] == "" {
					lines = append(lines, line(e.item(t, "goods", m[2], "1", 50, false), m[1]))
					continue
				}
				last := &lines[len(lines)-1]
				gid, err := opt.Save(ctx, a, nil, menuoption.Input{Name: "Pilihan " + uuid.NewString()[:8], Max: 1,
					Choices: []menuoption.ChoiceInput{{Name: "Pilihan", Price: m[3], Active: true}}, ItemIDs: &[]uuid.UUID{last.ItemID}})
				if err != nil {
					t.Fatal(err)
				}
				groups, err := opt.List(ctx, a)
				if err != nil {
					t.Fatal(err)
				}
				for _, g := range groups {
					if g.ID == gid {
						last.Options = append(last.Options, g.Choices[0].ID)
					}
				}
			}
			in := Request{ApplyTax: true}
			if d := find(`\n    discount: "(\d+)"`, block); d != nil {
				in.Discount = jsonNumber(d[1])
			}
			x := find(`expect: \{ subtotal: "(\d+)", discount: "(\d+)", service: "(\d+)", tax: "(\d+)", total: "(\d+)"`, block)
			check := func(what string, got ...string) {
				t.Helper()
				for i, name := range []string{"subtotal", "diskon", "layanan", "pajak", "total"} {
					if got[i] != x[i+1]+".00" {
						t.Errorf("%s %s = %s, spec %s", what, name, got[i], x[i+1])
					}
				}
			}
			ord := e.order(t, a, lines...)
			q, err := e.svc.QuoteOrder(ctx, a, ord.ID, in)
			if err != nil {
				t.Fatal(err)
			}
			check("pratinjau", q.Quote.Subtotal, q.Quote.Discount, q.Quote.ServiceCharge, q.Quote.TaxStore, q.Quote.Total)
			b, err := e.svc.OrderBill(ctx, a, ord.ID, in)
			if err != nil {
				t.Fatal(err)
			}
			check("tagihan", b.Sale.Subtotal, b.Sale.Discount, b.Sale.ServiceCharge, b.Sale.TaxStore, b.Sale.Total)
			in.Payments = []PaymentIn{pay("cash", x[5])}
			s, _, err := e.svc.PayOrder(ctx, a, ord.ID, key(), in)
			if err != nil {
				t.Fatal(err)
			}
			check("nota", s.Subtotal, s.Discount, s.ServiceCharge, s.TaxStore, s.Total)
			if s.ServicePct != o[1]+".00" || s.ServiceTaxable != (o[3] == "true") || s.Change != "0.00" {
				t.Errorf("salinan tarif: %+v", s)
			}
		})
	}
	if ran != 4 {
		t.Fatalf("kasus spec terbaca %d, ingin 4", ran)
	}
}

// Bawaan: layanan hanya untuk makan di tempat di outlet Mode Restoran; klien lama yang tidak mengirim jenis pesanan tidak pernah kurang bayar.
func TestServiceChargeScope(t *testing.T) {
	e, a, _, teh := serviceEnv(t)
	ctx := context.Background()
	req := func(service string) Request {
		return Request{Lines: []LineIn{line(teh, "1")}, ServiceType: service, Payments: []PaymentIn{pay("cash", "8000")}}
	}
	for _, service := range []string{"", "takeaway"} {
		if s, _, err := e.svc.Create(ctx, a, key(), req(service)); err != nil || s.Total != "8000.00" || s.ServiceCharge != "0.00" || s.ServicePct != "0.00" || s.ServiceTaxable {
			t.Errorf("jenis %q: %v %+v", service, err, s)
		}
	}
	off := req("")
	off.Offline = true
	if s, _, err := e.svc.Create(ctx, a, key(), off); err != nil || s.Total != "8000.00" {
		t.Errorf("offline: %v %+v", err, s)
	}
	_, _, err := e.svc.Create(ctx, a, key(), req("dine_in"))
	fieldErr(t, err, "payments", codePaymentShort)
	in := req("dine_in")
	in.Payments = []PaymentIn{pay("cash", "8400")}
	if q, err := e.svc.Quote(ctx, a, in); err != nil || q.Total != "8400.00" || q.ServiceCharge != "400.00" {
		t.Errorf("pratinjau makan di tempat: %v %+v", err, q)
	}
	if s, _, err := e.svc.Create(ctx, a, key(), in); err != nil || s.Total != "8400.00" || s.ServiceCharge != "400.00" {
		t.Errorf("makan di tempat: %v %+v", err, s)
	}
	// Daftar pesanan terbuka memakai hitungan yang sama.
	e.order(t, a, line(teh, "1"))
	if l, err := e.svc.OpenOrders(ctx, a); err != nil || len(l) != 1 || l[0].Total != "8400.00" {
		t.Errorf("daftar pesanan: %v %+v", err, l)
	}
	e.exec(t, `UPDATE outlets SET fnb_enabled = false WHERE id = $1`, e.outlet)
	if s, _, err := e.svc.Create(ctx, a, key(), req("")); err != nil || s.Total != "8000.00" {
		t.Errorf("mode mati: %v %+v", err, s)
	}
}

// Outlet yang mengaturnya mengenakan layanan juga ke bawa pulang: pratinjau, pesanan, tagihan sementara, dan nota sama angkanya.
// Makan di tempat tidak berubah, penjualan tanpa jenis tetap nol, dan nota lama tidak ikut saat pengaturannya diubah lagi.
func TestServiceChargeTakeaway(t *testing.T) {
	e, a, _, teh := serviceEnv(t)
	ctx := context.Background()
	e.exec(t, `UPDATE outlets SET service_takeaway = true WHERE id = $1`, e.outlet)
	in := func(service, amount string) Request {
		return Request{Lines: []LineIn{line(teh, "1")}, ServiceType: service, ApplyTax: true, Payments: []PaymentIn{pay("cash", amount)}}
	}
	// 8.000 + layanan 400 + pajak 840; tanpa jenis: 8.000 + 800.
	for _, c := range []struct{ service, charge, total string }{{"takeaway", "400.00", "9240.00"}, {"dine_in", "400.00", "9240.00"}, {"", "0.00", "8800.00"}} {
		if q, err := e.svc.Quote(ctx, a, in(c.service, c.total)); err != nil || q.ServiceCharge != c.charge || q.Total != c.total {
			t.Errorf("pratinjau %q: %v %+v", c.service, err, q)
		}
		if s, _, err := e.svc.Create(ctx, a, key(), in(c.service, c.total)); err != nil || s.ServiceCharge != c.charge || s.Total != c.total {
			t.Errorf("nota %q: %v %+v", c.service, err, s)
		}
	}
	off := in("", "8800")
	off.Offline = true
	if s, _, err := e.svc.Create(ctx, a, key(), off); err != nil || s.ServiceCharge != "0.00" {
		t.Errorf("offline: %v %+v", err, s)
	}

	o, _, err := e.svc.CreateOrder(ctx, a, key(), OrderInput{ServiceType: "takeaway", Lines: []LineIn{line(teh, "1")}})
	if err != nil {
		t.Fatal(err)
	}
	bill, err := e.svc.OrderBill(ctx, a, o.ID, Request{ApplyTax: true})
	if err != nil || bill.Sale.ServiceCharge != "400.00" || bill.Sale.Total != "9240.00" {
		t.Errorf("tagihan sementara: %v %+v", err, bill)
	}
	s, _, err := e.svc.PayOrder(ctx, a, o.ID, key(), Request{ApplyTax: true, Payments: []PaymentIn{pay("cash", "9240")}})
	if err != nil || s.ServiceCharge != "400.00" || s.Total != "9240.00" {
		t.Fatalf("bayar pesanan: %v %+v", err, s)
	}
	e.exec(t, `UPDATE outlets SET service_takeaway = false WHERE id = $1`, e.outlet)
	if g, err := e.svc.Get(ctx, a, s.ID); err != nil || g.ServiceCharge != "400.00" || g.Total != "9240.00" {
		t.Errorf("nota lama: %v %+v", err, g)
	}
}

// Diskon, kupon, dan poin mengurangi dasar layanan; biaya lain di luarnya; layanan dan pajak tidak menghasilkan poin.
func TestServiceChargeWithVoucherPointsAndCosts(t *testing.T) {
	e, a, _, _ := serviceEnv(t)
	it := e.item(t, "goods", "100000", "1", 10, false)
	m := e.newMember(t, 100, true)
	e.newVoucher(t, "POT10", "amount", "10000", "", "0", "NULL", "NULL", nil, true)
	// 100.000 − 5.000 − 10.000 − 1.000 (10 poin) = 84.000; layanan 4.200; pajak 8.820; biaya lain 2.000.
	q, err := e.svc.Quote(context.Background(), a, Request{Lines: []LineIn{line(it, "1")}, ServiceType: "dine_in", Discount: "5000", VoucherCodes: []string{"POT10"},
		MemberID: &m, RedeemPoints: 10, OtherCost: "2000", ApplyTax: true})
	if err != nil || q.Discount != "16000.00" || q.ServiceCharge != "4200.00" || q.TaxStore != "8820.00" || q.Total != "99020.00" || q.PointsEarn != 8 {
		t.Fatalf("%v %+v", err, q)
	}
}

// Nota memegang tarifnya sendiri: pengaturan outlet yang berubah tidak menyentuh nota lama, editnya, maupun pembatalannya.
// Ringkasan harian, laporan per tanggal (dua jalur), per faktur, dan daftar faktur harus menunjukkan layanan yang sama.
func TestServiceChargeSnapshotAndReports(t *testing.T) {
	e, a, geprek, _ := serviceEnv(t)
	ctx := context.Background()
	in := Request{ApplyTax: true, Payments: []PaymentIn{pay("cash", "28875")}} // 25.000 + 1.250 + 2.625
	s, _, err := e.svc.PayOrder(ctx, a, e.order(t, a, line(geprek, "1")).ID, key(), in)
	if err != nil || s.Total != "28875.00" {
		t.Fatalf("bayar: %v %+v", err, s)
	}
	e.exec(t, `UPDATE outlets SET service_pct = 20, service_taxable = false WHERE id = $1`, e.outlet)
	if g, err := e.svc.Get(ctx, a, s.ID); err != nil || g.ServicePct != "5.00" || !g.ServiceTaxable || g.ServiceCharge != "1250.00" || g.Total != "28875.00" {
		t.Fatalf("nota lama: %v %+v", err, g)
	}
	day := summaryDay(t, e)
	reports := func(want, total string) {
		t.Helper()
		var sum string
		if err := e.admin.QueryRow(ctx, `SELECT service_charge::text FROM sales_daily_summary WHERE tenant_id = $1`, e.tenant).Scan(&sum); err != nil || sum != want {
			t.Errorf("ringkasan harian = %s (%v), ingin %s", sum, err, want)
		}
		svc := reportsales.NewService(e.app)
		p := reportsales.ByDateParams{From: day, To: day}
		for range 2 {
			r, err := svc.ByDate(ctx, a, p)
			if err != nil || len(r.Data) != 1 || r.Data[0].ServiceCharge != want || r.Data[0].Total != total {
				t.Errorf("per tanggal %+v: %v %+v", p, err, r.Data)
			}
			if _, err := reportsales.ToPDF(r); err != nil {
				t.Error(err)
			}
			p.MethodID = e.methodID(t, "cash").String() // jalur kedua: langsung dari tabel sales
		}
		d, err := svc.Detail(ctx, a, reportsales.DetailParams{From: day, To: day, Status: "completed"})
		if err != nil || d.Summary.ServiceCharge != want || len(d.Data) > 0 && (d.Data[0].ServiceCharge != want || d.Data[0].Sales[0].ServiceCharge != want) {
			t.Errorf("per faktur: %v %+v", err, d)
		}
		i, err := svc.Invoices(ctx, a, reportsales.InvoiceParams{From: day, To: day, Status: "completed"})
		if err != nil || i.Summary.ServiceCharge != want || len(i.Data) > 0 && i.Data[0].ServiceCharge != want {
			t.Errorf("daftar faktur: %v %+v", err, i)
		}
	}
	reports("1250.00", "28875.00")

	_, ap := e.editor(t)
	ed := EditRequest{Request: Request{Lines: []LineIn{line(geprek, "2")}, ApplyTax: true}, Reason: "tambah satu"}
	q, err := e.svc.QuoteEdit(ctx, a, s.ID, ed.Request)
	if err != nil || q.ServiceCharge != "2500.00" || q.Total != "57750.00" {
		t.Fatalf("pratinjau edit: %v %+v", err, q)
	}
	ed.Payments, ed.Approval = []PaymentIn{pay("cash", "57750")}, ap
	r, _, err := e.svc.Edit(ctx, a, s.ID, key(), ed)
	if err != nil || r.ServicePct != "5.00" || !r.ServiceTaxable || r.ServiceCharge != "2500.00" || r.Total != "57750.00" {
		t.Fatalf("edit: %v %+v", err, r)
	}
	reports("2500.00", "57750.00")
	if _, err := e.svc.Void(ctx, a, r.ID, VoidInput{Reason: "salah input", Approval: ap}); err != nil {
		t.Fatal(err)
	}
	reports("0.00", "0.00")
}

// Retur sebagian mengembalikan layanan sebanding nilai barangnya; retur terakhir menghabiskan sisanya tepat.
func TestServiceChargeReturn(t *testing.T) {
	e, a, _, _ := serviceEnv(t)
	ctx := context.Background()
	it := e.item(t, "goods", "3333", "1", 50, false)
	// 9.999 → layanan 499,95; pajak 10% × 10.498,95 = 1.049,90 (dibulatkan); total 11.548,85.
	s, _, err := e.svc.PayOrder(ctx, a, e.order(t, a, line(it, "3")).ID, key(), Request{ApplyTax: true, Payments: []PaymentIn{pay("cash", "12000")}})
	if err != nil || s.ServiceCharge != "499.95" || s.Total != "11548.85" {
		t.Fatalf("nota: %v %+v", err, s)
	}
	method := saleRefundMethod(t, e, "cash")
	var service, total decimal.Decimal
	var lastID uuid.UUID
	for i, want := range []string{"166.65", "333.30"} {
		in := saleReturnRequest(s.ID, 1, []string{"1", "2"}[i], &method)
		q, err := e.svc.QuoteSaleReturn(ctx, a, in)
		if err != nil || q.ServiceCharge != want {
			t.Fatalf("pratinjau retur ke-%d: %v %+v", i+1, err, q)
		}
		r, _, err := e.svc.CreateSaleReturn(ctx, a, key(), in)
		if err != nil || r.ServiceCharge != want || r.Lines[0].ServiceCharge != want || r.Total != q.Total {
			t.Fatalf("retur ke-%d: %v %+v", i+1, err, r)
		}
		service, total, lastID = service.Add(money(t, r.ServiceCharge)), total.Add(money(t, r.Total)), r.ID
	}
	if service.StringFixed(2) != s.ServiceCharge || total.StringFixed(2) != s.Total {
		t.Errorf("jumlah retur %s/%s, nota %s/%s", service, total, s.ServiceCharge, s.Total)
	}
	day := summaryDay(t, e)
	rep, err := returns.NewService(e.app).Invoices(ctx, a, returns.KindSale, returns.Params{From: day, To: day, OutletID: e.outlet.String()})
	if err != nil || rep.Summary.ServiceCharge != "499.95" || rep.Summary.Total != s.Total {
		t.Errorf("laporan retur: %v %+v", err, rep.Summary)
	}
	if v, err := e.svc.GetSaleReturn(ctx, a, lastID); err != nil || v.ServiceCharge != "333.30" {
		t.Errorf("detail retur: %v %+v", err, v)
	}
}

// Tagihan sementara: isi dari server (sisa setelah batal), tanpa nomor nota, dan tidak menulis apa pun.
func TestOrderBill(t *testing.T) {
	e, a, geprek, teh := serviceEnv(t)
	ctx := context.Background()
	_, ap := e.editor(t)
	m := e.table(t, a, "Meja 7")
	src, o := e.mustOrderAt(t, a, nil, line(teh, "3")), e.mustOrderAt(t, a, &m, line(geprek, "1"))
	o, err := e.svc.MergeOrder(ctx, a, src.ID, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := second(e.svc.CancelItem(ctx, a, o.ID, key(), cancelIn(*o.Quote.Lines[1].LineID, "1", "3", ap))); err != nil {
		t.Fatal(err)
	}
	audits := e.count(t, "audit_log")
	// 25.000 + 2 × 8.000 = 41.000; layanan 2.050; pajak 4.305. Pesanan asal gabungan mencetak tagihan tujuannya.
	for _, id := range []uuid.UUID{o.ID, src.ID} {
		b, err := e.svc.OrderBill(ctx, a, id, Request{ApplyTax: true})
		if err != nil {
			t.Fatal(err)
		}
		if s := b.Sale; !b.Bill || b.TableName != "Meja 7" || s.QueueNo != o.QueueNo || len(s.Lines) != 2 || s.Lines[1].Qty != "2" ||
			s.ServiceCharge != "2050.00" || s.TaxStore != "4305.00" || s.Total != "47355.00" ||
			s.DocNo != "" || s.ID != uuid.Nil || len(s.Payments) != 0 || s.Paid != "0.00" || b.Store.OutletName != "Pusat" || b.LocalTime == "" || s.CashierName != "Kasir Uji" {
			t.Errorf("tagihan: %+v", b)
		}
	}
	if e.count(t, "sales") != 0 || e.count(t, "audit_log") != audits || e.stockOf(t, geprek) != "50" {
		t.Error("tagihan sementara menulis data")
	}
	_, err = e.svc.OrderBill(ctx, a, o.ID, Request{Lines: []LineIn{line(teh, "1")}})
	fieldErr(t, err, "lines", "INVALID")
	other := e.actor(e.other)
	if _, err := e.svc.OrderBill(ctx, other, o.ID, Request{}); err == nil {
		t.Error("tenant lain mendapat tagihan")
	}
	if _, _, err := e.svc.PayOrder(ctx, a, o.ID, key(), cash("43050")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.OrderBill(ctx, a, o.ID, Request{}); !errors.Is(err, ErrOrderClosed) {
		t.Errorf("pesanan lunas: %v", err)
	}
}
