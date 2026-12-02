package db

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Hak akses DB (migration 00130): fungsi SECURITY DEFINER tidak boleh dapat dieksekusi PUBLIC, dan aciraba_app tidak
// boleh memegang hak langsung pada user_identities (tabel tanpa RLS yang hanya diakses lewat fungsi auth_identity_*).
func TestDefinerFunctionsAndIdentitiesPrivileges(t *testing.T) {
	adminURL := os.Getenv("TEST_ADMIN_DATABASE_URL")
	if adminURL == "" {
		t.Skip("TEST_ADMIN_DATABASE_URL tidak di-set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var applied bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM goose_db_version WHERE version_id = 130 AND is_applied)`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if !applied {
		t.Skip("migration 00130 belum diterapkan pada DB uji")
	}

	rows, err := pool.Query(ctx, `
		SELECT p.oid::regprocedure::text FROM pg_proc p
		 WHERE p.pronamespace = 'public'::regnamespace AND p.prosecdef
		   AND EXISTS (SELECT 1 FROM aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
		                WHERE a.grantee = 0 AND a.privilege_type = 'EXECUTE')`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var sig string
		_ = rows.Scan(&sig)
		t.Errorf("fungsi SECURITY DEFINER dapat dieksekusi PUBLIC: %s", sig)
	}
	rows.Close()

	var has bool
	if err := pool.QueryRow(ctx, `SELECT has_table_privilege('aciraba_app', 'user_identities', 'SELECT,INSERT,UPDATE,DELETE')`).Scan(&has); err != nil {
		t.Fatal(err)
	}
	if has {
		t.Error("aciraba_app tidak boleh punya hak langsung pada user_identities")
	}
	if err := pool.QueryRow(ctx, `SELECT has_function_privilege('aciraba_app', 'auth_identity_user(text,text)', 'EXECUTE')`).Scan(&has); err != nil || !has {
		t.Errorf("aciraba_app tetap harus bisa memakai auth_identity_user: has=%v err=%v", has, err)
	}
}
