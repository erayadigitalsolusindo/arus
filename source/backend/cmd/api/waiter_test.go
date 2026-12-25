package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/background"
	"aciraba/internal/platform/config"
	"aciraba/internal/platform/mailer"
	"aciraba/internal/platform/testdb"
)

// Pelayan (FR-RES-05) tidak boleh mencapai pembayaran, nota, modal, atau laporan lewat rute mana pun. Diperiksa di SEMUA rute API:
// hanya middleware-nya yang dijalankan dengan token sungguhan, handler-nya tidak. Rute baru yang terbuka untuk pelayan harus
// ditambahkan ke daftar ini dengan sadar.
func TestWaiterReachesOnlyOrderRoutes(t *testing.T) {
	d := testdb.Open(t)
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		t.Skip("TEST_REDIS_URL tidak di-set")
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	opt.DB = 9 // presence dan pembatas laju jangan tercampur dengan test paket lain
	rdb := redis.NewClient(opt)
	defer rdb.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	const secret = "rahasia-uji-rahasia-uji-rahasia-uji-123"
	r := chi.NewRouter()
	if err := mountModules(r, appDeps{Cfg: config.Config{JWTSecret: secret, UploadDir: t.TempDir(), Env: "development"}, Log: log, Pool: d.App, Ctx: ctx, Redis: rdb,
		Mailer: mailer.NewLog(log), Jobs: background.New(log, 1, time.Second)}); err != nil {
		t.Fatal(err)
	}

	n := d.NewTenant(t)
	tokens := pauth.NewTokenIssuer(secret)
	open := func(perms string) []string {
		t.Helper()
		tok, err := tokens.Issue(d.NewUser(t, n, "x", perms, n.Outlet).String(), n.ID.String(), n.Outlet.String(), "x", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		if err := chi.Walk(r, func(method, route string, _ http.Handler, mws ...func(http.Handler) http.Handler) error {
			// Login punya pembatas laju per IP; /ext memakai tanda tangan, bukan token pengguna.
			if strings.HasPrefix(route, "/ext/") || strings.HasPrefix(route, "/auth/") {
				return nil
			}
			req := httptest.NewRequestWithContext(ctx, method, strings.ReplaceAll(route, "{id}", uuid.NewString()), nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			rec := httptest.NewRecorder()
			chi.Chain(mws...).HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(299) }).ServeHTTP(rec, req)
			if rec.Code == 299 {
				out = append(out, method+" "+strings.ReplaceAll(route, "/*/", "/"))
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}
	extra := func(perms string) []string {
		base := open(`{}`)
		out := slices.DeleteFunc(open(perms), func(s string) bool { return slices.Contains(base, s) })
		slices.Sort(out)
		return out
	}

	want := []string{
		"GET /approvals/approvers",
		"GET /catalog/lookup/categories/",
		"GET /items/by-barcode",
		"GET /items/search",
		"GET /items/{id}/images/{imageId}/file",
		"GET /kitchen/stream",
		"GET /kitchen/tickets",
		"GET /kitchen/menus",
		"GET /option-groups/menu",
		"GET /orders/",
		"GET /orders/{id}",
		"GET /orders/{id}/split",
		"GET /reservations/",
		"POST /approvals/check",
		"POST /kitchen/lines/status",
		"POST /orders/",
		"POST /orders/{id}/bill",
		"POST /orders/{id}/items",
		"POST /orders/{id}/items/cancel",
		"POST /orders/{id}/merge",
		"POST /orders/{id}/move",
		"POST /orders/{id}/quote",
		"POST /orders/{id}/split/bill",
		"POST /reservations/",
		"POST /reservations/{id}/arrive",
		"POST /reservations/{id}/settle", // saldo DP > 0 ditolak di service (DEPOSIT_CASHIER_ONLY)
		"POST /sales/quote",
		"PUT /orders/{id}/split",
		"PUT /reservations/{id}",
	}
	slices.Sort(want)
	waiter := extra(`{"waiter":["view"]}`)
	if !slices.Equal(waiter, want) {
		t.Errorf("rute pelayan:\n%s\ningin:\n%s", strings.Join(waiter, "\n"), strings.Join(want, "\n"))
	}
	// Kasir tetap boleh semuanya, dan hanya kasir yang membayar.
	cashier := extra(`{"sales_orders":["view","create"],"items":["view"]}`)
	for _, s := range append(want, "POST /sales/", "POST /orders/{id}/pay", "POST /orders/{id}/split/pay", "POST /reservations/{id}/deposit", "POST /shifts/open") {
		if !slices.Contains(cashier, s) {
			t.Errorf("kasir kehilangan %s", s)
		}
	}
}
