package kitchen

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"aciraba/internal/approval"
	"aciraba/internal/authz"
	"aciraba/internal/live"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/testdb"
	"aciraba/internal/sales"
)

type env struct {
	testdb.Env
	testdb.Tenant
	svc        *Service
	sales      *sales.Service
	cook       authz.Actor // semua izin
	food       uuid.UUID   // kategori Makanan
	geprek, es uuid.UUID   // geprek berkategori Makanan; es tanpa kategori
}

func setup(t *testing.T) *env {
	t.Helper()
	d := testdb.Open(t)
	e := &env{Env: d, Tenant: d.NewTenant(t), svc: NewService(d.App), sales: sales.NewService(d.App, approval.NewService(d.App, nil, "uji-rahasia-uji-rahasia-uji-rahasia")), food: uuid.New(), geprek: uuid.New(), es: uuid.New()}
	unit := uuid.New()
	e.Exec(t, `UPDATE outlets SET fnb_enabled = true WHERE tenant_id = $1`, e.ID)
	e.Exec(t, `INSERT INTO units (id, tenant_id, name) VALUES ($1, $2, 'Porsi')`, unit, e.ID)
	e.Exec(t, `INSERT INTO categories (id, tenant_id, name) VALUES ($1, $2, 'Makanan')`, e.food, e.ID)
	e.Exec(t, `INSERT INTO items (id, tenant_id, sku, name, unit_id, kind, sell_price, category_id) VALUES ($1, $3, 'G', 'Geprek', $4, 'service', 25000, $5), ($2, $3, 'E', 'Es Teh', $4, 'service', 8000, NULL)`,
		e.geprek, e.es, e.ID, unit, e.food)
	e.cook = e.at(e.Outlet, authz.Permissions{All: true})
	return e
}

func (e *env) at(outlet uuid.UUID, p authz.Permissions) authz.Actor {
	return authz.Actor{TenantID: e.ID, UserID: e.User, OutletID: outlet, Name: "Uji", Perms: p, Outlets: map[uuid.UUID]bool{e.Outlet: true, e.Outlet2: true}}
}

// approval = penyetuju edit/batal nota ber-PIN.
func (e *env) approval(t *testing.T) *sales.ApprovalIn {
	t.Helper()
	hash, err := pauth.HashPassword("sandi-uji")
	if err != nil {
		t.Fatal(err)
	}
	u := e.NewUser(t, e.Tenant, hash, `{"sale_edit":["approve"]}`, e.Outlet)
	if err := approval.NewService(e.App, nil, "uji-rahasia-uji-rahasia-uji-rahasia").SetPin(context.Background(), authz.Actor{TenantID: e.ID, UserID: u}, "sandi-uji", "482915"); err != nil {
		t.Fatal(err)
	}
	return &sales.ApprovalIn{UserID: u, PIN: "482915"}
}

func key() string { return uuid.NewString() }
func (e *env) lines(ids ...uuid.UUID) []sales.LineIn {
	var out []sales.LineIn
	for _, id := range ids {
		out = append(out, sales.LineIn{ItemID: id, Qty: "2", Note: "pedas"})
	}
	return out
}
func (e *env) order(t *testing.T, label string, ids ...uuid.UUID) sales.Order {
	t.Helper()
	o, _, err := e.sales.CreateOrder(context.Background(), e.cook, key(), sales.OrderInput{ServiceType: "dine_in", Label: label, Lines: e.lines(ids...)})
	if err != nil {
		t.Fatal(err)
	}
	return o
}
func (e *env) paid(total string) sales.Request {
	return sales.Request{Payments: []sales.PaymentIn{{MethodID: &e.Cash, Amount: json.Number(total)}}}
}
func (e *env) board(t *testing.T, a authz.Actor) []Ticket {
	t.Helper()
	b, err := e.svc.Board(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	return b.Tickets
}
func (e *env) set(t *testing.T, from, to string, want int64, ids ...uuid.UUID) {
	t.Helper()
	if n, err := e.svc.SetStatus(context.Background(), e.cook, StatusInput{LineIDs: ids, From: from, To: to}); err != nil || n != want {
		t.Fatalf("%q → %q: %d baris (%v), ingin %d", from, to, n, err, want)
	}
}

func TestStatusSteps(t *testing.T) {
	e := setup(t)
	o := e.order(t, "Budi", e.geprek, e.es)
	tk := e.board(t, e.cook)
	if len(tk) != 1 || tk[0].OrderID != o.ID || tk[0].QueueNo != o.QueueNo || tk[0].Label != "Budi" || tk[0].Cancelled || len(tk[0].Lines) != 2 ||
		tk[0].Lines[0].Status != "new" || tk[0].Lines[0].Qty != "2" || tk[0].Lines[0].Note != "pedas" {
		t.Fatalf("tiket: %+v", tk)
	}
	a, b := tk[0].Lines[0].ID, tk[0].Lines[1].ID

	e.set(t, "cooking", "ready", 0, a) // baris yang belum punya status tidak bisa dilompati
	e.set(t, "new", "cooking", 2, a, b)
	e.set(t, "new", "cooking", 0, a, b) // tekan ganda / layar basi
	e.set(t, "cooking", "ready", 1, a)
	e.set(t, "ready", "cooking", 1, a) // salah tekan
	if got := e.Num(t, `SELECT count(*) FROM fnb_order_line_status WHERE line_id = $1 AND started_at IS NOT NULL AND ready_at IS NULL`, a); got != "1" {
		t.Error("mundur harus menghapus waktu siap dan mempertahankan waktu mulai")
	}
	e.set(t, "cooking", "ready", 1, a)
	e.set(t, "ready", "served", 1, a)
	if tk = e.board(t, e.cook); len(tk) != 1 || len(tk[0].Lines) != 1 || tk[0].Lines[0].ID != b {
		t.Fatalf("yang tersaji harus hilang dari papan: %+v", tk)
	}
	if got := e.Num(t, `SELECT count(*) FROM fnb_order_line_status WHERE line_id = $1 AND started_at <= ready_at AND ready_at <= served_at AND updated_by = $2`, a, e.User); got != "1" {
		t.Error("waktu perubahan tidak lengkap")
	}
	e.set(t, "served", "ready", 1, a)

	for _, in := range []StatusInput{{[]uuid.UUID{a}, "new", "ready"}, {[]uuid.UUID{a}, "new", "new"}, {[]uuid.UUID{a}, "", "cooking"}, {[]uuid.UUID{a}, "new", "cancelled"}, {nil, "new", "cooking"}} {
		var fe FieldErrors
		if _, err := e.svc.SetStatus(context.Background(), e.cook, in); !errors.As(err, &fe) {
			t.Errorf("%+v diterima: %v", in, err)
		}
	}
	e.set(t, "", "cancelled", 0, a) // pesanan yang berjalan tidak bisa disingkirkan

	// Dua layar menekan bersamaan: tepat satu yang mengubah, tidak ada yang gagal atau melompat.
	c := e.board(t, e.cook)
	o2 := e.order(t, "", e.geprek, e.es)
	var ids []uuid.UUID
	for _, x := range e.board(t, e.cook) {
		if x.OrderID == o2.ID {
			ids = []uuid.UUID{x.Lines[0].ID, x.Lines[1].ID}
		}
	}
	counts := make([]int64, 8)
	for i, err := range testdb.Race(len(counts), func(i int) (err error) {
		in := StatusInput{LineIDs: []uuid.UUID{ids[i%2], ids[1-i%2]}, From: "new", To: "cooking"}
		counts[i], err = e.svc.SetStatus(context.Background(), e.cook, in)
		return err
	}) {
		if err != nil {
			t.Errorf("layar %d: %v", i, err)
		}
	}
	var sum int64
	for _, n := range counts {
		sum += n
	}
	if sum != 2 || len(c) != 1 {
		t.Errorf("perubahan serentak = %d, ingin 2", sum)
	}
}

// Gabung, bayar, batal: tiketnya tetap milik pesanan asal, tetapi nomor dan nasibnya mengikuti pesanan ujung rantai.
func TestMergedPaidCancelled(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	table := uuid.New()
	e.Exec(t, `INSERT INTO fnb_tables (id, tenant_id, outlet_id, name) VALUES ($1, $2, $3, 'Meja 9')`, table, e.ID, e.Outlet)
	a, b, c := e.order(t, "A", e.geprek), e.order(t, "B", e.es), e.order(t, "C", e.geprek)
	for _, m := range [][2]uuid.UUID{{a.ID, b.ID}, {b.ID, c.ID}} { // berantai a → b → c
		if _, err := e.sales.MergeOrder(ctx, e.cook, m[0], m[1]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.sales.MoveOrder(ctx, e.cook, c.ID, table); err != nil {
		t.Fatal(err)
	}
	check := func(when string, cancelled bool) []uuid.UUID {
		t.Helper()
		tk := e.board(t, e.cook)
		if len(tk) != 3 || tk[0].OrderID != a.ID {
			t.Fatalf("%s: tiket hilang: %+v", when, tk)
		}
		var ids []uuid.UUID
		for _, x := range tk {
			if x.QueueNo != c.QueueNo || x.TableName != "Meja 9" || x.Label != "C" || x.Cancelled != cancelled {
				t.Errorf("%s: %+v", when, x)
			}
			ids = append(ids, x.Lines[0].ID)
		}
		return ids
	}
	ids := check("digabung", false)
	s, _, err := e.sales.PayOrder(ctx, e.cook, c.ID, key(), e.paid("200000"))
	if err != nil {
		t.Fatal(err)
	}
	check("dibayar", false) // sudah dibayar tetap harus dimasak
	e.set(t, "new", "cooking", 1, ids[0])
	e.Exec(t, `UPDATE sales SET status = 'void', void_reason = 'uji', voided_at = now() WHERE id = $1`, s.ID)
	check("nota batal", true)
	e.set(t, "new", "cooking", 0, ids[1]) // tidak dilanjutkan
	e.set(t, "", "cancelled", 3, ids...)
	if tk := e.board(t, e.cook); len(tk) != 0 {
		t.Errorf("batal yang sudah diketahui dapur masih tampil: %+v", tk)
	}

	d := e.order(t, "D", e.es)
	if _, err := e.sales.CancelOrder(ctx, e.cook, d.ID, sales.VoidInput{Reason: "tamu pulang", Approval: e.approval(t)}); err != nil {
		t.Fatal(err)
	}
	if tk := e.board(t, e.cook); len(tk) != 1 || !tk[0].Cancelled {
		t.Errorf("pesanan batal: %+v", tk)
	}
	e.Exec(t, `UPDATE fnb_order_batches SET created_at = now() - interval '25 hours' WHERE tenant_id = $1`, e.ID)
	if tk := e.board(t, e.cook); len(tk) != 0 {
		t.Errorf("tiket kemarin masih tampil: %+v", tk)
	}
}

// Jualan langsung (tanpa pesanan terbuka) juga sampai ke dapur; outlet ritel tidak.
func TestDirectSale(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	table, k := uuid.New(), key()
	e.Exec(t, `INSERT INTO fnb_tables (id, tenant_id, outlet_id, name) VALUES ($1, $2, $3, 'Meja 1')`, table, e.ID, e.Outlet)
	in := e.paid("100000")
	in.Lines, in.ServiceType, in.TableID = e.lines(e.geprek), "dine_in", &table
	s, _, err := e.sales.Create(ctx, e.cook, k, in)
	if err != nil || s.QueueNo != 1 {
		t.Fatalf("jual: %v antrean %d", err, s.QueueNo)
	}
	if again, replayed, err := e.sales.Create(ctx, e.cook, k, in); err != nil || !replayed || again.QueueNo != 1 {
		t.Fatalf("kirim ulang: %v %v", replayed, err)
	}
	if tk := e.board(t, e.cook); len(tk) != 1 || tk[0].TableName != "Meja 1" || tk[0].ServiceType != "dine_in" || tk[0].Lines[0].Note != "pedas" {
		t.Fatalf("tiket: %+v", tk)
	}
	// Pesanan yang sudah lunas tidak menempati meja, dan pembayaran di meja terisi tetap jalan.
	if open, err := e.sales.OpenOrders(ctx, e.cook); err != nil || len(open) != 0 {
		t.Errorf("pesanan terbuka: %v %+v", err, open)
	}
	if _, _, err := e.sales.CreateOrder(ctx, e.cook, key(), sales.OrderInput{ServiceType: "dine_in", TableID: &table, Lines: e.lines(e.es)}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.sales.Create(ctx, e.cook, key(), in); err != nil {
		t.Errorf("jual di meja terisi: %v", err)
	}
	// Klien lama tidak mengirim jenis pesanan; meja yang sudah diarsipkan tidak menggagalkan pembayaran.
	old := in
	old.ServiceType, old.TableID = "", nil
	if s, _, err = e.sales.Create(ctx, e.cook, key(), old); err != nil || s.QueueNo != 4 {
		t.Errorf("tanpa jenis: %v %d", err, s.QueueNo)
	}
	bad := old
	bad.TableID = &table
	if _, _, err := e.sales.Create(ctx, e.cook, key(), bad); err == nil {
		t.Error("meja tanpa makan di tempat diterima")
	}
	// Nota offline yang baru disinkronkan berjam-jam kemudian: masih tampil bila hari yang sama, tidak bila sudah lewat.
	before := len(e.board(t, e.cook))
	for _, age := range []time.Duration{2 * time.Hour, 30 * time.Hour} {
		at := time.Now().Add(-age)
		off := old
		off.Offline, off.OccurredAt = true, &at
		if _, _, err := e.sales.Create(ctx, e.cook, key(), off); err != nil {
			t.Fatal(err)
		}
	}
	tk := e.board(t, e.cook)
	if len(tk) != before+1 || time.Since(tk[0].SentAt) < time.Hour {
		t.Errorf("nota offline: %d tiket, tadinya %d", len(tk), before)
	}
	// Mode Restoran mati = kasir ritel: tidak ada pesanan, tidak ada nomor antrean.
	n := e.Num(t, `SELECT count(*) FROM fnb_orders WHERE tenant_id = $1`, e.ID)
	e.Exec(t, `UPDATE outlets SET fnb_enabled = false WHERE id = $1`, e.Outlet)
	if s, _, err = e.sales.Create(ctx, e.cook, key(), old); err != nil || s.QueueNo != 0 || e.Num(t, `SELECT count(*) FROM fnb_orders WHERE tenant_id = $1`, e.ID) != n {
		t.Errorf("ritel membuat pesanan: %v %d", err, s.QueueNo)
	}
}

// Batal item: sebagian tetap dimasak dengan jumlah baru, seluruhnya merah sampai dapur menekan Mengerti.
func TestItemCancelOnBoard(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	o, _, err := e.sales.CreateOrder(ctx, e.cook, key(), sales.OrderInput{ServiceType: "dine_in", Lines: []sales.LineIn{{ItemID: e.geprek, Qty: "3"}, {ItemID: e.es, Qty: "1"}}})
	if err != nil {
		t.Fatal(err)
	}
	ap := e.approval(t)
	line, es := *o.Quote.Lines[0].LineID, *o.Quote.Lines[1].LineID
	cancel := func(qty, from string) error {
		_, _, err := e.sales.CancelItem(ctx, e.cook, o.ID, key(), sales.CancelItemInput{LineID: line, Qty: json.Number(qty), FromQty: json.Number(from), Reason: "tamu berubah", Approval: ap})
		return err
	}
	e.set(t, "new", "cooking", 1, line)
	if err := cancel("1", "3"); err != nil {
		t.Fatal(err)
	}
	if l := e.board(t, e.cook)[0].Lines[0]; l.Qty != "2" || l.CancelledQty != "1" || l.Cancelled || l.Status != "cooking" {
		t.Fatalf("batal sebagian: %+v", l)
	}
	e.set(t, "", "cancelled", 0, line) // masih harus dimasak: tidak bisa disingkirkan
	if err := cancel("2", "2"); err != nil {
		t.Fatal(err)
	}
	tk := e.board(t, e.cook)[0]
	if l := tk.Lines[0]; l.Qty != "3" || !l.Cancelled || tk.Cancelled || tk.Lines[1].Cancelled {
		t.Fatalf("batal seluruhnya: %+v", tk)
	}
	e.set(t, "cooking", "ready", 0, line) // tidak dilanjutkan
	e.set(t, "", "cancelled", 1, line, es)
	if tk := e.board(t, e.cook); len(tk) != 1 || len(tk[0].Lines) != 1 || tk[0].Lines[0].ID != es {
		t.Fatalf("setelah Mengerti: %+v", tk)
	}

	// Batal vs ubah status serentak: status di audit = status sebenarnya saat dibatalkan, dan sesudahnya tidak berubah lagi.
	for range 6 {
		o := e.order(t, "", e.geprek, e.es)
		line = *o.Quote.Lines[0].LineID
		var moved int64
		errs := testdb.Race(2, func(i int) (err error) {
			if i == 0 {
				moved, err = e.svc.SetStatus(ctx, e.cook, StatusInput{LineIDs: []uuid.UUID{line}, From: "new", To: "cooking"})
				return err
			}
			_, _, err = e.sales.CancelItem(ctx, e.cook, o.ID, key(), sales.CancelItemInput{LineID: line, Qty: json.Number(o.Quote.Lines[0].Qty), FromQty: json.Number(o.Quote.Lines[0].Qty), Reason: "tamu berubah", Approval: ap})
			return err
		})
		if err := errors.Join(errs...); err != nil {
			t.Fatal(err)
		}
		want := map[int64]string{0: "new", 1: "cooking"}[moved]
		if got := e.Num(t, `SELECT details->>'kitchen_status' FROM audit_log WHERE tenant_id = $1 AND entity_id = $2 AND action = 'fnb_order.item_cancel'`, e.ID, o.ID.String()); got != want {
			t.Fatalf("status di audit %q, ingin %q", got, want)
		}
		if got := e.Num(t, `SELECT status FROM fnb_order_line_status WHERE line_id = $1`, line); got != want {
			t.Fatalf("status akhir %q, ingin %q", got, want)
		}
	}
}

func TestSoldOut(t *testing.T) {
	e, other := setup(t), setup(t)
	ctx := context.Background()
	branch := e.at(e.Outlet2, authz.Permissions{All: true})
	for range 2 { // kedua kalinya tidak berefek
		if err := e.svc.SetSoldOut(ctx, e.cook, e.geprek, true); err != nil {
			t.Fatal(err)
		}
	}
	sold := func(a authz.Actor) int {
		t.Helper()
		b, err := e.svc.Board(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		return len(b.SoldOut)
	}
	if sold(e.cook) != 1 || sold(branch) != 0 || sold(other.cook) != 0 {
		t.Fatal("penanda habis harus hanya di outlet yang menandai")
	}
	if m, err := e.svc.Menus(ctx, e.cook, ""); err != nil || len(m) != 2 || m[0].ID != e.geprek || !m[0].SoldOut || m[1].SoldOut {
		t.Fatalf("daftar menu: %v %+v", err, m)
	}
	if m, err := e.svc.Menus(ctx, branch, "GEP"); err != nil || len(m) != 1 || m[0].SoldOut {
		t.Fatalf("cari menu di cabang: %v %+v", err, m)
	}
	if err := e.svc.SetSoldOut(ctx, other.cook, e.geprek, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("menandai barang tenant lain: %v", err)
	}
	e.Exec(t, `UPDATE outlets SET fnb_enabled = false WHERE id = $1`, e.Outlet2)
	if err := e.svc.SetSoldOut(ctx, branch, e.geprek, true); !errors.Is(err, ErrFnbDisabled) {
		t.Errorf("menandai di outlet ritel: %v", err)
	}
	if e.Num(t, `SELECT count(*) FROM items WHERE tenant_id = $1 AND active`, e.ID) != "2" {
		t.Error("barang ikut terarsip")
	}

	// RLS: tanpa filter tenant pun tidak terlihat, tidak terhapus, dan tidak bisa ditulis untuk tenant lain.
	if err := db.WithTenant(ctx, e.App, other.ID, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM fnb_sold_out`).Scan(&n); err != nil || n != 0 {
			t.Errorf("tenant lain melihat %d penanda (%v)", n, err)
		}
		tag, err := tx.Exec(ctx, `DELETE FROM fnb_sold_out`)
		if tag.RowsAffected() != 0 {
			t.Error("tenant lain menghapus penanda")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for name, row := range map[string][3]uuid.UUID{
		"baris tenant lain":  {e.ID, e.Outlet, e.es},
		"outlet tenant lain": {other.ID, e.Outlet, other.es},
		"barang tenant lain": {other.ID, other.Outlet, e.es},
	} {
		if err := db.WithTenant(ctx, e.App, other.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO fnb_sold_out (tenant_id, outlet_id, item_id) VALUES ($1, $2, $3)`, row[0], row[1], row[2])
			return err
		}); err == nil {
			t.Errorf("DB menerima %s", name)
		}
	}

	for range 2 {
		if err := e.svc.SetSoldOut(ctx, e.cook, e.geprek, false); err != nil {
			t.Fatal(err)
		}
	}
	if sold(e.cook) != 0 || e.Num(t, `SELECT string_agg(action, ',' ORDER BY created_at) FROM audit_log WHERE tenant_id = $1 AND entity = 'fnb_menu'`, e.ID) != "fnb_menu.sold_out,fnb_menu.available" {
		t.Error("buka lagi atau auditnya salah")
	}
}

func TestStationsAndIsolation(t *testing.T) {
	e, other := setup(t), setup(t)
	ctx := context.Background()
	st, err := e.svc.SaveStation(ctx, e.cook, nil, StationInput{Name: " Dapur "})
	if err != nil || st.Name != "Dapur" || !st.Active {
		t.Fatalf("stasiun: %v %+v", err, st)
	}
	if _, err := e.svc.SaveStation(ctx, e.cook, nil, StationInput{Name: "DAPUR"}); !errors.Is(err, ErrNameTaken) {
		t.Errorf("nama kembar: %v", err)
	}
	if err := e.svc.SetRoute(ctx, e.cook, e.food, &st.ID); err != nil {
		t.Fatal(err)
	}
	e.order(t, "", e.geprek, e.es)
	station := func() (geprek, es *uuid.UUID) {
		l := e.board(t, e.cook)[0].Lines
		return l[0].StationID, l[1].StationID
	}
	if g, es := station(); g == nil || *g != st.ID || es != nil {
		t.Errorf("arah menu: %v %v (tanpa kategori harus kosong)", g, es)
	}

	branch := e.at(e.Outlet2, authz.Permissions{All: true})
	line := e.board(t, e.cook)[0].Lines[0].ID
	for name, a := range map[string]authz.Actor{"outlet lain": branch, "tenant lain": other.cook} {
		if tk := e.board(t, a); len(tk) != 0 {
			t.Errorf("%s melihat tiket", name)
		}
		if _, err := e.svc.SetStatus(ctx, a, StatusInput{LineIDs: []uuid.UUID{line}, From: "new", To: "cooking"}); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s mengubah status: %v", name, err)
		}
		if _, err := e.svc.SaveStation(ctx, a, &st.ID, StationInput{Name: "X"}); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s mengubah stasiun: %v", name, err)
		}
		if err := e.svc.SetRoute(ctx, a, e.food, &st.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s memakai stasiun: %v", name, err)
		}
		if list, routes, err := e.svc.Stations(ctx, a); err != nil || len(list) != 0 || len(routes) != 1 || routes[0].StationID != nil {
			t.Errorf("%s: daftar %v %+v %+v", name, err, list, routes)
		}
	}
	e.set(t, "new", "cooking", 1, line)

	// Arsip: menunya kembali ke semua layar, tidak hilang.
	if _, err := e.svc.SaveStation(ctx, e.cook, &st.ID, StationInput{Name: "Dapur"}); err != nil {
		t.Fatal(err)
	}
	if g, _ := station(); g != nil {
		t.Error("menu stasiun arsip harus kembali tanpa stasiun")
	}
	if err := e.svc.SetRoute(ctx, e.cook, e.food, &st.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("mengarahkan ke stasiun arsip: %v", err)
	}
	if err := e.svc.SetRoute(ctx, e.cook, e.food, nil); err != nil {
		t.Error(err)
	}

	// Query tanpa filter tenant: RLS yang menahan, dan isi pesanan tetap tidak bisa diubah aplikasi.
	if err := e.svc.SetRoute(ctx, other.cook, other.food, nil); err != nil {
		t.Fatal(err)
	}
	e.Exec(t, `INSERT INTO fnb_station_categories VALUES ($1, $2, $3, $4)`, e.ID, e.Outlet, e.food, st.ID)
	for _, table := range []string{"fnb_stations", "fnb_station_categories", "fnb_order_line_status"} {
		for tenant, want := range map[uuid.UUID]int{e.ID: 1, other.ID: 0} {
			var n int
			if err := db.WithTenant(ctx, e.App, tenant, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n)
			}); err != nil || n != want {
				t.Errorf("%s: terlihat %d (%v), ingin %d", table, n, err, want)
			}
		}
	}
	me, them, out := other.ID.String(), e.ID.String(), e.Outlet.String()
	for name, sql := range map[string]string{
		"stasiun untuk tenant lain": `INSERT INTO fnb_stations (tenant_id, outlet_id, name) VALUES ('` + them + `', '` + out + `', 'X')`,
		"stasiun di outlet orang":   `INSERT INTO fnb_stations (tenant_id, outlet_id, name) VALUES ('` + me + `', '` + out + `', 'X')`,
		"rute ke stasiun orang":     `INSERT INTO fnb_station_categories VALUES ('` + me + `', '` + other.Outlet.String() + `', '` + other.food.String() + `', '` + st.ID.String() + `')`,
		"status baris tenant lain":  `INSERT INTO fnb_order_line_status (tenant_id, line_id, status) VALUES ('` + me + `', '` + line.String() + `', 'ready')`,
		"menghapus stasiun":         `DELETE FROM fnb_stations`,
		"menghapus status":          `DELETE FROM fnb_order_line_status`,
		"mengubah isi pesanan":      `UPDATE fnb_order_lines SET qty = 9`,
		"status di luar daftar sah": `INSERT INTO fnb_order_line_status (tenant_id, line_id, status) VALUES ('` + me + `', '` + line.String() + `', 'x')`,
	} {
		if err := db.WithTenant(ctx, e.App, other.ID, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, sql); return err }); err == nil {
			t.Errorf("DB menerima: %s", name)
		}
	}
}

// Rute: izin petugas dapur, kasir, dan tanpa izin; jawabannya tanpa harga; aliran memberi tahu setelah status berubah.
func TestRoutes(t *testing.T) {
	e := setup(t)
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		t.Skip("TEST_REDIS_URL tidak di-set")
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opt)
	defer rdb.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	hub := live.NewHub(rdb, live.ChannelKitchen, log)
	go hub.Run(ctx)
	tokens := pauth.NewTokenIssuer("rahasia-uji-rahasia-uji-rahasia-uji-123")
	r := chi.NewRouter()
	NewHandler(e.svc, hub, authz.NewResolver(e.App), tokens, log).Routes(r)
	srv := httptest.NewServer(r)
	defer srv.Close()

	group := uuid.New()
	e.order(t, "", e.geprek)
	e.Exec(t, `UPDATE fnb_order_lines SET options = jsonb_build_array(jsonb_build_object('group_id', $2::text, 'group', 'Pedas', 'id', $2::text, 'name', 'Level 3', 'price', '1234.00')) WHERE tenant_id = $1`, e.ID, group)
	line := e.board(t, e.cook)[0].Lines[0].ID
	call := func(user uuid.UUID, method, path, body string) (*http.Response, string) {
		t.Helper()
		tok, err := tokens.Issue(user.String(), e.ID.String(), e.Outlet.String(), "x", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		req, _ := http.NewRequestWithContext(ctx, method, srv.URL+"/kitchen"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
			return res, ""
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res, string(raw)
	}
	perms := func(p string) uuid.UUID { return e.NewUser(t, e.Tenant, "x", p, e.Outlet) }
	cook, viewer, cashier, none := perms(`{"kitchen":["view","update"]}`), perms(`{"kitchen":["view"]}`), perms(`{"sales_orders":["view","create"]}`), perms(`{"items":["view"]}`)
	move := func(from, to string) string {
		return `{"line_ids":["` + line.String() + `"],"from":"` + from + `","to":"` + to + `"}`
	}

	stream, _ := call(cook, "GET", "/stream", "")
	defer stream.Body.Close()
	events := make(chan string, 16)
	go func() {
		buf := make([]byte, 512)
		for {
			n, err := stream.Body.Read(buf)
			if err != nil {
				return
			}
			events <- string(buf[:n])
		}
	}()
	waitFor := func(want string) {
		t.Helper()
		for {
			select {
			case s := <-events:
				if strings.Contains(s, want) {
					return
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("tidak ada %q di aliran", want)
			}
		}
	}
	waitFor("event: ready")

	for _, c := range []struct {
		name         string
		user         uuid.UUID
		method, path string
		body         string
		want         int
	}{
		{"dapur melihat", cook, "GET", "/tickets", "", 200},
		{"kasir melihat", cashier, "GET", "/tickets", "", 200},
		{"tanpa izin melihat", none, "GET", "/tickets", "", 403},
		{"tanpa izin aliran", none, "GET", "/stream", "", 403},
		{"hanya lihat mengubah", viewer, "POST", "/lines/status", move("new", "cooking"), 403},
		{"kasir memasak", cashier, "POST", "/lines/status", move("new", "cooking"), 403},
		{"dapur memasak", cook, "POST", "/lines/status", move("new", "cooking"), 200},
		{"dapur siap", cook, "POST", "/lines/status", move("cooking", "ready"), 200},
		{"kasir mengantar", cashier, "POST", "/lines/status", move("ready", "served"), 200},
		{"kasir urung mengantar", cashier, "POST", "/lines/status", move("served", "ready"), 200},
		{"kasir memundurkan ke dapur", cashier, "POST", "/lines/status", move("ready", "cooking"), 403},
		{"dapur menandai habis", cook, "PUT", "/sold-out/" + e.es.String(), `{"sold_out":true}`, 204},
		{"kasir membuka lagi", cashier, "PUT", "/sold-out/" + e.es.String(), `{"sold_out":false}`, 204},
		{"hanya lihat menandai habis", viewer, "PUT", "/sold-out/" + e.es.String(), `{"sold_out":true}`, 403},
		{"dapur mencari menu", cook, "GET", "/menus?q=es", "", 200},
		{"tanpa izin mencari menu", none, "GET", "/menus", "", 403},
		{"dapur melihat stasiun", cook, "GET", "/stations", "", 200},
		{"dapur membuat stasiun", cook, "POST", "/stations", `{"name":"Bar"}`, 403},
	} {
		res, body := call(c.user, c.method, c.path, c.body)
		if res.StatusCode != c.want {
			t.Errorf("%s: %d %s, ingin %d", c.name, res.StatusCode, body, c.want)
		}
		if c.path == "/tickets" && c.want == 200 && (!strings.Contains(body, `"Level 3"`) || strings.Contains(body, "price") || strings.Contains(body, "1234") || strings.Contains(body, "25000")) {
			t.Errorf("%s: isi tiket salah atau memuat harga: %s", c.name, body)
		}
	}
	waitFor("event: kitchen")
}

// Split bill: bayar sebagian tidak menghapus atau menggandakan tiket, dan hanya bagian yang notanya batal setelah pesanan selesai yang ditandai.
func TestSplitBillKeepsTickets(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	o := e.order(t, "Split", e.geprek, e.es)
	s, err := e.sales.GetSplit(ctx, e.cook, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	in := sales.SplitInput{Names: []string{"A", "B"}}
	for i, l := range s.Lines {
		in.Lines = append(in.Lines, sales.SplitLineInput{LineID: *l.LineID, Qty: json.Number(l.Qty), Payers: []int{i}})
	}
	if s, err = e.sales.SaveSplit(ctx, e.cook, o.ID, in); err != nil {
		t.Fatal(err)
	}
	pay := func(i int) uuid.UUID {
		t.Helper()
		sale, _, err := e.sales.PaySplit(ctx, e.cook, o.ID, key(), sales.SplitPayInput{Request: e.paid(s.Bills[i].Total.Total), Rev: s.Bills[i].Rev})
		if err != nil {
			t.Fatal(err)
		}
		return sale.ID
	}
	check := func(when string, cancelled ...bool) {
		t.Helper()
		tk := e.board(t, e.cook)
		var got []bool
		for _, x := range tk {
			for _, l := range x.Lines {
				got = append(got, l.Cancelled || x.Cancelled)
			}
		}
		if !slices.Equal(got, cancelled) {
			t.Errorf("%s: batal %v, ingin %v (%+v)", when, got, cancelled, tk)
		}
	}
	a := pay(0)
	check("A dibayar", false, false)
	void := func(id uuid.UUID) {
		e.Exec(t, `UPDATE sales SET status = 'void', void_reason = 'uji', voided_at = now() WHERE id = $1`, id)
	}
	void(a)
	check("nota A batal, pesanan terbuka", false, false)
	if s, err = e.sales.GetSplit(ctx, e.cook, o.ID); err != nil {
		t.Fatal(err)
	}
	b := pay(0) // B
	if s, err = e.sales.GetSplit(ctx, e.cook, o.ID); err != nil {
		t.Fatal(err)
	}
	pay(len(s.Bills) - 1)
	check("semua dibayar", false, false)
	void(b)
	check("nota B batal, pesanan selesai", false, true)
}
