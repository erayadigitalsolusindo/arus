package platformadmin

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// Penerima push: broadcast, saring tenant/pengguna, dan bukan-admin ditolak.
func TestPushTargets(t *testing.T) {
	e := newEnv(t, "")
	a := mustActor(t, e)
	f := e.newTenant(t)
	ctx := context.Background()

	roleID, userID := uuid.New(), uuid.New()
	if _, err := e.admin.Exec(ctx, `INSERT INTO roles (id, tenant_id, name) VALUES ($1, $2, 'r')`, roleID, f.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.admin.Exec(ctx, `INSERT INTO users (id, tenant_id, role_id, email, name, password_hash) VALUES ($1, $2, $3, $4, 'K', 'x')`,
		userID, f.ID, roleID, userID.String()+"@uji.test"); err != nil {
		t.Fatal(err)
	}
	tok := "tok-uji-" + userID.String()
	if _, err := e.admin.Exec(ctx, `INSERT INTO push_tokens (tenant_id, token, user_id, outlet_id) VALUES ($1, $2, $3, $4)`, f.ID, tok, userID, uuid.New()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = e.admin.Exec(ctx, `DELETE FROM push_inbox WHERE tenant_id = $1`, f.ID)
		_, _ = e.admin.Exec(ctx, `DELETE FROM push_tokens WHERE tenant_id = $1`, f.ID)
		_, _ = e.admin.Exec(ctx, `DELETE FROM users WHERE tenant_id = $1`, f.ID)
		_, _ = e.admin.Exec(ctx, `DELETE FROM roles WHERE tenant_id = $1`, f.ID)
	})

	count := func(admin uuid.UUID, tenants, users []uuid.UUID) (n int, err error) {
		rows, err := e.app.Query(ctx, `SELECT token FROM platform_push_targets($1, $2, $3) WHERE token = $4`, admin, tenants, users, tok)
		if err != nil {
			return 0, err
		}
		defer rows.Close()
		for rows.Next() {
			n++
		}
		return n, rows.Err()
	}
	for name, c := range map[string]struct {
		tenants, users []uuid.UUID
		want           int
	}{
		"broadcast":    {nil, nil, 1},
		"tenant cocok": {[]uuid.UUID{f.ID}, nil, 1},
		"tenant lain":  {[]uuid.UUID{uuid.New()}, nil, 0},
		"user cocok":   {nil, []uuid.UUID{userID}, 1},
		"user lain":    {nil, []uuid.UUID{uuid.New()}, 0},
	} {
		if n, err := count(a.ID, c.tenants, c.users); err != nil || n != c.want {
			t.Fatalf("%s: n=%d err=%v", name, n, err)
		}
	}
	// kotak masuk: satu baris per pengguna penerima
	var n int
	if err := e.app.QueryRow(ctx, `SELECT platform_push_inbox_add($1, $2, NULL, 'info', 'Judul', 'Isi')`, a.ID, []uuid.UUID{f.ID}).Scan(&n); err != nil || n != 1 {
		t.Fatalf("inbox n=%d err=%v", n, err)
	}
	if _, err := count(uuid.New(), nil, nil); err == nil {
		t.Fatal("bukan admin harus ditolak")
	}
}
