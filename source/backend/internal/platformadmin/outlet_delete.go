package platformadmin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/go-chi/chi/v5"

	"aciraba/internal/audit"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/httpx"
)

// Hapus outlet permanen beserta semua datanya (fungsi DB `platform_outlet_purge`). Hanya outlet nonaktif; saldo tingkat
// tenant (deposit, kredit pemasok, poin) dan stok outlet lain tetap.

var (
	ErrOutletActive  = errors.New("outlet masih aktif")
	ErrLastOutlet    = errors.New("outlet terakhir tidak boleh dihapus")
	ErrOutletTransit = errors.New("masih ada mutasi stok dalam perjalanan")
)

// PurgeOutlet menghapus outlet; confirmName harus sama dengan nama outlet. Hasil = jumlah baris terhapus per tabel.
func (s *Service) PurgeOutlet(ctx context.Context, a Actor, tenantID, outletID uuid.UUID, confirmName string) (map[string]int64, error) {
	tenant, err := s.tenantName(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	// Outlet besar bisa butuh beberapa menit: jangan batalkan di tengah jalan bila klien memutus koneksi.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), purgeTimeout)
	defer cancel()
	var res struct {
		Rows map[string]int64 `json:"rows"`
	}
	err = db.WithTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var name string
		if err := tx.QueryRow(ctx, `SELECT name FROM outlets WHERE tenant_id = $1 AND id = $2`, tenantID, outletID).Scan(&name); err != nil {
			return err
		}
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT platform_outlet_purge($1, $2, $3, $4)`, a.ID, tenantID, outletID, confirmName).Scan(&raw); err != nil {
			return err
		}
		if raw == nil {
			return pgx.ErrNoRows
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			return err
		}
		if err := s.recordTx(ctx, tx, a, ActionOutletPurge, tenantID, tenant, map[string]any{"outlet_id": outletID.String(), "outlet": name, "rows": res.Rows}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Actor{TenantID: tenantID, Name: "Platform: " + a.Name}, audit.Entry{
			Action: ActionOutletPurge, Entity: audit.EntityOutlet, EntityID: outletID.String(),
			Details: map[string]any{"admin_id": a.ID.String(), "outlet": name},
		})
	})
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, ErrOutletNotFound
	case errors.As(err, &pgErr) && pgErr.Code == errCodeRaiseCustom:
		switch pgErr.Message {
		case "outlet_active":
			return nil, ErrOutletActive
		case "name_mismatch":
			return nil, ErrNameMismatch
		case "last_outlet":
			return nil, ErrLastOutlet
		case "transfer_in_transit":
			return nil, ErrOutletTransit
		}
		return nil, err
	case err != nil:
		return nil, err
	}
	s.Perms.InvalidateTenant(tenantID)
	return res.Rows, nil
}

// PurgeOutlet: POST /platform/tenants/{id}/outlets/{outletId}/purge {"confirm_name": "..."}.
func (h *Handler) PurgeOutlet(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	outletID, err := uuid.Parse(chi.URLParam(r, "outletId"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Tidak ditemukan.")
		return
	}
	var req purgeRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	rows, err := h.svc.PurgeOutlet(r.Context(), actor(r), id, outletID, req.ConfirmName)
	switch {
	case errors.Is(err, ErrOutletNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Outlet tidak ditemukan.")
	case errors.Is(err, ErrOutletActive):
		httpx.Error(w, http.StatusConflict, "OUTLET_ACTIVE", "Nonaktifkan outlet lebih dulu sebelum menghapusnya.")
	case errors.Is(err, ErrLastOutlet):
		httpx.Error(w, http.StatusConflict, "OUTLET_LAST", "Outlet terakhir tidak bisa dihapus.")
	case errors.Is(err, ErrOutletTransit):
		httpx.Error(w, http.StatusConflict, "OUTLET_TRANSFER_PENDING", "Masih ada mutasi stok dalam perjalanan dari/ke outlet ini.")
	default:
		if h.deletionError(w, r, err) {
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"deleted": true, "rows": rows})
	}
}
