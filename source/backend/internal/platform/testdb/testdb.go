// Package testdb: pembantu test integrasi (hanya diimpor berkas _test.go).
package testdb

import (
	"context"
	"fmt"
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
