package platformadmin

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// Hapus outlet A: semua data A hilang; stok outlet B, saldo deposit, dan tagihan B yang dilunasi di A tidak berubah.
func TestHapusOutletPermanen(t *testing.T) {
	e := newEnv(t, "")
	ctx := context.Background()
	adminID, email, pw := e.newAdmin(t, "Penghapus")
	a := Actor{ID: adminID, Name: "Penghapus"}
	if _, err := e.admin.Exec(ctx, `INSERT INTO platform_admin_roles (admin_id, role_id) SELECT $1, id FROM platform_roles WHERE is_system`, adminID); err != nil {
		t.Fatal(err)
	}
	f := e.newTenant(t)
	t.Cleanup(func() { // cleanup newTenant hanya mengenal beberapa tabel
		if _, err := e.admin.Exec(ctx, `SELECT tenant_purge_core($1::uuid)`, f.ID); err != nil {
			t.Errorf("bersihkan tenant uji: %v", err)
		}
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.admin.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
	}
	str := func(sql string, args ...any) (v string) {
		t.Helper()
		if err := e.admin.QueryRow(ctx, `SELECT coalesce((`+sql+`)::text, '')`, args...).Scan(&v); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
		return v
	}
	eq := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s = %q, mau %q", what, got, want)
		}
	}

	unit, item, member, method, owner := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	A, B := f.Outlet1, f.Outlet2
	exec(`INSERT INTO units (id, tenant_id, name) VALUES ($1, $2, 'Pcs')`, unit, f.ID)
	exec(`INSERT INTO items (id, tenant_id, sku, name, unit_id) VALUES ($1, $2, 'X-1', 'Barang', $3)`, item, f.ID, unit)
	exec(`INSERT INTO members (id, tenant_id, code, name, points) VALUES ($1, $2, 'M1', 'Budi', 7)`, member, f.ID)
	exec(`INSERT INTO payment_methods (id, tenant_id, name, kind) VALUES ($1, $2, 'Transfer uji', 'transfer')`, method, f.ID)
	exec(`INSERT INTO item_owners (id, tenant_id, name, paid_total) VALUES ($1, $2, 'Titip', 150)`, owner, f.ID)
	for o, share := range map[uuid.UUID]int{A: 100, B: 80} { // hutang ke pemilik = 180 − 150 = 30
		exec(`INSERT INTO sales_daily_owner_summary (tenant_id, outlet_id, day, owner_id, share) VALUES ($1, $2, '2026-01-01', $3, $4)`, f.ID, o, owner, share)
	}

	// Rantai revisi nota di A (saling menunjuk) + satu nota di B.
	s1, s2, sB := uuid.New(), uuid.New(), uuid.New()
	sale := func(id, outlet uuid.UUID, no string) {
		exec(`INSERT INTO sales (id, tenant_id, outlet_id, doc_no, idempotency_key, request_hash, subtotal, discount, tax_store_pct, tax_gov_pct,
			tax_store, tax_gov, other_cost, total, paid, change, receivable, member_id)
			VALUES ($1, $2, $3, $4, 'kunci-' || $4::text, 'h', 100, 0, 0, 0, 0, 0, 0, 100, 0, 0, 100, $5)`, id, f.ID, outlet, no, member)
	}
	sale(s1, A, "NOTA-A1")
	sale(s2, A, "NOTA-A2")
	sale(sB, B, "NOTA-B1")
	exec(`UPDATE sales SET revision = 2, supersedes_id = $1, root_id = $1 WHERE id = $2`, s1, s2)
	exec(`UPDATE sales SET status = 'superseded', superseded_by = $2 WHERE id = $1`, s1, s2)

	// Mutasi A -> B sudah diterima: stok B (5) harus bertahan walau dokumennya hilang.
	tr := uuid.New()
	exec(`INSERT INTO stock_transfers (id, tenant_id, doc_no, idempotency_key, request_hash, from_outlet_id, from_bucket, to_outlet_id, to_bucket, status)
		VALUES ($1, $2, 'MT-1', 'kunci-mt-1', 'h', $3, 'display', $4, 'display', 'sent')`, tr, f.ID, A, B)
	for _, m := range []struct {
		o        uuid.UUID
		qty, bal int
		ref      string
	}{{A, 10, 10, "OPENING"}, {A, -5, 5, "TRANSFER_OUT"}, {B, 5, 5, "TRANSFER_IN"}} {
		exec(`INSERT INTO stock_movements (tenant_id, outlet_id, item_id, bucket, qty_delta, balance_after, ref_type, ref_id) VALUES ($1, $2, $3, 'display', $4, $5, $6, $7)`,
			f.ID, m.o, item, m.qty, m.bal, m.ref, tr)
	}
	for _, o := range []uuid.UUID{A, B} {
		exec(`INSERT INTO stock_balances (tenant_id, outlet_id, item_id, bucket, qty) VALUES ($1, $2, $3, 'display', 5)`, f.ID, o, item)
	}

	// Deposit diisi di A, terpakai di B: saldo 30.
	exec(`INSERT INTO member_deposit_movements (tenant_id, member_id, outlet_id, kind, amount, balance_after, method, method_id, idempotency_key)
		VALUES ($1, $2, $3, 'TOPUP', 100, 100, 'transfer', $4, 'kunci-dep-1')`, f.ID, member, A, method)
	exec(`INSERT INTO member_deposit_movements (tenant_id, member_id, outlet_id, kind, amount, balance_after) VALUES ($1, $2, $3, 'SALE_PAYMENT', -70, 30)`, f.ID, member, B)

	// Pelunasan silang: setA diterima di A untuk piutang A dan B; setB diterima di B hanya untuk piutang A.
	recA, recB, setA, setB := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO receivables (id, tenant_id, outlet_id, sale_id, member_id, amount) VALUES ($1, $2, $3, $4, $5, 100)`, recA, f.ID, A, s2, member)
	exec(`INSERT INTO receivables (id, tenant_id, outlet_id, sale_id, member_id, amount) VALUES ($1, $2, $3, $4, $5, 100)`, recB, f.ID, B, sB, member)
	for id, o := range map[uuid.UUID]uuid.UUID{setA: A, setB: B} {
		exec(`INSERT INTO receivable_settlements (id, tenant_id, outlet_id, member_id, doc_no, idempotency_key, request_hash, mode, method, method_id, method_name, total)
			VALUES ($1, $2, $3, $4, $1::uuid::text, $1::uuid::text, 'h', 'auto', 'transfer', $5, 'T', 50)`, id, f.ID, o, member, method)
	}
	pay := func(rec, outlet, set uuid.UUID) {
		k := uuid.NewString()
		exec(`INSERT INTO receivable_payments (tenant_id, receivable_id, outlet_id, doc_no, idempotency_key, request_hash, method, method_id, method_name, amount, settlement_id)
			VALUES ($1, $2, $3, $4, $4, 'h', 'transfer', $5, 'T', 25, $6)`, f.ID, rec, outlet, k, method, set)
	}
	pay(recA, A, setA)
	pay(recB, A, setA)
	pay(recA, B, setB)

	purge := func(o uuid.UUID, name string) error {
		_, err := e.svc.PurgeOutlet(ctx, a, f.ID, o, name)
		return err
	}
	// Penolakan: aktif, nama salah, mutasi di jalan, tenant lain, tak ada.
	if err := purge(A, "Outlet A"); !errors.Is(err, ErrOutletActive) {
		t.Fatalf("outlet aktif: %v", err)
	}
	exec(`UPDATE outlets SET active = false WHERE id = $1`, A)
	if err := purge(A, "salah"); !errors.Is(err, ErrNameMismatch) {
		t.Fatalf("nama salah: %v", err)
	}
	if err := purge(A, "Outlet A"); !errors.Is(err, ErrOutletTransit) {
		t.Fatalf("mutasi di jalan: %v", err)
	}
	exec(`UPDATE stock_transfers SET status = 'received', received_at = now() WHERE id = $1`, tr)
	other := e.newTenant(t)
	if _, err := e.svc.PurgeOutlet(ctx, a, other.ID, A, "Outlet A"); !errors.Is(err, ErrOutletNotFound) {
		t.Fatalf("outlet milik tenant lain: %v", err)
	}
	eq("nota sebelum hapus", str(`SELECT count(*) FROM sales WHERE tenant_id = $1`, f.ID), "3")

	tok := e.loginToken(t, email, pw)
	path := "/platform/tenants/" + f.ID.String() + "/outlets/" + A.String() + "/purge"
	if rec := e.do(http.MethodPost, path, tok, `{"confirm_name":"Outlet A"}`); rec.Code != http.StatusOK {
		t.Fatalf("hapus outlet: %d %s", rec.Code, rec.Body)
	}

	eq("outlet tersisa", str(`SELECT string_agg(name, ',') FROM outlets WHERE tenant_id = $1`, f.ID), "Outlet B")
	eq("nota tersisa", str(`SELECT string_agg(doc_no, ',') FROM sales WHERE tenant_id = $1`, f.ID), "NOTA-B1")
	eq("mutasi", str(`SELECT count(*) FROM stock_transfers WHERE tenant_id = $1`, f.ID), "0")
	eq("saldo stok B", str(`SELECT sum(qty)::int FROM stock_balances WHERE tenant_id = $1`, f.ID), "5")
	eq("ledger stok B", str(`SELECT sum(qty_delta)::int FROM stock_movements WHERE tenant_id = $1`, f.ID), "5")
	eq("saldo deposit", str(`SELECT balance_after::int FROM member_deposit_movements WHERE tenant_id = $1 ORDER BY id DESC LIMIT 1`, f.ID), "30")
	eq("ledger deposit", str(`SELECT sum(amount)::int FROM member_deposit_movements WHERE tenant_id = $1 AND outlet_id = $2`, f.ID, B), "30")
	eq("poin", str(`SELECT points FROM members WHERE id = $1`, member), "7")
	eq("piutang tersisa", str(`SELECT string_agg(id::text, ',') FROM receivables WHERE tenant_id = $1`, f.ID), recB.String())
	eq("pelunasan piutang B", str(`SELECT sum(amount)::int FROM receivable_payments WHERE tenant_id = $1 AND outlet_id = $2 AND receivable_id = $3`, f.ID, B, recB), "25")
	eq("bukti pelunasan", str(`SELECT string_agg(id::text, ',') FROM receivable_settlements WHERE tenant_id = $1 AND outlet_id = $2`, f.ID, B), setA.String())
	eq("hutang pemilik titipan", str(`SELECT (SELECT sum(share) FROM sales_daily_owner_summary WHERE owner_id = o.id)::int - paid_total::int FROM item_owners o WHERE id = $1`, owner), "30")
	eq("audit platform", str(`SELECT count(*) FROM platform_audit_log WHERE tenant_id = $1 AND action = $2`, f.ID, ActionOutletPurge), "1")
	eq("tenant lain", str(`SELECT count(*) FROM outlets WHERE tenant_id = $1`, other.ID), "2")

	exec(`UPDATE outlets SET active = false WHERE id = $1`, B)
	if err := purge(B, "Outlet B"); !errors.Is(err, ErrLastOutlet) {
		t.Fatalf("outlet terakhir: %v", err)
	}
}

// Setiap tabel yang merujuk outlets harus tercakup; tabel baru tanpa syarat akan gagal di sini, bukan di produksi.
func TestHapusOutletMencakupSemuaTabel(t *testing.T) {
	e := newEnv(t, "")
	var missing *string
	if err := e.admin.QueryRow(context.Background(), `SELECT string_agg(DISTINCT conrelid::regclass::text, ', ') FROM pg_constraint
		WHERE contype = 'f' AND confrelid = 'outlets'::regclass AND outlet_purge_cond(conrelid) IS NULL`).Scan(&missing); err != nil {
		t.Fatal(err)
	}
	if missing != nil {
		t.Errorf("tidak ikut terhapus: %s", *missing)
	}
}
