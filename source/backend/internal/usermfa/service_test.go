package usermfa

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"aciraba/internal/authz"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/testdb"
)

// Alur login dengan 2FA, nonaktifkan, dan reset diuji di auth (mfa_test.go). Di sini: sekali pakai saat serentak, kode lama
// hangus, dan rahasia terikat pemiliknya.

type fixture struct {
	testdb.Env
	svc   *Service
	tn    testdb.Tenant
	a     authz.Actor
	clock time.Time
}

func setup(t *testing.T) *fixture {
	e := testdb.Open(t)
	box, err := pauth.NewUserTOTPBox("rahasia-uji-rahasia-uji-rahasia-uji-123")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{Env: e, svc: New(e.App, box, nil), tn: e.NewTenant(t), clock: time.Now()}
	f.svc.now = func() time.Time { return f.clock }
	f.a = authz.Actor{TenantID: f.tn.ID, UserID: f.tn.User, OutletID: f.tn.Outlet}
	return f
}

// enable mendaftarkan 2FA lalu memajukan jam satu periode agar kode berikutnya segar.
func (f *fixture) enable(t *testing.T, a authz.Actor) (secret string, recovery []string) {
	t.Helper()
	s, err := f.svc.Begin(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err = f.svc.Enable(context.Background(), a, f.code(s.Secret))
	if err != nil || len(recovery) != recoveryCount {
		t.Fatalf("aktivasi: %d kode, %v", len(recovery), err)
	}
	f.clock = f.clock.Add(30 * time.Second)
	return s.Secret, recovery
}

func (f *fixture) code(secret string) string { c, _ := pauth.TOTPCode(secret, f.clock); return c }

func (f *fixture) verify(t *testing.T, a authz.Actor, code string) bool {
	t.Helper()
	ok, err := f.svc.Verify(context.Background(), a.TenantID, a.UserID, code)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// wins = berapa dari n percobaan serentak dengan kode yang sama yang diterima.
func (f *fixture) wins(t *testing.T, code string) int {
	t.Helper()
	errRejected := errors.New("ditolak")
	n := 0
	for _, err := range testdb.Race(8, func(int) error {
		ok, err := f.svc.Verify(context.Background(), f.a.TenantID, f.a.UserID, code)
		if err == nil && !ok {
			return errRejected
		}
		return err
	}) {
		if err == nil {
			n++
		} else if !errors.Is(err, errRejected) {
			t.Errorf("galat tak terduga: %v", err)
		}
	}
	return n
}

func TestCodesAreSingleUseConcurrently(t *testing.T) {
	f := setup(t)
	secret, recovery := f.enable(t, f.a)
	code := f.code(secret)
	if n := f.wins(t, code); n != 1 {
		t.Errorf("kode TOTP yang sama diterima %d kali, ingin 1", n)
	}
	if f.verify(t, f.a, code) {
		t.Error("kode TOTP terpakai diterima lagi")
	}
	if n := f.wins(t, recovery[0]); n != 1 {
		t.Errorf("kode pemulihan yang sama diterima %d kali, ingin 1", n)
	}
	if st, err := f.svc.Status(context.Background(), f.a); err != nil || st.RecoveryRemaining != recoveryCount-1 {
		t.Errorf("sisa kode pemulihan: %+v %v", st, err)
	}
	// Kode dari periode yang sudah lewat tidak berlaku.
	f.clock = f.clock.Add(5 * time.Minute)
	if f.verify(t, f.a, code) {
		t.Error("kode TOTP kedaluwarsa diterima")
	}
}

func TestRegenerateInvalidatesOldRecoveryCodes(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	secret, old := f.enable(t, f.a)
	if _, err := f.svc.Regenerate(ctx, f.a, old[0]); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("buat ulang dengan kode pemulihan: %v", err)
	}
	fresh, err := f.svc.Regenerate(ctx, f.a, f.code(secret))
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(fresh, old[0]) || f.verify(t, f.a, old[0]) {
		t.Error("kode pemulihan lama masih berlaku")
	}
	if !f.verify(t, f.a, fresh[0]) {
		t.Error("kode pemulihan baru ditolak")
	}
}

func TestCodesBelongToOneUserAndTenant(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	secret, recovery := f.enable(t, f.a)
	b := f.a
	b.UserID = f.NewUser(t, f.tn, "x", "{}", f.tn.Outlet)
	bSecret, _ := f.enable(t, b)
	if f.verify(t, b, f.code(secret)) || f.verify(t, b, recovery[0]) {
		t.Error("kode pengguna lain diterima")
	}
	other := f.a
	other.TenantID = f.NewTenant(t).ID
	if f.verify(t, other, f.code(secret)) || f.verify(t, other, recovery[0]) {
		t.Error("kode berlaku di konteks tenant lain")
	}
	// Rahasia terenkripsi terikat pemiliknya: menyalin barisnya ke akun lain tidak membuat kode itu berlaku.
	f.Exec(t, `UPDATE users SET totp_secret_enc = (SELECT totp_secret_enc FROM users WHERE id = $2) WHERE id = $1`, b.UserID, f.a.UserID)
	if ok, err := f.svc.Verify(ctx, b.TenantID, b.UserID, f.code(secret)); ok || err == nil {
		t.Errorf("rahasia salinan: ok=%v err=%v, ingin galat dekripsi", ok, err)
	}
	if ok, _ := f.svc.Verify(ctx, b.TenantID, b.UserID, f.code(bSecret)); ok {
		t.Error("rahasia lama masih berlaku setelah ditimpa")
	}
	if !f.verify(t, f.a, f.code(secret)) {
		t.Error("kode pemilik sah ditolak")
	}
	// Sesi "masuk sebagai" tidak boleh menyentuh 2FA pemilik akun.
	imp := f.a
	imp.Impersonator = uuid.New()
	if _, err := f.svc.Begin(ctx, imp); !errors.Is(err, ErrForbidden) {
		t.Errorf("daftar lewat impersonasi: %v", err)
	}
	if err := f.svc.Disable(ctx, imp, "x", recovery[1]); !errors.Is(err, ErrForbidden) {
		t.Errorf("nonaktifkan lewat impersonasi: %v", err)
	}
}
