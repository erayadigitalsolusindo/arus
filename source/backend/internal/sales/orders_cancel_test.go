package sales

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aciraba/internal/approval"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/testdb"
)

func (e *env) soldOut(t *testing.T, item uuid.UUID) {
	t.Helper()
	e.exec(t, `INSERT INTO fnb_sold_out (tenant_id, outlet_id, item_id) VALUES ($1, $2, $3)`, e.tenant, e.outlet, item)
}

func TestSoldOutBlocksNewOrdersOnly(t *testing.T) {
	e, a, geprek, teh := fnbEnv(t)
	ctx := context.Background()
	o := e.order(t, a, line(teh, "1"))
	old, _, err := e.svc.Create(ctx, a, key(), Request{Lines: []LineIn{line(teh, "2")}, Payments: []PaymentIn{pay("cash", "16000")}})
	if err != nil {
		t.Fatal(err)
	}
	_, ap := e.editor(t)
	e.soldOut(t, teh)

	two := []LineIn{line(geprek, "1"), line(teh, "1")}
	sale := Request{Lines: two, Payments: []PaymentIn{pay("cash", "33000")}}
	fieldErr(t, second(e.svc.CreateOrder(ctx, a, key(), OrderInput{ServiceType: "dine_in", Lines: two})), "lines.1.item_id", codeSoldOut)
	fieldErr(t, second(e.svc.AddOrderLines(ctx, a, o.ID, key(), two)), "lines.1.item_id", codeSoldOut)
	fieldErr(t, second(e.svc.Create(ctx, a, key(), sale)), "lines.1.item_id", codeSoldOut)
	if q, err := e.svc.Quote(ctx, a, Request{Lines: two}); err != nil || q.Lines[0].Issue != "" || q.Lines[1].Issue != codeSoldOut || q.Total != "33000.00" {
		t.Errorf("quote: %v %+v", err, q)
	}
	// Nota offline: barangnya sudah diserahkan, jadi tetap tersimpan.
	sale.Offline = true
	if err := second(e.svc.Create(ctx, a, key(), sale)); err != nil {
		t.Errorf("nota offline: %v", err)
	}
	// Nota lama: baris aslinya bisa diedit, tetapi tidak bisa ditambah.
	edit := func(qty, amount string) (Sale, error) {
		s, _, err := e.svc.Edit(ctx, a, old.ID, key(), EditRequest{Request: Request{Lines: []LineIn{line(teh, qty)}, Payments: []PaymentIn{pay("cash", amount)}, Approval: ap}, Reason: "salah hitung"})
		return s, err
	}
	_, err = edit("3", "24000")
	fieldErr(t, err, "lines.0.item_id", codeSoldOut)
	if _, err := edit("1", "8000"); err != nil {
		t.Errorf("edit nota lama: %v", err)
	}
	// Yang sudah dipesan sebelum habis tetap bisa ditambah menu lain dan dibayar.
	if got, _, err := e.svc.AddOrderLines(ctx, a, o.ID, key(), []LineIn{line(geprek, "1")}); err != nil || got.Quote.Lines[1].Issue != "" {
		t.Fatalf("tambah menu lain: %v %+v", err, got)
	}
	if err := second(e.svc.PayOrder(ctx, a, o.ID, key(), cash("33000"))); err != nil {
		t.Errorf("bayar yang sudah dipesan: %v", err)
	}
	// Outlet tanpa Mode Restoran mengabaikan penanda.
	e.exec(t, `UPDATE outlets SET fnb_enabled = false WHERE id = $1`, e.outlet)
	sale.Offline = false
	if err := second(e.svc.Create(ctx, a, key(), sale)); err != nil {
		t.Errorf("outlet ritel: %v", err)
	}
}

func cancelIn(line uuid.UUID, qty, from string, ap *ApprovalIn) CancelItemInput {
	return CancelItemInput{LineID: line, Qty: json.Number(qty), FromQty: json.Number(from), Reason: "tamu berubah pikiran", Approval: ap}
}

func TestCancelItem(t *testing.T) {
	e, a, geprek, teh := fnbEnv(t)
	ctx := context.Background()
	_, ap := e.editor(t)
	price := e.approverIn(t) // penyetuju ubah harga, bukan batal
	m := e.table(t, a, "Meja 1")
	src, o := e.mustOrderAt(t, a, nil, line(teh, "3")), e.mustOrderAt(t, a, &m, line(geprek, "1"))
	o, err := e.svc.MergeOrder(ctx, a, src.ID, o.ID)
	if err != nil || o.Quote.Total != "49000.00" {
		t.Fatalf("gabung: %v %+v", err, o)
	}
	gl, tl := *o.Quote.Lines[0].LineID, *o.Quote.Lines[1].LineID
	do := func(k string, in CancelItemInput) (Order, bool, error) { return e.svc.CancelItem(ctx, a, o.ID, k, in) }

	bad := cancelIn(tl, "1", "3", ap)
	bad.Reason = " "
	fieldErr(t, second(do(key(), bad)), "reason", "REQUIRED")
	fieldErr(t, second(do(key(), cancelIn(tl, "0", "3", ap))), "qty", "INVALID")
	fieldErr(t, second(do(key(), cancelIn(tl, "4", "3", ap))), "from_qty", "INVALID")
	for name, c := range map[string]struct {
		in   CancelItemInput
		want error
	}{
		"tanpa PIN":                {cancelIn(tl, "1", "3", nil), approval.ErrPinRequired},
		"PIN salah":                {cancelIn(tl, "1", "3", &ApprovalIn{UserID: ap.UserID, PIN: "000111"}), approval.ErrInvalidPin},
		"penyetuju tanpa hak":      {cancelIn(tl, "1", "3", price), approval.ErrInvalidPin},
		"baris pesanan lain":       {cancelIn(uuid.New(), "1", "3", ap), ErrNotFound},
		"jumlah sudah berubah":     {cancelIn(tl, "1", "2", ap), ErrOrderChanged},
		"lebih besar dari sisanya": {cancelIn(tl, "5", "5", ap), ErrOrderChanged},
	} {
		if err := second(do(key(), c.in)); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, ingin %v", name, err, c.want)
		}
	}
	if err := second(do("", cancelIn(tl, "1", "3", ap))); !errors.Is(err, ErrKeyRequired) {
		t.Errorf("tanpa kunci: %v", err)
	}
	if err := second(e.svc.CancelItem(ctx, a, src.ID, key(), cancelIn(tl, "1", "3", ap))); !errors.Is(err, ErrOrderClosed) {
		t.Errorf("lewat pesanan yang sudah digabung: %v", err)
	}
	if e.count(t, "fnb_order_line_cancels") != 0 {
		t.Fatal("penolakan meninggalkan pembatalan")
	}

	// Sebagian, dari baris pesanan yang digabung; kirim ulang tidak mengurangi dua kali.
	k := key()
	for i := range 2 {
		got, replayed, err := do(k, cancelIn(tl, "1", "3", ap))
		if err != nil || replayed != (i == 1) || got.Quote.Total != "41000.00" || got.Quote.Lines[1].Qty != "2" || len(got.Cancels) != 1 {
			t.Fatalf("batal sebagian ke-%d: %v %v %+v", i, err, replayed, got)
		}
		if c := got.Cancels[0]; c.Qty != "1" || c.Reason != "tamu berubah pikiran" || c.By != "Kasir Uji" || c.ApprovedBy != "SpvEdit" {
			t.Fatalf("riwayat: %+v", c)
		}
	}
	if err := second(do(k, cancelIn(tl, "2", "3", ap))); !errors.Is(err, ErrKeyMismatch) {
		t.Errorf("kunci sama isi beda: %v", err)
	}
	var raw []byte
	if err := e.admin.QueryRow(ctx, `SELECT details FROM audit_log WHERE tenant_id = $1 AND action = 'fnb_order.item_cancel' AND entity_id = $2 AND actor_id = $3`, e.tenant, o.ID.String(), e.user).Scan(&raw); err != nil {
		t.Fatalf("audit: %v", err)
	}
	var d map[string]any
	if err := json.Unmarshal(raw, &d); err != nil || d["approver"] != "SpvEdit" || d["reason"] != "tamu berubah pikiran" || d["qty"] != "1" || d["from_qty"] != "3" || d["kitchen_status"] != "new" || d["name"] == "" || d["order_cancelled"] != false {
		t.Errorf("rincian audit: %s", raw)
	}

	// Seluruh baris: hilang dari hitungan, riwayat tetap; kiriman berikutnya tidak bentrok nomor.
	if got, _, err := do(key(), cancelIn(gl, "1", "1", ap)); err != nil || got.LineCount != 1 || got.Quote.Total != "16000.00" || len(got.Cancels) != 2 || *got.Quote.Lines[0].LineID != tl {
		t.Fatalf("batal sebaris: %v %+v", err, got)
	}
	if list, err := e.svc.OpenOrders(ctx, a); err != nil || list[0].Total != "16000.00" || list[0].LineCount != 1 {
		t.Fatalf("daftar: %v %+v", err, list)
	}
	if got, _, err := e.svc.AddOrderLines(ctx, a, o.ID, key(), []LineIn{line(teh, "1")}); err != nil || got.Quote.Total != "24000.00" {
		t.Fatalf("tambah setelah batal: %v %+v", err, got)
	}
	k = key()
	for i := range 2 {
		s, replayed, err := e.svc.PayOrder(ctx, a, o.ID, k, cash("24000"))
		if err != nil || replayed != (i == 1) || s.Total != "24000.00" || len(s.Lines) != 2 {
			t.Fatalf("bayar ke-%d: %v %+v", i, err, s)
		}
	}
	if e.stockOf(t, geprek) != "50" || e.stockOf(t, teh) != "47" {
		t.Errorf("stok: %s %s", e.stockOf(t, geprek), e.stockOf(t, teh))
	}
	if got, err := e.svc.GetOrder(ctx, a, o.ID); err != nil || got.Status != "paid" || len(got.Cancels) != 2 {
		t.Errorf("riwayat pesanan lunas: %v %+v", err, got)
	}
	if err := second(do(key(), cancelIn(tl, "1", "2", ap))); !errors.Is(err, ErrOrderClosed) {
		t.Errorf("batal setelah lunas: %v", err)
	}
}

// Item terakhir batal = pesanan batal: tidak ada nota nol dan mejanya kosong lagi.
func TestCancelLastItemClosesOrder(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	_, ap := e.editor(t)
	m := e.table(t, a, "Meja 1")
	o := e.mustOrderAt(t, a, &m, line(teh, "2"))
	k, in := key(), cancelIn(*o.Quote.Lines[0].LineID, "2", "2", ap)
	for i := range 2 {
		got, replayed, err := e.svc.CancelItem(ctx, a, o.ID, k, in)
		if err != nil || replayed != (i == 1) || got.Status != "cancelled" || got.CancelReason != in.Reason || got.LineCount != 0 || len(got.Cancels) != 1 {
			t.Fatalf("batal item terakhir ke-%d: %v %+v", i, err, got)
		}
	}
	if err := second(e.svc.PayOrder(ctx, a, o.ID, key(), cash("16000"))); !errors.Is(err, ErrOrderClosed) {
		t.Errorf("bayar pesanan kosong: %v", err)
	}
	e.mustOrderAt(t, a, &m, line(teh, "1"))
}

// Sisa yang tidak bisa dicatat di stok (qty dasar lebih dari 3 desimal) ditolak, karena pesanannya tidak akan bisa dibayar.
func TestCancelItemKeepsOrderPayable(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	_, ap := e.editor(t)
	half := uuid.New()
	e.exec(t, `INSERT INTO units (id, tenant_id, name) VALUES ($1, $2, 'Setengah')`, half, e.tenant)
	e.exec(t, `INSERT INTO item_units (tenant_id, item_id, unit_id, factor, position) VALUES ($1, $2, $3, 0.5, 1)`, e.tenant, teh, half)
	o := e.order(t, a, LineIn{ItemID: teh, UnitID: &half, Qty: "2"})
	l := *o.Quote.Lines[0].LineID
	fieldErr(t, second(e.svc.CancelItem(ctx, a, o.ID, key(), cancelIn(l, "0.001", "2", ap))), "qty", "INVALID")
	if got, _, err := e.svc.CancelItem(ctx, a, o.ID, key(), cancelIn(l, "1", "2", ap)); err != nil || got.Quote.Lines[0].Qty != "1" {
		t.Fatalf("batal setengah porsi: %v %+v", err, got)
	}
}

func TestCancelItemRaces(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	_, ap := e.editor(t)
	e.exec(t, `UPDATE stock_balances SET qty = 1000 WHERE tenant_id = $1 AND item_id = $2`, e.tenant, teh)
	allowed := func(name string, errs []error, ok ...error) (won int) {
		t.Helper()
		for _, err := range errs {
			if err == nil {
				won++
			} else if !slices.ContainsFunc(ok, func(x error) bool { return errors.Is(err, x) }) {
				t.Fatalf("%s: galat tak terduga: %v", name, err)
			}
		}
		return won
	}
	for range 5 {
		// Empat perangkat membatalkan 1 dari 3 yang sama: hanya satu yang berlaku.
		o := e.order(t, a, line(teh, "3"))
		l := *o.Quote.Lines[0].LineID
		if won := allowed("item sama", testdb.Race(4, func(int) error { return second(e.svc.CancelItem(ctx, a, o.ID, key(), cancelIn(l, "1", "3", ap))) }), ErrOrderChanged); won != 1 {
			t.Fatalf("batal item sama: berhasil %d", won)
		}
		// Kunci yang sama serentak: semua mendapat jawaban, berkurang sekali.
		k := key()
		if err := errors.Join(testdb.Race(3, func(int) error { return second(e.svc.CancelItem(ctx, a, o.ID, k, cancelIn(l, "1", "2", ap))) })...); err != nil {
			t.Fatal(err)
		}
		if got, err := e.svc.GetOrder(ctx, a, o.ID); err != nil || got.Quote.Lines[0].Qty != "1" {
			t.Fatalf("sisa: %v %+v", err, got)
		}

		// Batal vs bayar: nota memuat persis yang tidak batal.
		o = e.order(t, a, line(teh, "3"), line(teh, "1"))
		l = *o.Quote.Lines[0].LineID
		var s Sale
		errs := testdb.Race(2, func(i int) (err error) {
			if i == 0 {
				return second(e.svc.CancelItem(ctx, a, o.ID, key(), cancelIn(l, "2", "3", ap)))
			}
			s, _, err = e.svc.PayOrder(ctx, a, o.ID, key(), cash("32000"))
			return err
		})
		allowed("batal vs bayar", errs[:1], ErrOrderClosed)
		want := "32000.00"
		if errs[0] == nil {
			want = "16000.00"
		}
		if errs[1] != nil || s.Total != want {
			t.Fatalf("batal=%v bayar=%v total %s, ingin %s", errs[0], errs[1], s.Total, want)
		}

		// Batal vs gabung: batalnya berlaku di pesanan gabungan, atau ditolak dan tidak ada yang berkurang.
		x, y := e.order(t, a, line(teh, "3")), e.order(t, a, line(teh, "1"))
		l = *x.Quote.Lines[0].LineID
		errs = testdb.Race(2, func(i int) error {
			if i == 0 {
				return second(e.svc.CancelItem(ctx, a, x.ID, key(), cancelIn(l, "2", "3", ap)))
			}
			return first(e.svc.MergeOrder(ctx, a, x.ID, y.ID))
		})
		allowed("batal vs gabung", errs[:1], ErrOrderClosed)
		if got, err := e.svc.GetOrder(ctx, a, y.ID); err != nil || errs[1] != nil || got.Quote.Total != want2(errs[0]) {
			t.Fatalf("batal=%v gabung=%v: %v %+v", errs[0], errs[1], err, got)
		}
	}
}

func want2(cancel error) string {
	if cancel == nil {
		return "16000.00"
	}
	return "32000.00"
}

func TestCancelItemIsolationAndPurge(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	_, ap := e.editor(t)
	o := e.order(t, a, line(teh, "2"))
	l := *o.Quote.Lines[0].LineID
	foreign, branch := a, a
	foreign.TenantID = e.other
	branch.OutletID = uuid.New()
	e.exec(t, `INSERT INTO outlets (id, tenant_id, code, name, fnb_enabled) VALUES ($1, $2, 'cab', 'Cabang', true)`, branch.OutletID, e.tenant)
	if err := second(e.svc.CancelItem(ctx, foreign, o.ID, key(), cancelIn(l, "1", "2", ap))); !errors.Is(err, ErrNotFound) {
		t.Errorf("tenant lain: %v", err)
	}
	if err := second(e.svc.CancelItem(ctx, branch, o.ID, key(), cancelIn(l, "1", "2", ap))); !errors.Is(err, ErrNotFound) {
		t.Errorf("outlet lain: %v", err)
	}
	if err := second(e.svc.CancelItem(ctx, a, o.ID, key(), cancelIn(l, "1", "2", ap))); err != nil {
		t.Fatal(err)
	}
	e.soldOut(t, teh)

	as := func(tenant uuid.UUID, sql string, args ...any) error {
		return db.WithTenant(ctx, e.app, tenant, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, sql, args...); return err })
	}
	for tenant, want := range map[uuid.UUID]int{e.tenant: 1, e.other: 0} {
		var n int
		if err := db.WithTenant(ctx, e.app, tenant, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM fnb_order_line_cancels`).Scan(&n)
		}); err != nil || n != want {
			t.Errorf("terlihat %d, ingin %d (%v)", n, want, err)
		}
	}
	const ins = `INSERT INTO fnb_order_line_cancels (tenant_id, line_id, qty, reason, idempotency_key, request_hash, approved_by) VALUES ($1, $2, 1, 'x', 'kunci-uji', 'x', $3)`
	for name, err := range map[string]error{
		"menulis untuk tenant lain": as(e.other, ins, e.tenant, l, ap.UserID),
		"menunjuk baris orang lain": as(e.other, ins, e.other, l, ap.UserID),
		"mengubah pembatalan":       as(e.tenant, `UPDATE fnb_order_line_cancels SET qty = 9`),
		"menghapus pembatalan":      as(e.tenant, `DELETE FROM fnb_order_line_cancels`),
	} {
		if err == nil {
			t.Errorf("DB menerima: %s", name)
		}
	}

	// Alat pembersihan tetap jalan dengan pembatalan dan penanda habis.
	if err := second(e.svc.PayOrder(ctx, a, o.ID, key(), cash("8000"))); err != nil {
		t.Fatal(err)
	}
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
		{`INSERT INTO platform_admins (id, email, name, password_hash) VALUES ($1::uuid, $1::uuid || '@pa.test', 'Uji', 'x')`, []any{admin}},
		{`UPDATE outlets SET active = false WHERE id = $1`, []any{e.outlet}},
		{`SAVEPOINT awal`, nil},
		{`SELECT platform_outlet_purge($1, $2, $3, 'Pusat')`, []any{admin, e.tenant, e.outlet}},
		{`ROLLBACK TO SAVEPOINT awal`, nil},
		{`SELECT tenant_purge_core($1)`, []any{e.tenant}},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	_ = tx.Rollback(ctx)
	if err := as(e.tenant, `SELECT danger_clear_sales($1)`, e.tenant); err != nil || e.count(t, "fnb_order_line_cancels") != 0 {
		t.Errorf("danger_clear_sales: %v", err)
	}
}
