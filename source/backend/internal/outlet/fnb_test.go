package outlet

import (
	"context"
	"encoding/json"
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

	pauth "aciraba/internal/platform/auth"
)

func TestFnbModeDefaultAndUpdate(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	on, off := true, false

	// Bawaan mati: outlet lama (baris tanpa nilai F&B) dan outlet baru.
	made, err := e.svc.Create(ctx, e.owner, Input{Code: "cab2", Name: "Cabang 2"})
	if err != nil {
		t.Fatal(err)
	}
	list, err := e.svc.List(ctx, e.owner)
	if err != nil || len(list) != 2 {
		t.Fatalf("daftar outlet: %d %v", len(list), err)
	}
	for _, o := range list {
		if o.FnbEnabled || o.FnbService != FnbPayLater {
			t.Errorf("%s: bawaan = %v/%s, want mati/%s", o.Code, o.FnbEnabled, o.FnbService, FnbPayLater)
		}
	}

	for _, step := range []struct {
		name    string
		in      Input
		enabled bool
		service string
	}{
		{"nyalakan bayar dulu", Input{FnbEnabled: &on, FnbService: FnbPayFirst}, true, FnbPayFirst},
		{"klien lama tidak mengirim bidang F&B", Input{}, true, FnbPayFirst},
		{"matikan: pola terakhir tetap tersimpan", Input{FnbEnabled: &off}, false, FnbPayFirst},
	} {
		step.in.Name, step.in.Active = "Pusat", true
		o, err := e.svc.Update(ctx, e.owner, e.first, step.in)
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if o.FnbEnabled != step.enabled || o.FnbService != step.service {
			t.Errorf("%s: dapat %v/%s, want %v/%s", step.name, o.FnbEnabled, o.FnbService, step.enabled, step.service)
		}
	}

	// Mode milik outlet: outlet lain di tenant yang sama tidak ikut berubah.
	var otherOn bool
	if err := e.admin.QueryRow(ctx, `SELECT fnb_enabled FROM outlets WHERE id = $1`, made.ID).Scan(&otherOn); err != nil || otherOn {
		t.Errorf("outlet lain ikut berubah: %v %v", otherOn, err)
	}

	// Audit perubahan pertama mencatat sebelum dan sesudah.
	var before, after string
	err = e.admin.QueryRow(ctx, `SELECT details->'before'->>'fnb_enabled', (details->'after'->>'fnb_enabled') || '/' || (details->'after'->>'fnb_service')
		FROM audit_log WHERE tenant_id = $1 AND action = 'outlet.update' AND entity_id = $2 ORDER BY created_at LIMIT 1`, e.tenant, e.first.String()).Scan(&before, &after)
	if err != nil || before != "false" || after != "true/"+FnbPayFirst {
		t.Errorf("audit: %q -> %q (%v)", before, after, err)
	}
}

func TestFnbModeInvalidValue(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	on := true
	var fe FieldErrors
	_, err := e.svc.Update(ctx, e.owner, e.first, Input{Name: "Pusat", Active: true, FnbEnabled: &on, FnbService: "nanti_saja"})
	if !errors.As(err, &fe) || fe["fnb_service"] != "INVALID" {
		t.Errorf("pola tidak sah: err = %v, want fnb_service INVALID", err)
	}
	// Lapis kedua: constraint DB, walau service dilewati.
	if _, err := e.admin.Exec(ctx, `UPDATE outlets SET fnb_service = 'nanti_saja' WHERE id = $1`, e.first); err == nil || !strings.Contains(err.Error(), "outlets_fnb_service_chk") {
		t.Errorf("constraint DB: err = %v", err)
	}
}

func TestFnbModeTenantIsolation(t *testing.T) {
	a, b := newEnv(t), newEnv(t)
	ctx := context.Background()
	on := true
	_, err := a.svc.Update(ctx, a.owner, b.first, Input{Name: "Curang", Active: true, FnbEnabled: &on})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("ubah outlet tenant lain: err = %v, want ErrNotFound", err)
	}
	var enabled bool
	if err := b.admin.QueryRow(ctx, `SELECT fnb_enabled FROM outlets WHERE id = $1`, b.first).Scan(&enabled); err != nil || enabled {
		t.Errorf("outlet tenant lain berubah: %v %v", enabled, err)
	}
}

// Lewat rute sungguhan: tanpa izin outlets.update ditolak 403, tetapi status mode tetap terbaca untuk outlet aktif.
func TestFnbModePermission(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	roleID, userID := uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO roles (id, tenant_id, name, permissions) VALUES ($1, $2, 'Kasir', '{"outlets":["view"]}')`, []any{roleID, e.tenant}},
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
	call := func(user uuid.UUID, method, path, body string) *httptest.ResponseRecorder {
		tok, err := tokens.Issue(user.String(), e.tenant.String(), e.first.String(), "x", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	const body = `{"name":"Pusat","active":true,"fnb_enabled":true,"fnb_service":"pay_first"}`
	path := "/outlets/" + e.first.String()
	if w := call(userID, http.MethodPut, path, body); w.Code != http.StatusForbidden {
		t.Errorf("tanpa izin ubah: %d %s, want 403", w.Code, w.Body)
	}
	if w := call(e.owner.UserID, http.MethodPut, path, body); w.Code != http.StatusOK {
		t.Fatalf("pemilik: %d %s, want 200", w.Code, w.Body)
	}
	w := call(userID, http.MethodGet, "/outlets/accessible", "")
	var res struct {
		Outlets []Outlet `json:"outlets"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || len(res.Outlets) != 1 {
		t.Fatalf("accessible: %d %s (%v)", w.Code, w.Body, err)
	}
	if o := res.Outlets[0]; !o.FnbEnabled || o.FnbService != FnbPayFirst {
		t.Errorf("status mode bagi kasir: %v/%s, want true/%s", o.FnbEnabled, o.FnbService, FnbPayFirst)
	}
}

// Biaya layanan (11.8): bawaan 0% kena pajak, klien lama yang tidak mengirimnya tidak mengubah nilai, mode mati tetap menyimpannya.
func TestServiceChargeSetting(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	on, off := true, false
	for _, c := range []struct {
		name     string
		in       Input
		pct      string
		taxable  bool
		takeaway bool
	}{
		{"bawaan", Input{}, "0", true, false},
		{"diisi", Input{FnbEnabled: &on, ServicePct: "7.5", ServiceTaxable: &off, ServiceTakeaway: &on}, "7.5", false, true},
		{"klien lama", Input{}, "7.5", false, true},
		{"mode mati", Input{FnbEnabled: &off}, "7.5", false, true},
		{"nol", Input{ServicePct: "0", ServiceTaxable: &on, ServiceTakeaway: &off}, "0", true, false},
	} {
		c.in.Name, c.in.Active = "Pusat", true
		o, err := e.svc.Update(ctx, e.owner, e.first, c.in)
		if err != nil || o.ServicePct.String() != c.pct || o.ServiceTaxable != c.taxable || o.ServiceTakeaway != c.takeaway {
			t.Errorf("%s: %v %s/%v/%v, ingin %s/%v/%v", c.name, err, o.ServicePct, o.ServiceTaxable, o.ServiceTakeaway, c.pct, c.taxable, c.takeaway)
		}
	}
	for _, bad := range []string{"-1", "101", "abc"} {
		_, err := e.svc.Update(ctx, e.owner, e.first, Input{Name: "Pusat", Active: true, ServicePct: bad})
		var f FieldErrors
		if !errors.As(err, &f) || f["service_pct"] != "INVALID" {
			t.Errorf("persen %s: %v", bad, err)
		}
	}
	var after string
	if err := e.admin.QueryRow(ctx, `SELECT (details->'after'->>'service_pct') || '/' || (details->'after'->>'service_taxable') || '/' || (details->'after'->>'service_takeaway') FROM audit_log
		WHERE tenant_id = $1 AND action = 'outlet.update' ORDER BY created_at OFFSET 1 LIMIT 1`, e.tenant).Scan(&after); err != nil || after != "7.5/false/true" {
		t.Errorf("audit: %q %v", after, err)
	}
}
