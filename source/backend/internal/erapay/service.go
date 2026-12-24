package erapay

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"aciraba/internal/authz"
	"aciraba/internal/paymentmethod"
	"aciraba/internal/platform/db"
)

// MethodName = nama metode pembayaran yang dibuat saat key disimpan.
const MethodName = "EraPay"

const (
	StatusPending   = "pending"
	StatusSucceeded = "succeeded"

	maxAmount = 100_000_000 // batas wajar satu tagihan QRIS (Rp)
)

var (
	ErrDisabled               = errors.New("integrasi EraPay belum diaktifkan di server")
	ErrNotConfigured          = errors.New("API key EraPay belum dipasang untuk toko ini")
	ErrNotFound               = errors.New("tagihan tidak ditemukan")
	ErrAmount                 = errors.New("nominal QRIS harus rupiah bulat dan di atas nol")
	ErrKeyConflict            = errors.New("kunci idempotensi sudah dipakai untuk nominal lain")
	ErrChargeNotOK            = errors.New("pembayaran EraPay belum lunas, tidak cocok, atau sudah dipakai nota lain")
	ErrUnavailable            = errors.New("EraPay tidak dapat dihubungi, coba lagi")
	ErrEcosystemNotConfigured = errors.New("koneksi provisioning EraPay belum dikonfigurasi")
	ErrEcosystemOwner         = errors.New("hanya Owner yang dapat mengaktifkan ekosistem EraPay")
	ErrEcosystemEmail         = errors.New("email Owner harus diverifikasi sebelum aktivasi EraPay")
	ErrEcosystemTerms         = errors.New("syarat EraPay harus disetujui")
	ErrEcosystemAmbiguous     = errors.New("lebih dari satu merchant EraPay cocok dengan toko ini")
	ErrEcosystemSSO           = errors.New("masuk otomatis ke EraPay tidak tersedia untuk akun ini")
	ErrQRISInvalid            = errors.New("QRIS tidak valid: harus QRIS statis merchant yang utuh")
	ErrMerchantNotApproved    = errors.New("merchant EraPay belum disetujui EraPay")
	ErrBadFees                = errors.New("tarif persetujuan EraPay tidak valid")
	ErrPartnerDisabled        = errors.New("PARTNER PAYMENT belum diaktifkan untuk toko ini")
	ErrMerchantState          = errors.New("merchant EraPay tidak bisa disetujui dari statusnya sekarang")
	ErrKeyExists              = errors.New("API key otomatis untuk toko ini sudah ada di EraPay")
	ErrBadKey                 = errors.New("format API key EraPay tidak valid")
	ErrKeyScope               = errors.New("API key EraPay harus punya izin payment:create dan payment:read")
	ErrKeyEnvironment         = errors.New("API key sandbox tidak boleh dipakai di server production")
	ErrImpersonating          = errors.New("tidak tersedia pada sesi masuk-sebagai")
	keyFormat                 = regexp.MustCompile(`^epk_(prd|sbx)_[0-9a-f]{8}_[0-9a-f]{64}$`)
)

// Service: tiap tenant memakai API key EraPay-nya sendiri (tersimpan terenkripsi). Alamat API EraPay sama untuk semua (env server).
type Service struct {
	pool        *pgxpool.Pool
	baseURL     string // kosong = integrasi mati
	apiBase     string // alamat publik API ARUS (untuk URL webhook)
	provisioner *ProvisioningClient
	box         *secretBox
	methods     *paymentmethod.Service
	requireProd bool         // di luar development: hanya key production yang diterima
	paid        PaidNotifier // push "QRIS lunas" ke kasir (nil = mati)
}

func NewService(pool *pgxpool.Pool, baseURL, secret string, requireProd bool, methods *paymentmethod.Service) (*Service, error) {
	box, err := newSecretBox(secret)
	if err != nil {
		return nil, err
	}
	return &Service{pool: pool, baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"), box: box, methods: methods, requireProd: requireProd}, nil
}

// Charge = bentuk respons API ke kasir.
type Charge struct {
	ID        uuid.UUID  `json:"id"`
	Status    string     `json:"status"`
	Amount    string     `json:"amount"`
	QRValue   string     `json:"qr_value,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	PayAmount string     `json:"pay_amount,omitempty"` // yang dibayar pelanggan bila beda dari Amount (QRISGate: + kode unik)
}

type chargeRow struct {
	Charge
	methodID  uuid.UUID
	paymentID string
	saleID    *uuid.UUID
	amountDec decimal.Decimal
}

const chargeCols = `id, method_id, status, amount, coalesce(erapay_payment_id, ''), coalesce(qr_value, ''), expires_at, sale_id, pay_amount`

func scanCharge(row pgx.Row) (chargeRow, error) {
	var c chargeRow
	var pay *decimal.Decimal
	if err := row.Scan(&c.ID, &c.methodID, &c.Status, &c.amountDec, &c.paymentID, &c.QRValue, &c.ExpiresAt, &c.saleID, &pay); err != nil {
		return chargeRow{}, err
	}
	c.Amount = c.amountDec.StringFixed(2)
	if pay != nil && pay.GreaterThan(c.amountDec) {
		c.PayAmount = pay.StringFixed(2)
	}
	return c, nil
}

// clientTx membangun klien dari key tenant (nil bila belum dipasang / integrasi mati).
func (s *Service) clientTx(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) (*Client, error) {
	if s.baseURL == "" {
		return nil, nil
	}
	var enc string
	if err := tx.QueryRow(ctx, `SELECT api_key_enc FROM erapay_settings WHERE tenant_id = $1`, tenant).Scan(&enc); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	key, err := s.box.open(enc, tenant.String())
	if err != nil {
		return nil, err
	}
	return NewClient(s.baseURL, key), nil
}

func (s *Service) client(ctx context.Context, tenant uuid.UUID) (c *Client, err error) {
	err = db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		c, err = s.clientTx(ctx, tx, tenant)
		return err
	})
	return c, err
}

// Config = status integrasi untuk kasir dan halaman pengaturan.
type Config struct {
	Enabled     bool       `json:"enabled"`               // kasir bisa memakai QRIS (server siap + key terpasang + metode aktif)
	MethodID    *uuid.UUID `json:"method_id,omitempty"`   // metode "EraPay" milik tenant
	ServerReady bool       `json:"server_ready"`          // alamat EraPay terpasang di server
	Configured  bool       `json:"configured"`            // tenant sudah menyimpan API key
	KeyHint     string     `json:"key_hint,omitempty"`    // 4 karakter terakhir key
	Environment string     `json:"environment,omitempty"` // "sandbox" | "production"
	// PartnerPayment: Platform Admin menyalakan tombol PARTNER PAYMENT (checkout hosted) untuk toko ini.
	PartnerPayment bool `json:"partner_payment"`
	// Webhook EraPay -> ARUS: path penerima untuk didaftarkan di EraPay (/v1/webhook-endpoints) dan 4 karakter terakhir rahasianya
	// (kosong = belum dipasang; status charge hanya lewat polling).
	WebhookPath string `json:"webhook_path,omitempty"`
	WebhookHint string `json:"webhook_hint,omitempty"`
	// Rincian tarif (hanya tampilan, lihat applyFeesTx): nil sebelum tarif pernah disinkron.
	MDRFeePct      *decimal.Decimal `json:"mdr_fee_pct,omitempty"`
	PlatformFeePct *decimal.Decimal `json:"platform_fee_pct,omitempty"`
}

func (s *Service) Config(ctx context.Context, a authz.Actor) (Config, error) {
	cfg := Config{ServerReady: s.baseURL != ""}
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT key_hint, environment, partner_payment, coalesce(webhook_hint, '') FROM erapay_settings WHERE tenant_id = $1`, a.TenantID).Scan(&cfg.KeyHint, &cfg.Environment, &cfg.PartnerPayment, &cfg.WebhookHint)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		cfg.Configured = err == nil
		if cfg.Configured {
			cfg.WebhookPath = "/webhooks/erapay/" + a.TenantID.String()
		}
		var id uuid.UUID
		var mdrBPS, platBPS int
		err = tx.QueryRow(ctx, `SELECT m.method_id, m.mdr_bps, m.platform_bps FROM erapay_methods m JOIN payment_methods p ON p.id = m.method_id AND p.active WHERE m.tenant_id = $1`, a.TenantID).Scan(&id, &mdrBPS, &platBPS)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		cfg.MethodID = &id
		cfg.Enabled = cfg.ServerReady && cfg.Configured
		if mdrBPS > 0 || platBPS > 0 {
			mdr := decimal.NewFromInt(int64(mdrBPS)).Div(decimal.NewFromInt(100))
			plat := decimal.NewFromInt(int64(platBPS)).Div(decimal.NewFromInt(100))
			cfg.MDRFeePct, cfg.PlatformFeePct = &mdr, &plat
		}
		return nil
	})
	if err == nil && cfg.Enabled { // tarif ikut EraPay: segarkan sebelum balik supaya pemuatan daftar metode sesudah ini sudah dapat angka baru
		s.syncFeesSoon(ctx, a.TenantID, false)
	}
	return cfg, err
}

// SaveKey memverifikasi API key ke EraPay (dikenal, aktif, punya izin payment:create + payment:read, lingkungan sesuai), menyimpannya
// terenkripsi, lalu menyiapkan metode "EraPay" bila belum ada. Mengganti key lama bila sudah ada.
func (s *Service) SaveKey(ctx context.Context, a authz.Actor, apiKey string) (Config, error) {
	if a.Impersonator != uuid.Nil {
		return Config{}, ErrImpersonating
	}
	return s.saveKey(ctx, a, apiKey)
}

// SaveKeyForTenant: jalur Platform Admin (otorisasi oleh pemanggil). Bertindak sebagai Owner tenant, seperti sesi
// "masuk sebagai", agar FK pelaku (updated_by, pembuat metode pembayaran) valid.
func (s *Service) SaveKeyForTenant(ctx context.Context, tenant uuid.UUID, adminName, apiKey string) (Config, error) {
	var owner uuid.UUID
	err := db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT u.id FROM users u JOIN roles r ON r.tenant_id = u.tenant_id AND r.id = u.role_id
			WHERE u.tenant_id = $1 AND u.active AND r.is_system ORDER BY u.created_at LIMIT 1`, tenant).Scan(&owner)
	})
	if err != nil {
		return Config{}, err
	}
	return s.saveKey(ctx, authz.Actor{TenantID: tenant, UserID: owner, Name: "Platform: " + adminName, Perms: authz.Permissions{All: true}}, apiKey)
}

func (s *Service) saveKey(ctx context.Context, a authz.Actor, apiKey string) (Config, error) {
	if s.baseURL == "" {
		return Config{}, ErrDisabled
	}
	apiKey = strings.TrimSpace(apiKey)
	if !keyFormat.MatchString(apiKey) {
		return Config{}, ErrBadKey
	}
	info, err := NewClient(s.baseURL, apiKey).Self(ctx)
	switch {
	case errors.Is(err, ErrKeyInvalid):
		return Config{}, err
	case err != nil:
		return Config{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	case !slices.Contains(info.Scopes, "payment:create") || !slices.Contains(info.Scopes, "payment:read"):
		return Config{}, ErrKeyScope
	case s.requireProd && info.Environment != "production":
		return Config{}, ErrKeyEnvironment
	}
	enc, err := s.box.seal(apiKey, a.TenantID.String())
	if err != nil {
		return Config{}, err
	}
	err = db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO erapay_settings (tenant_id, api_key_enc, key_hint, environment, updated_by) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (tenant_id) DO UPDATE SET api_key_enc = EXCLUDED.api_key_enc, key_hint = EXCLUDED.key_hint,
			environment = EXCLUDED.environment, updated_by = EXCLUDED.updated_by, updated_at = now()`,
			a.TenantID, enc, apiKey[len(apiKey)-4:], info.Environment, a.UserID)
		return err
	})
	if err != nil {
		return Config{}, err
	}
	if err := s.ensureMethod(ctx, a); err != nil {
		return Config{}, err
	}
	s.syncFeesSoon(ctx, a.TenantID, true)
	return s.Config(ctx, a)
}

// RemoveKey menghapus key tenant: kasir tak lagi bisa membuat QR baru. Metode dan charge lama tetap ada (menempel di nota lama).
func (s *Service) RemoveKey(ctx context.Context, a authz.Actor) error {
	if a.Impersonator != uuid.Nil {
		return ErrImpersonating
	}
	return db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM erapay_settings WHERE tenant_id = $1`, a.TenantID)
		return err
	})
}

// RestoreMethod membuat ulang metode "EraPay" (dan menyinkronkan tarifnya) bila key EraPay tenant masih terpasang. Dipakai setelah
// reset metode pembayaran; tanpa key tidak berbuat apa-apa.
func (s *Service) RestoreMethod(ctx context.Context, a authz.Actor) error {
	cfg, err := s.Config(ctx, a)
	if err != nil || !cfg.Configured {
		return err
	}
	if err := s.ensureMethod(ctx, a); err != nil {
		return err
	}
	s.syncFeesSoon(ctx, a.TenantID, true)
	return nil
}

var feeSyncedAt sync.Map // tenant -> waktu sinkron tarif terakhir (Config memicu sinkron paling sering tiap feeSyncEvery)

const feeSyncEvery = 5 * time.Minute

// SyncFees menyalin tarif MDR EraPay (persen, tetap, transaksi kecil) ke metode "EraPay" tenant. Tarif milik EraPay:
// pengguna Arus tidak bisa mengubahnya (paymentmethod.Update menguncinya). Tanpa provisioner / endpoint: tidak berbuat apa-apa.
func (s *Service) SyncFees(ctx context.Context, tenant uuid.UUID) error {
	// Jenis metode EraPay selalu Debit (QRIS), bukan E-Wallet/e-money; dibetulkan juga untuk metode lama, tanpa bergantung pada endpoint tarif.
	if err := db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE payment_methods SET kind = $2 WHERE tenant_id = $1 AND kind <> $2
			AND id = (SELECT method_id FROM erapay_methods WHERE tenant_id = $1)`, tenant, paymentmethod.KindDebit)
		return err
	}); err != nil {
		return err
	}
	if s.provisioner == nil {
		return nil
	}
	f, found, err := s.provisioner.MerchantFees(ctx, tenant)
	if err != nil || !found {
		return err
	}
	return s.applyFees(ctx, tenant, f)
}

// applyFees menulis satu tarif MDR (dari polling SyncFees) ke metode "EraPay" tenant, di transaksinya sendiri.
func (s *Service) applyFees(ctx context.Context, tenant uuid.UUID, f Fees) error {
	return db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		return applyFeesTx(ctx, tx, tenant, f)
	})
}

// applyFeesTx = applyFees di dalam transaksi yang sudah berjalan (dipakai juga oleh webhook "merchant.fees_updated").
// fee_pct/fee_flat yang ditagih ke merchant = MDR bank + markup EraPay (mis. 0.7%+0.3% = 1%); EraPay bisa mengirim
// keduanya terpisah (mdr_bps/platform_bps), jadi dijumlahkan di sini, bukan hanya memakai komponen MDR saja.
func applyFeesTx(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, f Fees) error {
	pct := decimal.NewFromInt(int64(f.MDRBPS + f.PlatformBPS)).Div(decimal.NewFromInt(100))
	flat := decimal.NewFromInt(f.MDRFixed + f.PlatformFixed)
	if _, err := tx.Exec(ctx, `UPDATE payment_methods SET fee_pct = $2, fee_flat = $3, small_tx_limit = $4, small_tx_flat = $5
		WHERE tenant_id = $1 AND id = (SELECT method_id FROM erapay_methods WHERE tenant_id = $1)`,
		tenant, pct, flat, decimal.NewFromInt(f.MDRFlatUpTo), decimal.NewFromInt(f.MDRFlatFee)); err != nil {
		return err
	}
	// Rincian (bukan dipakai untuk hitung biaya, hanya ditampilkan di UI agar MDR bank vs markup EraPay jelas).
	_, err := tx.Exec(ctx, `UPDATE erapay_methods SET mdr_bps = $2, platform_bps = $3 WHERE tenant_id = $1`,
		tenant, f.MDRBPS, f.PlatformBPS)
	return err
}

// syncFeesSoon = SyncFees bila sudah lewat feeSyncEvery; gagal hanya dicatat (tarif lama tetap berlaku).
func (s *Service) syncFeesSoon(ctx context.Context, tenant uuid.UUID, force bool) {
	if last, ok := feeSyncedAt.Load(tenant); !force && ok && time.Since(last.(time.Time)) < feeSyncEvery {
		return
	}
	feeSyncedAt.Store(tenant, time.Now())
	if err := s.SyncFees(ctx, tenant); err != nil {
		slog.Warn("erapay: sinkron tarif gagal", "err", err)
	}
}

// ensureMethod membuat metode pembayaran "EraPay" (jenis Debit/QRIS, bukan e-money; tarif disinkron dari EraPay) lalu menandainya. Idempotent.
func (s *Service) ensureMethod(ctx context.Context, a authz.Actor) error {
	var have bool
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM erapay_methods m JOIN payment_methods p ON p.id = m.method_id AND p.active WHERE m.tenant_id = $1)`, a.TenantID).Scan(&have)
	})
	if err != nil || have {
		return err
	}
	m, err := s.methods.Create(ctx, a, paymentmethod.Input{Name: MethodName, Kind: paymentmethod.KindDebit})
	if errors.Is(err, paymentmethod.ErrNameTaken) { // sudah ada (dibuat manual atau diarsipkan): pakai yang itu
		list, _, lerr := s.methods.List(ctx, a, paymentmethod.ListParams{Q: MethodName, Limit: 100})
		if lerr != nil {
			return lerr
		}
		for i := range list {
			if list[i].Name == MethodName && !paymentmethod.IsInternal(list[i].Kind) && list[i].Kind != paymentmethod.KindCash { // jenis lama (mis. E-Wallet) dibetulkan ke Debit oleh SyncFees
				m, err = &list[i], nil
				if !list[i].Active {
					m, err = s.methods.SetActive(ctx, a, list[i].ID, true)
				}
				break
			}
		}
	}
	if err != nil {
		return err
	}
	return db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO erapay_methods (tenant_id, method_id) VALUES ($1, $2) ON CONFLICT (tenant_id) DO UPDATE SET method_id = EXCLUDED.method_id`, a.TenantID, m.ID)
		return err
	})
}

// CreateCharge membuat (atau mengembalikan, bila kunci sama) tagihan QRIS. key dibuat kasir per percobaan bayar.
// CreateCharge membuat tagihan QRIS biasa.
func (s *Service) CreateCharge(ctx context.Context, a authz.Actor, key string, amount decimal.Decimal) (Charge, error) {
	return s.CreateChargeMode(ctx, a, key, amount, false)
}

// CreateChargeMode: hosted = PARTNER PAYMENT: EraPay mengembalikan URL checkout gateway (disimpan di qr_value) dan hanya bila diaktifkan Platform Admin.
func (s *Service) CreateChargeMode(ctx context.Context, a authz.Actor, key string, amount decimal.Decimal, hosted bool) (Charge, error) {
	if s.baseURL == "" {
		return Charge{}, ErrDisabled
	}
	if !amount.IsPositive() || !amount.Equal(amount.Truncate(0)) || amount.GreaterThan(decimal.NewFromInt(maxAmount)) {
		return Charge{}, ErrAmount
	}
	var c chargeRow
	var cl *Client
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		var err error
		if cl, err = s.clientTx(ctx, tx, a.TenantID); err != nil {
			return err
		}
		if cl == nil {
			return ErrNotConfigured
		}
		if hosted {
			var on bool
			if err := tx.QueryRow(ctx, `SELECT partner_payment FROM erapay_settings WHERE tenant_id = $1`, a.TenantID).Scan(&on); err != nil {
				return err
			}
			if !on {
				return ErrPartnerDisabled
			}
		}
		var mid uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT method_id FROM erapay_methods WHERE tenant_id = $1`, a.TenantID).Scan(&mid); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotConfigured
			}
			return err
		}
		var outlet *uuid.UUID
		if a.OutletID != uuid.Nil {
			outlet = &a.OutletID
		}
		if _, err := tx.Exec(ctx, `INSERT INTO erapay_charges (tenant_id, outlet_id, method_id, idempotency_key, amount, created_by)
			VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (tenant_id, idempotency_key) DO NOTHING`, a.TenantID, outlet, mid, key, amount, a.UserID); err != nil {
			return err
		}
		c, err = scanCharge(tx.QueryRow(ctx, `SELECT `+chargeCols+` FROM erapay_charges WHERE tenant_id = $1 AND idempotency_key = $2`, a.TenantID, key))
		return err
	})
	if err != nil {
		return Charge{}, err
	}
	if !c.amountDec.Equal(amount) {
		return Charge{}, ErrKeyConflict
	}
	if c.paymentID == "" { // belum pernah sampai ke EraPay (atau gagal sebelumnya): kirim; Idempotency-Key = id charge, aman diulang
		req := createReq{MerchantReference: c.ID.String(), Amount: amount.IntPart(), Currency: "IDR", PaymentMethod: "QRIS", Description: "Kasir ARUS"}
		if hosted {
			req.Checkout = "hosted"
		}
		p, err := cl.Create(ctx, c.ID.String(), req)
		if errors.Is(err, ErrRejected) {
			return Charge{}, err
		}
		if err != nil {
			return Charge{}, fmt.Errorf("%w: %v", ErrUnavailable, err) // %v menyimpan sebab asli untuk log handler
		}
		if c, err = s.store(ctx, a.TenantID, c.ID, p); err != nil {
			return Charge{}, err
		}
	}
	return c.Charge, nil
}

// store menyimpan hasil EraPay ke charge dan mengembalikan barisnya.
func (s *Service) store(ctx context.Context, tenant, id uuid.UUID, p Payment) (chargeRow, error) {
	var c chargeRow
	err := db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		var err error
		c, err = storeTx(ctx, tx, tenant, id, p)
		return err
	})
	return c, err
}

func storeTx(ctx context.Context, tx pgx.Tx, tenant, id uuid.UUID, p Payment) (chargeRow, error) {
	var qr *string
	if p.QRCode != nil && p.QRCode.Value != "" {
		qr = &p.QRCode.Value
	}
	// Status akhir (lunas/gagal/kedaluwarsa) tidak diturunkan lagi ke pending.
	return scanCharge(tx.QueryRow(ctx, `UPDATE erapay_charges SET
			erapay_payment_id = coalesce(erapay_payment_id, $3), gateway = coalesce(nullif($7, ''), gateway),
			status = CASE WHEN status IN ('succeeded','failed','expired','cancelled') THEN status ELSE $4 END,
			qr_value = coalesce($5, qr_value), expires_at = coalesce($6, expires_at), pay_amount = coalesce(nullif($8::numeric, 0), pay_amount), updated_at = now()
		WHERE id = $1 AND tenant_id = $2 RETURNING `+chargeCols, id, tenant, p.ID, normStatus(p.Status), qr, p.ExpiresAt, strings.ToLower(strings.TrimSpace(p.Gateway)), p.PayAmount))
}

func normStatus(s string) string {
	switch s {
	case "succeeded", "failed", "expired", "cancelled", "pending":
		return s
	case "created":
		return StatusPending
	}
	return "unknown"
}

// GetCharge membaca tagihan; bila masih menunggu, status dimutakhirkan dari EraPay (memakai key tenant).
func (s *Service) GetCharge(ctx context.Context, a authz.Actor, id uuid.UUID) (Charge, error) {
	var c chargeRow
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		var err error
		c, err = scanCharge(tx.QueryRow(ctx, `SELECT `+chargeCols+` FROM erapay_charges WHERE id = $1 AND tenant_id = $2`, id, a.TenantID))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Charge{}, ErrNotFound
	}
	if err != nil {
		return Charge{}, err
	}
	if c.paymentID != "" && (c.Status == StatusPending || c.Status == "unknown") {
		cl, err := s.client(ctx, a.TenantID)
		if err != nil {
			return Charge{}, err
		}
		if cl != nil {
			if p, gerr := cl.Get(ctx, c.paymentID); gerr == nil {
				if c, err = s.store(ctx, a.TenantID, c.ID, p); err != nil {
					return Charge{}, err
				}
			} // gagal menghubungi EraPay: tampilkan status terakhir yang tersimpan, kasir tetap bisa polling lagi
		}
	}
	return c.Charge, nil
}

// ---- Dipakai penyimpanan nota (sales) ----

// FetchStatuses menanyakan status charge yang belum final ke EraPay. Dipanggil SEBELUM transaksi nota/rekonsiliasi: penyedia
// yang lambat (sampai 20 detik) tidak boleh menahan koneksi pool maupun kunci baris. Tidak menulis apa pun; hasilnya disimpan
// VerifyPayment/SettleChargeTx. Charge yang tidak dikenal atau gagal ditanyakan tidak ada di hasil.
func (s *Service) FetchStatuses(ctx context.Context, tenant uuid.UUID, chargeIDs []uuid.UUID) (map[uuid.UUID]Payment, error) {
	if s.baseURL == "" || len(chargeIDs) == 0 {
		return map[uuid.UUID]Payment{}, nil
	}
	var cl *Client
	open := map[uuid.UUID]string{} // id charge -> id pembayaran EraPay
	err := db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, erapay_payment_id FROM erapay_charges
			WHERE tenant_id = $1 AND id = ANY($2) AND erapay_payment_id <> '' AND status IN ('pending', 'unknown')`, tenant, chargeIDs)
		if err != nil {
			return err
		}
		var id uuid.UUID
		var paymentID string
		if _, err := pgx.ForEachRow(rows, []any{&id, &paymentID}, func() error { open[id] = paymentID; return nil }); err != nil {
			return err
		}
		if len(open) > 0 {
			cl, err = s.clientTx(ctx, tx, tenant)
		}
		return err
	})
	out := make(map[uuid.UUID]Payment, len(open))
	if err != nil || cl == nil {
		return out, err
	}
	for id, paymentID := range open {
		if p, gerr := cl.Get(ctx, paymentID); gerr == nil {
			out[id] = p
		}
	}
	return out, nil
}

// VerifyPayment memastikan pembayaran berjenis EraPay QRIS di nota benar-benar lunas. isEra=false bila methodID bukan metode EraPay
// milik tenant (tak ada yang diperiksa). Bila isEra, ref harus id charge yang LUNAS, nominal sama, dan belum dipakai nota lain
// (reuseSale = nota yang sedang direvisi; boleh memakai ulang charge miliknya). polled = hasil FetchStatuses yang diambil
// pemanggil sebelum transaksi (penyedia tidak pernah dihubungi dari sini). Bila force=true, charge yang masih `pending`/
// `unknown` (belum ada keputusan akhir karena penyedia tidak dapat dihubungi) juga boleh dipakai nota → mengembalikan
// pending=true supaya nota ditandai `erapay_pending` dan dicek penjadwal nanti. Dalam mode force, pemanggil TIDAK menghubungi
// penyedia (polled kosong): justru membiarkan nota tersimpan walau EraPay/DOKU down. Baris charge dikunci sampai transaksi selesai.
func (s *Service) VerifyPayment(ctx context.Context, tx pgx.Tx, tenant, methodID uuid.UUID, ref string, amount decimal.Decimal, reuseSale *uuid.UUID, force bool, polled map[uuid.UUID]Payment) (chargeID uuid.UUID, isEra bool, pending bool, err error) {
	var mid uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT method_id FROM erapay_methods WHERE tenant_id = $1`, tenant).Scan(&mid); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, false, false, nil
		}
		return uuid.Nil, false, false, err
	}
	if mid != methodID {
		return uuid.Nil, false, false, nil
	}
	id, perr := uuid.Parse(ref)
	if perr != nil {
		return uuid.Nil, true, false, ErrChargeNotOK
	}
	c, err := lockChargeTx(ctx, tx, tenant, id, polled)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, true, false, ErrChargeNotOK
	}
	if err != nil {
		return uuid.Nil, true, false, err
	}
	if c.paymentID == "" && c.Status != StatusSucceeded {
		// Belum pernah terkirim ke EraPay/penyedia (gagal sebelum ada QR): tidak ada pembayaran yang bisa dicek rekonsiliasi.
		return uuid.Nil, true, false, ErrChargeNotOK
	}
	if !c.amountDec.Equal(amount) || c.methodID != methodID ||
		(c.saleID != nil && (reuseSale == nil || *c.saleID != *reuseSale)) {
		return uuid.Nil, true, false, ErrChargeNotOK
	}
	switch c.Status {
	case StatusSucceeded:
		return c.ID, true, false, nil
	case StatusPending, "unknown":
		if force {
			return c.ID, true, true, nil
		}
		fallthrough
	default:
		return uuid.Nil, true, false, ErrChargeNotOK
	}
}

// SettleChargeTx menyimpan status hasil FetchStatuses (bila ada) ke satu charge dan mengembalikan status termutakhir. Dipakai
// penjadwal rekonsiliasi (sales) di dalam transaksi RLS tenant. Tanpa hasil (penyedia tidak terjangkau atau key dicabut),
// status tersimpan dikembalikan agar dicoba lagi pada putaran berikutnya. Baris charge dikunci sampai transaksi selesai.
func (s *Service) SettleChargeTx(ctx context.Context, tx pgx.Tx, tenant, chargeID uuid.UUID, polled map[uuid.UUID]Payment) (string, error) {
	c, err := lockChargeTx(ctx, tx, tenant, chargeID, polled)
	return c.Status, err
}

// lockChargeTx mengunci baris charge lalu menyimpan status dari penyedia bila ada; status akhir tidak diturunkan (storeTx).
func lockChargeTx(ctx context.Context, tx pgx.Tx, tenant, id uuid.UUID, polled map[uuid.UUID]Payment) (chargeRow, error) {
	c, err := scanCharge(tx.QueryRow(ctx, `SELECT `+chargeCols+` FROM erapay_charges WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenant))
	if err != nil {
		return chargeRow{}, err
	}
	if p, ok := polled[id]; ok {
		return storeTx(ctx, tx, tenant, id, p)
	}
	return c, nil
}

// LinkPayment menandai charge terpakai oleh nota saleID (dipanggil setelah nota disimpan, di transaksi yang sama).
func (s *Service) LinkPayment(ctx context.Context, tx pgx.Tx, tenant, chargeID, saleID uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE erapay_charges SET sale_id = $3, updated_at = now() WHERE id = $1 AND tenant_id = $2`, chargeID, tenant, saleID)
	return err
}
