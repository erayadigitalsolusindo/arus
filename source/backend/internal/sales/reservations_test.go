package sales

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"aciraba/internal/authz"
	"aciraba/internal/outlet"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/testdb"
	"aciraba/internal/shift"
)

// dpEnv = outlet restoran (layanan 5% kena pajak 10%) dengan kasir yang shift-nya terbuka dan penyetuju ber-PIN.
type dpEnv struct {
	*env
	a           authz.Actor
	geprek, teh uuid.UUID
	ap          *ApprovalIn
	shifts      *shift.Service
}

func newDPEnv(t *testing.T) dpEnv {
	t.Helper()
	e, a, geprek, teh := serviceEnv(t)
	_, ap := e.editor(t)
	d := dpEnv{env: e, a: a, geprek: geprek, teh: teh, ap: ap, shifts: shift.NewService(e.app, e.svc.approvals)}
	e.svc.WithShiftGuard(shift.Guard)
	d.openShift(t)
	return d
}

func (d dpEnv) openShift(t *testing.T) {
	t.Helper()
	if _, err := d.shifts.Open(context.Background(), d.a, shift.OpenInput{OpeningCash: "0"}); err != nil {
		t.Fatal(err)
	}
}

// drawer = uang tunai yang seharusnya ada di laci menurut rekap shift berjalan.
func (d dpEnv) drawer(t *testing.T) string {
	t.Helper()
	sh, err := d.shifts.Current(context.Background(), d.a)
	if err != nil || sh == nil {
		t.Fatalf("shift berjalan: %v", err)
	}
	for _, c := range sh.Counts {
		if c.Kind == "reservation" {
			t.Errorf("DP dihitung sebagai uang laci: %+v", c)
		}
		if c.Kind == "cash" {
			return whole(c.Expected)
		}
	}
	return "0"
}

// closeShift menutup shift dengan uang yang persis seperti rekapnya, lalu membuka shift baru.
func (d dpEnv) closeShift(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	sh, err := d.shifts.Current(ctx, d.a)
	if err != nil {
		t.Fatal(err)
	}
	var in shift.CloseInput
	for _, c := range sh.Counts {
		in.Counts = append(in.Counts, shift.CountIn{MethodID: c.MethodID, Counted: json.Number(c.Expected)})
	}
	if _, err := d.shifts.Close(ctx, d.a, sh.ID, key(), in); err != nil {
		t.Fatal(err)
	}
	d.openShift(t)
}

func at(d time.Duration) string {
	loc, _ := time.LoadLocation("Asia/Jakarta")
	return time.Now().In(loc).Add(d).Format(dayTimeLayout)
}

// book membuat reservasi untuk sekarang, dengan DP tunai bila dp tidak kosong.
func (d dpEnv) book(t *testing.T, name string, table *uuid.UUID, dp string) Reservation {
	t.Helper()
	ctx := context.Background()
	r, _, err := d.svc.CreateReservation(ctx, d.a, key(), ReservationInput{Name: name, Phone: "0812-3456-7890", Guests: 4, At: at(0), TableID: table})
	if err != nil {
		t.Fatal(err)
	}
	if dp != "" {
		if r, _, err = d.svc.ReceiveDeposit(ctx, d.a, r.ID, key(), ReceiveInput{Amount: json.Number(dp), MethodID: d.methodID(t, "cash")}); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// seat = tamu datang, lalu memesan.
func (d dpEnv) seat(t *testing.T, r Reservation, lines ...LineIn) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	r, err := d.svc.ArriveReservation(ctx, d.a, r.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) > 0 {
		if _, _, err := d.svc.AddOrderLines(ctx, d.a, *r.OrderID, key(), lines); err != nil {
			t.Fatal(err)
		}
	}
	return *r.OrderID
}

func (d dpEnv) reservation(t *testing.T, id uuid.UUID) Reservation {
	t.Helper()
	day, err := d.svc.Reservations(context.Background(), d.a, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range append(day.Data, day.Unsettled...) {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("reservasi %s tidak ada di daftar", id)
	return Reservation{}
}

func (d dpEnv) settle(r uuid.UUID, outcome string, method uuid.UUID) error {
	return second(d.svc.SettleReservation(context.Background(), d.a, r, key(), SettleInput{Outcome: outcome, MethodID: method, Approval: d.ap}))
}

// ledgerOK: setiap saldo sama dengan jumlah geraknya dan tidak ada yang negatif; total uang masuk = keluar + dipakai + sisa.
func (d dpEnv) ledgerOK(t *testing.T) {
	t.Helper()
	if n := d.scalar(t, `SELECT count(*) FROM (SELECT balance_after, sum(amount) OVER (PARTITION BY reservation_id ORDER BY id) AS run FROM fnb_deposit_movements WHERE tenant_id = $1) x
		WHERE run <> balance_after OR run < 0`, d.tenant); n != "0" {
		t.Errorf("%s baris ledger DP tidak cocok", n)
	}
	if a, b := d.scalar(t, `SELECT coalesce(-sum(amount), 0) FROM fnb_deposit_movements WHERE tenant_id = $1 AND kind IN ('USE', 'RETURN')`, d.tenant),
		d.scalar(t, `SELECT coalesce(sum(p.amount), 0) FROM sale_payments p JOIN sales s ON s.id = p.sale_id WHERE p.tenant_id = $1 AND p.method = 'reservation' AND s.status = 'completed'`, d.tenant); money(t, a).Cmp(money(t, b)) != 0 {
		t.Errorf("DP terpakai di ledger %s, di nota %s", a, b)
	}
}

// Kasus R09a–R10b dibaca langsung dari berkas spec yang disetujui.
func TestReservationDepositSpec(t *testing.T) {
	raw, err := os.ReadFile("../../../tests/spec/restaurant_bill.yaml")
	if err != nil {
		t.Fatal(err)
	}
	spec := strings.ReplaceAll(string(raw), "\r\n", "\n")
	one := func(t *testing.T, pattern, s string) []string {
		t.Helper()
		m := regexp.MustCompile(pattern).FindStringSubmatch(s)
		if m == nil {
			t.Fatalf("pola %q tidak ada di spec", pattern)
		}
		return m
	}
	ran := map[string]bool{}
	for _, block := range strings.Split(spec, "\n  - id: ")[1:] {
		id := strings.TrimSpace(strings.SplitN(block, "\n", 2)[0])
		if !strings.HasPrefix(id, "R09") && !strings.HasPrefix(id, "R10") {
			continue
		}
		ran[id] = true
		t.Run(id, func(t *testing.T) {
			d := newDPEnv(t)
			ctx := context.Background()
			res := d.book(t, "Bu Rina", nil, one(t, `deposit: \{ method: cash, amount: "(\d+)" \}`, block)[1])
			if got, want := d.drawer(t), one(t, `expect_shift_cash: \{ deposit: "(\d+)"`, block)[1]; got != want {
				t.Errorf("shift saat DP diterima %s, spec %s", got, want)
			}
			d.closeShift(t)

			if strings.HasPrefix(id, "R10") {
				d.exec(t, `UPDATE outlets SET fnb_dp_policy = $2 WHERE id = $1`, d.outlet, one(t, `cancel: (refund|forfeit)`, block)[1])
				if err := d.settle(res.ID, "cancelled", d.methodID(t, "cash")); err != nil {
					t.Fatal(err)
				}
				if got, want := d.drawer(t), one(t, `cancel: "(-?\d+)" \}`, block)[1]; got != want {
					t.Errorf("shift saat batal %s, spec %s", got, want)
				}
				x := one(t, `expect_books: \{ sales: "(\d+)", other_income: "(\d+)" \}`, block)
				if got := d.salesTotal(t); got != x[1] {
					t.Errorf("penjualan %s, spec %s", got, x[1])
				}
				if got := whole(d.scalar(t, `SELECT coalesce(-sum(amount), 0) FROM fnb_deposit_movements WHERE tenant_id = $1 AND kind = 'FORFEIT'`, d.tenant)); got != x[2] {
					t.Errorf("pendapatan lain %s, spec %s", got, x[2])
				}
				if r := d.reservation(t, res.ID); r.Status != "cancelled" || r.Deposit != "0.00" {
					t.Errorf("reservasi sesudah batal: %+v", r)
				}
				return
			}

			o := one(t, one(t, `outlet: (\w+)`, block)[1]+`:\s+\{ service_pct: "(\d+)", tax_pct: "(\d+)", service_taxable: (\w+)`, spec)
			d.exec(t, `UPDATE outlets SET service_pct = $2, tax_store_pct = $3, service_taxable = $4 WHERE id = $1`, d.outlet, o[1], o[2], o[3] == "true")
			var lines []LineIn
			for _, m := range regexp.MustCompile(`\{ name: [^,\n]+, qty: (\d+), unit_price: "(\d+)" \}`).FindAllStringSubmatch(block, -1) {
				lines = append(lines, line(d.item(t, "goods", m[2], "1", 50, false), m[1]))
			}
			order := d.seat(t, res, lines...)
			in := Request{ApplyTax: true}
			if m := regexp.MustCompile(`\n    discount: "(\d+)"`).FindStringSubmatch(block); m != nil {
				in.Discount = json.Number(m[1])
			}
			x := one(t, `expect: \{ subtotal: "(\d+)", discount: "(\d+)", service: "(\d+)", tax: "(\d+)", total: "(\d+)"`, block)
			st := one(t, `settle: \{ method: cash, received: "(\d+)", expect_due: "(\d+)"(?:, expect_change: "(\d+)")?(?:, expect_refund: "(\d+)")? \}`, block)
			q, err := d.svc.QuoteOrder(ctx, d.a, order, in)
			if err != nil {
				t.Fatal(err)
			}
			due := decimal.Max(decimal.Zero, money(t, q.Quote.Total).Sub(money(t, q.Deposit)))
			if q.Paid != "" || due.String() != st[2] {
				t.Errorf("ditagih %s (paid %q), spec %s", due, q.Paid, st[2])
			}
			if b, err := d.svc.OrderBill(ctx, d.a, order, in); err != nil || b.Sale.Total != x[5]+".00" || b.Deposit != q.Deposit {
				t.Errorf("tagihan sementara: %v %s DP %s", err, b.Sale.Total, b.Deposit)
			}
			if st[1] != "0" {
				in.Payments = []PaymentIn{pay("cash", st[1])}
			}
			s, _, err := d.svc.PayOrder(ctx, d.a, order, key(), in)
			if err != nil {
				t.Fatal(err)
			}
			for i, got := range []string{s.Subtotal, s.Discount, s.ServiceCharge, s.TaxStore, s.Total} {
				if whole(got) != x[i+1] {
					t.Errorf("nota %d = %s, spec %s", i, got, x[i+1])
				}
			}
			orZero := func(s string) string {
				if s == "" {
					return "0"
				}
				return whole(s)
			}
			if whole(s.Change) != orZero(st[3]) || orZero(s.DepositRefund) != orZero(st[4]) {
				t.Errorf("kembalian %s (spec %s), DP kembali %q (spec %s)", s.Change, st[3], s.DepositRefund, st[4])
			}
			if got, want := d.drawer(t), one(t, `settle: "(-?\d+)" \}`, block)[1]; got != want {
				t.Errorf("shift saat makan %s, spec %s", got, want)
			}
			if r := d.reservation(t, res.ID); r.Deposit != "0.00" || r.OrderStatus != "paid" {
				t.Errorf("reservasi sesudah lunas: %+v", r)
			}
			if got := d.scalar(t, `SELECT sum(amount_net) FROM sales_daily_method_summary WHERE tenant_id = $1`, d.tenant); money(t, got).LessThan(money(t, x[5])) {
				t.Errorf("rekap per metode %s kurang dari total %s", got, x[5])
			}
			d.ledgerOK(t)
		})
	}
	if len(ran) != 4 {
		t.Fatalf("kasus spec terbaca %v", ran)
	}
}

// Contoh keputusan pengguna: DP 100.000, dua tagihan @57.750 → pertama bayar 0, sisa DP 42.250, kedua bayar 15.500.
func TestDepositCutsFirstSplitBill(t *testing.T) {
	d := newDPEnv(t)
	ctx := context.Background()
	res := d.book(t, "Pak Budi", nil, "100000")
	id := d.seat(t, res, line(d.item(t, "goods", "50000", "1", 50, false), "2"))
	s := d.split(t, d.a, id, func(in *SplitInput) { even("A", "B")(in); in.ApplyTax = true })
	if s.Deposit != "100000.00" || billOf(t, s, "A").Total.Total != "57750.00" || s.Paid != "0.00" {
		t.Fatalf("pembagian: %+v", s)
	}
	first, _, err := d.svc.PaySplit(ctx, d.a, id, key(), SplitPayInput{Rev: billOf(t, s, "A").Rev})
	if err != nil || first.DepositRefund != "" || first.Change != "0.00" {
		t.Fatalf("tagihan pertama tanpa uang: %v %+v", err, first)
	}
	if s, err = d.svc.GetSplit(ctx, d.a, id); err != nil || s.Deposit != "42250.00" || s.Remaining != "57750.00" {
		t.Fatalf("sisa DP: %v %+v", err, s)
	}
	list, err := d.svc.OpenOrders(ctx, d.a)
	if err != nil || list[0].Paid != "57750.00" || list[0].Deposit != "42250.00" {
		t.Fatalf("daftar: %v %+v", err, list)
	}
	b := billOf(t, s, "B")
	_, _, err = d.svc.PaySplit(ctx, d.a, id, key(), payRev(b.Rev, "15499"))
	fieldErr(t, err, "payments", codePaymentShort)
	if _, _, err := d.svc.PaySplit(ctx, d.a, id, key(), payRev(b.Rev, "15500")); err != nil {
		t.Fatal(err)
	}
	if got := d.drawer(t); got != "115500" {
		t.Errorf("laci %s, ingin 115500 (DP 100.000 + 15.500)", got)
	}
	// Nota pertama batal sesudah pesanan selesai: DP-nya kembali ke reservasi dan dikembalikan ke tamu, walau aturan outlet hangus.
	d.exec(t, `UPDATE outlets SET fnb_dp_policy = 'forfeit' WHERE id = $1`, d.outlet)
	if err := second2(d.svc.Void(ctx, d.a, first.ID, VoidInput{Reason: "salah tagih", Approval: d.ap})); err != nil {
		t.Fatal(err)
	}
	if r := d.reservation(t, res.ID); r.Deposit != "57750.00" || r.Settle != "refund" {
		t.Fatalf("DP sesudah nota batal: %+v", r)
	}
	if err := d.settle(res.ID, "", d.methodID(t, "cash")); err != nil {
		t.Fatal(err)
	}
	if err := d.settle(res.ID, "", d.methodID(t, "cash")); !errors.Is(err, ErrReservationClosed) {
		t.Errorf("dikembalikan dua kali: %v", err)
	}
	if got := d.drawer(t); got != "57750" {
		t.Errorf("laci akhir %s, ingin 57750", got)
	}
	d.ledgerOK(t)
}

// Nota ber-DP yang batal selama pesanannya terbuka: tagihan berikutnya memakai DP itu lagi, tidak dua kali. Edit ditolak.
func TestDepositAfterVoidEditReturn(t *testing.T) {
	d := newDPEnv(t)
	ctx := context.Background()
	res := d.book(t, "Tamu", nil, "20000")
	id := d.seat(t, res, line(d.teh, "2"))
	s := d.split(t, d.a, id, even("A", "B")) // @8.400
	a := billOf(t, s, "A")
	n, _, err := d.svc.PaySplit(ctx, d.a, id, key(), SplitPayInput{Rev: a.Rev})
	if err != nil {
		t.Fatal(err)
	}
	if err := second2(d.svc.Void(ctx, d.a, n.ID, VoidInput{Reason: "salah tagih", Approval: d.ap})); err != nil {
		t.Fatal(err)
	}
	if err := d.settle(res.ID, "", d.methodID(t, "cash")); !errors.Is(err, ErrDepositInUse) {
		t.Fatalf("DP pesanan terbuka dikembalikan: %v", err)
	}
	if o, err := d.svc.GetOrder(ctx, d.a, id); err != nil || o.Deposit != "20000.00" || o.Paid != "" {
		t.Fatalf("sesudah batal: %v %+v", err, o)
	}
	// Kasir lama (mis. ARUS Mobile yang belum diperbarui) menagih penuh: kelebihannya menjadi kembalian, uangnya tetap benar.
	sale, _, err := d.svc.PayOrder(ctx, d.a, id, key(), cash("16800"))
	if err != nil || sale.Change != "16800.00" || sale.DepositRefund != "3200.00" {
		t.Fatalf("bayar penuh: %v %+v", err, sale)
	}
	if got := d.drawer(t); got != "16800" {
		t.Errorf("laci %s, ingin 16800", got)
	}
	_, _, err = d.svc.Edit(ctx, d.a, sale.ID, key(), EditRequest{Request: Request{Lines: []LineIn{line(d.teh, "1")}, Payments: []PaymentIn{pay("cash", "8000")}, Approval: d.ap}, Reason: "salah input"})
	if !errors.Is(err, ErrSaleDeposit) {
		t.Errorf("edit nota ber-DP: %v", err)
	}
	// Klien tidak boleh memasang DP sendiri.
	m := d.methodID(t, "reservation")
	_, _, err = d.svc.Create(ctx, d.a, key(), Request{Lines: []LineIn{line(d.teh, "1")}, Payments: []PaymentIn{{MethodID: &m, Amount: "8000"}}})
	fieldErr(t, err, "payments.0.method_id", "INVALID")
	d.ledgerOK(t)
}

// DP mengikuti pesanan yang dipindah dan digabung (dua-duanya ber-DP), dan tidak hilang saat pesanannya batal.
func TestDepositFollowsMoveMergeCancel(t *testing.T) {
	d := newDPEnv(t)
	ctx := context.Background()
	m1, m2, m3 := d.table(t, d.a, "1"), d.table(t, d.a, "2"), d.table(t, d.a, "3")
	r1, r2 := d.book(t, "Satu", &m1, "10000"), d.book(t, "Dua", &m2, "15000")
	o1, o2 := d.seat(t, r1, line(d.teh, "1")), d.seat(t, r2)
	if _, _, err := d.svc.PayOrder(ctx, d.a, o2, key(), Request{}); err == nil {
		t.Error("pesanan tanpa item bisa dibayar")
	}
	if _, err := d.svc.MoveOrder(ctx, d.a, o1, m3); err != nil {
		t.Fatal(err)
	}
	o, err := d.svc.MergeOrder(ctx, d.a, o1, o2)
	if err != nil || o.Deposit != "25000.00" || o.Paid != "" || o.LineCount != 1 {
		t.Fatalf("gabung: %v %+v", err, o)
	}
	if err := second2(d.svc.CancelOrder(ctx, d.a, o2, VoidInput{Reason: "tamu pulang", Approval: d.ap})); err != nil {
		t.Fatal(err)
	}
	if err := d.settle(r1.ID, "", d.methodID(t, "cash")); err != nil { // aturan bawaan: dikembalikan
		t.Fatal(err)
	}
	d.exec(t, `UPDATE outlets SET fnb_dp_policy = 'forfeit' WHERE id = $1`, d.outlet)
	if r := d.reservation(t, r2.ID); r.Settle != "forfeit" || r.Deposit != "15000.00" {
		t.Fatalf("DP pesanan batal: %+v", r)
	}
	if err := d.settle(r2.ID, "", uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if got := d.drawer(t); got != "15000" {
		t.Errorf("laci %s, ingin 15000", got)
	}
	d.ledgerOK(t)
}

func TestReservedTable(t *testing.T) {
	d := newDPEnv(t)
	ctx := context.Background()
	m1, m2 := d.table(t, d.a, "1"), d.table(t, d.a, "2")
	book := func(name, when string, table uuid.UUID) (Reservation, error) {
		r, _, err := d.svc.CreateReservation(ctx, d.a, key(), ReservationInput{Name: name, Guests: 2, At: when, TableID: &table})
		return r, err
	}
	soon, err := book("Segera", at(30*time.Minute), m1)
	if err != nil || !soon.Held {
		t.Fatalf("reservasi 30 menit lagi: %v %+v", err, soon)
	}
	if _, err := book("Bentrok", at(2*time.Hour), m1); !errors.Is(err, ErrReservationConflict) {
		t.Errorf("1,5 jam sesudahnya: %v", err)
	}
	later, err := book("Nanti", at(3*time.Hour), m1)
	if err != nil || later.Held {
		t.Fatalf("2,5 jam sesudahnya: %v %+v", err, later)
	}
	if _, err := book("Lampau", at(-2*time.Hour), m2); err == nil {
		t.Error("reservasi di masa lalu diterima")
	}
	open := func(table uuid.UUID) error {
		return second(d.svc.CreateOrder(ctx, d.a, key(), OrderInput{ServiceType: "dine_in", Lines: []LineIn{line(d.teh, "1")}, TableID: &table}))
	}
	if err := open(m1); !errors.Is(err, ErrTableReserved) {
		t.Errorf("meja yang ditahan dipakai tamu lain: %v", err)
	}
	// Terlambat lebih dari satu jam: meja bebas lagi tanpa ada yang menutup reservasinya, dan tamunya masih bisa datang ke meja lain.
	d.exec(t, `UPDATE fnb_reservations SET reserved_at = now() - interval '61 minutes' WHERE id = $1`, soon.ID)
	if err := open(m1); err != nil {
		t.Errorf("reservasi yang lewat masih mengunci meja: %v", err)
	}
	if _, err := d.svc.ArriveReservation(ctx, d.a, soon.ID, nil); !errors.Is(err, ErrTableOccupied) {
		t.Errorf("mejanya sudah dipakai: %v", err)
	}
	r, err := d.svc.ArriveReservation(ctx, d.a, soon.ID, &m2)
	if err != nil || r.Status != "arrived" || r.TableName != "2" || r.OrderID == nil {
		t.Fatalf("datang ke meja pengganti: %v %+v", err, r)
	}
	if again, err := d.svc.ArriveReservation(ctx, d.a, soon.ID, nil); err != nil || *again.OrderID != *r.OrderID {
		t.Errorf("datang dua kali membuka pesanan kedua: %v", err)
	}
	if _, err := d.svc.UpdateReservation(ctx, d.a, soon.ID, ReservationInput{Name: "X", Guests: 1, At: at(0)}); !errors.Is(err, ErrReservationClosed) {
		t.Errorf("ubah yang sudah datang: %v", err)
	}
	if up, err := d.svc.UpdateReservation(ctx, d.a, later.ID, ReservationInput{Name: "Nanti Sekali", Phone: "081234567890", Guests: 6, At: later.At, TableID: &m1}); err != nil || up.Guests != 6 {
		t.Errorf("ubah: %v %+v", err, up)
	}
	// Nomor telepon tidak masuk audit.
	if n := d.scalar(t, `SELECT count(*) FROM audit_log WHERE tenant_id = $1 AND details::text LIKE '%81234567890%'`, d.tenant); n != "0" {
		t.Errorf("%s audit memuat nomor telepon", n)
	}
	if err := d.settle(later.ID, "no_show", uuid.Nil); err != nil {
		t.Errorf("tidak datang tanpa DP: %v", err)
	}
}

func TestDepositIdempotentAndGuarded(t *testing.T) {
	d := newDPEnv(t)
	ctx := context.Background()
	k, in := key(), ReservationInput{Name: "Tamu", Guests: 2, At: at(0)}
	r, _, err := d.svc.CreateReservation(ctx, d.a, k, in)
	if err != nil {
		t.Fatal(err)
	}
	if again, replayed, err := d.svc.CreateReservation(ctx, d.a, k, in); err != nil || !replayed || again.ID != r.ID {
		t.Errorf("kirim ulang reservasi: %v %v", replayed, err)
	}
	k = key()
	dp := ReceiveInput{Amount: "50000", MethodID: d.methodID(t, "cash")}
	errs := testdb.Race(4, func(int) error { return second(d.svc.ReceiveDeposit(ctx, d.a, r.ID, k, dp)) })
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	if got := d.reservation(t, r.ID); got.Deposit != "50000.00" || len(got.Moves) != 1 {
		t.Fatalf("DP kiriman ganda: %+v", got)
	}
	dp.Amount = "60000"
	if err := second(d.svc.ReceiveDeposit(ctx, d.a, r.ID, k, dp)); !errors.Is(err, ErrKeyMismatch) {
		t.Errorf("kunci sama isi beda: %v", err)
	}
	era := uuid.New()
	d.exec(t, `INSERT INTO payment_methods (id, tenant_id, name, kind) VALUES ($1, $2, 'QRIS EraPay', 'debit')`, era, d.tenant)
	d.exec(t, `INSERT INTO erapay_methods (tenant_id, method_id) VALUES ($1, $2)`, d.tenant, era)
	for name, m := range map[string]uuid.UUID{"erapay": era, "deposit": d.methodID(t, "deposit"), "dp": d.methodID(t, "reservation")} {
		err := second(d.svc.ReceiveDeposit(ctx, d.a, r.ID, key(), ReceiveInput{Amount: "1000", MethodID: m, RefNo: "x"}))
		var fe FieldErrors
		if !errors.As(err, &fe) || fe["method_id"] != "INVALID" {
			t.Errorf("DP lewat %s: %v", name, err)
		}
	}
	if err := second(d.svc.SettleReservation(ctx, d.a, r.ID, key(), SettleInput{Outcome: "cancelled", MethodID: d.methodID(t, "cash")})); err == nil {
		t.Error("DP dikembalikan tanpa PIN")
	}
	if d.reservation(t, r.ID).Status != "booked" {
		t.Error("penolakan PIN meninggalkan reservasi batal")
	}
	other := d.a
	other.UserID = d.person(t, "Kasir2", `{"sales_orders":["view","create"]}`, true).UserID
	dp.Amount = "1000"
	if err := second(d.svc.ReceiveDeposit(ctx, other, r.ID, key(), dp)); !errors.Is(err, shift.ErrRequired) {
		t.Errorf("DP tanpa shift: %v", err)
	}
	d.ledgerOK(t)
}

// Balapan uang: setiap pasangan hanya boleh berakhir di keadaan yang konsisten.
func TestDepositRaces(t *testing.T) {
	d := newDPEnv(t)
	ctx := context.Background()
	cashM := d.methodID(t, "cash")
	for range 5 {
		// Dua kasir melunasi pesanan yang sama: DP hanya terpakai sekali.
		r := d.book(t, "A", nil, "5000")
		o := d.seat(t, r, line(d.teh, "1")) // 8.400
		errs := testdb.Race(2, func(int) error { return second(d.svc.PayOrder(ctx, d.a, o, key(), cash("3400"))) })
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("dua pelunasan: %v", errs)
		}
		// Terima DP vs batal: DP tidak pernah menempel ke reservasi yang sudah batal.
		r = d.book(t, "B", nil, "")
		errs = testdb.Race(2, func(i int) error {
			if i == 0 {
				return second(d.svc.ReceiveDeposit(ctx, d.a, r.ID, key(), ReceiveInput{Amount: "5000", MethodID: cashM}))
			}
			return d.settle(r.ID, "cancelled", cashM)
		})
		got := d.reservation(t, r.ID)
		if errs[1] != nil || got.Status != "cancelled" || got.Deposit != "0.00" || (errs[0] != nil && !errors.Is(errs[0], ErrReservationClosed)) {
			t.Fatalf("terima vs batal: %v %+v", errs, got)
		}
		// Kembalikan vs tamu datang lalu bayar.
		r = d.book(t, "C", nil, "8400")
		errs = testdb.Race(2, func(i int) error {
			if i == 0 {
				return d.settle(r.ID, "cancelled", cashM)
			}
			_, err := d.svc.ArriveReservation(ctx, d.a, r.ID, nil)
			return err
		})
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("kembalikan vs datang: %v", errs)
		}
		if errs[1] == nil {
			o := *d.reservation(t, r.ID).OrderID
			if err := second(d.svc.AddOrderLines(ctx, d.a, o, key(), []LineIn{line(d.teh, "1")})); err != nil {
				t.Fatal(err)
			}
			errs = testdb.Race(2, func(i int) error {
				if i == 0 {
					return d.settle(r.ID, "", cashM)
				}
				return second(d.svc.PayOrder(ctx, d.a, o, key(), Request{}))
			})
			if errs[0] == nil || errs[1] != nil {
				t.Fatalf("kembalikan vs pakai: %v", errs)
			}
		}
		// Dua tagihan split serentak dengan satu DP: tepat satu yang memakainya penuh.
		r = d.book(t, "D", nil, "8400")
		o = d.seat(t, r, line(d.teh, "2"))
		s := d.split(t, d.a, o, even("X", "Y"))
		revs := []string{billOf(t, s, "X").Rev, billOf(t, s, "Y").Rev}
		errs = testdb.Race(2, func(i int) error {
			return second(d.svc.PaySplit(ctx, d.a, o, key(), SplitPayInput{Rev: revs[i]}))
		})
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("dua tagihan satu DP: %v", errs)
		}
		if s, err := d.svc.GetSplit(ctx, d.a, o); err != nil || s.Deposit != "" || s.Remaining != "8400.00" {
			t.Fatalf("sesudahnya: %v %+v", err, s)
		}
		if err := second(d.svc.PayOrder(ctx, d.a, o, key(), cash("8400"))); !errors.Is(err, ErrOrderPartlyPaid) {
			t.Fatal(err)
		}
		// Batal nota ber-DP vs bayar tagihan berikutnya: tanpa deadlock, DP yang kembali tidak hilang dan tidak dobel.
		r = d.book(t, "F", nil, "8400")
		o = d.seat(t, r, line(d.teh, "2"))
		s = d.split(t, d.a, o, even("X", "Y"))
		x, _, err := d.svc.PaySplit(ctx, d.a, o, key(), SplitPayInput{Rev: billOf(t, s, "X").Rev})
		if err != nil {
			t.Fatal(err)
		}
		if s, err = d.svc.GetSplit(ctx, d.a, o); err != nil {
			t.Fatal(err)
		}
		errs = testdb.Race(2, func(i int) error {
			if i == 0 {
				return second2(d.svc.Void(ctx, d.a, x.ID, VoidInput{Reason: "salah tagih", Approval: d.ap}))
			}
			return second(d.svc.PaySplit(ctx, d.a, o, key(), payRev(billOf(t, s, "Y").Rev, "8400")))
		})
		if errs[0] != nil || (errs[1] != nil && !errors.Is(errs[1], ErrOrderChanged)) {
			t.Fatalf("batal vs bayar: %v", errs)
		}
		// Tutup shift vs terima DP: DP masuk rekap yang dibekukan, atau ditolak karena shift sudah tutup.
		r = d.book(t, "E", nil, "")
		sh, err := d.shifts.Current(ctx, d.a)
		if err != nil {
			t.Fatal(err)
		}
		var in shift.CloseInput
		for _, c := range sh.Counts {
			in.Counts = append(in.Counts, shift.CountIn{MethodID: c.MethodID, Counted: json.Number(c.Expected)})
		}
		errs = testdb.Race(2, func(i int) error {
			if i == 0 {
				return second(d.svc.ReceiveDeposit(ctx, d.a, r.ID, key(), ReceiveInput{Amount: "7000", MethodID: cashM}))
			}
			return second2(d.shifts.Close(ctx, d.a, sh.ID, key(), in))
		})
		switch {
		case errs[1] == nil && errors.Is(errs[0], shift.ErrRequired):
			d.openShift(t)
		case errs[0] == nil && errs[1] != nil: // rekap berubah: tutup ditolak, kasir menghitung ulang
			if got := d.drawer(t); got != whole(money(t, sh.ExpectedTotal).Add(decimal.NewFromInt(7000)).StringFixed(2)) {
				t.Fatalf("laci %s sesudah DP, sebelumnya %s", got, sh.ExpectedTotal)
			}
			d.closeShift(t)
		default:
			t.Fatalf("tutup shift vs DP: %v", errs)
		}
	}
	// Uang semua shift (yang sudah tutup dan yang berjalan) = uang DP masuk/keluar + pembayaran tunai nota.
	flows := d.scalar(t, `SELECT coalesce(sum(amount) FILTER (WHERE method = 'cash'), 0) + (SELECT coalesce(sum(p.amount - s.change), 0) FROM sales s JOIN sale_payments p ON p.sale_id = s.id
		WHERE s.tenant_id = $1 AND s.status = 'completed' AND p.method = 'cash') FROM fnb_deposit_movements WHERE tenant_id = $1`, d.tenant)
	closed := d.scalar(t, `SELECT coalesce(sum(sales + flows), 0) FROM cash_shift_counts WHERE tenant_id = $1 AND kind = 'cash'`, d.tenant)
	if got := money(t, closed).Add(money(t, d.drawer(t))); !got.Equal(money(t, flows)) {
		t.Errorf("uang di semua shift %s, uang yang bergerak %s", got, flows)
	}
	d.ledgerOK(t)
}

// Mode Restoran tidak bisa mati selama ada DP belum selesai, juga saat keduanya terjadi serentak.
func TestDepositBlocksDisablingFnbMode(t *testing.T) {
	d := newDPEnv(t)
	ctx := context.Background()
	outlets := outlet.NewService(d.app, authz.NewResolver(d.app))
	owner, off := d.a, false
	owner.Perms.All = true
	disable := func() error {
		_, err := outlets.Update(ctx, owner, d.outlet, outlet.Input{Name: "Pusat", Active: true, FnbEnabled: &off, FnbDpPolicy: outlet.DpForfeit})
		return err
	}
	for round := range 8 {
		d.exec(t, `UPDATE outlets SET fnb_enabled = true WHERE id = $1`, d.outlet)
		r := d.book(t, "Tamu", nil, "")
		errs := testdb.Race(2, func(i int) error {
			if i == 0 {
				return disable()
			}
			return second(d.svc.ReceiveDeposit(ctx, d.a, r.ID, key(), ReceiveInput{Amount: "5000", MethodID: d.methodID(t, "cash")}))
		})
		if (errs[0] == nil) == (errs[1] == nil) || (errs[0] != nil && !errors.Is(errs[0], outlet.ErrOpenDeposits)) || (errs[1] != nil && !errors.Is(errs[1], ErrFnbDisabled)) {
			t.Fatalf("putaran %d: matikan=%v dp=%v", round, errs[0], errs[1])
		}
		if errs[1] == nil {
			if err := d.settle(r.ID, "no_show", d.methodID(t, "cash")); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Klien lama yang tidak mengirim aturan DP tidak mengubahnya.
	d.exec(t, `UPDATE outlets SET fnb_enabled = true, fnb_dp_policy = 'forfeit' WHERE id = $1`, d.outlet)
	if o, err := outlets.Update(ctx, owner, d.outlet, outlet.Input{Name: "Pusat", Active: true}); err != nil || o.FnbDpPolicy != outlet.DpForfeit {
		t.Errorf("aturan DP berubah sendiri: %v %+v", err, o)
	}
}

// Pelayan lewat HTTP: mencatat, menerima tamu, dan membatalkan reservasi tanpa DP; uang DP hanya kasir. Kode galat meja dipesan sendiri.
func TestWaiterReservationsWithoutMoney(t *testing.T) {
	d := newDPEnv(t)
	waiter := d.person(t, "Pelayan", `{"waiter":["view"]}`, true)
	cashier := d.person(t, "Kasir", `{"sales_orders":["view","create"]}`, true)
	d.exec(t, `INSERT INTO cash_shifts (tenant_id, outlet_id, user_id, doc_no, opening_cash, opened_at) VALUES ($1, $2, $3, 'SHF-UJI', 0, now())`, d.tenant, d.outlet, cashier.UserID)
	tokens := pauth.NewTokenIssuer("rahasia-uji-rahasia-uji-rahasia-uji-123")
	var logs bytes.Buffer
	h, r := NewHandler(d.svc, authz.NewResolver(d.app), tokens, slog.New(slog.NewTextHandler(io.MultiWriter(&logs), nil))), chi.NewRouter()
	h.OrderRoutes(r)
	h.ReservationRoutes(r)
	call := func(a authz.Actor, method, path string, body any, want int, code string) (out Reservation) {
		t.Helper()
		tok, err := tokens.Issue(a.UserID.String(), d.tenant.String(), d.outlet.String(), a.Name, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key())
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != want || (code != "" && !strings.Contains(rec.Body.String(), `"`+code+`"`)) {
			t.Fatalf("%s %s oleh %s: %d %s, ingin %d %s", method, path, a.Name, rec.Code, rec.Body, want, code)
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	type m = map[string]any
	table := d.table(t, d.a, "7")
	res := call(waiter, "POST", "/reservations/", m{"name": "Bu Ani", "phone": "081234567890", "guests": 3, "at": at(0), "table_id": table}, 201, "")
	id := "/reservations/" + res.ID.String()
	call(waiter, "POST", "/orders/", m{"service_type": "dine_in", "table_id": table, "lines": []m{{"item_id": d.teh, "qty": 1}}}, 409, "TABLE_RESERVED")
	call(waiter, "PUT", id, m{"name": "Bu Ani", "guests": 5, "at": res.At, "table_id": table}, 201, "")
	dp := m{"amount": "10000", "method_id": d.methodID(t, "cash")}
	call(waiter, "POST", id+"/deposit", dp, 403, "")
	call(cashier, "POST", id+"/deposit", dp, 201, "")
	call(waiter, "POST", id+"/settle", m{"outcome": "cancelled", "method_id": d.methodID(t, "cash"), "approval": d.ap}, 403, "DEPOSIT_CASHIER_ONLY")
	if got := call(waiter, "POST", id+"/arrive", m{}, 201, ""); got.OrderID == nil || got.Deposit != "10000.00" {
		t.Fatalf("tamu datang: %+v", got)
	}
	call(cashier, "POST", id+"/settle", m{"method_id": d.methodID(t, "cash"), "approval": d.ap}, 409, "DEPOSIT_IN_USE")
	free := call(waiter, "POST", "/reservations/", m{"name": "Batal", "guests": 1, "at": at(0)}, 201, "")
	call(waiter, "POST", "/reservations/"+free.ID.String()+"/settle", m{"outcome": "cancelled"}, 201, "")
	if strings.Contains(logs.String(), "81234567890") {
		t.Error("nomor telepon tamu masuk log")
	}
}

// RLS, tabel hanya-tambah, dan semua jalur hapus data (outlet, tenant, zona berbahaya).
func TestReservationIsolationAndPurge(t *testing.T) {
	d := newDPEnv(t)
	ctx := context.Background()
	r := d.book(t, "Tamu", nil, "100000")
	o := d.seat(t, r, line(d.teh, "1"))
	if err := second(d.svc.PayOrder(ctx, d.a, o, key(), Request{})); err != nil {
		t.Fatal(err)
	}
	booked := d.book(t, "Besok", nil, "5000")

	foreign := d.actor(d.other)
	if err := second2(d.svc.ArriveReservation(ctx, foreign, r.ID, nil)); err == nil {
		t.Error("reservasi tenant lain bisa diubah")
	}
	as := func(tenant uuid.UUID, sql string, args ...any) error {
		return db.WithTenant(ctx, d.app, tenant, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, sql, args...); return err })
	}
	for _, table := range []string{"fnb_reservations", "fnb_deposit_movements"} {
		var n int
		if err := db.WithTenant(ctx, d.app, d.other, func(tx pgx.Tx) error { return tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n) }); err != nil || n != 0 {
			t.Errorf("%s: tenant lain melihat %d baris (%v)", table, n, err)
		}
		if err := as(d.tenant, `DELETE FROM `+table); err == nil {
			t.Errorf("%s bisa dihapus aplikasi", table)
		}
	}
	const res = `INSERT INTO fnb_reservations (tenant_id, outlet_id, name, guests, reserved_at, idempotency_key, request_hash) VALUES ($1, $2, 'X', 1, now(), $3, '')`
	const mov = `INSERT INTO fnb_deposit_movements (tenant_id, outlet_id, reservation_id, kind, amount, balance_after, sale_id) VALUES ($1, $2, $3, 'RETURN', 1, 1, gen_random_uuid())`
	for name, err := range map[string]error{
		"reservasi untuk tenant lain": as(d.other, res, d.tenant, d.outlet, key()),
		"reservasi di outlet asing":   as(d.other, res, d.other, d.outlet, key()),
		"DP untuk tenant lain":        as(d.other, mov, d.tenant, d.outlet, r.ID),
		"DP menunjuk reservasi asing": as(d.other, mov, d.other, d.outlet, r.ID),
		"mengubah riwayat DP":         as(d.tenant, `UPDATE fnb_deposit_movements SET amount = 1`),
		"saldo DP negatif":            as(d.tenant, `INSERT INTO fnb_deposit_movements (tenant_id, outlet_id, reservation_id, kind, amount, balance_after, shift_id) SELECT tenant_id, outlet_id, reservation_id, 'FORFEIT', -1, -1, shift_id FROM fnb_deposit_movements LIMIT 1`),
		"DP masuk tanpa shift":        as(d.tenant, `INSERT INTO fnb_deposit_movements (tenant_id, outlet_id, reservation_id, kind, amount, balance_after, method, method_id) SELECT tenant_id, outlet_id, reservation_id, 'RECEIVE', 1, 1, method, method_id FROM fnb_deposit_movements WHERE method_id IS NOT NULL LIMIT 1`),
	} {
		if err == nil {
			t.Errorf("DB menerima: %s", name)
		}
	}

	tx, err := d.admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	admin := uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO platform_admins (id, email, name, password_hash) VALUES ($1, $2, 'Uji', 'x')`, []any{admin, admin.String() + "@pa.test"}},
		{`INSERT INTO outlets (tenant_id, code, name) VALUES ($1, 'waris', 'Waris')`, []any{d.tenant}},
		{`UPDATE outlets SET active = false WHERE id = $1`, []any{d.outlet}},
		{`SAVEPOINT awal`, nil},
		{`SELECT platform_outlet_purge($1, $2, $3, 'Pusat')`, []any{admin, d.tenant, d.outlet}},
		{`ROLLBACK TO SAVEPOINT awal`, nil},
		{`SELECT tenant_purge_core($1)`, []any{d.tenant}},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.args...); err != nil {
			t.Errorf("%s: %v", q.sql, err)
			break
		}
	}
	_ = tx.Rollback(ctx)

	if err := as(d.tenant, `SELECT danger_reset_payment_methods($1)`, d.tenant); err != nil {
		t.Fatalf("danger_reset_payment_methods: %v", err)
	}
	if n := d.count(t, "fnb_deposit_movements"); n != 0 {
		t.Errorf("sisa %d gerak DP", n)
	}
	if got := d.reservation(t, booked.ID); got.Status != "booked" || got.Deposit != "0.00" || d.count(t, "fnb_reservations") != 1 {
		t.Errorf("reservasi yang belum datang: %+v", got)
	}
	if n := d.scalar(t, `SELECT count(*) FROM payment_methods WHERE tenant_id = $1 AND kind = 'reservation' AND name = 'DP Reservasi'`, d.tenant); n != "1" {
		t.Error("nama metode DP rusak sesudah reset")
	}
}
