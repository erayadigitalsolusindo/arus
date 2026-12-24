package iam

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	"aciraba/internal/platform/db"
)

// SSOProvisi membuat akun di SSO Eraya dari profil pengguna lokal. *auth.Eraya memenuhinya.
// Akun SSO tidak disalin ke tabel pengguna: identitasnya diikat lewat user_identities (provider 'eraya').
type SSOProvisi interface {
	SiapProvisi() bool
	BuatPengguna(ctx context.Context, nama, surel, ref string) (sub, sandi string, baru bool, err error)
}

var (
	ErrSSOMati      = errors.New("pembuatan akun SSO belum diaktifkan")
	ErrSSOSudahLain = errors.New("akun sudah tertaut ke identitas SSO lain")
	ErrSSOTakAktif  = errors.New("akun nonaktif tidak bisa dihubungkan ke SSO")
	ErrSSOGagal     = errors.New("SSO tidak menjawab atau menolak permintaan")
)

// WithSSO memasang klien SSO Eraya untuk tombol "Jadikan Login SSO". Nil = tombol mati.
func (s *Service) WithSSO(p SSOProvisi) *Service {
	s.sso = p
	return s
}

// TautkanSSO membuat akun SSO Eraya dari nama + email pengguna, lalu menautkannya lewat
// auth_identity_link. sandi hanya terisi untuk akun SSO yang baru dibuat (ditampilkan sekali).
func (s *Service) TautkanSSO(ctx context.Context, a authz.Actor, id uuid.UUID) (sandi string, baru bool, err error) {
	if s.sso == nil || !s.sso.SiapProvisi() {
		return "", false, ErrSSOMati
	}
	// Sebelum memanggil SSO: sandi sementara akun yang izinnya lebih tinggi (mis. Owner) tidak boleh jatuh ke staf.
	if err := s.CheckCanManage(ctx, a, id); err != nil {
		return "", false, err
	}
	var name, email string
	var active bool
	err = db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT name, email, active FROM users WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&name, &email, &active)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", false, ErrNotFound
	case err != nil:
		return "", false, err
	case !active:
		return "", false, ErrSSOTakAktif
	}

	sub, sandi, baru, err := s.sso.BuatPengguna(ctx, name, email, id.String())
	if err != nil {
		return "", false, fmt.Errorf("%w: %v", ErrSSOGagal, err)
	}
	err = db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT auth_identity_link('eraya', $1, $2, $3)`, sub, a.TenantID, id).Scan(&ok); err != nil {
			return err
		}
		if !ok { // pengguna ini sudah punya identitas 'eraya' lain (unik per pengguna + penyedia)
			return ErrSSOSudahLain
		}
		return audit.Record(ctx, tx, audit.Actor{TenantID: a.TenantID, UserID: a.UserID, OutletID: a.OutletID, Name: a.Name}, audit.Entry{
			Action: audit.ActionUserSSOLink, Entity: audit.EntityUser, EntityID: id.String(),
			Details: map[string]any{"surel": email, "akun_baru": baru},
		})
	})
	if err != nil {
		return "", false, err
	}
	return sandi, baru, nil
}
