package erapay

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"aciraba/internal/authz"
	"aciraba/internal/platform/db"
)

// Webhook EraPay -> ARUS. EraPay menandatangani tiap pengiriman: `X-EraPay-Signature: t=<unix>,v1=<hex(HMAC-SHA256(secret, "<t>." + body))>`
// dengan rahasia `whsec_...` milik endpoint webhook tenant ini. Tenant dibaca dari URL (`/webhooks/erapay/{tenant}`), bukan dari body;
// signature diperiksa memakai rahasia tenant itu sehingga URL tenant lain tidak pernah lolos.
const webhookTolerance = 5 * time.Minute

var (
	ErrWebhookSignature = errors.New("tanda tangan webhook EraPay tidak valid")
	ErrWebhookPayload   = errors.New("isi webhook EraPay tidak dapat dipakai")
	ErrBadWebhookSecret = errors.New("format rahasia webhook EraPay tidak valid")
	webhookSecretFormat = regexp.MustCompile(`^whsec_[0-9a-f]{32,128}$`)
)

func webhookAAD(tenant uuid.UUID) string { return tenant.String() + "/webhook" }

// verifyWebhookSignature = pemeriksaan penerima acuan EraPay: hitung ulang atas body mentah, banding waktu-konstan, tolak timestamp
// di luar toleransi (anti replay).
func verifyWebhookSignature(secret, header string, body []byte, now time.Time) bool {
	var ts, v1 string
	for _, part := range strings.Split(header, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "t":
			ts = v
		case "v1":
			v1 = v
		}
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || v1 == "" {
		return false
	}
	if d := now.Sub(time.Unix(sec, 0)); d > webhookTolerance || d < -webhookTolerance {
		return false
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "."))
	m.Write(body)
	return hmac.Equal([]byte(hex.EncodeToString(m.Sum(nil))), []byte(v1))
}

// webhookEnvelope = amplop EraPay: {"id","type","created_at","data":{"payment":{...}}} atau {"data":{"fees":{...}}}
// untuk "merchant.fees_updated" (tarif MDR berubah di EraPay; lihat Fees di ecosystem.go).
type webhookEnvelope struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Data struct {
		Payment struct {
			ID     string      `json:"id"`
			Status string      `json:"status"`
			Amount json.Number `json:"amount"`
		} `json:"payment"`
		Fees *Fees `json:"fees"`
	} `json:"data"`
}

// PaidNotifier memberi tahu kasir (push) bahwa QRIS lunas. Dipanggil SETELAH commit, tidak memblokir jawaban webhook.
type PaidNotifier interface {
	NotifyPaid(ctx context.Context, tenant, user, outlet uuid.UUID, amount decimal.Decimal, chargeID uuid.UUID)
}

// WithPaidNotifier memasang pengirim notifikasi lunas (nil = tanpa push).
func (s *Service) WithPaidNotifier(n PaidNotifier) *Service {
	s.paid = n
	return s
}

// paidInfo = bahan notifikasi untuk satu pelunasan yang BARU diterapkan oleh webhook.
type paidInfo struct {
	user, outlet, chargeID uuid.UUID
	amount                 decimal.Decimal
}

// ReceiveWebhook memproses satu pengiriman webhook EraPay untuk `tenant`. Idempoten per event id; status akhir charge tidak diturunkan;
// nominal "lunas" harus sama dengan nominal charge. Mengembalikan ErrWebhookSignature (401), ErrWebhookPayload (400), ErrNotFound
// (charge belum/tidak dikenal: 404 agar EraPay mencoba lagi bila ini balapan dengan penyimpanan charge) atau nil (diterima/duplikat).
func (s *Service) ReceiveWebhook(ctx context.Context, tenant uuid.UUID, signature string, body []byte) error {
	paid, err := s.receiveWebhook(ctx, tenant, signature, body, time.Now())
	if err == nil && paid != nil && s.paid != nil {
		// Setelah commit; di goroutine supaya jawaban ke EraPay tidak menunggu FCM.
		go s.paid.NotifyPaid(context.WithoutCancel(ctx), tenant, paid.user, paid.outlet, paid.amount, paid.chargeID)
	}
	return err
}

func (s *Service) receiveWebhook(ctx context.Context, tenant uuid.UUID, signature string, body []byte, now time.Time) (*paidInfo, error) {
	var paid *paidInfo
	err := db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		paid = nil
		var enc *string
		err := tx.QueryRow(ctx, `SELECT webhook_secret_enc FROM erapay_settings WHERE tenant_id = $1`, tenant).Scan(&enc)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && enc == nil) {
			return ErrWebhookSignature // tenant tanpa rahasia webhook: jawaban sama dengan signature salah (tidak membocorkan tenant mana yang ada)
		}
		if err != nil {
			return err
		}
		secret, err := s.box.open(*enc, webhookAAD(tenant))
		if err != nil {
			return err
		}
		if !verifyWebhookSignature(secret, signature, body, now) {
			return ErrWebhookSignature
		}

		var env webhookEnvelope
		if json.Unmarshal(body, &env) != nil {
			return ErrWebhookPayload
		}
		eventID, perr := uuid.Parse(env.ID)
		if perr != nil {
			return ErrWebhookPayload
		}
		if env.Type == "merchant.fees_updated" {
			if env.Data.Fees == nil {
				return ErrWebhookPayload
			}
			tag, err := tx.Exec(ctx, `INSERT INTO erapay_webhook_events (tenant_id, event_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, tenant, eventID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return nil // event ini sudah diproses
			}
			return applyFeesTx(ctx, tx, tenant, *env.Data.Fees)
		}
		p := env.Data.Payment
		if p.ID == "" {
			return ErrWebhookPayload
		}
		status := normStatus(p.Status)
		switch status {
		case StatusSucceeded, "failed", "expired", "cancelled":
		default:
			return nil // bukan status akhir: tidak ada yang diubah
		}

		c, err := scanCharge(tx.QueryRow(ctx, `SELECT `+chargeCols+` FROM erapay_charges WHERE tenant_id = $1 AND erapay_payment_id = $2 FOR UPDATE`, tenant, p.ID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO erapay_webhook_events (tenant_id, event_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, tenant, eventID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil // event ini sudah diproses
		}
		if status == StatusSucceeded {
			amt, derr := decimal.NewFromString(p.Amount.String())
			if derr != nil || !amt.Equal(c.amountDec) {
				slog.Error("webhook EraPay: nominal lunas tidak cocok dengan charge; TIDAK diterapkan", "tenant", tenant, "charge", c.ID, "expected", c.amountDec.String(), "got", p.Amount.String())
				return nil // jangan diulang: EraPay yang salah kirim tidak akan benar dengan percobaan ulang
			}
		}
		if _, err = storeTx(ctx, tx, tenant, c.ID, Payment{ID: p.ID, Status: status}); err != nil {
			return err
		}
		if status == StatusSucceeded && c.Status != StatusSucceeded {
			var user uuid.UUID
			var outlet *uuid.UUID
			if qerr := tx.QueryRow(ctx, `SELECT created_by, outlet_id FROM erapay_charges WHERE id = $1`, c.ID).Scan(&user, &outlet); qerr == nil && outlet != nil {
				shown := c.amountDec
				if pay, perr := decimal.NewFromString(c.PayAmount); perr == nil && pay.GreaterThan(shown) {
					shown = pay // nominal di QR (harga + kode unik)
				}
				paid = &paidInfo{user: user, outlet: *outlet, chargeID: c.ID, amount: shown}
			}
		}
		return nil
	})
	return paid, err
}

// SaveWebhookSecret menyimpan rahasia webhook (`whsec_...`) dari endpoint yang dibuat di EraPay. Butuh API key terpasang lebih dulu.
func (s *Service) SaveWebhookSecret(ctx context.Context, a authz.Actor, secret string) (Config, error) {
	if a.Impersonator != uuid.Nil {
		return Config{}, ErrImpersonating
	}
	secret = strings.TrimSpace(secret)
	if !webhookSecretFormat.MatchString(secret) {
		return Config{}, ErrBadWebhookSecret
	}
	enc, err := s.box.seal(secret, webhookAAD(a.TenantID))
	if err != nil {
		return Config{}, err
	}
	err = db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE erapay_settings SET webhook_secret_enc = $2, webhook_hint = $3, updated_by = $4, updated_at = now() WHERE tenant_id = $1`,
			a.TenantID, enc, secret[len(secret)-4:], a.UserID)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotConfigured
		}
		return err
	})
	if err != nil {
		return Config{}, err
	}
	return s.Config(ctx, a)
}

// SaveWebhookSecretForTenant: jalur Platform Admin (otorisasi oleh pemanggil). Bertindak sebagai Owner tenant agar FK pelaku valid.
func (s *Service) SaveWebhookSecretForTenant(ctx context.Context, tenant uuid.UUID, secret string) (Config, error) {
	var owner uuid.UUID
	err := db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT u.id FROM users u JOIN roles r ON r.tenant_id = u.tenant_id AND r.id = u.role_id
			WHERE u.tenant_id = $1 AND u.active AND r.is_system ORDER BY u.created_at LIMIT 1`, tenant).Scan(&owner)
	})
	if err != nil {
		return Config{}, err
	}
	return s.SaveWebhookSecret(ctx, authz.Actor{TenantID: tenant, UserID: owner}, secret)
}

// RemoveWebhookSecretForTenant: jalur Platform Admin.
func (s *Service) RemoveWebhookSecretForTenant(ctx context.Context, tenant uuid.UUID) error {
	return s.RemoveWebhookSecret(ctx, authz.Actor{TenantID: tenant})
}

// RemoveWebhookSecret menghapus rahasia webhook: pengiriman EraPay berikutnya ditolak (401) dan status kembali bergantung pada polling.
func (s *Service) RemoveWebhookSecret(ctx context.Context, a authz.Actor) error {
	if a.Impersonator != uuid.Nil {
		return ErrImpersonating
	}
	return db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE erapay_settings SET webhook_secret_enc = NULL, webhook_hint = NULL, updated_at = now() WHERE tenant_id = $1`, a.TenantID)
		return err
	})
}
