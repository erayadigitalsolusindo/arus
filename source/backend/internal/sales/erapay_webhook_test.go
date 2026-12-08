package sales

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"aciraba/internal/erapay"
	"aciraba/internal/paymentmethod"
)

const whSecret = "whsec_" + "00000000000000000000000000000000000000000000000000000000000000aa"

// whSign meniru penanda tangan EraPay: t=<unix>,v1=<hex(HMAC-SHA256(secret, "<t>." + body))>.
func whSign(secret string, at time.Time, body string) string {
	ts := strconv.FormatInt(at.Unix(), 10)
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "." + body))
	return "t=" + ts + ",v1=" + hex.EncodeToString(m.Sum(nil))
}

func whBody(eventID uuid.UUID, typ, paymentID, status string, amount int) string {
	return fmt.Sprintf(`{"id":%q,"type":%q,"created_at":"2026-12-02T10:00:00Z","data":{"payment":{"id":%q,"status":%q,"amount":%d,"currency":"IDR"}}}`, eventID, typ, paymentID, status, amount)
}

// TestEraPayWebhook menguji penerima webhook EraPay -> ARUS: tanda tangan, anti replay, idempotensi, status akhir tidak turun,
// nominal harus cocok, tenant lain tidak bisa dipakai.
func TestEraPayWebhook(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	fake := newFakeEraPay(t)
	era, err := erapay.NewService(e.app, fake.srv.URL, "uji-rahasia-uji-rahasia-uji-rahasia", true, paymentmethod.NewService(e.app))
	if err != nil {
		t.Fatal(err)
	}
	actor := e.actor(e.tenant)
	if _, err := era.SaveWebhookSecret(ctx, actor, whSecret); !errors.Is(err, erapay.ErrNotConfigured) {
		t.Fatalf("rahasia sebelum key terpasang harus ditolak: %v", err)
	}
	if _, err := era.SaveKey(ctx, actor, keyA); err != nil {
		t.Fatal(err)
	}
	if _, err := era.SaveWebhookSecret(ctx, actor, "bukan-whsec"); !errors.Is(err, erapay.ErrBadWebhookSecret) {
		t.Fatalf("format rahasia salah: %v", err)
	}
	cfg, err := era.SaveWebhookSecret(ctx, actor, whSecret)
	if err != nil || cfg.WebhookHint != whSecret[len(whSecret)-4:] || cfg.WebhookPath != "/webhooks/erapay/"+e.tenant.String() {
		t.Fatalf("simpan rahasia: %+v %v", cfg, err)
	}
	var enc string
	if err := e.admin.QueryRow(ctx, `SELECT webhook_secret_enc FROM erapay_settings WHERE tenant_id = $1`, e.tenant).Scan(&enc); err != nil || enc == "" || enc == whSecret {
		t.Fatalf("rahasia harus terenkripsi di DB: %q %v", enc, err)
	}

	c, err := era.CreateCharge(ctx, actor, "pos-webhook-01", decimal.NewFromInt(3000))
	if err != nil || c.Status != "pending" {
		t.Fatalf("charge: %+v %v", c, err)
	}
	var payID string
	if err := e.admin.QueryRow(ctx, `SELECT erapay_payment_id FROM erapay_charges WHERE id = $1`, c.ID).Scan(&payID); err != nil || payID == "" {
		t.Fatalf("id pembayaran EraPay: %q %v", payID, err)
	}
	status := func(id uuid.UUID) string {
		var s string
		if err := e.admin.QueryRow(ctx, `SELECT status FROM erapay_charges WHERE id = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	send := func(tenant uuid.UUID, secret string, at time.Time, body string) error {
		return era.ReceiveWebhook(ctx, tenant, whSign(secret, at, body), []byte(body))
	}
	now := time.Now()
	ev1 := uuid.New()
	paid := whBody(ev1, "payment.succeeded", payID, "succeeded", 3000)

	// Tanda tangan salah, kedaluwarsa (replay), dan tenant tanpa rahasia: semuanya ErrWebhookSignature, charge tidak berubah.
	if err := send(e.tenant, "whsec_salah", now, paid); !errors.Is(err, erapay.ErrWebhookSignature) {
		t.Fatalf("signature salah: %v", err)
	}
	if err := send(e.tenant, whSecret, now.Add(-10*time.Minute), paid); !errors.Is(err, erapay.ErrWebhookSignature) {
		t.Fatalf("timestamp kedaluwarsa: %v", err)
	}
	if err := send(e.other, whSecret, now, paid); !errors.Is(err, erapay.ErrWebhookSignature) {
		t.Fatalf("tenant lain tanpa rahasia: %v", err)
	}
	if err := era.ReceiveWebhook(ctx, e.tenant, "", []byte(paid)); !errors.Is(err, erapay.ErrWebhookSignature) {
		t.Fatalf("tanpa header: %v", err)
	}
	if status(c.ID) != "pending" {
		t.Fatalf("charge berubah oleh pengiriman yang ditolak: %s", status(c.ID))
	}

	// Isi tidak dapat dipakai (tanda tangan benar): ErrWebhookPayload.
	if err := send(e.tenant, whSecret, now, `{"id":"bukan-uuid","data":{"payment":{"id":"x","status":"succeeded"}}}`); !errors.Is(err, erapay.ErrWebhookPayload) {
		t.Fatalf("id event bukan uuid: %v", err)
	}
	if err := send(e.tenant, whSecret, now, `bukan json`); !errors.Is(err, erapay.ErrWebhookPayload) {
		t.Fatalf("bukan json: %v", err)
	}
	// Charge tidak dikenal: ErrNotFound (EraPay akan mencoba lagi), event tidak dianggap terpakai.
	if err := send(e.tenant, whSecret, now, whBody(uuid.New(), "payment.succeeded", "pay-tidak-ada", "succeeded", 3000)); !errors.Is(err, erapay.ErrNotFound) {
		t.Fatalf("charge tidak dikenal: %v", err)
	}

	// Nominal lunas tidak cocok: diterima (tanpa ulang) tetapi TIDAK diterapkan.
	if err := send(e.tenant, whSecret, now, whBody(uuid.New(), "payment.succeeded", payID, "succeeded", 5000)); err != nil {
		t.Fatalf("nominal beda: %v", err)
	}
	if status(c.ID) != "pending" {
		t.Fatalf("nominal tidak cocok tidak boleh melunasi: %s", status(c.ID))
	}

	// Lunas sah: status berubah; pengiriman ulang event yang sama tanpa efek ganda.
	if err := send(e.tenant, whSecret, now, paid); err != nil || status(c.ID) != "succeeded" {
		t.Fatalf("lunas: %v %s", err, status(c.ID))
	}
	if err := send(e.tenant, whSecret, now, paid); err != nil {
		t.Fatalf("event ganda harus diterima: %v", err)
	}
	var n int
	if err := e.admin.QueryRow(ctx, `SELECT count(*) FROM erapay_webhook_events WHERE tenant_id = $1 AND event_id = $2`, e.tenant, ev1).Scan(&n); err != nil || n != 1 {
		t.Fatalf("event harus tercatat sekali: %d %v", n, err)
	}

	// Status akhir tidak diturunkan oleh event susulan (urutan pengiriman bisa terbalik).
	if err := send(e.tenant, whSecret, now, whBody(uuid.New(), "payment.expired", payID, "expired", 3000)); err != nil || status(c.ID) != "succeeded" {
		t.Fatalf("lunas tidak boleh turun: %v %s", err, status(c.ID))
	}

	// Event kedaluwarsa pada charge yang masih pending: ikut berubah.
	c2, err := era.CreateCharge(ctx, actor, "pos-webhook-02", decimal.NewFromInt(2000))
	var payID2 string
	_ = e.admin.QueryRow(ctx, `SELECT erapay_payment_id FROM erapay_charges WHERE id = $1`, c2.ID).Scan(&payID2)
	if err != nil {
		t.Fatal(err)
	}
	if err := send(e.tenant, whSecret, now, whBody(uuid.New(), "payment.expired", payID2, "expired", 2000)); err != nil || status(c2.ID) != "expired" {
		t.Fatalf("expired: %v %s", err, status(c2.ID))
	}

	// Rahasia dihapus: pengiriman berikutnya ditolak.
	if err := era.RemoveWebhookSecret(ctx, actor); err != nil {
		t.Fatal(err)
	}
	if err := send(e.tenant, whSecret, now, whBody(uuid.New(), "payment.succeeded", payID, "succeeded", 3000)); !errors.Is(err, erapay.ErrWebhookSignature) {
		t.Fatalf("setelah rahasia dihapus: %v", err)
	}
}

func whFeesBody(eventID uuid.UUID, mdrBPS, mdrFixed, flatUpTo, flatFee int) string {
	return fmt.Sprintf(`{"id":%q,"type":"merchant.fees_updated","created_at":"2026-12-08T10:00:00Z",
		"data":{"fees":{"mdr_bps":%d,"mdr_fixed":%d,"mdr_flat_up_to":%d,"mdr_flat_fee":%d}}}`, eventID, mdrBPS, mdrFixed, flatUpTo, flatFee)
}

// TestEraPayWebhookFeesUpdated menguji webhook "merchant.fees_updated": tarif metode "EraPay" langsung diperbarui tanpa
// menunggu halaman dibuka, event dipakai sekali (idempoten, berbagi tabel dengan webhook pembayaran), dan payload tanpa
// fees ditolak ErrWebhookPayload.
func TestEraPayWebhookFeesUpdated(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	fake := newFakeEraPay(t)
	era, err := erapay.NewService(e.app, fake.srv.URL, "uji-rahasia-uji-rahasia-uji-rahasia", true, paymentmethod.NewService(e.app))
	if err != nil {
		t.Fatal(err)
	}
	actor := e.actor(e.tenant)
	cfg, err := era.SaveKey(ctx, actor, keyA)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := era.SaveWebhookSecret(ctx, actor, whSecret); err != nil {
		t.Fatal(err)
	}
	send := func(body string) error {
		return era.ReceiveWebhook(ctx, e.tenant, whSign(whSecret, time.Now(), body), []byte(body))
	}
	feesOf := func() (pct, flat, limit, flatFee string) {
		if err := e.admin.QueryRow(ctx, `SELECT fee_pct, fee_flat, small_tx_limit, small_tx_flat FROM payment_methods WHERE id = $1`, *cfg.MethodID).
			Scan(&pct, &flat, &limit, &flatFee); err != nil {
			t.Fatal(err)
		}
		return
	}

	ev := uuid.New()
	if err := send(whFeesBody(ev, 70, 100, 100000, 500)); err != nil {
		t.Fatalf("tarif baru: %v", err)
	}
	if pct, flat, limit, flatFee := feesOf(); pct != "0.70" || flat != "100.00" || limit != "100000.00" || flatFee != "500.00" {
		t.Fatalf("tarif tidak tersalin: pct=%s flat=%s limit=%s flatFee=%s", pct, flat, limit, flatFee)
	}

	// Event yang sama tidak dipakai ulang (berbagi dedup dengan webhook pembayaran).
	if err := send(whFeesBody(ev, 999, 0, 0, 0)); err != nil {
		t.Fatalf("event ganda harus diterima tanpa efek: %v", err)
	}
	if pct, _, _, _ := feesOf(); pct != "0.70" {
		t.Fatalf("event ganda tidak boleh menimpa tarif: pct=%s", pct)
	}

	// Payload tanpa "fees" ditolak.
	if err := send(fmt.Sprintf(`{"id":%q,"type":"merchant.fees_updated","data":{}}`, uuid.New())); !errors.Is(err, erapay.ErrWebhookPayload) {
		t.Fatalf("tanpa fees: %v", err)
	}
}
