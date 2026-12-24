package iam

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

// fakeSSO mencatat berapa kali akun SSO diminta dibuat.
type fakeSSO struct{ calls int }

func (f *fakeSSO) SiapProvisi() bool { return true }

func (f *fakeSSO) BuatPengguna(_ context.Context, _, _, ref string) (sub, sandi string, baru bool, err error) {
	f.calls++
	return "uji-" + ref, "sandi-sementara", true, nil
}

// Staf users.update tidak boleh menautkan akun Owner: sandi sementara SSO-nya akan memberi akses penuh sebagai Owner.
func TestLinkSSOFollowsPermissionHierarchy(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	t.Cleanup(func() { // berjalan sebelum pembersihan newEnv
		_, _ = e.admin.Exec(ctx, `DELETE FROM user_identities WHERE tenant_id = $1`, e.tenant)
	})
	sso := &fakeSSO{}
	e.svc.WithSSO(sso)

	adminRole := e.role(t, e.owner, "Admin", map[string][]string{"users": {"update"}, "items": {"view"}})
	staffRole := e.role(t, e.owner, "Magang", map[string][]string{"items": {"view"}})
	admin := e.actor(uuid.New(), adminRole.Permissions)
	staff := e.user(t, e.owner, e.mail("magang"), staffRole.ID)

	sandi, _, err := e.svc.TautkanSSO(ctx, admin, e.owner.UserID)
	if !errors.Is(err, ErrEscalation) || sandi != "" || sso.calls != 0 {
		t.Fatalf("staf atas Owner: err = %v, sandi terisi = %v, panggilan SSO = %d; want ErrEscalation tanpa sandi/panggilan", err, sandi != "", sso.calls)
	}

	sandi, baru, err := e.svc.TautkanSSO(ctx, e.owner, staff.ID)
	if err != nil || !baru || sandi == "" || sso.calls != 1 {
		t.Fatalf("Owner atas staf: err = %v, baru = %v, panggilan SSO = %d", err, baru, sso.calls)
	}
	if n := e.count(t, `SELECT count(*) FROM user_identities WHERE provider = 'eraya' AND user_id = $1`, staff.ID); n != 1 {
		t.Errorf("identitas staf = %d, want 1", n)
	}
}
