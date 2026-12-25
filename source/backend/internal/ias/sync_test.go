package ias

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"aciraba/internal/authz"
	"aciraba/internal/platform/testdb"
)

// fakeIAS meniru aturan API jurnal IAS: idempoten per ref, hanya draf yang bisa diubah/dihapus, periode tertutup ditolak.
type fakeIAS struct {
	j       map[string]*fakeJournal
	closed  string // awalan tanggal yang periodenya tertutup, mis. "2026-03"
	writes  int
	down    bool
	revoked string // kunci yang dicabut di IAS
}

type fakeJournal struct {
	journalBody
	status   string
	reversal *string
}

const fakeSecret = "ss_uji"

// Dua perusahaan IAS, masing-masing dengan kuncinya. Jurnal perusahaan kedua disimpan dengan awalan "2|".
var fakeCompanies = map[string]remoteCompany{
	"sk_uji": {ID: uuid.MustParse("00000000-0000-0000-0000-0000000000a1"), Name: "PT Satu"},
	"sk_dua": {ID: uuid.MustParse("00000000-0000-0000-0000-0000000000b2"), Name: "PT Dua"},
}

func (f *fakeIAS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	out := func(code int, v any) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(code int, msg string) { out(code, map[string]string{"error": msg}) }
	if f.down {
		fail(500, "server_error")
		return
	}
	key := r.Header.Get("X-Siak-Key")
	if _, ok := fakeCompanies[key]; !ok || key == f.revoked || r.Header.Get("X-Siak-Signature") != sign(fakeSecret, r.Header.Get("X-Siak-Timestamp"), r.Method, r.URL.RequestURI(), raw) {
		fail(401, "invalid_credentials")
		return
	}
	if r.URL.Path == "/api/v1/company" {
		out(200, fakeCompanies[key])
		return
	}
	if r.URL.Path == "/api/v1/accounts" {
		accs := []map[string]any{{"code": "1-GRUP", "name": "Induk", "is_group": true, "active": true}}
		for _, c := range []string{"1110", "1130", "1210", "1310", "1320", "1330", "1400", "2110", "2400", "2130", "4100", "4200", "4300", "5100", "5200", "6160"} {
			accs = append(accs, map[string]any{"code": c, "name": "Akun " + c, "class": "asset", "active": true})
		}
		out(200, map[string]any{"accounts": accs})
		return
	}
	var b journalBody
	_ = json.Unmarshal(raw, &b)
	ref := strings.TrimPrefix(r.URL.Path, "/api/v1/journals/arus/")
	if r.Method == "POST" {
		ref = b.Ref
	}
	if key == "sk_dua" {
		ref = "2|" + ref
	}
	j := f.j[ref]
	view := func(j *fakeJournal) map[string]any {
		t := decimal.Zero
		for _, l := range j.Lines {
			t = t.Add(l.Debit)
		}
		return map[string]any{"status": j.status, "total": t.StringFixed(2), "lines": j.Lines, "reversal_status": j.reversal, "number": nil}
	}
	if r.Method == "POST" && j != nil {
		out(200, view(j))
		return
	}
	if r.Method != "POST" && j == nil {
		fail(404, "not_found")
		return
	}
	if r.Method == "GET" {
		out(200, view(j))
		return
	}
	if r.Method != "POST" && j.status == "posted" {
		fail(422, "JOURNAL_POSTED")
		return
	}
	if r.Method == "DELETE" {
		f.writes++
		delete(f.j, ref)
		w.WriteHeader(204)
		return
	}
	d, c := decimal.Zero, decimal.Zero
	for _, l := range b.Lines {
		d, c = d.Add(l.Debit), c.Add(l.Credit)
	}
	if len(b.Lines) < 2 || !d.Equal(c) {
		fail(422, "JOURNAL_UNBALANCED")
		return
	}
	if f.closed != "" && strings.HasPrefix(b.Date, f.closed) {
		fail(422, "PERIOD_CLOSED")
		return
	}
	f.writes++
	f.j[ref] = &fakeJournal{journalBody: b, status: "draft"}
	code := 200
	if r.Method == "POST" {
		code = 201
	}
	out(code, view(f.j[ref]))
}

type env struct {
	app, admin                         *pgxpool.Pool
	svc                                *Service
	ias                                *fakeIAS
	a                                  authz.Actor
	item, unit, cash, qris, qrisC, mem uuid.UUID
	credit                             uuid.UUID // metode Kredit Pemasok
}

// Integrasi: butuh TEST_DATABASE_URL (aciraba_app) dan TEST_ADMIN_DATABASE_URL (pemilik); tanpa itu di-SKIP.
func newEnv(t *testing.T) *env {
	t.Helper()
	appURL, adminURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_ADMIN_DATABASE_URL")
	if appURL == "" || adminURL == "" {
		t.Skip("TEST_DATABASE_URL/TEST_ADMIN_DATABASE_URL tidak di-set")
	}
	ctx := context.Background()
	pool := func(url string) *pgxpool.Pool {
		p, err := pgxpool.New(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
		return p
	}
	e := &env{app: pool(appURL), admin: pool(adminURL), ias: &fakeIAS{j: map[string]*fakeJournal{}},
		item: uuid.New(), unit: uuid.New(), cash: uuid.New(), qris: uuid.New(), qrisC: uuid.New(), mem: uuid.New(), credit: uuid.New()}
	srv := httptest.NewServer(e.ias)
	t.Cleanup(srv.Close)
	var err error
	if e.svc, err = NewService(ctx, e.app, srv.URL, strings.Repeat("x", 32), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	tenant, outlet, role, user := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	e.a = authz.Actor{TenantID: tenant, UserID: user, OutletID: outlet, Name: "Uji", Outlets: map[uuid.UUID]bool{outlet: true}}
	t.Cleanup(func() { testdb.DropTenants(t, e.admin, tenant) })
	e.exec(t, `INSERT INTO tenants (id, code, name) VALUES ($1, $2, 'UJI-IAS')`, tenant, "ias-"+tenant.String()[:8])
	e.exec(t, `INSERT INTO outlets (id, tenant_id, code, name) VALUES ($1, $2, 'main', 'Pusat')`, outlet, tenant)
	e.exec(t, `INSERT INTO roles (id, tenant_id, name, permissions, is_system) VALUES ($1, $2, 'Owner', '{"*":true}', true)`, role, tenant)
	e.exec(t, `INSERT INTO users (id, tenant_id, role_id, email, name, password_hash) VALUES ($1, $2, $3, $4, 'Uji', 'x')`, user, tenant, role, user.String()+"@example.test")
	e.exec(t, `INSERT INTO units (id, tenant_id, name) VALUES ($1, $2, 'Pcs')`, e.unit, tenant)
	e.exec(t, `INSERT INTO items (id, tenant_id, sku, name, unit_id) VALUES ($1, $2, 'SKU-1', 'Barang Uji', $3)`, e.item, tenant, e.unit)
	e.exec(t, `INSERT INTO members (id, tenant_id, code, name) VALUES ($1, $2, 'M1', 'Budi')`, e.mem, tenant)
	e.exec(t, `INSERT INTO payment_methods (id, tenant_id, name, kind, is_system) VALUES ($1, $2, 'Tunai', 'cash', true)`, e.cash, tenant)
	e.exec(t, `INSERT INTO payment_methods (id, tenant_id, name, kind, fee_pct, fee_bearer) VALUES ($1, $2, 'QRIS', 'ewallet', 1, 'store')`, e.qris, tenant)
	e.exec(t, `INSERT INTO payment_methods (id, tenant_id, name, kind, fee_pct, fee_bearer) VALUES ($1, $2, 'QRIS Pelanggan', 'ewallet', 1, 'customer')`, e.qrisC, tenant)
	e.exec(t, `INSERT INTO payment_methods (id, tenant_id, name, kind, is_system) VALUES ($1, $2, 'Kredit Pemasok', 'supplier_credit', true)`, e.credit, tenant)
	return e
}

func (e *env) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.admin.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// connect menghubungkan perusahaan pemilik kunci dan mengembalikan id lokalnya.
func (e *env) connect(t *testing.T, key string) (id uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	if err := e.svc.Connect(ctx, e.a, ConnectInput{KeyID: key, Secret: fakeSecret}); err != nil {
		t.Fatal(err)
	}
	if err := e.admin.QueryRow(ctx, `SELECT id FROM ias_companies WHERE tenant_id = $1 AND ias_company_id = $2`, e.a.TenantID, fakeCompanies[key].ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return
}

type pay struct {
	method                    uuid.UUID
	kind, amount, fee, bearer string
}

func (e *env) sale(t *testing.T, at, status, subtotal, discount, tax, other, total, paid, change, surcharge, qty, cost, receivable string, pays ...pay) uuid.UUID {
	t.Helper()
	id := uuid.New()
	var member, reason any
	if receivable != "0" {
		member = e.mem
	}
	if status == "void" {
		reason = "uji"
	}
	e.exec(t, `INSERT INTO sales (id, tenant_id, outlet_id, doc_no, idempotency_key, request_hash, status, subtotal, discount, tax_store_pct, tax_gov_pct, tax_store,
		tax_gov, other_cost, total, paid, change, surcharge, void_reason, member_id, receivable, created_at)
		VALUES ($1, $2, $3, $4, $5, 'h', $6, $7, $8, 0, 0, 0, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18::timestamptz)`,
		id, e.a.TenantID, e.a.OutletID, "UJI-"+id.String()[:8], id.String(), status, subtotal, discount, tax, other, total, paid, change, surcharge, reason, member, receivable, at)
	e.exec(t, `INSERT INTO sale_lines (tenant_id, sale_id, position, item_id, sku, name, unit_id, unit_name, factor, qty, list_price, unit_price, unit_cost, line_total)
		VALUES ($1, $2, 1, $3, 'SKU-1', 'Barang Uji', $4, 'Pcs', 1, $5, 1, 1, $6, $7)`, e.a.TenantID, id, e.item, e.unit, qty, cost, subtotal)
	for i, p := range pays {
		e.exec(t, `INSERT INTO sale_payments (tenant_id, sale_id, position, method, amount, method_id, method_name, fee_amount, fee_bearer) VALUES ($1, $2, $3, $4, $5, $6, 'm', $7, $8)`,
			e.a.TenantID, id, i+1, p.kind, p.amount, p.method, p.fee, p.bearer)
	}
	return id
}

func (e *env) void(t *testing.T, id uuid.UUID) {
	t.Helper()
	e.exec(t, `UPDATE sales SET status = 'void', void_reason = 'uji' WHERE id = $1`, id)
}

func (e *env) sync(t *testing.T, day string, want map[string]int) {
	t.Helper()
	d, _ := time.Parse(dateLayout, day)
	got, err := e.svc.Sync(context.Background(), e.a.TenantID, []uuid.UUID{e.a.OutletID}, sourcesOf("sales"), d, d)
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("sync %s: %v %v, mau %v", day, got, err, want)
	}
}

func (e *env) ref(day string) string { return e.a.OutletID.String() + ":sales_daily:" + day }

func (e *env) wantNet(t *testing.T, ref string, want map[string]string) {
	t.Helper()
	j := e.ias.j[ref]
	if j == nil {
		t.Fatalf("jurnal %s tidak ada; yang ada: %v", ref, slices.Collect(maps.Keys(e.ias.j)))
	}
	got := map[string]decimal.Decimal{}
	for _, l := range j.Lines {
		got[l.AccountCode] = got[l.AccountCode].Add(l.Debit).Sub(l.Credit)
	}
	for code, g := range got {
		if w, _ := decimal.NewFromString(want[code]); !g.Equal(w) {
			t.Errorf("akun %s: %s, mau %q", code, g, want[code])
		}
	}
	for code := range want {
		if _, ok := got[code]; !ok {
			t.Errorf("akun %s tidak ada", code)
		}
	}
}

func TestDailyJournal(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	const day = "2026-03-10"
	cash := func(amount string) pay { return pay{e.cash, "cash", amount, "0", "store"} }

	// Koneksi: rahasia salah ditolak, rahasia tersimpan terenkripsi.
	var ae *Error
	in := ConnectInput{KeyID: "sk_uji", Secret: "salah"}
	if err := e.svc.Connect(ctx, e.a, in); !errors.As(err, &ae) || ae.Status != 401 {
		t.Fatalf("rahasia salah: %v", err)
	}
	var bad FieldErrors
	if err := e.svc.SaveSchedule(ctx, e.a, ScheduleInput{RunTime: "25:00", StartDate: "2026-03-01"}); !errors.As(err, &bad) || bad["run_time"] == "" {
		t.Fatalf("jam salah: %v", err)
	}
	company := e.connect(t, "sk_uji")
	if st, err := e.svc.Settings(ctx, e.a); err != nil || st.Active || !st.Connected {
		t.Fatalf("kirim otomatis harus mati sampai dinyalakan: %+v %v", st, err)
	}
	if err := e.svc.SaveSchedule(ctx, e.a, ScheduleInput{Active: true, RunTime: "07:30", StartDate: "2026-03-01"}); err != nil {
		t.Fatal(err)
	}
	var enc string
	if err := e.admin.QueryRow(ctx, `SELECT secret_enc FROM ias_companies WHERE tenant_id = $1`, e.a.TenantID).Scan(&enc); err != nil || strings.Contains(enc, fakeSecret) {
		t.Fatalf("rahasia harus terenkripsi: %q %v", enc, err)
	}

	e.sale(t, day+" 10:00+07", "completed", "20000", "0", "2000", "1000", "23000", "25000", "2000", "0", "2", "6000", "0", cash("25000"))
	s2 := e.sale(t, day+" 11:00+07", "completed", "10000", "1000", "0", "0", "9000", "9000", "0", "0", "1", "4000", "0", pay{e.qris, "ewallet", "9000", "90", "store"})
	e.sale(t, day+" 12:00+07", "completed", "5000", "0", "0", "0", "5000", "5000", "0", "50", "1", "2000", "0", pay{e.qrisC, "ewallet", "5000", "50", "customer"})
	s4 := e.sale(t, day+" 13:00+07", "completed", "8000", "0", "0", "0", "8000", "3000", "0", "0", "1", "3000", "5000", cash("3000"))
	e.sale(t, day+" 14:00+07", "void", "99999", "0", "0", "0", "99999", "99999", "0", "0", "1", "1", "0", cash("99999"))
	e.sale(t, day+" 23:30+00", "completed", "777", "0", "0", "0", "777", "777", "0", "0", "1", "1", "0", cash("777")) // = 11 Maret WIB

	// Pemetaan belum ada: tidak ada yang terkirim, penyebabnya tercatat.
	d, _ := time.Parse(dateLayout, day)
	var miss *MissingMappingError
	if _, err := e.svc.Sync(ctx, e.a.TenantID, []uuid.UUID{e.a.OutletID}, sourcesOf(""), d, d); !errors.As(err, &miss) || len(miss.Methods) != 3 || e.ias.writes != 0 {
		t.Fatalf("pemetaan kosong: %v", err)
	}
	if st, err := e.svc.Settings(ctx, e.a); err != nil || st.RunTime != "07:30" || len(st.Companies) != 1 || len(st.Companies[0].Groups) != 5 || len(st.Companies[0].Groups[0].Items) != 6 || st.Companies[0].Groups[0].Sendable || st.ErrorCode != "IAS_MAPPING_INCOMPLETE" || st.Running || !st.Connected {
		t.Fatalf("status: %+v %v", st, err)
	}
	m := map[string]string{MapSalesRevenue: "4100", MapOtherIncome: "4200", MapReceivable: "1210", MapCOGS: "5100", MapInventory: "1310", MapTaxOut: "2130", MapFeeExpense: "6160",
		methodKey(e.cash): "1110", methodKey(e.qris): "1130", methodKey(e.qrisC): "1130"}
	var fe FieldErrors
	if err := e.svc.SaveMap(ctx, e.a, company, map[string]string{MapCOGS: "1-GRUP", "ngawur": "1110"}); !errors.As(err, &fe) || len(fe) != 2 {
		t.Fatalf("akun induk/kunci asing: %v", err)
	}
	if err := e.svc.SaveMap(ctx, e.a, company, m); err != nil {
		t.Fatal(err)
	}

	// Draf pertama: angka sama dengan contoh modul akuntansi lama.
	full := map[string]string{"1110": "26000", "1130": "13910", "6160": "140", "1210": "5000", "5100": "21000", "4100": "-42000", "2130": "-2000", "4200": "-1050", "1310": "-21000"}
	ref := e.ref(day)
	e.sync(t, day, map[string]int{"created": 1})
	e.wantNet(t, ref, full)
	if memo := e.ias.j[ref].Memo; memo != "Penjualan 2026-03-10 · Pusat (4 nota)" {
		t.Fatalf("keterangan %q", memo)
	}

	// Tanpa perubahan transaksi tidak ada yang ditulis, jadi suntingan akuntan pada draf bertahan.
	e.ias.j[ref].Memo = "disunting akuntan"
	n := e.ias.writes
	e.sync(t, day, map[string]int{"unchanged": 1})
	if e.ias.writes != n || e.ias.j[ref].Memo != "disunting akuntan" {
		t.Fatal("draf tertimpa padahal transaksi tidak berubah")
	}

	// Nota baru saat masih draf: draf yang sama diperbarui.
	extra := e.sale(t, day+" 15:00+07", "completed", "1000", "0", "0", "0", "1000", "1000", "0", "0", "1", "400", "0", cash("1000"))
	e.sync(t, day, map[string]int{"updated": 1})
	if len(e.ias.j) != 1 || !strings.Contains(e.ias.j[ref].Memo, "(5 nota)") {
		t.Fatalf("draf diperbarui: %+v", e.ias.j)
	}
	e.void(t, extra)
	e.sync(t, day, map[string]int{"updated": 1})
	e.wantNet(t, ref, full)

	// Biaya layanan: ikut pendapatan lain sampai akunnya dipetakan, lalu berdiri sendiri; jurnal seimbang di keduanya.
	svc := e.sale(t, day+" 16:00+07", "completed", "1000", "0", "0", "0", "1000", "1000", "0", "0", "1", "400", "0", cash("1000"))
	e.exec(t, `UPDATE sales SET service_pct = 5, service_charge = 50, total = 1050, paid = 1050 WHERE id = $1`, svc)
	e.exec(t, `UPDATE sale_payments SET amount = 1050 WHERE sale_id = $1`, svc)
	withSvc := maps.Clone(full)
	withSvc["1110"], withSvc["5100"], withSvc["4100"], withSvc["1310"], withSvc["4200"] = "27050", "21400", "-43000", "-21400", "-1100"
	e.sync(t, day, map[string]int{"updated": 1})
	e.wantNet(t, ref, withSvc)
	if err := e.svc.SaveMap(ctx, e.a, company, map[string]string{MapServiceIncome: "4300"}); err != nil {
		t.Fatal(err)
	}
	withSvc["4200"], withSvc["4300"] = "-1050", "-50"
	e.sync(t, day, map[string]int{"updated": 1})
	e.wantNet(t, ref, withSvc)
	e.void(t, svc)
	e.sync(t, day, map[string]int{"updated": 1})
	e.wantNet(t, ref, full)

	// Catatan lokal hilang (proses terputus setelah kirim): tidak jadi jurnal ganda.
	e.exec(t, `DELETE FROM ias_journals WHERE tenant_id = $1`, e.a.TenantID)
	e.sync(t, day, map[string]int{"updated": 1})
	if len(e.ias.j) != 1 {
		t.Fatalf("jurnal ganda: %v", e.ias.j)
	}

	// Diposting, lalu nota dibatalkan: hanya selisihnya, di jurnal terpisah, bertanggal hari ini bila periodenya tertutup.
	e.ias.j[ref].status = "posted"
	e.sync(t, day, map[string]int{"unchanged": 1})
	e.void(t, s2)
	e.ias.closed = "2026-03"
	e.sync(t, day, map[string]int{"adjusted": 1})
	e.wantNet(t, ref, full)
	adj := ref + ":adj:1"
	e.wantNet(t, adj, map[string]string{"4100": "9000", "1130": "-8910", "6160": "-90", "5100": "-4000", "1310": "4000"})
	if got := e.ias.j[adj].Date; strings.HasPrefix(got, "2026-03") {
		t.Fatalf("tanggal selisih %s masih di periode tertutup", got)
	}
	e.sync(t, day, map[string]int{"unchanged": 1})
	// Perubahan berikutnya masuk ke draf selisih yang sama; setelah diposting membuat selisih baru.
	e.void(t, s4)
	e.sync(t, day, map[string]int{"adjusted": 1})
	if len(e.ias.j) != 2 {
		t.Fatalf("draf selisih harus dipakai ulang: %v", slices.Collect(maps.Keys(e.ias.j)))
	}
	e.ias.j[adj].status = "posted"
	e.exec(t, `UPDATE sales SET status = 'completed', void_reason = NULL WHERE id = $1`, s4)
	e.sync(t, day, map[string]int{"adjusted": 1})
	e.wantNet(t, ref+":adj:2", map[string]string{"1110": "3000", "1210": "5000", "5100": "3000", "4100": "-8000", "1310": "-3000"})
	// Kembali sama dengan yang terposting: draf selisih dihapus.
	e.void(t, s4)
	e.sync(t, day, map[string]int{"deleted": 1})

	// Hari lain: zona waktu outlet, dibalik di IAS, kirim ulang atas permintaan.
	const next = "2026-03-11"
	e.ias.closed = ""
	e.sync(t, next, map[string]int{"created": 1})
	nref, rev := e.ref(next), "draft"
	e.ias.j[nref].status, e.ias.j[nref].reversal = "posted", &rev
	e.sync(t, next, map[string]int{"reversed": 1})
	list, _, err := e.svc.Journals(ctx, e.a, next, next, "")
	if err != nil || len(list) != 1 || list[0].ReversalStatus == nil {
		t.Fatalf("daftar: %+v %v", list, err)
	}
	if _, err := e.svc.Resend(ctx, e.a, list[0].ID); !errors.Is(err, ErrReversalPending) {
		t.Fatalf("pembalik belum diposting: %v", err)
	}
	rev = "posted"
	if action, err := e.svc.Resend(ctx, e.a, list[0].ID); err != nil || action != "created" {
		t.Fatalf("kirim ulang: %s %v", action, err)
	}
	e.wantNet(t, nref+":adj:1", map[string]string{"1110": "777", "4100": "-777", "5100": "1", "1310": "-1"})
	e.sync(t, next, map[string]int{"unchanged": 1})

	// Draf dihapus akuntan: ditandai saja, tidak muncul lagi sendiri.
	delete(e.ias.j, nref+":adj:1")
	e.sync(t, next, map[string]int{"unchanged": 1})
	if len(e.ias.j) != 3 {
		t.Fatalf("draf yang dihapus muncul lagi: %v", slices.Collect(maps.Keys(e.ias.j)))
	}

	// Sebelum tanggal mulai tidak dijurnal; IAS mati = galat sementara yang dicoba lagi oleh penjadwal.
	e.sale(t, "2026-02-20 10:00+07", "completed", "1000", "0", "0", "0", "1000", "1000", "0", "0", "1", "400", "0", cash("1000"))
	e.sync(t, "2026-02-20", map[string]int{})
	state := map[uuid.UUID]schedState{}
	wib := time.FixedZone("WIB", 7*3600)
	at := func(h, m int) schedState {
		e.svc.tick(ctx, time.Date(2026, 3, 12, h, m, 0, 0, wib), state)
		return state[e.a.OutletID]
	}
	if st := at(7, 29); st.done != "" || !st.retry.IsZero() {
		t.Fatalf("belum jamnya: %+v", st)
	}
	e.ias.down = true
	if st := at(7, 30); st.done != "" || st.retry.IsZero() {
		t.Fatalf("IAS mati harus dicoba lagi: %+v", st)
	}
	e.ias.down = false
	if st := at(7, 45); st.done != "" {
		t.Fatalf("belum waktunya coba lagi: %+v", st)
	}
	if st := at(8, 0); st.done != "2026-03-12 07:30" {
		t.Fatalf("penjadwal tidak selesai: %+v", st)
	}
	// Jam malam ikut mengirim hari berjalan; jam pagi hanya sampai kemarin.
	const today = "2026-03-12"
	e.sale(t, today+" 09:00+07", "completed", "1000", "0", "0", "0", "1000", "1000", "0", "0", "1", "400", "0", cash("1000"))
	e.exec(t, `UPDATE ias_settings SET run_time = '09:30' WHERE tenant_id = $1`, e.a.TenantID)
	if st := at(10, 0); st.done != today+" 09:30" || e.ias.j[e.ref(today)] != nil {
		t.Fatalf("jam pagi: %+v", st)
	}
	e.exec(t, `UPDATE ias_settings SET run_time = '21:00' WHERE tenant_id = $1`, e.a.TenantID)
	if at(21, 0); e.ias.j[e.ref(today)] == nil {
		t.Fatal("jam malam harus mengirim hari berjalan")
	}

	// Kirim manual mengikuti rentang pilihan walau sebelum tanggal mulai.
	if err := e.svc.Start(ctx, e.a, "sales", "2026-02-20", "2026-02-20"); err != nil {
		t.Fatal(err)
	}
	for i := 0; ; i++ {
		st, err := e.svc.Settings(ctx, e.a)
		if err != nil || i > 100 {
			t.Fatalf("kirim manual tidak selesai: %v", err)
		}
		if !st.Running {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if e.ias.j[e.ref("2026-02-20")] == nil {
		t.Fatal("kirim manual sebelum tanggal mulai harus terkirim")
	}

	// Kirim manual butuh jenis yang dikenal.
	if err := e.svc.Start(ctx, e.a, "shared", day, day); !errors.As(err, &fe) || fe["group"] == "" {
		t.Fatalf("jenis tak dikenal: %v", err)
	}

	// Tenant lain tidak melihat apa pun.
	other := e.a
	other.TenantID = uuid.New()
	if list, _, err := e.svc.Journals(ctx, other, day, next, ""); err != nil || len(list) != 0 {
		t.Fatalf("isolasi tenant: %v %v", list, err)
	}
}

func TestPurchaseJournal(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	const day = "2026-03-20"
	company := e.connect(t, "sk_uji")
	if err := e.svc.SaveSchedule(ctx, e.a, ScheduleInput{Active: true, RunTime: "01:00", StartDate: "2026-03-01"}); err != nil {
		t.Fatal(err)
	}
	supplier, p1, p2, pr := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	e.exec(t, `INSERT INTO suppliers (id, tenant_id, name) VALUES ($1, $2, 'Pemasok Uji')`, supplier, e.a.TenantID)
	buy := func(id uuid.UUID, typ, subtotal, tax, other, total string) {
		e.exec(t, `INSERT INTO purchases (id, tenant_id, outlet_id, doc_no, idempotency_key, request_hash, supplier_id, purchase_date, payment_type, subtotal, tax_amount, other_cost, total)
			VALUES ($1, $2, $3, $4, $5, 'h', $6, $7::date, $8, $9, $10, $11, $12)`, id, e.a.TenantID, e.a.OutletID, "PB-"+id.String()[:8], id.String(), supplier, day, typ, subtotal, tax, other, total)
	}
	buy(p1, "credit", "100000", "11000", "5000", "116000")
	buy(p2, "cash", "20000", "0", "0", "20000")
	// Retur 10.000 + PPN 1.100: potong hutang 6.100, sisanya 5.000 jadi kredit pemasok; harga pokok 2 × 4.500.
	e.exec(t, `INSERT INTO purchase_returns (id, tenant_id, outlet_id, purchase_id, supplier_id, doc_no, idempotency_key, request_hash, return_date, subtotal, tax_amount, total, payable_cut, refund,
		refund_method, refund_method_id, refund_method_name) VALUES ($1, $2, $3, $4, $5, $6, $7, 'h', $8::date, 10000, 1100, 11100, 6100, 5000, 'supplier_credit', $9, 'Kredit Pemasok')`,
		pr, e.a.TenantID, e.a.OutletID, p1, supplier, "RB-"+pr.String()[:8], pr.String(), day, e.credit)
	e.exec(t, `INSERT INTO purchase_return_lines (tenant_id, return_id, position, purchase_position, item_id, item_sku, item_name, unit_name, qty, value, unit_cost)
		VALUES ($1, $2, 1, 1, $3, 'SKU-1', 'Barang Uji', 'Pcs', 2, 10000, 4500)`, e.a.TenantID, pr, e.item)
	e.sale(t, day+" 10:00+07", "completed", "1000", "0", "0", "0", "1000", "1000", "0", "0", "1", "400", "0", pay{e.cash, "cash", "1000", "0", "store"})

	// Pemetaan pembelian belum lengkap: penjualan tetap terkirim, kekurangannya dilaporkan.
	m := map[string]string{MapSalesRevenue: "4100", MapCOGS: "5100", MapInventory: "1310", methodKey(e.cash): "1110"}
	if err := e.svc.SaveMap(ctx, e.a, company, m); err != nil {
		t.Fatal(err)
	}
	d, _ := time.Parse(dateLayout, day)
	run := func() (map[string]int, error) {
		return e.svc.Sync(ctx, e.a.TenantID, []uuid.UUID{e.a.OutletID}, sourcesOf(""), d, d)
	}
	var miss *MissingMappingError
	if got, err := run(); !errors.As(err, &miss) || got["created"] != 1 || e.ias.j[e.ref(day)] == nil {
		t.Fatalf("penjualan harus tetap terkirim: %v %v", got, err)
	}
	if err := e.svc.SaveMap(ctx, e.a, company, map[string]string{MapPayable: "2110", MapTaxIn: "1330", MapStockVariance: "5200", methodKey(e.credit): "1320"}); err != nil {
		t.Fatal(err)
	}
	if got, err := run(); err != nil || !maps.Equal(got, map[string]int{"created": 2, "unchanged": 1}) {
		t.Fatalf("pembelian: %v %v", got, err)
	}
	pre := e.a.OutletID.String() + ":"
	e.wantNet(t, pre+"purchases_daily:"+day, map[string]string{"1310": "125000", "1330": "11000", "2110": "-116000", "1110": "-20000"})
	e.wantNet(t, pre+"purchase_returns_daily:"+day, map[string]string{"2110": "6100", "1320": "5000", "1310": "-9000", "1330": "-1100", "5200": "-1000"})
	if memo := e.ias.j[pre+"purchases_daily:"+day].Memo; memo != "Pembelian 2026-03-20 · Pusat (2 nota)" {
		t.Fatalf("keterangan %q", memo)
	}
}

// Dua outlet di dua perusahaan IAS: arah jurnal, opname, mutasi, dan pindah perusahaan.
func TestCompaniesPerOutlet(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a1, a2, b := e.a.OutletID, uuid.New(), uuid.New() // a1 + a2 di PT Satu, b di PT Dua
	e.exec(t, `INSERT INTO outlets (id, tenant_id, code, name) VALUES ($1, $3, 'a2', 'Cabang A2'), ($2, $3, 'b', 'Cabang B')`, a2, b, e.a.TenantID)
	e.a.Outlets[a2], e.a.Outlets[b] = true, true
	one := e.connect(t, "sk_uji")
	two := e.connect(t, "sk_dua")
	if again := e.connect(t, "sk_uji"); again != one {
		t.Fatal("kunci baru untuk perusahaan yang sama tidak boleh membuat perusahaan ganda")
	}
	if err := e.svc.SaveSchedule(ctx, e.a, ScheduleInput{Active: true, RunTime: "01:00", StartDate: "2026-03-01"}); err != nil {
		t.Fatal(err)
	}
	m := map[string]string{MapInventory: "1310", MapStockVariance: "5200", MapInterReceivable: "1400", MapInterPayable: "2400", MapSalesRevenue: "4100", MapCOGS: "5100", methodKey(e.cash): "1110"}
	for _, c := range []uuid.UUID{one, two} {
		if err := e.svc.SaveMap(ctx, e.a, c, m); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.svc.SetOutlet(ctx, e.a, b, two); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.SetOutlet(ctx, e.a, uuid.New(), two); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outlet di luar akses: %v", err)
	}
	var fe FieldErrors
	if err := e.svc.SetOutlet(ctx, e.a, b, uuid.New()); !errors.As(err, &fe) {
		t.Fatalf("perusahaan asing: %v", err)
	}

	// Barang titipan tidak ikut opname maupun mutasi.
	owner, titip := uuid.New(), uuid.New()
	e.exec(t, `INSERT INTO item_owners (id, tenant_id, name) VALUES ($1, $2, 'Penitip')`, owner, e.a.TenantID)
	e.exec(t, `INSERT INTO items (id, tenant_id, sku, name, unit_id, owner_id) VALUES ($1, $2, 'SKU-T', 'Titipan', $3, $4)`, titip, e.a.TenantID, e.unit, owner)

	const day = "2026-03-10"
	move := func(from, to uuid.UUID, sent, received string) {
		id := uuid.New()
		e.exec(t, `INSERT INTO stock_transfers (id, tenant_id, doc_no, idempotency_key, request_hash, from_outlet_id, from_bucket, to_outlet_id, to_bucket, status, sent_at, received_at)
			VALUES ($1, $2, $3, $4, 'h', $5, 'display', $6, 'warehouse', 'received', $7::date - 3, $8::timestamptz)`, id, e.a.TenantID, "MT-"+id.String()[:8], id.String(), from, to, day, day+" 10:00+07")
		e.exec(t, `INSERT INTO stock_transfer_lines (tenant_id, transfer_id, item_id, qty_sent, qty_received, unit_cost) VALUES ($1, $2, $3, $5, $6, 1000), ($1, $2, $4, $5, $6, 999)`,
			e.a.TenantID, id, e.item, titip, sent, received)
	}
	move(a1, a2, "10", "8") // sama perusahaan: hanya kurang 2
	move(a1, a2, "5", "5")  // sama perusahaan, lengkap: tidak dijurnal
	move(a1, a1, "7", "7")  // antar bucket: tidak dijurnal
	move(a1, b, "6", "5")   // beda perusahaan, kurang 1
	count := uuid.New()
	e.exec(t, `INSERT INTO stock_counts (id, tenant_id, outlet_id, doc_no, bucket, status, completed_at) VALUES ($1, $2, $3, 'OP-1', 'display', 'completed', $4::timestamptz)`, count, e.a.TenantID, b, day+" 12:00+07")
	e.exec(t, `INSERT INTO stock_count_lines (tenant_id, count_id, item_id, snapshot_qty, counted_qty, diff, unit_cost) VALUES ($1, $2, $3, 10, 7, -3, 1000), ($1, $2, $4, 10, 1, -9, 999)`, e.a.TenantID, count, e.item, titip)

	d, _ := time.Parse(dateLayout, day)
	run := func(day time.Time, want map[string]int) {
		t.Helper()
		if got, err := e.svc.Sync(ctx, e.a.TenantID, []uuid.UUID{a1, a2, b}, sourcesOf(""), day, day); err != nil || !maps.Equal(got, want) {
			t.Fatalf("sync: %v %v, mau %v", got, err, want)
		}
	}
	run(d, map[string]int{"created": 3})
	ref := func(prefix string, outlet uuid.UUID, src, day string) string {
		return prefix + outlet.String() + ":" + src + ":" + day
	}
	out, in := ref("", a1, SourceStockTransfersDaily, day), ref("2|", b, SourceStockTransfersDaily, day)
	e.wantNet(t, out, map[string]string{"5200": "3000", "1400": "5000", "1310": "-8000"})
	e.wantNet(t, in, map[string]string{"1310": "5000", "2400": "-5000"})
	e.wantNet(t, ref("2|", b, SourceStockCountsDaily, day), map[string]string{"5200": "3000", "1310": "-3000"})
	if memo := e.ias.j[out].Memo; !strings.Contains(memo, "(2 mutasi)") {
		t.Fatalf("keterangan %q", memo)
	}

	// Outlet yang sudah punya jurnal dipindah: hari lama tetap di perusahaan asal, hari berikutnya ke yang baru.
	if err := e.svc.SetOutlet(ctx, e.a, b, one); err != nil {
		t.Fatal(err)
	}
	st, err := e.svc.Settings(ctx, e.a)
	if err != nil || len(st.Outlets) != 3 || len(st.Companies) != 2 {
		t.Fatalf("status: %+v %v", st, err)
	}
	for _, o := range st.Outlets {
		if o.ID == b && (o.CompanyID != one || deref(o.FromDate) != "2026-03-11") || o.ID == a1 && (o.CompanyID != one || o.FromDate != nil) {
			t.Fatalf("arah outlet: %+v", o)
		}
	}
	run(d, map[string]int{"unchanged": 3})
	list, _, err := e.svc.Journals(ctx, e.a, day, day, "")
	if err != nil || len(list) != 3 || slices.ContainsFunc(list, func(j Journal) bool { return (j.CompanyName == "PT Dua") != (j.OutletName == "Cabang B") }) {
		t.Fatalf("perusahaan di daftar: %+v %v", list, err)
	}

	// Salah arah: draf dihapus di IAS, lalu outlet dipindah; hari yang sama terkirim ke perusahaan yang benar.
	delete(e.ias.j, in)
	delete(e.ias.j, ref("2|", b, SourceStockCountsDaily, day))
	run(d, map[string]int{"unchanged": 3})
	if err := e.svc.SetOutlet(ctx, e.a, b, one); err != nil {
		t.Fatal(err)
	}
	// Kini satu perusahaan: mutasi a1 -> b tinggal kekurangannya, dan sisi penerima tidak dijurnal.
	run(d, map[string]int{"created": 1, "updated": 1})
	e.wantNet(t, out, map[string]string{"5200": "3000", "1310": "-3000"})
	e.wantNet(t, ref("", b, SourceStockCountsDaily, day), map[string]string{"5200": "3000", "1310": "-3000"})

	// Kunci satu perusahaan dicabut: perusahaan lain tetap terkirim, penyebabnya tercatat.
	if err := e.svc.SetOutlet(ctx, e.a, a2, two); err != nil {
		t.Fatal(err)
	}
	const next = "2026-03-11"
	for _, o := range []uuid.UUID{a2, a1} {
		e.a.OutletID = o
		e.sale(t, next+" 10:00+07", "completed", "1000", "0", "0", "0", "1000", "1000", "0", "0", "1", "400", "0", pay{e.cash, "cash", "1000", "0", "store"})
	}
	e.ias.revoked = "sk_dua"
	n, _ := time.Parse(dateLayout, next)
	got, err := e.svc.Sync(ctx, e.a.TenantID, []uuid.UUID{a2, a1}, sourcesOf(""), n, n)
	if !hasStatus(err, 401) || got["created"] != 1 || e.ias.j[ref("", a1, SourceSalesDaily, next)] == nil {
		t.Fatalf("kunci dicabut: %v %v", got, err)
	}
	if st, _ := e.svc.Settings(ctx, e.a); st.ErrorCode != "IAS_AUTH" || !strings.HasPrefix(st.ErrorDetail, "PT Dua · ") {
		t.Fatalf("status kunci dicabut: %+v", st)
	}
	if err := e.svc.Disconnect(ctx, e.a, two); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Sync(ctx, e.a.TenantID, []uuid.UUID{a2, a1}, sourcesOf(""), n, n); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("perusahaan diputus: %v", err)
	}
}
