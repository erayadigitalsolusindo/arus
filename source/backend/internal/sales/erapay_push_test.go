package sales

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"aciraba/internal/erapay"
	"aciraba/internal/paymentmethod"
	"aciraba/internal/push"
)

type fakePush struct {
	mu   sync.Mutex
	sent map[string][]push.Message
	gone map[string]bool
	got  chan struct{}
}

func (f *fakePush) Send(_ context.Context, token string, m push.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent[token] = append(f.sent[token], m)
	select {
	case f.got <- struct{}{}:
	default:
	}
	if f.gone[token] {
		return push.ErrTokenGone
	}
	return nil
}

func (f *fakePush) count(token string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent[token])
}

// TestEraPayWebhookPush: webhook lunas -> push hanya ke kasir pembuat tagihan di cabangnya, sekali per event; token mati dibuang.
func TestEraPayWebhookPush(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	fake := newFakeEraPay(t)
	era, err := erapay.NewService(e.app, fake.srv.URL, "uji-rahasia-uji-rahasia-uji-rahasia", true, paymentmethod.NewService(e.app))
	if err != nil {
		t.Fatal(err)
	}
	fp := &fakePush{sent: map[string][]push.Message{}, gone: map[string]bool{}, got: make(chan struct{}, 8)}
	psvc := push.NewService(e.app, fp, slog.Default())
	era.WithPaidNotifier(psvc)
	actor := e.actor(e.tenant)
	if _, err := era.SaveKey(ctx, actor, keyA); err != nil {
		t.Fatal(err)
	}
	if _, err := era.SaveWebhookSecret(ctx, actor, whSecret); err != nil {
		t.Fatal(err)
	}

	tokOK := "token-perangkat-kasir-0000000001"
	tokGone := "token-perangkat-mati-00000000002"
	tokOtherOutlet := "token-kasir-cabang-lain-000000003"
	if err := psvc.Register(ctx, e.tenant, e.user, e.outlet, "pendek"); !errors.Is(err, push.ErrBadToken) {
		t.Fatalf("token terlalu pendek harus ditolak: %v", err)
	}
	for _, tok := range []string{tokOK, tokGone} {
		if err := psvc.Register(ctx, e.tenant, e.user, e.outlet, tok); err != nil {
			t.Fatal(err)
		}
	}
	if err := psvc.Register(ctx, e.tenant, e.user, e.outlet, tokOK); err != nil { // idempoten
		t.Fatal(err)
	}
	if err := psvc.Register(ctx, e.tenant, e.user, uuid.New(), tokOtherOutlet); err != nil {
		t.Fatal(err)
	}
	fp.gone[tokGone] = true

	c, err := era.CreateCharge(ctx, actor, "pos-push-0001", decimal.NewFromInt(3000))
	if err != nil {
		t.Fatal(err)
	}
	var payID string
	if err := e.admin.QueryRow(ctx, `SELECT erapay_payment_id FROM erapay_charges WHERE id = $1`, c.ID).Scan(&payID); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	ev := uuid.New()
	body := whBody(ev, "payment.succeeded", payID, "succeeded", 3000)
	if err := era.ReceiveWebhook(ctx, e.tenant, whSign(whSecret, now, body), []byte(body)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-fp.got:
	case <-time.After(5 * time.Second):
		t.Fatal("push tidak terkirim")
	}
	time.Sleep(200 * time.Millisecond) // token kedua + penghapusan token mati
	if fp.count(tokOK) != 1 || fp.count(tokGone) != 1 || fp.count(tokOtherOutlet) != 0 {
		t.Fatalf("tujuan push: ok=%d mati=%d cabangLain=%d", fp.count(tokOK), fp.count(tokGone), fp.count(tokOtherOutlet))
	}
	m := fp.sent[tokOK][0]
	if m.Data["type"] != "era_paid" || m.Data["charge_id"] != c.ID.String() || m.Body == "" {
		t.Fatalf("isi push: %+v", m)
	}
	var n int
	if err := e.admin.QueryRow(ctx, `SELECT count(*) FROM push_tokens WHERE tenant_id = $1 AND token = $2`, e.tenant, tokGone).Scan(&n); err != nil || n != 0 {
		t.Fatalf("token mati harus dibuang: %d %v", n, err)
	}

	// Event yang sama dikirim ulang: tidak ada push kedua.
	if err := era.ReceiveWebhook(ctx, e.tenant, whSign(whSecret, now, body), []byte(body)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if fp.count(tokOK) != 1 {
		t.Fatalf("event ganda tidak boleh mengirim push lagi: %d", fp.count(tokOK))
	}

	// Setelah logout (token dihapus) tidak ada push untuk pelunasan berikutnya.
	if err := psvc.Unregister(ctx, e.tenant, e.user, tokOK); err != nil {
		t.Fatal(err)
	}
	c2, err := era.CreateCharge(ctx, actor, "pos-push-0002", decimal.NewFromInt(2000))
	if err != nil {
		t.Fatal(err)
	}
	var payID2 string
	_ = e.admin.QueryRow(ctx, `SELECT erapay_payment_id FROM erapay_charges WHERE id = $1`, c2.ID).Scan(&payID2)
	body2 := whBody(uuid.New(), "payment.succeeded", payID2, "succeeded", 2000)
	if err := era.ReceiveWebhook(ctx, e.tenant, whSign(whSecret, now, body2), []byte(body2)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if fp.count(tokOK) != 1 {
		t.Fatalf("token sudah dihapus, tidak boleh ada push: %d", fp.count(tokOK))
	}
}
