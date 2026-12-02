package push

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"aciraba/internal/platform/db"
)

// Sender = pengirim push (FCM). Antarmuka supaya test memakai pengirim palsu.
type Sender interface {
	Send(ctx context.Context, deviceToken string, m Message) error
}

var ErrBadToken = errors.New("token push tidak valid")

// Service menyimpan token push per pengguna+cabang dan mengirim notifikasi. Tanpa Sender (FCM belum dikonfigurasi) pendaftaran
// token tetap diterima, tetapi tidak ada yang dikirim.
type Service struct {
	pool   *pgxpool.Pool
	sender Sender
	log    *slog.Logger
}

func NewService(pool *pgxpool.Pool, sender Sender, log *slog.Logger) *Service {
	return &Service{pool: pool, sender: sender, log: log}
}

// Register mendaftarkan token perangkat untuk pengguna+cabang aktif (idempoten; token yang sama dipindahkan ke pengguna/cabang ini).
func (s *Service) Register(ctx context.Context, tenant, user, outlet uuid.UUID, token string) error {
	token = strings.TrimSpace(token)
	if len(token) < 20 || len(token) > 4096 {
		return ErrBadToken
	}
	return db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO push_tokens (tenant_id, token, user_id, outlet_id) VALUES ($1, $2, $3, $4)
			ON CONFLICT (tenant_id, token) DO UPDATE SET user_id = EXCLUDED.user_id, outlet_id = EXCLUDED.outlet_id, updated_at = now()`,
			tenant, token, user, outlet)
		return err
	})
}

// Unregister menghapus token milik pengguna ini (dipanggil saat logout).
func (s *Service) Unregister(ctx context.Context, tenant, user uuid.UUID, token string) error {
	return db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM push_tokens WHERE tenant_id = $1 AND user_id = $2 AND token = $3`, tenant, user, strings.TrimSpace(token))
		return err
	})
}

// NotifyPaid memberi tahu kasir pembuat tagihan di cabangnya bahwa QRIS lunas. Galat hanya dicatat (tidak mengganggu pemanggil);
// token yang dinyatakan mati dibuang.
func (s *Service) NotifyPaid(ctx context.Context, tenant, user, outlet uuid.UUID, amount decimal.Decimal, chargeID uuid.UUID) {
	if s.sender == nil {
		return
	}
	var tokens []string
	err := db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT token FROM push_tokens WHERE tenant_id = $1 AND user_id = $2 AND outlet_id = $3`, tenant, user, outlet)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t string
			if err := rows.Scan(&t); err != nil {
				return err
			}
			tokens = append(tokens, t)
		}
		return rows.Err()
	})
	if err != nil {
		s.log.Error("push: baca token gagal", "err", err)
		return
	}
	msg := Message{
		Title: "Pembayaran QRIS lunas",
		Body:  "Rp " + rupiah(amount) + " diterima. Buka Nota Pending untuk menyimpan.",
		Data:  map[string]string{"type": "era_paid", "charge_id": chargeID.String(), "amount": amount.StringFixed(2)},
	}
	for _, t := range tokens {
		sctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		err := s.sender.Send(sctx, t, msg)
		cancel()
		switch {
		case errors.Is(err, ErrTokenGone):
			_ = db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
				_, e := tx.Exec(ctx, `DELETE FROM push_tokens WHERE tenant_id = $1 AND token = $2`, tenant, t)
				return e
			})
		case err != nil:
			s.log.Warn("push: kirim gagal", "err", err)
		}
	}
}

// Target = satu token tujuan beserta tenant pemiliknya (untuk membuang token mati).
type Target struct {
	Tenant uuid.UUID
	Token  string
}

// Deliver mengirim satu pesan ke banyak token (maks 16 paralel); token mati dibuang. Mengembalikan jumlah terkirim/gagal.
func (s *Service) Deliver(ctx context.Context, targets []Target, m Message) (sent, failed int) {
	if s.sender == nil {
		return 0, len(targets)
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 16)
	for _, t := range targets {
		sem <- struct{}{}
		wg.Add(1)
		go func(t Target) {
			defer func() { <-sem; wg.Done() }()
			sctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			err := s.sender.Send(sctx, t.Token, m)
			cancel()
			if err != nil {
				s.log.Warn("push: kirim gagal", "tenant", t.Tenant, "err", err)
			}
			if errors.Is(err, ErrTokenGone) {
				_ = db.WithTenant(ctx, s.pool, t.Tenant, func(tx pgx.Tx) error {
					_, e := tx.Exec(ctx, `DELETE FROM push_tokens WHERE tenant_id = $1 AND token = $2`, t.Tenant, t.Token)
					return e
				})
			}
			mu.Lock()
			if err != nil {
				failed++
			} else {
				sent++
			}
			mu.Unlock()
		}(t)
	}
	wg.Wait()
	return sent, failed
}

// rupiah memformat nominal dengan pemisah ribuan titik (tanpa desimal bila bulat): 10037 -> "10.037".
func rupiah(d decimal.Decimal) string {
	s := d.Truncate(0).String()
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return fmt.Sprint(b.String())
}
