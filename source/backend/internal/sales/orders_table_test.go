package sales

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aciraba/internal/authz"
	"aciraba/internal/outlet"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/testdb"
)

func (e *env) table(t *testing.T, a authz.Actor, name string) uuid.UUID {
	t.Helper()
	tb, err := outlet.NewService(e.app, authz.NewResolver(e.app)).SaveTable(context.Background(), a, nil, outlet.TableInput{Name: name, Area: "Teras"})
	if err != nil {
		t.Fatal(err)
	}
	return tb.ID
}

func (e *env) orderAt(a authz.Actor, k string, table *uuid.UUID, lines ...LineIn) (Order, bool, error) {
	return e.svc.CreateOrder(context.Background(), a, k, OrderInput{ServiceType: "dine_in", TableID: table, Lines: lines})
}

func (e *env) mustOrderAt(t *testing.T, a authz.Actor, table *uuid.UUID, lines ...LineIn) Order {
	t.Helper()
	o, _, err := e.orderAt(a, key(), table, lines...)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestOrderTable(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	m1, m2 := e.table(t, a, "Meja 1"), e.table(t, a, "Meja 2")
	tables := outlet.NewService(e.app, authz.NewResolver(e.app))

	k := key()
	o, _, err := e.orderAt(a, k, &m1, line(teh, "2"))
	if err != nil || o.TableID == nil || *o.TableID != m1 || o.TableName != "Meja 1" {
		t.Fatalf("buat di meja: %v %+v", err, o)
	}
	if again, replayed, err := e.orderAt(a, k, &m1, line(teh, "2")); err != nil || !replayed || again.ID != o.ID {
		t.Fatalf("kirim ulang di meja yang sama: %v %v", replayed, err)
	}
	if err := second(e.orderAt(a, k, &m2, line(teh, "2"))); !errors.Is(err, ErrKeyMismatch) {
		t.Errorf("kunci sama meja beda: %v", err)
	}
	if err := second(e.orderAt(a, key(), &m1, line(teh, "1"))); !errors.Is(err, ErrTableOccupied) {
		t.Errorf("meja terisi: %v", err)
	}
	unknown := uuid.New()
	if err := second(e.orderAt(a, key(), &unknown, line(teh, "1"))); !errors.Is(err, ErrTableUnavailable) {
		t.Errorf("meja tidak ada: %v", err)
	}
	fieldErr(t, second(e.svc.CreateOrder(ctx, a, key(), OrderInput{ServiceType: "takeaway", TableID: &m2, Lines: []LineIn{line(teh, "1")}})), "table_id", "INVALID")

	// Daftar = sumber status meja: meja dan total berjalan yang sama dengan isi pesanannya.
	list, err := e.svc.OpenOrders(ctx, a)
	if err != nil || len(list) != 1 || list[0].TableID == nil || *list[0].TableID != m1 || list[0].TableName != "Meja 1" || list[0].Total != "16000.00" || list[0].Total != o.Quote.Total {
		t.Fatalf("daftar: %v %+v", err, list)
	}

	// Pindah, diulang, dan pindah ke meja yang tidak bisa dipakai.
	for i := range 2 {
		if got, err := e.svc.MoveOrder(ctx, a, o.ID, m2); err != nil || *got.TableID != m2 || got.LineCount != 1 {
			t.Fatalf("pindah ke-%d: %v %+v", i, err, got)
		}
	}
	var n int
	var from, to string
	if err := e.admin.QueryRow(ctx, `SELECT count(*), min(details->>'from'), min(details->>'to') FROM audit_log WHERE tenant_id = $1 AND action = 'fnb_order.move'`, e.tenant).Scan(&n, &from, &to); err != nil || n != 1 || from != "Meja 1" || to != "Meja 2" {
		t.Errorf("audit pindah: %d %q→%q %v", n, from, to, err)
	}
	if _, err := tables.SaveTable(ctx, a, &m2, outlet.TableInput{Name: "Meja 2"}); !errors.Is(err, outlet.ErrTableOccupied) {
		t.Errorf("arsipkan meja terisi: %v", err)
	}
	if _, err := tables.SaveTable(ctx, a, &m1, outlet.TableInput{Name: "Meja 1"}); err != nil {
		t.Errorf("arsipkan meja kosong: %v", err)
	}
	if err := first(e.svc.MoveOrder(ctx, a, o.ID, m1)); !errors.Is(err, ErrTableUnavailable) {
		t.Errorf("pindah ke meja arsip: %v", err)
	}
	if err := second(e.orderAt(a, key(), &m1, line(teh, "1"))); !errors.Is(err, ErrTableUnavailable) {
		t.Errorf("pesan di meja arsip: %v", err)
	}
	out, _, err := e.svc.CreateOrder(ctx, a, key(), OrderInput{ServiceType: "takeaway", Lines: []LineIn{line(teh, "1")}})
	if err != nil {
		t.Fatal(err)
	}
	fieldErr(t, first(e.svc.MoveOrder(ctx, a, out.ID, m2)), "table_id", "INVALID")

	// Dibayar = meja kosong lagi; pesanan lunas tidak bisa dipindah.
	if err := second(e.svc.PayOrder(ctx, a, o.ID, key(), cash("16000"))); err != nil {
		t.Fatal(err)
	}
	e.mustOrderAt(t, a, &m2, line(teh, "1"))
	if err := first(e.svc.MoveOrder(ctx, a, o.ID, m2)); !errors.Is(err, ErrOrderClosed) {
		t.Errorf("pindah pesanan lunas: %v", err)
	}
}

// Gabung berantai C→B→A: semua item tertagih sekali di A, baris dan kirimannya tidak berubah, meja asal kosong.
func TestOrderMerge(t *testing.T) {
	e, a, geprek, teh := fnbEnv(t)
	ctx := context.Background()
	m1, m2 := e.table(t, a, "Meja 1"), e.table(t, a, "Meja 2")
	oa, ob, oc := e.mustOrderAt(t, a, &m1, line(teh, "1")), e.mustOrderAt(t, a, &m2, line(geprek, "1")), e.mustOrderAt(t, a, nil, line(teh, "2"))
	addKey := key()
	if err := second(e.svc.AddOrderLines(ctx, a, oc.ID, addKey, []LineIn{line(teh, "3")})); err != nil {
		t.Fatal(err)
	}
	lineIDs := func() (ids []string) {
		rows, err := e.admin.Query(ctx, `SELECT order_id || '/' || batch_no || '/' || id FROM fnb_order_lines WHERE tenant_id = $1 ORDER BY 1`, e.tenant)
		if err != nil {
			t.Fatal(err)
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}
	before := lineIDs()

	fieldErr(t, first(e.svc.MergeOrder(ctx, a, oa.ID, oa.ID)), "into", "INVALID")
	if err := first(e.svc.MergeOrder(ctx, a, oa.ID, uuid.New())); !errors.Is(err, ErrNotFound) {
		t.Errorf("tujuan tidak ada: %v", err)
	}
	for i := range 2 { // kedua kalinya = kirim ulang
		if got, err := e.svc.MergeOrder(ctx, a, oc.ID, ob.ID); err != nil || got.ID != ob.ID || got.LineCount != 3 || got.Quote.Total != "65000.00" {
			t.Fatalf("gabung C→B ke-%d: %v %+v", i, err, got)
		}
	}
	got, err := e.svc.MergeOrder(ctx, a, ob.ID, oa.ID)
	if err != nil || got.LineCount != 4 || got.Quote.Total != "73000.00" || *got.TableID != m1 {
		t.Fatalf("gabung B→A: %v %+v", err, got)
	}
	if !slices.Equal(before, lineIDs()) {
		t.Error("baris pesanan berubah saat digabung")
	}
	src, err := e.svc.GetOrder(ctx, a, ob.ID)
	if err != nil || src.Status != "merged" || src.MergedInto == nil || *src.MergedInto != oa.ID || src.Quote != nil {
		t.Fatalf("pesanan asal: %v %+v", err, src)
	}
	for name, err := range map[string]error{
		"tambah":       second(e.svc.AddOrderLines(ctx, a, ob.ID, key(), []LineIn{line(teh, "1")})),
		"bayar":        second(e.svc.PayOrder(ctx, a, ob.ID, key(), cash("100000"))),
		"batal":        first(e.svc.CancelOrder(ctx, a, ob.ID, VoidInput{Reason: "salah pesan"})),
		"pindah":       first(e.svc.MoveOrder(ctx, a, ob.ID, m2)),
		"gabung balik": first(e.svc.MergeOrder(ctx, a, oa.ID, ob.ID)),
	} {
		if !errors.Is(err, ErrOrderClosed) {
			t.Errorf("%s pesanan yang sudah digabung: %v", name, err)
		}
	}
	// Kiriman lama yang jawabannya hilang: dikirim ulang setelah digabung, tidak menambah item.
	if o, replayed, err := e.svc.AddOrderLines(ctx, a, oc.ID, addKey, []LineIn{line(teh, "3")}); err != nil || !replayed || o.Status != "merged" {
		t.Fatalf("kirim ulang tambah setelah gabung: %v %v %+v", replayed, err, o)
	}
	var n int
	if err := e.admin.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE tenant_id = $1 AND action = 'fnb_order.merge' AND jsonb_array_length(details->'lines') > 0`, e.tenant).Scan(&n); err != nil || n != 2 {
		t.Errorf("audit gabung = %d (%v), ingin 2", n, err)
	}
	e.mustOrderAt(t, a, &m2, line(teh, "1")) // meja asal kosong lagi
	if list, err := e.svc.OpenOrders(ctx, a); err != nil || len(list) != 2 || list[0].ID != oa.ID || list[0].Total != "73000.00" || list[0].LineCount != 4 {
		t.Fatalf("daftar: %v %+v", err, list)
	}

	// Setelah digabung pesanan tujuan tetap bisa ditambah, lalu dibayar (dan bayarnya dikirim ulang) sekali.
	if o, _, err := e.svc.AddOrderLines(ctx, a, oa.ID, key(), []LineIn{line(teh, "1")}); err != nil || o.LineCount != 5 {
		t.Fatalf("tambah setelah gabung: %v %+v", err, o)
	}
	k := key()
	var ids [2]uuid.UUID
	for i := range ids {
		s, replayed, err := e.svc.PayOrder(ctx, a, oa.ID, k, cash("81000"))
		if err != nil || replayed != (i == 1) || s.Total != "81000.00" || len(s.Lines) != 5 {
			t.Fatalf("bayar ke-%d: %v %v %+v", i, replayed, err, s)
		}
		ids[i] = s.ID
	}
	if ids[0] != ids[1] || e.stockOf(t, teh) != "43" || e.stockOf(t, geprek) != "49" {
		t.Fatalf("nota %v, stok teh %s geprek %s", ids, e.stockOf(t, teh), e.stockOf(t, geprek))
	}

	// Alat pembersihan: bagian yang digabung ikut terhapus bersama pesanan lunasnya, pesanan terbuka tetap.
	if err := db.WithTenant(ctx, e.app, e.tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT danger_clear_sales($1)`, e.tenant)
		return err
	}); err != nil {
		t.Fatalf("danger_clear_sales: %v", err)
	}
	if n := e.count(t, "fnb_orders"); n != 1 {
		t.Errorf("sisa pesanan %d, ingin 1", n)
	}
}

// Dua perangkat membuka meja yang sama = satu pesanan; kunci yang sama = semuanya mendapat pesanan itu.
func TestTableConcurrentOpen(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	m := e.table(t, a, "Meja 1")
	won := 0
	for _, err := range testdb.Race(6, func(int) error { return second(e.orderAt(a, key(), &m, line(teh, "1"))) }) {
		if err == nil {
			won++
		} else if !errors.Is(err, ErrTableOccupied) {
			t.Fatalf("galat tak terduga: %v", err)
		}
	}
	if won != 1 || e.count(t, "fnb_orders") != 1 {
		t.Fatalf("berhasil %d, pesanan %d", won, e.count(t, "fnb_orders"))
	}
	m2, k := e.table(t, a, "Meja 2"), key()
	if err := errors.Join(testdb.Race(6, func(int) error { return second(e.orderAt(a, k, &m2, line(teh, "1"))) })...); err != nil {
		t.Fatalf("kunci sama serentak: %v", err)
	}
	if e.count(t, "fnb_orders") != 2 {
		t.Fatalf("pesanan %d, ingin 2", e.count(t, "fnb_orders"))
	}
}

func TestMoveAndMergeRaces(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	e.exec(t, `UPDATE stock_balances SET qty = 1000 WHERE tenant_id = $1 AND item_id = $2`, e.tenant, teh)
	m1, m2, m3 := e.table(t, a, "Meja 1"), e.table(t, a, "Meja 2"), e.table(t, a, "Meja 3")
	tables := outlet.NewService(e.app, authz.NewResolver(e.app))
	only := func(name string, errs []error, allowed ...error) (won int) {
		t.Helper()
		for _, err := range errs {
			if err == nil {
				won++
			} else if !slices.ContainsFunc(allowed, func(x error) bool { return errors.Is(err, x) }) {
				t.Fatalf("%s: galat tak terduga: %v", name, err)
			}
		}
		return won
	}
	_, ap := e.editor(t)
	clear := func(ids ...uuid.UUID) {
		t.Helper()
		for _, id := range ids {
			if err := first(e.svc.CancelOrder(ctx, a, id, VoidInput{Reason: "uji selesai", Approval: ap})); err != nil && !errors.Is(err, ErrOrderClosed) {
				t.Fatal(err)
			}
		}
	}
	for range 8 {
		oa, ob := e.mustOrderAt(t, a, &m1, line(teh, "1")), e.mustOrderAt(t, a, &m2, line(teh, "1"))
		// Tukar meja dan berebut meja kosong.
		only("tukar meja", testdb.Race(2, func(i int) error {
			if i == 0 {
				return first(e.svc.MoveOrder(ctx, a, oa.ID, m2))
			}
			return first(e.svc.MoveOrder(ctx, a, ob.ID, m1))
		}), ErrTableOccupied)
		if won := only("berebut meja", testdb.Race(2, func(i int) error {
			return first(e.svc.MoveOrder(ctx, a, []uuid.UUID{oa.ID, ob.ID}[i], m3))
		}), ErrTableOccupied); won != 1 {
			t.Fatalf("berebut meja: berhasil %d", won)
		}
		// Gabung silang: tepat satu arah yang berhasil.
		if won := only("gabung silang", testdb.Race(4, func(i int) error {
			if i%2 == 0 {
				return first(e.svc.MergeOrder(ctx, a, oa.ID, ob.ID))
			}
			return first(e.svc.MergeOrder(ctx, a, ob.ID, oa.ID))
		}), ErrOrderClosed); won != 2 { // dua permintaan searah: yang kedua = kirim ulang
			t.Fatalf("gabung silang: berhasil %d", won)
		}
		list, err := e.svc.OpenOrders(ctx, a)
		if err != nil || len(list) != 1 || list[0].LineCount != 2 {
			t.Fatalf("setelah gabung silang: %v %+v", err, list)
		}
		clear(oa.ID, ob.ID)

		// Pindah vs bayar vs arsip meja tujuan.
		oa = e.mustOrderAt(t, a, &m1, line(teh, "1"))
		errs := testdb.Race(3, func(i int) error {
			switch i {
			case 0:
				return first(e.svc.MoveOrder(ctx, a, oa.ID, m2))
			case 1:
				return second(e.svc.PayOrder(ctx, a, oa.ID, key(), cash("8000")))
			}
			_, err := tables.SaveTable(ctx, a, &m2, outlet.TableInput{Name: "Meja 2"})
			return err
		})
		if errs[1] != nil {
			t.Fatalf("bayar kalah dari pindah: %v", errs[1])
		}
		only("pindah vs bayar", errs, ErrOrderClosed, ErrTableUnavailable, outlet.ErrTableOccupied)
		if _, err := tables.SaveTable(ctx, a, &m2, outlet.TableInput{Name: "Meja 2", Active: true}); err != nil {
			t.Fatal(err)
		}

		// Gabung vs tambah item di kedua sisi vs bayar tujuan: tiap item yang diterima ada di tepat satu tempat.
		oa, ob = e.mustOrderAt(t, a, &m1, line(teh, "1")), e.mustOrderAt(t, a, &m2, line(teh, "1"))
		errs = testdb.Race(4, func(i int) error {
			switch i {
			case 0:
				return first(e.svc.MergeOrder(ctx, a, oa.ID, ob.ID))
			case 1:
				return second(e.svc.AddOrderLines(ctx, a, oa.ID, key(), []LineIn{line(teh, "1")}))
			case 2:
				return second(e.svc.AddOrderLines(ctx, a, ob.ID, key(), []LineIn{line(teh, "1")}))
			}
			return second(e.svc.PayOrder(ctx, a, ob.ID, key(), cash("100000")))
		})
		only("gabung vs tambah vs bayar", errs, ErrOrderClosed)
		want := 2
		for _, err := range errs[1:3] {
			if err == nil {
				want++
			}
		}
		got := 0
		ga, err1 := e.svc.GetOrder(ctx, a, oa.ID)
		gb, err2 := e.svc.GetOrder(ctx, a, ob.ID)
		if err := errors.Join(err1, err2); err != nil {
			t.Fatal(err)
		}
		if ga.Status == "open" {
			got += ga.LineCount
		}
		sale, err := e.svc.Get(ctx, a, *gb.SaleID)
		if err != nil {
			t.Fatal(err)
		}
		if got += len(sale.Lines); got != want || (ga.Status == "merged") != (errs[0] == nil) {
			t.Fatalf("item tertagih %d, ingin %d (asal %s, gabung %v)", got, want, ga.Status, errs[0])
		}
		clear(oa.ID)
	}
}

func TestTableOutletAndTenantIsolation(t *testing.T) {
	e, a, _, teh := fnbEnv(t)
	ctx := context.Background()
	m := e.table(t, a, "Meja 1")
	o, free := e.mustOrderAt(t, a, &m, line(teh, "1")), e.mustOrderAt(t, a, nil, line(teh, "1"))
	branch := a
	branch.OutletID, branch.Outlets = uuid.New(), map[uuid.UUID]bool{e.outlet: true}
	e.exec(t, `INSERT INTO outlets (id, tenant_id, code, name, fnb_enabled) VALUES ($1, $2, 'cab', 'Cabang', true)`, branch.OutletID, e.tenant)
	theirs := e.table(t, branch, "Meja 1") // nama sama di outlet lain boleh
	foreign := a
	foreign.TenantID = e.other
	for name, x := range map[string]authz.Actor{"outlet lain": branch, "tenant lain": foreign} {
		if err := first(e.svc.MoveOrder(ctx, x, o.ID, theirs)); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s pindah: %v", name, err)
		}
		if err := first(e.svc.MergeOrder(ctx, x, o.ID, free.ID)); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s gabung: %v", name, err)
		}
	}
	if err := first(e.svc.MoveOrder(ctx, a, free.ID, theirs)); !errors.Is(err, ErrTableUnavailable) {
		t.Errorf("pindah ke meja outlet lain: %v", err)
	}
	if err := second(e.orderAt(a, key(), &theirs, line(teh, "1"))); !errors.Is(err, ErrTableUnavailable) {
		t.Errorf("pesan di meja outlet lain: %v", err)
	}
	// Lapis kedua di DB, walau service dilewati.
	for name, sql := range map[string]string{
		"meja outlet lain":   `UPDATE fnb_orders SET table_id = '` + theirs.String() + `' WHERE id = '` + free.ID.String() + `'`,
		"dua pesanan semeja": `UPDATE fnb_orders SET table_id = '` + m.String() + `' WHERE id = '` + free.ID.String() + `'`,
	} {
		if _, err := e.admin.Exec(ctx, sql); err == nil {
			t.Errorf("%s: DB menerima", name)
		}
	}
	// Hapus outlet dan hapus tenant tetap jalan dengan meja dan gabungan (inti ada di TestOrderDangerClearAndOutletPurge).
	if err := first(e.svc.MergeOrder(ctx, a, o.ID, free.ID)); err != nil {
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
}
