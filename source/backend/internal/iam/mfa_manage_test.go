package iam

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

// Reset 2FA (dan aksi akun serupa) harus mengikuti hierarki izin: staf users.update tidak boleh menyentuh Owner.
func TestCheckCanManageFollowsPermissionHierarchy(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	adminRole := e.role(t, e.owner, "Admin", map[string][]string{"users": {"update"}, "items": {"view"}})
	magangRole := e.role(t, e.owner, "Magang", map[string][]string{"items": {"view"}})
	admin := e.actor(uuid.New(), adminRole.Permissions)
	magang := e.user(t, e.owner, e.mail("magang"), magangRole.ID)

	if err := e.svc.CheckCanManage(ctx, admin, e.owner.UserID); !errors.Is(err, ErrEscalation) {
		t.Errorf("admin atas Owner: err = %v, want ErrEscalation", err)
	}
	if err := e.svc.CheckCanManage(ctx, admin, magang.ID); err != nil {
		t.Errorf("admin atas role di bawahnya: %v", err)
	}
	if err := e.svc.CheckCanManage(ctx, e.owner, magang.ID); err != nil {
		t.Errorf("Owner atas pegawai: %v", err)
	}
	if err := e.svc.CheckCanManage(ctx, e.owner, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("id tak dikenal: err = %v, want ErrNotFound", err)
	}
}
