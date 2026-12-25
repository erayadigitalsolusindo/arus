package sales

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aciraba/internal/approval"
	"aciraba/internal/authz"
	"aciraba/internal/menuoption"
	"aciraba/internal/outlet"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/testdb"
)

// fnbEnv = outlet ber-Mode Restoran dengan dua menu berstok 50: harga 25.000 dan 8.000.
func fnbEnv(t *testing.T) (e *env, a authz.Actor, geprek, teh uuid.UUID) {
	t.Helper()
	e = newEnv(t)
	e.exec(t, `UPDATE outlets SET fnb_enabled = true WHERE id = $1`, e.outlet)
	return e, e.actor(e.tenant), e.item(t, "goods", "25000", "10000", 50, false), e.item(t, "goods", "8000", "2000", 50, false)
}

func (e *env) order(t *testing.T, a authz.Actor, lines ...LineIn) Order {
	t.Helper()
	o, replayed, err := e.svc.CreateOrder(context.Background(), a, key(), OrderInput{ServiceType: "dine_in", Label: "Meja Budi", Lines: lines})
	if err != nil || replayed {
		t.Fatalf("buat pesanan: %v replayed=%v", err, replayed)
	}
	return o
}

func cash(amount string) Request { return Request{Payments: []PaymentIn{pay("cash", amount)}} }

func TestOrderLifecycle(t *testing.T) {
	e, a, geprek, teh := fnbEnv(t)
	ctx := context.Background()

	k := key()
	in := OrderInput{ServiceType: "takeaway", Label: "Bu Ani", Lines: []LineIn{{ItemID: geprek, Qty: "2", Note: "tanpa sambal"}}}
	o, _, err := e.svc.CreateOrder(ctx, a, k, in)
	if err != nil || o.QueueNo != 1 || o.Status != "open" || o.ServiceType != "takeaway" || o.Label != "Bu Ani" || o.Quote.Total != "50000.00" || o.Quote.Lines[0].Note != "tanpa sambal" {
		t.Fatalf("buat: %v %+v", err, o)
	}
	if again, replayed, err := e.svc.CreateOrder(ctx, a, k, in); err != nil || !replayed || again.ID != o.ID || again.LineCount != 1 {
		t.Fatalf("kirim ulang buat: %v %v %+v", replayed, err, again)
	}
	in.Label = "Orang lain"
	if _, _, err := e.svc.CreateOrder(ctx, a, k, in); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("kunci sama isi beda: %v", err)
	}
	k = key()
	for i := range 2 {
		got, replayed, err := e.svc.AddOrderLines(ctx, a, o.ID, k, []LineIn{line(teh, "3")})
		if err != nil || replayed != (i == 1) || got.LineCount != 2 || got.Quote.Total != "74000.00" {
			t.Fatalf("tambah ke-%d: %v %v %+v", i, replayed, err, got)
		}
	}
	if e.order(t, a, line(teh, "1")).QueueNo != 2 {
		t.Error("nomor antrean berikutnya bukan 2")
	}

	// Pesanan terbuka tidak menyentuh stok, nota, atau laporan.
	if e.stockOf(t, geprek) != "50" || e.count(t, "sales") != 0 || e.count(t, "sales_daily_summary") != 0 {
		t.Fatalf("pesanan terbuka berdampak: stok %s nota %d", e.stockOf(t, geprek), e.count(t, "sales"))
	}
	// Pratinjau bayar: isian kasir ikut, item belum terkirim berada di depan dan tidak tersimpan.
	q, err := e.svc.QuoteOrder(ctx, a, o.ID, Request{Lines: []LineIn{line(teh, "1")}, ApplyTax: true})
	if err != nil || len(q.Quote.Lines) != 3 || q.Quote.Lines[0].Qty != "1" || q.Quote.Total != "91020.00" { // 82.000 + 11%
		t.Fatalf("quote: %v %+v", err, q.Quote)
	}

	_, _, err = e.svc.PayOrder(ctx, a, o.ID, key(), Request{Lines: []LineIn{line(teh, "1")}, Payments: []PaymentIn{pay("cash", "8000")}})
	fieldErr(t, err, "lines", "INVALID")
	_, _, err = e.svc.PayOrder(ctx, a, o.ID, key(), cash("50000"))
	fieldErr(t, err, "payments", codePaymentShort)
	k = key()
	s, _, err := e.svc.PayOrder(ctx, a, o.ID, k, cash("100000"))
	if err != nil || s.Total != "74000.00" || s.Change != "26000.00" || len(s.Lines) != 2 || s.Lines[0].Note != "tanpa sambal" {
		t.Fatalf("bayar: %v %+v", err, s)
	}
	if again, replayed, err := e.svc.PayOrder(ctx, a, o.ID, k, cash("100000")); err != nil || !replayed || again.ID != s.ID {
		t.Fatalf("kirim ulang bayar: %v %v", replayed, err)
	}
	if _, _, err := e.svc.PayOrder(ctx, a, o.ID, k, cash("90000")); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("kunci bayar sama isi beda: %v", err)
	}
	if e.stockOf(t, geprek) != "48" || e.stockOf(t, teh) != "47" {
		t.Fatalf("stok setelah bayar: %s %s", e.stockOf(t, geprek), e.stockOf(t, teh))
	}
	got, err := e.svc.GetOrder(ctx, a, o.ID)
	if err != nil || got.Status != "paid" || got.SaleID == nil || *got.SaleID != s.ID || got.Quote != nil {
		t.Fatalf("pesanan lunas: %v %+v", err, got)
	}
	for name, err := range map[string]error{
		"tambah": second(e.svc.AddOrderLines(ctx, a, o.ID, key(), []LineIn{line(teh, "1")})),
		"bayar":  second(e.svc.PayOrder(ctx, a, o.ID, key(), cash("74000"))),
		"batal":  first(e.svc.CancelOrder(ctx, a, o.ID, VoidInput{Reason: "salah pesan"})),
	} {
		if !errors.Is(err, ErrOrderClosed) {
			t.Errorf("%s pesanan lunas: %v", name, err)
		}
	}
	if list, err := e.svc.OpenOrders(ctx, a); err != nil || len(list) != 1 || list[0].QueueNo != 2 || list[0].LineCount != 1 {
		t.Fatalf("daftar terbuka: %v %+v", err, list)
	}
}

func first(_ Order, err error) error             { return err }
func second[T any](_ T, _ bool, err error) error { return err }

func TestOrderValidation(t *testing.T) {
	e, a, geprek, teh := fnbEnv(t)
	ctx := context.Background()
	try := func(in OrderInput) error { return second(e.svc.CreateOrder(ctx, a, key(), in)) }
	ok := OrderInput{ServiceType: "dine_in", Lines: []LineIn{line(teh, "1")}}

	bad := ok
	bad.ServiceType = "delivery"
	fieldErr(t, try(bad), "service_type", "INVALID")
	bad = ok
	bad.Lines = nil
	fieldErr(t, try(bad), "lines", "REQUIRED")
	bad.Lines = []LineIn{{ItemID: teh, Qty: "1", UnitPrice: "1"}}
	fieldErr(t, try(bad), "lines.0.unit_price", "INVALID")
	bad.Lines = []LineIn{{ItemID: teh, Qty: "1", Discount: "1"}}
	fieldErr(t, try(bad), "lines.0.discount", "INVALID")
	bad.Lines = []LineIn{line(teh, "1"), line(uuid.New(), "1")}
	fieldErr(t, try(bad), "lines.1.item_id", codeItemMissing)
	if err := second(e.svc.CreateOrder(ctx, a, "", ok)); !errors.Is(err, ErrKeyRequired) {
		t.Errorf("tanpa kunci: %v", err)
	}

	// Stok dihitung dari isi pesanan + kiriman baru; item yang sudah dipesan tidak menghalangi item lain.
	o := e.order(t, a, line(teh, "40"))
	fieldErr(t, second(e.svc.AddOrderLines(ctx, a, o.ID, key(), []LineIn{line(geprek, "1"), line(teh, "11")})), "lines.1.item_id", codeStockShort)
	e.exec(t, `UPDATE stock_balances SET qty = 1 WHERE tenant_id = $1 AND item_id = $2`, e.tenant, teh)
	if err := second(e.svc.AddOrderLines(ctx, a, o.ID, key(), []LineIn{line(geprek, "1")})); err != nil {
		t.Errorf("tambah item lain saat stok teh kurang: %v", err)
	}

	e.exec(t, `UPDATE outlets SET fnb_enabled = false WHERE id = $1`, e.outlet)
	if err := try(ok); !errors.Is(err, ErrFnbDisabled) {
		t.Errorf("outlet ritel: %v", err)
	}
}

// Pilihan yang habis (atau barang yang diarsipkan) sesudah dipesan tetap bisa dibayar dengan harga pilihan saat dipesan.
func TestOrderKeepsOrderedOptions(t *testing.T) {
	e, a, geprek, _ := fnbEnv(t)
	ctx := context.Background()
	opt := menuoption.NewService(e.app)
	if _, err := opt.Save(ctx, a, nil, menuoption.Input{Name: "Topping", Min: 1, Max: 1, Choices: []menuoption.ChoiceInput{{Name: "Keju", Price: "5000", Active: true}}, ItemIDs: &[]uuid.UUID{geprek}}); err != nil {
		t.Fatal(err)
	}
	groups, err := opt.List(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	withCheese := LineIn{ItemID: geprek, Qty: "2", Options: []uuid.UUID{groups[0].Choices[0].ID}}
	fieldErr(t, second(e.svc.CreateOrder(ctx, a, key(), OrderInput{ServiceType: "dine_in", Lines: []LineIn{line(geprek, "1")}})), "lines.0.options", menuoption.CodeRequired)
	o := e.order(t, a, withCheese)

	e.exec(t, `UPDATE option_choices SET active = false, price = 9000 WHERE tenant_id = $1`, e.tenant)
	e.exec(t, `UPDATE items SET active = false WHERE id = $1`, geprek)
	fieldErr(t, second(e.svc.AddOrderLines(ctx, a, o.ID, key(), []LineIn{withCheese})), "lines.0.item_id", codeItemMissing)
	s, _, err := e.svc.PayOrder(ctx, a, o.ID, key(), cash("60000"))
	if err != nil || s.Total != "60000.00" || s.Lines[0].UnitPrice != "30000.00" || len(s.Lines[0].Options) != 1 || s.Lines[0].Options[0].Name != "Keju" {
		t.Fatalf("bayar: %v %+v", err, s)
	}
}

// Nomor antrean unik, kunci sama serentak = satu pesanan, dua perangkat menambah serentak tidak saling menimpa.
func TestOrderConcurrentCreateAndAdd(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	const n = 8
	noErr := func(errs []error) {
		t.Helper()
		if err := errors.Join(errs...); err != nil {
			t.Fatal(err)
		}
	}
	nos, ids := make([]int, n), make([]uuid.UUID, n)
	noErr(testdb.Race(n, func(i int) error {
		o, _, err := e.svc.CreateOrder(ctx, a, key(), OrderInput{ServiceType: "dine_in", Lines: []LineIn{line(teh, "1")}})
		nos[i] = o.QueueNo
		return err
	}))
	seen := map[int]bool{}
	for _, no := range nos {
		if no < 1 || no > n || seen[no] {
			t.Fatalf("nomor antrean: %v", nos)
		}
		seen[no] = true
	}
	same := key()
	noErr(testdb.Race(n, func(i int) error {
		o, _, err := e.svc.CreateOrder(ctx, a, same, OrderInput{ServiceType: "dine_in", Lines: []LineIn{line(teh, "1")}})
		ids[i] = o.ID
		return err
	}))
	if e.count(t, "fnb_orders") != n+1 {
		t.Fatalf("pesanan %d, ingin %d", e.count(t, "fnb_orders"), n+1)
	}
	same = key()
	noErr(testdb.Race(n, func(i int) error {
		k := key()
		if i < 2 {
			k = same // dua kiriman ulang yang sama
		}
		return second(e.svc.AddOrderLines(ctx, a, ids[0], k, []LineIn{line(teh, "1")}))
	}))
	if o, err := e.svc.GetOrder(ctx, a, ids[0]); err != nil || o.LineCount != n || o.Quote.Total != "64000.00" {
		t.Fatalf("setelah tambah serentak: %v %+v", err, o)
	}
}

// Dua kasir membayar serentak (dan satu lagi menambah item) = tepat satu nota yang isinya sama dengan pesanan.
func TestOrderConcurrentPay(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	for round := range 5 {
		o := e.order(t, a, line(teh, "1"))
		errs := testdb.Race(5, func(i int) error {
			if i == 4 {
				return second(e.svc.AddOrderLines(ctx, a, o.ID, key(), []LineIn{line(teh, "1")}))
			}
			return second(e.svc.PayOrder(ctx, a, o.ID, key(), cash("100000")))
		})
		paid := 0
		for i, err := range errs {
			if err != nil && !errors.Is(err, ErrOrderClosed) {
				t.Fatalf("galat tak terduga: %v", err)
			}
			if i < 4 && err == nil {
				paid++
			}
		}
		if paid != 1 || e.count(t, "sales") != round+1 {
			t.Fatalf("berhasil bayar %d, nota %d", paid, e.count(t, "sales"))
		}
		got, err := e.svc.GetOrder(ctx, a, o.ID)
		if err != nil {
			t.Fatal(err)
		}
		if s, err := e.svc.Get(ctx, a, *got.SaleID); err != nil || len(s.Lines) != got.LineCount {
			t.Fatalf("nota %d baris, pesanan %d (%v)", len(s.Lines), got.LineCount, err)
		}
	}
	// Kunci yang sama serentak: semua mendapat nota yang sama.
	o, k := e.order(t, a, line(teh, "1")), key()
	ids := make([]uuid.UUID, 4)
	if err := errors.Join(testdb.Race(4, func(i int) error {
		s, _, err := e.svc.PayOrder(ctx, a, o.ID, k, cash("8000"))
		ids[i] = s.ID
		return err
	})...); err != nil {
		t.Fatal(err)
	}
	if ids[0] != ids[1] || ids[0] != ids[2] || ids[0] != ids[3] {
		t.Fatalf("kunci sama, nota berbeda: %v", ids)
	}
}

// Bayar yang gagal di tengah jalan membatalkan semuanya: pesanan tetap terbuka.
func TestOrderPayFailureKeepsOrderOpen(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	o := e.order(t, a, line(teh, "5"))
	e.exec(t, `UPDATE stock_balances SET qty = 1 WHERE tenant_id = $1 AND item_id = $2`, e.tenant, teh)
	var se *StockError
	if err := second(e.svc.PayOrder(ctx, a, o.ID, key(), cash("40000"))); !errors.As(err, &se) {
		t.Fatalf("stok kurang: %v", err)
	}
	if got, err := e.svc.GetOrder(ctx, a, o.ID); err != nil || got.Status != "open" || e.count(t, "sales") != 0 {
		t.Fatalf("pesanan setelah gagal bayar: %v %+v", err, got)
	}
}

// Nota diedit: pesanan mengikuti revisinya. Nota dibatalkan: pesanan tetap tertutup dan menunjuk nota batal.
func TestOrderFollowsSaleEditAndVoid(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	o := e.order(t, a, line(teh, "2"))
	s, _, err := e.svc.PayOrder(ctx, a, o.ID, key(), cash("16000"))
	if err != nil {
		t.Fatal(err)
	}
	_, ap := e.editor(t)
	rev, _, err := e.svc.Edit(ctx, a, s.ID, key(), EditRequest{Request: Request{Lines: []LineIn{line(teh, "1")}, Payments: []PaymentIn{pay("cash", "8000")}, Approval: ap}, Reason: "salah hitung"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.GetOrder(ctx, a, o.ID); err != nil || got.Status != "paid" || *got.SaleID != rev.ID {
		t.Fatalf("setelah edit: %v %+v, ingin nota %s", err, got, rev.ID)
	}
	if _, err := e.svc.Void(ctx, a, rev.ID, VoidInput{Reason: "tamu komplain", Approval: ap}); err != nil {
		t.Fatal(err)
	}
	if got, err := e.svc.GetOrder(ctx, a, o.ID); err != nil || got.Status != "paid" || *got.SaleID != rev.ID {
		t.Fatalf("setelah batal nota: %v %+v", err, got)
	}
	if err := second(e.svc.PayOrder(ctx, a, o.ID, key(), cash("16000"))); !errors.Is(err, ErrOrderClosed) {
		t.Fatalf("bayar lagi setelah nota batal: %v", err)
	}
	if e.stockOf(t, teh) != "50" {
		t.Fatalf("stok setelah batal nota: %s", e.stockOf(t, teh))
	}
}

func TestOrderCancel(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	o := e.order(t, a, line(teh, "2"))
	_, ap := e.editor(t)
	fieldErr(t, first(e.svc.CancelOrder(ctx, a, o.ID, VoidInput{Reason: " ", Approval: ap})), "reason", "REQUIRED")
	// Tanpa PIN, batal seluruh pesanan akan menjadi jalan memutar batal item.
	if err := first(e.svc.CancelOrder(ctx, a, o.ID, VoidInput{Reason: "tamu pulang"})); !errors.Is(err, approval.ErrPinRequired) {
		t.Fatalf("batal tanpa PIN: %v", err)
	}
	if err := first(e.svc.CancelOrder(ctx, a, o.ID, VoidInput{Reason: "tamu pulang", Approval: &ApprovalIn{UserID: ap.UserID, PIN: "000111"}})); !errors.Is(err, approval.ErrInvalidPin) {
		t.Fatalf("batal dengan PIN salah: %v", err)
	}
	got, err := e.svc.CancelOrder(ctx, a, o.ID, VoidInput{Reason: "tamu pulang", Approval: ap})
	if err != nil || got.Status != "cancelled" || got.CancelReason != "tamu pulang" {
		t.Fatalf("batal: %v %+v", err, got)
	}
	var raw []byte
	if err := e.admin.QueryRow(ctx, `SELECT details FROM audit_log WHERE tenant_id = $1 AND action = 'fnb_order.cancel' AND entity_id = $2 AND actor_id = $3`,
		e.tenant, o.ID.String(), e.user).Scan(&raw); err != nil {
		t.Fatalf("audit: %v", err)
	}
	var d struct {
		Reason   string
		Approver string
		Lines    []struct{ Name, Qty, Kitchen_status string }
	}
	if err := json.Unmarshal(raw, &d); err != nil || d.Reason != "tamu pulang" || d.Approver != "SpvEdit" || d.Lines[0].Kitchen_status != "new" || len(d.Lines) != 1 || d.Lines[0].Qty != "2" {
		t.Fatalf("rincian audit: %s %v", raw, err)
	}
	if err := second(e.svc.PayOrder(ctx, a, o.ID, key(), cash("16000"))); !errors.Is(err, ErrOrderClosed) {
		t.Fatalf("bayar pesanan batal: %v", err)
	}
}

// Mematikan Mode Restoran vs membuat pesanan, serentak: tidak pernah berakhir "mode mati tetapi ada pesanan terbuka".
func TestOrderBlocksDisablingFnbMode(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	outlets := outlet.NewService(e.app, authz.NewResolver(e.app))
	owner := a
	owner.Perms.All = true
	off := false
	_, ap := e.editor(t)
	disable := func() error {
		_, err := outlets.Update(ctx, owner, e.outlet, outlet.Input{Name: "Pusat", Active: true, FnbEnabled: &off})
		return err
	}
	o := e.order(t, a, line(teh, "1"))
	if err := disable(); !errors.Is(err, outlet.ErrOpenOrders) {
		t.Fatalf("matikan saat ada pesanan: %v", err)
	}
	if _, err := outlets.Update(ctx, owner, e.outlet, outlet.Input{Name: "Pusat Baru", Active: true}); err != nil {
		t.Fatalf("ubah nama saat ada pesanan: %v", err)
	}
	if err := first(e.svc.CancelOrder(ctx, a, o.ID, VoidInput{Reason: "uji selesai", Approval: ap})); err != nil {
		t.Fatal(err)
	}
	for round := range 10 {
		e.exec(t, `UPDATE outlets SET fnb_enabled = true WHERE id = $1`, e.outlet)
		var id uuid.UUID
		errs := testdb.Race(2, func(i int) error {
			if i == 0 {
				return disable()
			}
			o, _, err := e.svc.CreateOrder(ctx, a, key(), OrderInput{ServiceType: "dine_in", Lines: []LineIn{line(teh, "1")}})
			id = o.ID
			return err
		})
		if (errs[0] == nil) == (errs[1] == nil) || (errs[0] != nil && !errors.Is(errs[0], outlet.ErrOpenOrders)) || (errs[1] != nil && !errors.Is(errs[1], ErrFnbDisabled)) {
			t.Fatalf("putaran %d: matikan=%v pesan=%v", round, errs[0], errs[1])
		}
		if errs[1] == nil {
			if err := first(e.svc.CancelOrder(ctx, a, id, VoidInput{Reason: "uji selesai", Approval: ap})); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestOrderOutletAndTenantIsolation(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	o := e.order(t, a, line(teh, "1"))

	// Outlet lain di tenant yang sama, walau pemanggil juga punya akses ke outlet asal.
	branch := a
	branch.OutletID, branch.Outlets = uuid.New(), map[uuid.UUID]bool{e.outlet: true}
	e.exec(t, `INSERT INTO outlets (id, tenant_id, code, name, fnb_enabled) VALUES ($1, $2, 'cab', 'Cabang', true)`, branch.OutletID, e.tenant)
	foreign := a
	foreign.TenantID = e.other
	for name, x := range map[string]authz.Actor{"outlet lain": branch, "tenant lain": foreign} {
		for op, err := range map[string]error{
			"baca":   first(e.svc.GetOrder(ctx, x, o.ID)),
			"tambah": second(e.svc.AddOrderLines(ctx, x, o.ID, key(), []LineIn{line(teh, "1")})),
			"bayar":  second(e.svc.PayOrder(ctx, x, o.ID, key(), cash("8000"))),
			"batal":  first(e.svc.CancelOrder(ctx, x, o.ID, VoidInput{Reason: "iseng saja"})),
		} {
			if !errors.Is(err, ErrNotFound) {
				t.Errorf("%s %s: %v, ingin ErrNotFound", name, op, err)
			}
		}
		if list, err := e.svc.OpenOrders(ctx, x); err != nil || len(list) != 0 {
			t.Errorf("%s melihat daftar: %d %v", name, len(list), err)
		}
	}

	// RLS: query tanpa filter tenant tidak melihat atau menulis milik tenant lain, dan baris tidak bisa dihapus.
	for _, tbl := range []string{"fnb_order_counters", "fnb_orders", "fnb_order_batches", "fnb_order_lines"} {
		var own, other, none int
		count := func(tenant uuid.UUID, dst *int) error {
			return db.WithTenant(ctx, e.app, tenant, func(tx pgx.Tx) error { return tx.QueryRow(ctx, `SELECT count(*) FROM `+tbl).Scan(dst) })
		}
		if err := errors.Join(count(e.tenant, &own), count(e.other, &other), e.app.QueryRow(ctx, `SELECT count(*) FROM `+tbl).Scan(&none)); err != nil {
			t.Fatal(err)
		}
		if own != 1 || other != 0 || none != 0 {
			t.Errorf("%s: pemilik %d, tenant lain %d, tanpa tenant %d", tbl, own, other, none)
		}
		if err := db.WithTenant(ctx, e.app, e.tenant, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, `DELETE FROM `+tbl); return err }); err == nil {
			t.Errorf("%s: role aplikasi bisa menghapus", tbl)
		}
	}
	insert := func(asTenant, rowTenant uuid.UUID) error {
		return db.WithTenant(ctx, e.app, asTenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO fnb_orders (tenant_id, outlet_id, day, queue_no, service_type) VALUES ($1, $2, '2026-01-01', 1, 'dine_in')`, rowTenant, e.outlet)
			return err
		})
	}
	if insert(e.other, e.tenant) == nil {
		t.Error("WITH CHECK: tenant lain bisa menulis baris milik tenant ini")
	}
	if insert(e.other, e.other) == nil {
		t.Error("FK komposit: pesanan bisa menunjuk outlet tenant lain")
	}
}

// Alat pembersihan tetap jalan: nota yang ditautkan pesanan terhapus beserta pesanannya, pesanan terbuka tidak.
func TestOrderDangerClearAndOutletPurge(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	paid := e.order(t, a, line(teh, "1"))
	if err := second(e.svc.PayOrder(ctx, a, paid.ID, key(), cash("8000"))); err != nil {
		t.Fatal(err)
	}
	open := e.order(t, a, line(teh, "1"))
	if err := db.WithTenant(ctx, e.app, e.tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT danger_clear_sales($1)`, e.tenant)
		return err
	}); err != nil {
		t.Fatalf("danger_clear_sales: %v", err)
	}
	if list, err := e.svc.OpenOrders(ctx, a); err != nil || len(list) != 1 || list[0].ID != open.ID || e.count(t, "fnb_orders") != 1 || e.count(t, "sales") != 0 {
		t.Fatalf("setelah hapus transaksi: %v %+v", err, list)
	}

	// Hapus outlet dan hapus tenant menyusun urutan dari katalog FK: jalankan intinya di transaksi yang dibatalkan.
	if err := second(e.svc.PayOrder(ctx, a, open.ID, key(), cash("8000"))); err != nil {
		t.Fatal(err)
	}
	e.order(t, a, line(teh, "1"))
	tx, err := e.admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	admin := uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO platform_admins (id, email, name, password_hash) VALUES ($1, $2, 'Uji', 'x')`, []any{admin, fmt.Sprintf("%s@pa.test", admin)}},
		{`INSERT INTO outlets (tenant_id, code, name) VALUES ($1, 'waris', 'Waris')`, []any{e.tenant}},
		{`UPDATE outlets SET active = false WHERE id = $1`, []any{e.outlet}},
		{`SAVEPOINT awal`, nil},
		{`SELECT platform_outlet_purge($1, $2, $3, 'Pusat')`, []any{admin, e.tenant, e.outlet}},
		{`DO $$ BEGIN IF EXISTS (SELECT 1 FROM fnb_order_lines l JOIN tenants t ON t.id = l.tenant_id WHERE t.name = 'UJI-JUAL' AND NOT EXISTS
			(SELECT 1 FROM outlets o JOIN fnb_orders f ON f.outlet_id = o.id WHERE f.id = l.order_id)) THEN RAISE EXCEPTION 'baris yatim'; END IF; END $$`, nil},
		{`ROLLBACK TO SAVEPOINT awal`, nil},
		{`SELECT tenant_purge_core($1)`, []any{e.tenant}},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
}
