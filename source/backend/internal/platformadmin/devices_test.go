package platformadmin

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// Perangkat dicatat (upsert) lewat app_device_touch, terbaca oleh admin, dan pencabutan tercermin di touch berikutnya.
func TestPerangkatMobile(t *testing.T) {
	e := newEnv(t, "")
	a := mustActor(t, e)
	f := e.newTenant(t)
	ctx := context.Background()

	roleID, userID := uuid.New(), uuid.New()
	uid := userID.String()
	if _, err := e.admin.Exec(ctx, `INSERT INTO roles (id, tenant_id, name) VALUES ($1, $2, 'r')`, roleID, f.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.admin.Exec(ctx, `INSERT INTO users (id, tenant_id, role_id, email, name, password_hash) VALUES ($1, $2, $3, $4, 'Kasir Uji', 'x')`,
		userID, f.ID, roleID, uid+"@uji.test"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = e.admin.Exec(ctx, `DELETE FROM users WHERE tenant_id = $1`, f.ID)
		_, _ = e.admin.Exec(ctx, `DELETE FROM roles WHERE tenant_id = $1`, f.ID)
	})

	touch := func(version string) bool {
		var revoked bool
		err := e.app.QueryRow(ctx, `SELECT app_device_touch($1, $2, 'dev-uji-0000000000001', 'Uji X', 'Android 14', $3, 7, '10.0.0.1')`,
			f.ID, userID, version).Scan(&revoked)
		if err != nil {
			t.Fatal(err)
		}
		return revoked
	}
	if touch("1.0.0+1") {
		t.Fatal("perangkat baru tidak boleh berstatus dicabut")
	}
	touch("1.0.1+2") // upsert: tetap satu baris, versi diperbarui

	tid := f.ID
	list, err := e.svc.ListDevices(ctx, a, &tid, nil, nil)
	if err != nil || len(list.Items) != 1 || list.Items[0].AppVersion != "1.0.1+2" || list.Items[0].UserName != "Kasir Uji" {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	if _, err := e.svc.ListDevices(ctx, Actor{ID: uuid.New()}, &tid, nil, nil); err == nil {
		t.Fatal("bukan admin harus ditolak")
	}

	var got uuid.UUID
	if err := e.app.QueryRow(ctx, `SELECT tenant_id FROM platform_device_revoke($1, $2, true)`, a.ID, list.Items[0].ID).Scan(&got); err != nil || got != f.ID {
		t.Fatalf("revoke tenant=%v err=%v", got, err)
	}
	if !touch("1.0.1+2") {
		t.Fatal("perangkat dicabut harus terdeteksi saat touch")
	}

	sum, err := e.svc.DeviceSummary(ctx, a, "1.0.1")
	if err != nil || sum.Versions == nil {
		t.Fatalf("summary=%+v err=%v", sum, err)
	}
}
