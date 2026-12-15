package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"aciraba/internal/approval"
	"aciraba/internal/authz"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/shift"
)

const (
	itPassword = "Rahasia-Uji-123"
	totpOK     = "123456"
)

// fakeMFA: 2FA aktif untuk semua pengguna kecuali yang ada di `off`; kode benar hanya totpOK.
type fakeMFA struct{ off map[uuid.UUID]bool }

func (f fakeMFA) Enabled(_ context.Context, _, user uuid.UUID) (bool, error) {
	return !f.off[user], nil
}
func (f fakeMFA) Verify(_ context.Context, _, _ uuid.UUID, code string) (bool, error) {
	return code == totpOK, nil
}

type actEnv struct {
	svc      *Service
	admin    *pgxpool.Pool
	tenant   uuid.UUID
	outlet   uuid.UUID
	cashier  authz.Actor
	other    authz.Actor // kasir lain, tanpa usulan
	approver authz.Actor
	pin      string
	rdb      *redis.Client
	app      *pgxpool.Pool
}

// newActEnv membuat TENANT SEMENTARA (dihapus saat selesai) berisi kasir bershift terbuka dan penyetuju ber-PIN. Tidak menyentuh data nyata.
func newActEnv(t *testing.T) *actEnv {
	t.Helper()
	appURL, adminURL, redisURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_ADMIN_DATABASE_URL"), os.Getenv("TEST_REDIS_URL")
	if appURL == "" || adminURL == "" || redisURL == "" {
		t.Skip("TEST_DATABASE_URL/TEST_ADMIN_DATABASE_URL/TEST_REDIS_URL tidak di-set")
	}
	ctx := context.Background()
	app, err := pgxpool.New(ctx, appURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opt)
	t.Cleanup(func() { _ = rdb.Close() })

	appr := approval.NewService(app, rdb, "uji-rahasia-uji-rahasia-uji-rahasia")
	svc, err := NewService(app, rdb, "0123456789abcdef0123456789abcdef", Free{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	svc.WithActions(appr).WithMFA(fakeMFA{off: map[uuid.UUID]bool{}})

	e := &actEnv{app: app, rdb: rdb, svc: svc, admin: admin, tenant: uuid.New(), outlet: uuid.New(), pin: "482915"}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tenants (id, code, name) VALUES ($1, $2, 'UJI-AI-AKSI')`, e.tenant, "ai-"+e.tenant.String()[:8])
	exec(`INSERT INTO outlets (id, tenant_id, code, name) VALUES ($1, $2, 'main', 'Pusat')`, e.outlet, e.tenant)
	exec(`INSERT INTO payment_methods (tenant_id, name, kind, is_system) VALUES ($1, 'Tunai', 'cash', true)`, e.tenant)
	t.Cleanup(func() {
		for _, tbl := range []string{"audit_log", "cash_shift_flows", "cash_shift_counts", "cash_shifts", "cash_shift_counters", "payment_methods", "user_outlets", "users", "roles", "outlets"} {
			_, _ = admin.Exec(ctx, `DELETE FROM `+tbl+` WHERE tenant_id = $1`, e.tenant)
		}
		_, _ = admin.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, e.tenant)
	})
	person := func(name, perms string) authz.Actor {
		role, user := uuid.New(), uuid.New()
		hash, err := pauth.HashPassword(itPassword)
		if err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO roles (id, tenant_id, name, permissions) VALUES ($1, $2, $3, $4::jsonb)`, role, e.tenant, name+"-"+role.String()[:6], perms)
		exec(`INSERT INTO users (id, tenant_id, role_id, email, name, password_hash) VALUES ($1, $2, $3, $4, $5, $6)`, user, e.tenant, role, name+"-"+user.String()+"@example.test", name, hash)
		exec(`INSERT INTO user_outlets (tenant_id, user_id, outlet_id) VALUES ($1, $2, $3)`, e.tenant, user, e.outlet)
		return authz.Actor{TenantID: e.tenant, UserID: user, OutletID: e.outlet, Name: name, Perms: authz.ParseStored([]byte(perms)), Outlets: map[uuid.UUID]bool{e.outlet: true}}
	}
	const kasirPerms = `{"sales_orders":["view","create"],"ai_assistant":["view","create"]}`
	e.cashier = person("Kasir", kasirPerms)
	e.other = person("KasirLain", kasirPerms)
	e.approver = person("Penyetuju", `{"ai_write":["approve"]}`)
	if err := appr.SetPin(ctx, e.approver, itPassword, e.pin); err != nil {
		t.Fatal(err)
	}
	if _, err := shift.NewService(app, appr).Open(ctx, e.cashier, shift.OpenInput{OpeningCash: "100000"}); err != nil {
		t.Fatal(err)
	}
	return e
}

// good = penyetuju + PIN yang benar.
func (e *actEnv) good() *shift.ApprovalIn {
	return &shift.ApprovalIn{UserID: e.approver.UserID, Pin: e.pin}
}

func (e *actEnv) propose(t *testing.T, a authz.Actor, tool, in string) (PendingAction, error) {
	t.Helper()
	pa, _, err := e.svc.propose(context.Background(), a, tool, json.RawMessage(in))
	return pa, err
}

func (e *actEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.admin.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Semua aksi tulis wajib kode 2FA PENYETUJU: tanpa kode / kode salah / 2FA belum aktif ditolak tanpa menulis, dan percobaan salah dikunci.
func TestAIWriteNeedsTOTP(t *testing.T) {
	m := newMasterEnv(t)
	e := m.actEnv
	ctx := context.Background()
	rows := func() int { return e.count(t, `SELECT count(*) FROM items WHERE tenant_id = $1`, e.tenant) }
	e.rdb.Del(ctx, e.svc.totpKey(e.tenant, e.approver.UserID))
	t.Cleanup(func() { e.rdb.Del(ctx, e.svc.totpKey(e.tenant, e.approver.UserID)) })

	pa, _, err := m.master(t, m.editor, `{"entity":"item","op":"create","fields":{"name":"Uji TOTP","sell_price":"5000","unit":"pcs"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ConfirmAction(ctx, m.editor, pa.ID, e.good(), ""); !errors.Is(err, ErrTOTPRequired) {
		t.Fatalf("tanpa TOTP: %v", err)
	}
	for i := 0; i < totpMaxFails; i++ {
		if _, err := e.svc.ConfirmAction(ctx, m.editor, pa.ID, e.good(), "000000"); !errors.Is(err, ErrTOTPInvalid) {
			t.Fatalf("TOTP salah #%d: %v", i, err)
		}
	}
	var lk *TOTPLockedError
	if _, err := e.svc.ConfirmAction(ctx, m.editor, pa.ID, e.good(), totpOK); !errors.As(err, &lk) {
		t.Fatalf("setelah %d salah harus terkunci walau kode benar: %v", totpMaxFails, err)
	}
	if rows() != 0 {
		t.Fatal("tidak boleh menulis tanpa TOTP yang benar")
	}
	e.rdb.Del(ctx, e.svc.totpKey(e.tenant, e.approver.UserID))
	if _, err := e.svc.ConfirmAction(ctx, m.editor, pa.ID, e.good(), totpOK); err != nil {
		t.Fatalf("PIN + TOTP benar: %v", err)
	}
	if rows() != 1 {
		t.Fatalf("harus tercatat 1, got %d", rows())
	}

	// Penyetuju tanpa 2FA aktif tidak bisa menyetujui; pengguna yang bekerja tidak perlu 2FA.
	pb, _, err := m.master(t, m.editor, `{"entity":"item","op":"create","fields":{"name":"Uji TOTP 2","sell_price":"5000","unit":"pcs"}}`)
	if err != nil {
		t.Fatal(err)
	}
	e.svc.mfa = fakeMFA{off: map[uuid.UUID]bool{e.approver.UserID: true}}
	if _, err := e.svc.ConfirmAction(ctx, m.editor, pb.ID, e.good(), totpOK); !errors.Is(err, ErrMFANotEnabled) {
		t.Fatalf("penyetuju tanpa 2FA harus ditolak: %v", err)
	}
	if rows() != 1 {
		t.Fatalf("tidak boleh menulis, got %d", rows())
	}
}
