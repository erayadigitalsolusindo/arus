package ai

// Aksi tulis HalloArus. PRINSIP KEAMANAN (jangan dilonggarkan):
//   - AI tidak pernah menulis. Tool `propose_*` hanya menyimpan USULAN di Redis (TTL singkat) dan mengembalikan id; ringkasan
//     usulan dibuat SERVER dari data/parameter tervalidasi, bukan dari teks model.
//   - Yang menulis adalah pengguna: tombol Setujui di UI memanggil ConfirmAction, yang menjalankan use-case resmi (shift.Service)
//     dengan hak pengguna itu sendiri: transaksi, idempotensi, audit, dan cek izin berlaku seperti layar biasa.
//   - SEMUA aksi tulis wajib PIN + kode TOTP milik PENYETUJU (pemegang izin penyetuju; bisa orang lain atau pengguna sendiri bila
//     ia berizin), diketik penyetuju di UI dan dikirim langsung ke server; keduanya tidak pernah lewat percakapan sehingga tidak
//     terlihat model dan tidak tersimpan di riwayat. Pengguna yang bekerja tidak mengetik apa pun. Penyetuju tanpa 2FA aktif
//     tidak bisa menyetujui. Transaksi, pembelian, pembayaran hutang/piutang, dan koreksi stok TIDAK PERNAH
//     dijalankan lewat AI (tidak ada tool-nya); AI hanya boleh membaca dan menjelaskannya.
//   - Hanya pengguna dengan izin ai_assistant.create yang diberi tool usulan, dan usulan terikat ke pengguna + outlet pembuatnya.
//   - Jalur MCP (connector) tidak memuat tool ini; ia tetap hanya-baca.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"aciraba/internal/approval"
	"aciraba/internal/audit"
	"aciraba/internal/authz"
	"aciraba/internal/platform/db"
	"aciraba/internal/shift"
)

const (
	actionTTL = 15 * time.Minute
)

var (
	ErrTOTPRequired   = errors.New("kode 2FA penyetuju wajib diisi untuk menyetujui aksi ini")
	ErrTOTPInvalid    = errors.New("kode 2FA penyetuju salah")
	ErrMFANotEnabled  = errors.New("penyetuju belum mengaktifkan 2FA (TOTP); aksi tulis lewat HalloArus butuh penyetuju ber-2FA")
	ErrActionNotFound = errors.New("usulan aksi tidak ditemukan atau sudah kedaluwarsa")
	ErrActionForbid   = errors.New("tidak berhak menjalankan aksi ini")
)

// PendingAction = usulan yang ditampilkan UI sebagai kartu konfirmasi.
type PendingAction struct {
	ID        string            `json:"id"`
	Kind      string            `json:"kind"`
	NeedsPin  bool              `json:"needs_pin"`  // selalu true: semua aksi tulis wajib PIN penyetuju
	NeedsTotp bool              `json:"needs_totp"` // selalu true: dan kode TOTP pengguna
	ExpiresAt time.Time         `json:"expires_at"`
	Fields    map[string]string `json:"fields"` // ringkasan buatan server (direction, amount, category, note, created)
}

// storedAction = usulan di Redis, lengkap dengan pemilik dan muatan yang akan dijalankan saat disetujui.
type storedAction struct {
	PendingAction
	UserID   uuid.UUID       `json:"user_id"`
	OutletID uuid.UUID       `json:"outlet_id"`
	Payload  json.RawMessage `json:"payload"`
}

// ActionResult = hasil persetujuan.
type ActionResult struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

// MFAVerifier = 2FA TOTP pengguna (usermfa.Service). Tanpa ini aksi tulis AI mati.
type MFAVerifier interface {
	Enabled(ctx context.Context, tenant, user uuid.UUID) (bool, error)
	Verify(ctx context.Context, tenant, user uuid.UUID, code string) (bool, error)
}

// WithMFA memasang pemeriksa TOTP untuk aksi tulis.
func (s *Service) WithMFA(m MFAVerifier) *Service {
	s.mfa = m
	return s
}

const (
	totpMaxFails = 5
	totpLockTTL  = 15 * time.Minute
)

// TOTPLockedError = terlalu banyak kode salah; RetryAfter dalam detik.
type TOTPLockedError struct{ RetryAfter int }

func (e *TOTPLockedError) Error() string { return "terlalu banyak percobaan kode 2FA" }

func (s *Service) totpKey(tenant, user uuid.UUID) string {
	return "ai:totpfail:" + tenant.String() + ":" + user.String()
}

// checkTOTP memverifikasi kode 2FA milik penyetuju dengan batas percobaan (5 salah → kunci 15 menit).
func (s *Service) checkTOTP(ctx context.Context, tenant, approver uuid.UUID, code string) error {
	key := s.totpKey(tenant, approver)
	if n, err := s.rdb.Get(ctx, key).Int(); err == nil && n >= totpMaxFails {
		ttl, _ := s.rdb.TTL(ctx, key).Result()
		return &TOTPLockedError{RetryAfter: max(int(ttl.Seconds()), 1)}
	}
	ok, err := s.mfa.Verify(ctx, tenant, approver, code)
	if err != nil {
		return err
	}
	if !ok {
		if n, err := s.rdb.Incr(ctx, key).Result(); err == nil && n == 1 {
			s.rdb.Expire(ctx, key, totpLockTTL)
		}
		return ErrTOTPInvalid
	}
	s.rdb.Del(ctx, key)
	return nil
}

// mfaOn = penyetuju sudah mengaktifkan 2FA (syarat menyetujui aksi tulis AI).
func (s *Service) mfaOn(ctx context.Context, tenant, user uuid.UUID) error {
	if s.mfa == nil {
		return ErrMFANotEnabled
	}
	on, err := s.mfa.Enabled(ctx, tenant, user)
	if err != nil {
		return err
	}
	if !on {
		return ErrMFANotEnabled
	}
	return nil
}

// WithActions mengaktifkan aksi tulis (butuh Redis untuk menyimpan usulan).
func (s *Service) WithActions(approvals *approval.Service) *Service {
	s.approvals = approvals
	return s
}

// canWrite = pengguna ini diberi tool usulan.
func (s *Service) canWrite(a authz.Actor) bool {
	return s.approvals != nil && s.rdb != nil && a.OutletID != uuid.Nil &&
		a.Impersonator == uuid.Nil && a.Perms.Has(Module, authz.ActCreate)
}

// writeAllowed = canWrite + platform mengizinkan aksi tulis AI (berlaku juga untuk usulan yang sudah terlanjur dibuat).
func (s *Service) writeAllowed(ctx context.Context, a authz.Actor) bool {
	if !s.canWrite(a) {
		return false
	}
	pol, err := s.mustPolicy(ctx, a)
	return err == nil && pol.AllowWrite
}

func writeToolDefs() []toolDef {
	return []toolDef{}
}

func isWriteTool(name string) bool {
	return isMasterTool(name)
}

func (s *Service) actKey(tenant uuid.UUID, id string) string {
	return "ai:act:" + tenant.String() + ":" + id
}

// readTx menjalankan fn di transaksi READ ONLY milik tenant (dipakai untuk memvalidasi usulan).
func (s *Service) readTx(ctx context.Context, a authz.Actor, fn func(tx pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := db.SetTenant(ctx, tx, a.TenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = '"+queryTimeout+"'"); err != nil {
			return err
		}
		return fn(tx)
	})
}

// propose memvalidasi parameter dari model, menyimpan usulan, dan mengembalikan teks tool_result untuk model.
func (s *Service) propose(ctx context.Context, a authz.Actor, name string, raw json.RawMessage) (PendingAction, string, error) {
	if !s.writeAllowed(ctx, a) {
		return PendingAction{}, "", errors.New("pengguna tidak punya izin menjalankan aksi tulis lewat AI")
	}
	p := params{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &p); err != nil {
			return PendingAction{}, "", errors.New("parameter bukan JSON objek yang valid")
		}
	}
	var (
		st        storedAction
		err       error
		modelView map[string]any
	)
	switch name {
	case ToolProposeMaster:
		st, modelView, err = s.proposeMaster(ctx, a, p)
	default:
		err = fmt.Errorf("tool %q tidak dikenal", name)
	}
	if err != nil {
		return PendingAction{}, "", err
	}
	st.ID = uuid.NewString()
	st.NeedsPin, st.NeedsTotp = true, true
	st.ExpiresAt = time.Now().UTC().Add(actionTTL)
	st.UserID, st.OutletID = a.UserID, a.OutletID
	b, err := json.Marshal(st)
	if err != nil {
		return PendingAction{}, "", err
	}
	if err := s.rdb.Set(ctx, s.actKey(a.TenantID, st.ID), b, actionTTL).Err(); err != nil {
		return PendingAction{}, "", err
	}
	var summary any = st.Fields
	if modelView != nil {
		summary = modelView // data master: model hanya diberi nama kolom yang berubah, bukan nilai lama
	}
	out, _ := json.Marshal(map[string]any{
		"status":     "awaiting_user_approval",
		"action_id":  st.ID,
		"summary":    summary,
		"expires_in": "15 minutes",
		"note":       "NOT saved yet. The user must press Approve on the card shown on screen and the approver must enter their PIN and 2FA code there (never ask for either in chat). Tell the user this; do not claim it is saved.",
	})
	return st.PendingAction, string(out), nil
}

func (s *Service) loadAction(ctx context.Context, a authz.Actor, id string) (storedAction, error) {
	if _, err := uuid.Parse(id); err != nil || s.rdb == nil {
		return storedAction{}, ErrActionNotFound
	}
	raw, err := s.rdb.Get(ctx, s.actKey(a.TenantID, id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return storedAction{}, ErrActionNotFound
	}
	if err != nil {
		return storedAction{}, err
	}
	var st storedAction
	if err := json.Unmarshal(raw, &st); err != nil || st.UserID != a.UserID || st.OutletID != a.OutletID {
		return storedAction{}, ErrActionNotFound // milik pengguna/outlet lain diperlakukan sama dengan tidak ada
	}
	return st, nil
}

// ConfirmAction menjalankan usulan atas persetujuan pengguna (tombol di UI). Gagal PIN/validasi tidak menghapus usulan,
// sehingga pengguna bisa mencoba lagi selama masih berlaku.
func (s *Service) ConfirmAction(ctx context.Context, a authz.Actor, id string, ap *shift.ApprovalIn, totp string) (*ActionResult, error) {
	if a.Impersonator != uuid.Nil {
		return nil, ErrImpersonating
	}
	if !s.writeAllowed(ctx, a) {
		return nil, ErrActionForbid
	}
	st, err := s.loadAction(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if ap == nil {
		return nil, approval.ErrPinRequired
	}
	if totp == "" {
		return nil, ErrTOTPRequired
	}
	if err := s.mfaOn(ctx, a.TenantID, ap.UserID); err != nil {
		return nil, err
	}
	if err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		_, err := s.approvals.VerifyFor(ctx, tx, a, approverModule(st.Kind), a.OutletID, ap.UserID, ap.Pin)
		return err
	}); err != nil {
		return nil, err
	}
	if err := s.checkTOTP(ctx, a.TenantID, ap.UserID, totp); err != nil {
		return nil, err
	}
	approver := &ap.UserID
	switch st.Kind {
	case KindMaster:
		if err := s.execMaster(ctx, a, st.Payload); err != nil {
			return nil, err
		}
	default:
		return nil, ErrActionNotFound
	}
	s.rdb.Del(ctx, s.actKey(a.TenantID, id))
	s.setActionStatus(ctx, a, id, "done")
	s.auditAction(ctx, a, st, approver)
	return &ActionResult{ID: id, Kind: st.Kind}, nil
}

// approverModule = izin penyetuju yang harus dimiliki pemilik PIN untuk jenis aksi ini.
// Semua aksi tulis HalloArus memakai satu izin penyetuju khusus (`ai_write`), terpisah dari penyetuju harga/kas.
func approverModule(string) string { return approval.ModuleAIWrite }

// CancelAction membuang usulan (idempoten).
func (s *Service) CancelAction(ctx context.Context, a authz.Actor, id string) error {
	if _, err := s.loadAction(ctx, a, id); err != nil {
		if errors.Is(err, ErrActionNotFound) {
			return nil
		}
		return err
	}
	s.setActionStatus(ctx, a, id, "cancelled")
	return s.rdb.Del(ctx, s.actKey(a.TenantID, id)).Err()
}

func (s *Service) auditAction(ctx context.Context, a authz.Actor, st storedAction, approver *uuid.UUID) {
	det := map[string]any{"kind": st.Kind, "action_id": st.ID, "fields": st.Fields}
	if approver != nil {
		det["approved_by"] = approver.String()
	}
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionAIAction, Entity: audit.EntityAI, EntityID: st.ID, Details: det})
	})
	if err != nil {
		s.log.WarnContext(ctx, "ai audit aksi gagal", "err", err)
	}
}
