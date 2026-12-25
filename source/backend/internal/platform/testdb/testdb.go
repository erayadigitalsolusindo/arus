// Package testdb: pembantu test integrasi (hanya diimpor berkas _test.go).
package testdb

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// dropSQL menghapus semua baris satu tenant dari setiap tabel ber-kolom tenant_id (dari katalog, jadi tabel baru ikut), lalu
// tenant-nya. Urutan FK tidak perlu diketahui: tabel yang masih dirujuk diulang di putaran berikutnya sampai tidak ada
// kemajuan. Sengaja bukan tenant_purge_core(): fungsi itu memakai ALTER TABLE, yang mengunci tabel DB dev bersama.
const dropSQL = `DO $$
DECLARE
	t    uuid := '%s';
	todo text[];
	rest text[];
	n    text;
	why  text;
BEGIN
	SELECT array_agg(c.oid::regclass::text) INTO todo FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid
	 WHERE c.relkind = 'r' AND c.relnamespace = 'public'::regnamespace AND c.relname <> 'platform_audit_log'
	   AND a.attname = 'tenant_id' AND NOT a.attisdropped;
	LOOP
		rest := '{}';
		FOREACH n IN ARRAY todo LOOP
			BEGIN
				EXECUTE 'DELETE FROM ' || n || ' WHERE tenant_id = $1' USING t;
			EXCEPTION WHEN foreign_key_violation OR restrict_violation THEN
				rest := rest || n;
				why := SQLERRM;
			END;
		END LOOP;
		EXIT WHEN cardinality(rest) = 0;
		IF cardinality(rest) = cardinality(todo) THEN
			RAISE EXCEPTION 'tabel tidak bisa dibersihkan: %% (%%)', rest, why;
		END IF;
		todo := rest;
	END LOOP;
	DELETE FROM tenants WHERE id = t;
END $$`

// DropTenants menghapus tenant uji beserta seluruh datanya; test GAGAL bila ada yang tersisa, supaya tenant uji tidak
// menumpuk diam-diam di DB dev. admin = koneksi pemilik skema (melewati RLS).
func DropTenants(t *testing.T, admin *pgxpool.Pool, ids ...uuid.UUID) {
	t.Helper()
	for _, id := range ids {
		if _, err := admin.Exec(context.Background(), fmt.Sprintf(dropSQL, id)); err != nil {
			t.Errorf("tenant uji %s tidak terhapus: %v", id, err)
		}
	}
}

// Env = koneksi ke DB uji: App = role aplikasi (RLS berlaku), Admin = pemilik skema.
type Env struct{ App, Admin *pgxpool.Pool }

// Open membuka DB uji; test di-SKIP bila TEST_DATABASE_URL/TEST_ADMIN_DATABASE_URL kosong.
func Open(t *testing.T) Env {
	t.Helper()
	open := func(name string) *pgxpool.Pool {
		url := os.Getenv(name)
		if url == "" {
			t.Skip(name + " tidak di-set")
		}
		pool, err := pgxpool.New(context.Background(), url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool
	}
	return Env{App: open("TEST_DATABASE_URL"), Admin: open("TEST_ADMIN_DATABASE_URL")}
}

// Exec menjalankan satu pernyataan sebagai pemilik skema.
func (e Env) Exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.Admin.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
}

// Num membaca satu angka sebagai teks (sebagai pemilik skema).
func (e Env) Num(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var s string
	if err := e.Admin.QueryRow(context.Background(), `SELECT (`+sql+`)::text`, args...).Scan(&s); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
	return s
}

// Tenant = tenant uji sementara: dua outlet, satu pengguna ber-akses keduanya, dan metode bayar bawaan.
type Tenant struct {
	ID, Outlet, Outlet2, User               uuid.UUID
	Cash, Transfer, Deposit, SupplierCredit uuid.UUID
}

// NewTenant membuat tenant sementara; dihapus lengkap saat test selesai.
func (e Env) NewTenant(t *testing.T) Tenant {
	t.Helper()
	n := Tenant{ID: uuid.New(), Outlet: uuid.New(), Outlet2: uuid.New(),
		Cash: uuid.New(), Transfer: uuid.New(), Deposit: uuid.New(), SupplierCredit: uuid.New()}
	t.Cleanup(func() { DropTenants(t, e.Admin, n.ID) })
	e.Exec(t, `INSERT INTO tenants (id, code, name) VALUES ($1, $2, 'UJI-UANG')`, n.ID, "uu-"+n.ID.String()[:8])
	e.Exec(t, `INSERT INTO outlets (id, tenant_id, code, name) VALUES ($1, $3, 'a', 'Outlet A'), ($2, $3, 'b', 'Outlet B')`, n.Outlet, n.Outlet2, n.ID)
	e.Exec(t, `INSERT INTO payment_methods (id, tenant_id, name, kind, is_system) VALUES ($1, $5, 'Tunai', 'cash', true),
		($2, $5, 'Transfer', 'transfer', false), ($3, $5, 'Deposit Member', 'deposit', true), ($4, $5, 'Kredit Pemasok', 'supplier_credit', true),
		(gen_random_uuid(), $5, 'DP Reservasi', 'reservation', true)`,
		n.Cash, n.Transfer, n.Deposit, n.SupplierCredit, n.ID)
	n.User = e.NewUser(t, n, "x", "{}", n.Outlet, n.Outlet2)
	return n
}

// NewUser menambah pengguna ber-role `perms` (JSON izin) dengan akses ke outlet yang disebut.
func (e Env) NewUser(t *testing.T, n Tenant, passwordHash, perms string, outlets ...uuid.UUID) uuid.UUID {
	t.Helper()
	role, user := uuid.New(), uuid.New()
	e.Exec(t, `INSERT INTO roles (id, tenant_id, name, permissions) VALUES ($1, $2, $3, $4::jsonb)`, role, n.ID, "R-"+role.String()[:8], perms)
	e.Exec(t, `INSERT INTO users (id, tenant_id, role_id, email, name, password_hash) VALUES ($1, $2, $3, $4, $5, $6)`,
		user, n.ID, role, user.String()+"@example.test", "Pengguna "+user.String()[:4], passwordHash)
	for _, o := range outlets {
		e.Exec(t, `INSERT INTO user_outlets (tenant_id, user_id, outlet_id) VALUES ($1, $2, $3)`, n.ID, user, o)
	}
	return user
}

// Race menjalankan fn(0..n-1) serentak dan mengembalikan galatnya menurut urutan.
func Race(n int, fn func(i int) error) []error {
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			<-start
			errs[i] = fn(i)
		})
	}
	close(start)
	wg.Wait()
	return errs
}
