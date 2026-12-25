package outlet

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/db"
)

// tableEnv = newEnv yang membersihkan mejanya sebelum outlet dihapus.
func tableEnv(t *testing.T) *env {
	e := newEnv(t)
	t.Cleanup(func() {
		_, _ = e.admin.Exec(context.Background(), `DELETE FROM fnb_tables WHERE tenant_id = $1`, e.tenant)
	})
	return e
}

func TestTableMaster(t *testing.T) {
	e := tableEnv(t)
	ctx := context.Background()
	m, err := e.svc.SaveTable(ctx, e.owner, nil, TableInput{Name: " Meja 1 ", Area: "Teras"})
	if err != nil || m.Name != "Meja 1" || m.Area != "Teras" || !m.Active {
		t.Fatalf("buat: %v %+v", err, m)
	}
	if _, err := e.svc.SaveTable(ctx, e.owner, nil, TableInput{Name: "MEJA 1"}); !errors.Is(err, ErrTableNameTaken) {
		t.Errorf("nama kembar: %v", err)
	}
	var fe FieldErrors
	if _, err := e.svc.SaveTable(ctx, e.owner, nil, TableInput{Name: " ", Area: strings.Repeat("x", 41)}); !errors.As(err, &fe) || fe["name"] != "REQUIRED" || fe["area"] != "TOO_LONG" {
		t.Errorf("validasi: %v", err)
	}
	if got, err := e.svc.SaveTable(ctx, e.owner, &m.ID, TableInput{Name: "VIP 1", Area: ""}); err != nil || got.Name != "VIP 1" || got.Area != "" || got.Active {
		t.Errorf("ubah: %v %+v", err, got)
	}
	unknown := uuid.New()
	if _, err := e.svc.SaveTable(ctx, e.owner, &unknown, TableInput{Name: "X"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("meja tidak ada: %v", err)
	}
	if list, err := e.svc.Tables(ctx, e.owner); err != nil || len(list) != 1 || list[0].Name != "VIP 1" {
		t.Errorf("daftar: %v %+v", err, list)
	}
	var n int
	if err := e.admin.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE tenant_id = $1 AND entity = 'fnb_table' AND entity_id = $2`, e.tenant, m.ID.String()).Scan(&n); err != nil || n != 2 {
		t.Errorf("audit = %d (%v), ingin 2", n, err)
	}
}

func TestTableTenantIsolation(t *testing.T) {
	a, b := tableEnv(t), tableEnv(t)
	ctx := context.Background()
	m, err := a.svc.SaveTable(ctx, a.owner, nil, TableInput{Name: "Meja 1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.svc.SaveTable(ctx, b.owner, &m.ID, TableInput{Name: "Curang"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("ubah meja tenant lain: %v", err)
	}
	// Query tanpa filter tenant: RLS yang menahan.
	for name, tenant := range map[string]uuid.UUID{"pemilik": a.tenant, "tenant lain": b.tenant} {
		var n int
		if err := db.WithTenant(ctx, b.svc.pool, tenant, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM fnb_tables WHERE id = $1`, m.ID).Scan(&n)
		}); err != nil || (n == 1) != (tenant == a.tenant) {
			t.Errorf("%s melihat %d meja (%v)", name, n, err)
		}
	}
	for name, sql := range map[string]string{
		"menulis untuk tenant lain":     `INSERT INTO fnb_tables (tenant_id, outlet_id, name) VALUES ('` + a.tenant.String() + `', '` + a.first.String() + `', 'X')`,
		"menunjuk outlet tenant lain":   `INSERT INTO fnb_tables (tenant_id, outlet_id, name) VALUES ('` + b.tenant.String() + `', '` + a.first.String() + `', 'X')`,
		"menghapus (hanya boleh arsip)": `DELETE FROM fnb_tables`,
	} {
		if err := db.WithTenant(ctx, b.svc.pool, b.tenant, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, sql); return err }); err == nil {
			t.Errorf("DB menerima: %s", name)
		}
	}
}

// Kasir tanpa izin outlet boleh membaca meja, tetapi tidak mengelolanya.
func TestTablePermission(t *testing.T) {
	e := tableEnv(t)
	ctx := context.Background()
	roleID, userID := uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO roles (id, tenant_id, name, permissions) VALUES ($1, $2, 'Kasir', '{"sales_orders":["view","create"]}')`, []any{roleID, e.tenant}},
		{`INSERT INTO users (id, tenant_id, role_id, email, name, password_hash) VALUES ($1, $2, $3, $4, 'Kasir', 'x')`, []any{userID, e.tenant, roleID, userID.String() + "@ot.test"}},
		{`INSERT INTO user_outlets (tenant_id, user_id, outlet_id) VALUES ($1, $2, $3)`, []any{e.tenant, userID, e.first}},
	} {
		if _, err := e.admin.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	tokens := pauth.NewTokenIssuer("rahasia-uji-rahasia-uji-rahasia-uji-123")
	r := chi.NewRouter()
	NewHandler(e.svc, e.svc.resolver, tokens, slog.New(slog.NewTextHandler(io.Discard, nil))).Routes(r)
	for _, c := range []struct {
		user   uuid.UUID
		method string
		want   int
	}{{userID, http.MethodPost, 403}, {e.owner.UserID, http.MethodPost, 201}, {userID, http.MethodGet, 200}} {
		tok, err := tokens.Issue(c.user.String(), e.tenant.String(), e.first.String(), "x", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(c.method, "/outlets/current/tables", strings.NewReader(`{"name":"Meja 1","area":"Teras"}`))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != c.want || (c.want < 300 && !strings.Contains(w.Body.String(), `"name":"Meja 1"`)) {
			t.Errorf("%s: %d %s, ingin %d", c.method, w.Code, w.Body, c.want)
		}
	}
}
