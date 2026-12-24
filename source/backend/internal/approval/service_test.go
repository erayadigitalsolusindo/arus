package approval

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"aciraba/internal/authz"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/testdb"
)

const (
	password = "Rahasia-Uji-123"
	pin      = "482915"
)

func TestValidatePin(t *testing.T) {
	for p, want := range map[string]error{
		pin: nil, "112233": nil, "111111": ErrPinWeak, "123456": ErrPinWeak, "654321": ErrPinWeak,
		"": ErrPinFormat, "48291": ErrPinFormat, "4829155": ErrPinFormat, "48291a": ErrPinFormat, "48 915": ErrPinFormat,
	} {
		if err := ValidatePin(p); !errors.Is(err, want) {
			t.Errorf("PIN %q: %v, ingin %v", p, err, want)
		}
	}
}

type fixture struct {
	testdb.Env
	t    *testing.T
	svc  *Service
	tn   testdb.Tenant
	a    authz.Actor // kasir di Outlet
	hash string
}

func setup(t *testing.T) *fixture {
	e := testdb.Open(t)
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		t.Skip("TEST_REDIS_URL tidak di-set")
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opt)
	t.Cleanup(func() { _ = rdb.Close() })
	hash, err := pauth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{Env: e, t: t, svc: NewService(e.App, rdb, "uji-rahasia-uji-rahasia-uji-rahasia"), tn: e.NewTenant(t), hash: hash}
	f.a = authz.Actor{TenantID: f.tn.ID, UserID: f.tn.User, OutletID: f.tn.Outlet}
	return f
}

// person membuat pengguna ber-izin perms; penghitung percobaannya di Redis dibersihkan saat test selesai.
func (f *fixture) person(perms string, outlets ...uuid.UUID) authz.Actor {
	f.t.Helper()
	id := f.NewUser(f.t, f.tn, f.hash, perms, outlets...)
	f.t.Cleanup(func() {
		f.svc.rdb.Del(context.Background(), f.svc.failKey(f.tn.ID, id), "pin:pw:"+f.tn.ID.String()+":"+id.String())
	})
	return authz.Actor{TenantID: f.tn.ID, UserID: id, OutletID: f.tn.Outlet}
}

func (f *fixture) approver(perms, pin string, outlets ...uuid.UUID) uuid.UUID {
	f.t.Helper()
	a := f.person(perms, outlets...)
	if err := f.svc.SetPin(context.Background(), a, password, pin); err != nil {
		f.t.Fatal(err)
	}
	return a.UserID
}

func (f *fixture) verify(a authz.Actor, module string, outlet, approver uuid.UUID, pin string) error {
	return db.WithTenant(context.Background(), f.App, a.TenantID, func(tx pgx.Tx) error {
		_, err := f.svc.VerifyFor(context.Background(), tx, a, module, outlet, approver, pin)
		return err
	})
}

const priceApprover = `{"price_override":["approve"]}`

// Hanya penyetuju aktif, berizin modul itu, dan ber-akses ke outlet itu yang lolos; semua sebab lain memberi galat yang sama.
func TestVerifyNeedsPermissionOutletAndOwnPin(t *testing.T) {
	f := setup(t)
	good := f.approver(priceApprover, pin, f.tn.Outlet)
	if err := f.verify(f.a, Module, f.tn.Outlet, good, pin); err != nil {
		t.Fatalf("penyetuju sah: %v", err)
	}
	if err := f.verify(f.a, Module, f.tn.Outlet, good, ""); !errors.Is(err, ErrPinRequired) {
		t.Errorf("tanpa PIN: %v", err)
	}
	inactive := f.approver(priceApprover, pin, f.tn.Outlet)
	f.Exec(t, `UPDATE users SET active = false WHERE id = $1`, inactive)
	revoked := f.approver(priceApprover, pin, f.tn.Outlet)
	f.Exec(t, `UPDATE roles SET permissions = '{"price_override":["view"]}' WHERE id = (SELECT role_id FROM users WHERE id = $1)`, revoked)
	noPin := f.person(priceApprover, f.tn.Outlet).UserID
	// Hash PIN disalin dari pengguna lain (mis. lewat akses DB): terikat ke pemiliknya, jadi tidak berlaku.
	copied := f.person(priceApprover, f.tn.Outlet).UserID
	f.Exec(t, `UPDATE users SET pin_hash = (SELECT pin_hash FROM users WHERE id = $2) WHERE id = $1`, copied, good)
	other := f.NewTenant(t)
	oa := authz.Actor{TenantID: other.ID, UserID: other.User, OutletID: other.Outlet}
	t.Cleanup(func() { f.svc.rdb.Del(context.Background(), f.svc.failKey(other.ID, good)) })

	for name, c := range map[string]struct {
		a        authz.Actor
		module   string
		outlet   uuid.UUID
		approver uuid.UUID
		pin      string
	}{
		"PIN salah":           {f.a, Module, f.tn.Outlet, good, "135790"},
		"izin modul lain":     {f.a, ModuleSaleEdit, f.tn.Outlet, good, pin},
		"outlet tanpa akses":  {f.a, Module, f.tn.Outlet2, good, pin},
		"nonaktif":            {f.a, Module, f.tn.Outlet, inactive, pin},
		"izin sudah dicabut":  {f.a, Module, f.tn.Outlet, revoked, pin},
		"belum punya PIN":     {f.a, Module, f.tn.Outlet, noPin, pin},
		"hash PIN orang lain": {f.a, Module, f.tn.Outlet, copied, pin},
		"tenant lain":         {oa, Module, other.Outlet, good, pin},
		"tidak dikenal":       {f.a, Module, f.tn.Outlet, uuid.New(), pin},
	} {
		if err := f.verify(c.a, c.module, c.outlet, c.approver, c.pin); !errors.Is(err, ErrInvalidPin) {
			t.Errorf("%s: %v, ingin ErrInvalidPin", name, err)
		}
	}
	list, err := f.svc.ApproversFor(context.Background(), f.a, Module, f.tn.Outlet)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if p.ID == inactive || p.ID == revoked {
			t.Errorf("daftar penyetuju memuat yang tidak berhak: %+v", p)
		}
	}
}

// Percobaan berurutan: setelah 5 kali salah, PIN benar pun ditolak; penyetuju lain tidak ikut terkunci; PIN benar menghapus hitungan.
func TestPinLockout(t *testing.T) {
	f := setup(t)
	id, second := f.approver(priceApprover, pin, f.tn.Outlet), f.approver(priceApprover, pin, f.tn.Outlet)
	try := func(who uuid.UUID, p string) error { return f.verify(f.a, Module, f.tn.Outlet, who, p) }
	for range maxFailures - 1 {
		_ = try(id, "135790")
	}
	if err := try(id, pin); err != nil {
		t.Fatalf("PIN benar sebelum batas: %v", err)
	}
	for i := range maxFailures { // hitungan mulai dari nol lagi
		if err := try(id, "135790"); !errors.Is(err, ErrInvalidPin) {
			t.Fatalf("percobaan salah ke-%d: %v", i+1, err)
		}
	}
	var locked *LockedError
	if err := try(id, pin); !errors.As(err, &locked) || locked.RetryAfter <= 0 || locked.RetryAfter > lockWindow {
		t.Fatalf("PIN benar saat terkunci: %v", err)
	}
	if err := try(second, pin); err != nil {
		t.Fatalf("penyetuju lain ikut terkunci: %v", err)
	}
}

func TestSetPinGuards(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	a := f.person(priceApprover, f.tn.Outlet)
	if err := f.svc.SetPin(ctx, a, "salah", pin); !errors.Is(err, ErrBadPassword) {
		t.Errorf("password salah: %v", err)
	}
	if err := f.svc.SetPin(ctx, a, password, "123456"); !errors.Is(err, ErrPinWeak) {
		t.Errorf("PIN lemah: %v", err)
	}
	if err := f.svc.SetPin(ctx, f.person(`{"items":["view"]}`, f.tn.Outlet), password, pin); !errors.Is(err, ErrForbidden) {
		t.Errorf("bukan penyetuju: %v", err)
	}
	if has, _, err := f.svc.PinStatus(ctx, a); err != nil || has {
		t.Errorf("PIN tersimpan dari permintaan yang ditolak: %v %v", has, err)
	}
	// Ganti PIN: yang lama langsung tidak berlaku.
	for _, p := range []string{pin, "907142"} {
		if err := f.svc.SetPin(ctx, a, password, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.verify(f.a, Module, f.tn.Outlet, a.UserID, pin); !errors.Is(err, ErrInvalidPin) {
		t.Errorf("PIN lama: %v", err)
	}
	if err := f.verify(f.a, Module, f.tn.Outlet, a.UserID, "907142"); err != nil {
		t.Errorf("PIN baru: %v", err)
	}
	// Password salah berulang juga terkunci, walau kemudian benar.
	for range maxFailures {
		_ = f.svc.SetPin(ctx, a, "salah", pin)
	}
	var locked *LockedError
	if err := f.svc.SetPin(ctx, a, password, pin); !errors.As(err, &locked) {
		t.Errorf("password benar saat terkunci: %v", err)
	}
}
