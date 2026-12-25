package sales

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"aciraba/internal/erapay"
	"aciraba/internal/paymentmethod"
)

// EraPay yang lambat tidak boleh menahan koneksi pool atau kunci baris: selama GET /v1/payments tertahan, tidak ada
// koneksi yang terpakai dan baris charge/nota masih bisa dikunci pihak lain.
func TestEraPaySlowProviderHoldsNoConnection(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	fake := newFakeEraPay(t)
	era, err := erapay.NewService(e.app, fake.srv.URL, "uji-rahasia-uji-rahasia-uji-rahasia", true, paymentmethod.NewService(e.app))
	if err != nil {
		t.Fatal(err)
	}
	e.svc.WithPayVerifier(era)
	actor := e.actor(e.tenant)
	cfg, err := era.SaveKey(ctx, actor, keyA)
	if err != nil {
		t.Fatal(err)
	}
	item := e.item(t, "goods", "1000", "400", 50, false)
	charge := func(key string) uuid.UUID {
		c, err := era.CreateCharge(ctx, actor, key, decimal.NewFromInt(3000))
		if err != nil {
			t.Fatal(err)
		}
		return c.ID
	}
	req := func(ref uuid.UUID) Request {
		return Request{Lines: []LineIn{line(item, "3")}, Payments: []PaymentIn{{MethodID: cfg.MethodID, Amount: json.Number("3000"), RefNo: ref.String()}}}
	}
	// slow menahan GET ke EraPay, memeriksa pool saat tertahan, lalu melepasnya dan mengembalikan hasil run.
	slow := func(name string, ref uuid.UUID, run func() error) error {
		t.Helper()
		entered, release := make(chan struct{}, 8), make(chan struct{})
		fake.onGet(func() { entered <- struct{}{}; <-release })
		defer fake.onGet(nil)
		done := make(chan error, 1)
		go func() { done <- run() }()
		select {
		case <-entered:
		case err := <-done:
			close(release)
			t.Fatalf("%s: EraPay tidak dihubungi: %v", name, err)
		case <-time.After(20 * time.Second):
			close(release)
			t.Fatalf("%s: EraPay tidak dihubungi", name)
		}
		held := e.app.Stat().AcquiredConns()
		_, lockErr := e.admin.Exec(ctx, `SELECT 1 FROM erapay_charges WHERE id = $1 FOR UPDATE NOWAIT`, ref)
		close(release)
		err := <-done
		if held != 0 || lockErr != nil {
			t.Fatalf("%s: %d koneksi tertahan, kunci charge: %v", name, held, lockErr)
		}
		return err
	}

	// Simpan nota: lunas menurut EraPay baru diketahui saat menyimpan.
	c1 := charge("pos-slow-0001")
	fake.set("succeeded")
	k := key()
	var s Sale
	if err := slow("simpan", c1, func() (err error) { s, _, err = e.svc.Create(ctx, actor, k, req(c1)); return err }); err != nil {
		t.Fatal(err)
	}
	// Replay idempoten: nota yang sama, tanpa menghubungi EraPay.
	fake.onGet(func() { t.Error("replay menghubungi EraPay") })
	if again, replayed, err := e.svc.Create(ctx, actor, k, req(c1)); err != nil || !replayed || again.ID != s.ID {
		t.Fatalf("replay: %v %v %v", again.ID, replayed, err)
	}
	fake.onGet(nil)

	// Bayar pesanan terbuka: EraPay juga dihubungi sebelum pesanan dikunci.
	e.exec(t, `UPDATE outlets SET fnb_enabled = true WHERE id = $1`, e.outlet)
	o := e.order(t, actor, line(item, "3"))
	fake.set("pending")
	c4 := charge("pos-slow-0004")
	fake.set("succeeded")
	pay := req(c4)
	pay.Lines = nil
	if err := slow("bayar pesanan", c4, func() error { return second(e.svc.PayOrder(ctx, actor, o.ID, key(), pay)) }); err != nil {
		t.Fatal(err)
	}

	// Status akhir yang tiba (webhook) selagi EraPay lambat menjawab tidak diturunkan oleh jawaban lama.
	fake.set("pending")
	c2 := charge("pos-slow-0002")
	fake.onGet(func() {
		e.exec(t, `UPDATE erapay_charges SET status = 'succeeded' WHERE id = $1`, c2)
	})
	if _, _, err := e.svc.Create(ctx, actor, key(), req(c2)); err != nil {
		t.Fatalf("lunas lewat webhook saat polling: %v", err)
	}
	fake.onGet(nil)

	// Rekonsiliasi nota paksa. Nota ditandai langsung di DB; alur PIN diuji di TestEraPayForceSave.
	c3 := charge("pos-slow-0003")
	s3, _, err := e.svc.Create(ctx, actor, key(), Request{Lines: []LineIn{line(item, "3")}, Payments: []PaymentIn{{Method: "cash", Amount: "3000"}}})
	if err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE sales SET erapay_pending = true WHERE id = $1`, s3.ID)
	e.exec(t, `UPDATE erapay_charges SET sale_id = $2 WHERE id = $1`, c3, s3.ID)
	fake.set("expired")
	r := NewEraPayReconciler(e.svc, e.app, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r.OnlyTenant = e.tenant
	if err := slow("rekonsiliasi", c3, func() error { r.Tick(ctx); return nil }); err != nil {
		t.Fatal(err)
	}
	if v, err := e.svc.Get(ctx, actor, s3.ID); err != nil || v.Status != "void" {
		t.Fatalf("nota kedaluwarsa harus void: %s %v", v.Status, err)
	}
}
