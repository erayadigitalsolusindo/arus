package backup

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testService(t *testing.T) *Service {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL tidak di-set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s, err := NewService(pool, nil, "test-secret", "", t.TempDir(), "https://arus.example", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestConfigHiddenFromAppRoleButLoadable(t *testing.T) {
	s := testService(t)
	ctx := context.Background()
	if _, err := s.pool.Exec(ctx, `SELECT 1 FROM backup_config`); err == nil {
		t.Fatal("role aplikasi tidak boleh membaca backup_config langsung")
	}
	if _, err := s.ListRuns(ctx, 5); err != nil {
		t.Fatal(err)
	}
	var stored bool
	if err := s.pool.QueryRow(ctx, `SELECT concat(secret_enc, refresh_enc, passphrase_enc) <> '' FROM backup_config_load()`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	l, err := s.load(ctx)
	if stored { // DB ini sudah diisi rahasia server sungguhan: kunci uji tidak boleh membukanya, dan backup tidak boleh jalan
		if err == nil {
			t.Fatal("rahasia backup terbuka dengan kunci lain")
		}
		if _, err := s.Start(ctx, "manual"); err == nil {
			t.Fatal("backup jalan walau rahasianya tidak terbuka")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if l.ready() {
		t.Fatal("konfigurasi baru tidak boleh dianggap siap")
	}
	if _, err := s.Start(ctx, "manual"); err != ErrNotReady {
		t.Fatalf("Start tanpa Drive/passphrase harus ErrNotReady, dapat %v", err)
	}
}

func TestReadyNeedsEverySecret(t *testing.T) {
	full := loaded{clientID: "id", secret: "s", refresh: "r", pass: "p"}
	if !full.ready() {
		t.Fatal("konfigurasi lengkap harus siap")
	}
	for name, clear := range map[string]func(*loaded){
		"client_id": func(l *loaded) { l.clientID = "" }, "secret": func(l *loaded) { l.secret = "" },
		"refresh": func(l *loaded) { l.refresh = "" }, "passphrase": func(l *loaded) { l.pass = "" },
	} {
		l := full
		if clear(&l); l.ready() {
			t.Errorf("tanpa %s tidak boleh siap", name)
		}
	}
}

func TestParseConnAndTarGz(t *testing.T) {
	c, err := parseConn("postgres://aciraba:pw@db.local:6969/aciraba?sslmode=disable")
	if err != nil || c.host != "db.local" || c.port != "6969" || c.user != "aciraba" || c.pass != "pw" || c.name != "aciraba" || c.ssl != "disable" {
		t.Fatalf("parseConn: %+v %v", c, err)
	}
	if _, err := parseConn(""); err == nil {
		t.Fatal("URL kosong harus ditolak")
	}
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/a.txt", []byte("halo"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := tarGz(io.Discard, dir); err != nil {
		t.Fatal(err)
	}
}
