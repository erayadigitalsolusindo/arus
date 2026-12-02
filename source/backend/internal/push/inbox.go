package push

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aciraba/internal/authz"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/httpx"
)

const inboxLimit = 50

type InboxItem struct {
	ID        uuid.UUID  `json:"id"`
	Severity  string     `json:"severity"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `json:"read_at"`
}

type Inbox struct {
	Unread int         `json:"unread"`
	Items  []InboxItem `json:"items"`
}

// Inbox = 50 notifikasi terbaru pengguna + jumlah yang belum dibaca (indeks parsial, tanpa menghitung seluruh tabel).
func (s *Service) Inbox(ctx context.Context, tenant, user uuid.UUID) (Inbox, error) {
	out := Inbox{Items: []InboxItem{}}
	err := db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM push_inbox WHERE tenant_id = $1 AND user_id = $2 AND read_at IS NULL`, tenant, user).Scan(&out.Unread); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id, severity, title, body, created_at, read_at FROM push_inbox
			WHERE tenant_id = $1 AND user_id = $2 ORDER BY created_at DESC LIMIT $3`, tenant, user, inboxLimit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it InboxItem
			if err := rows.Scan(&it.ID, &it.Severity, &it.Title, &it.Body, &it.CreatedAt, &it.ReadAt); err != nil {
				return err
			}
			out.Items = append(out.Items, it)
		}
		return rows.Err()
	})
	return out, err
}

// MarkRead menandai semua notifikasi pengguna terbaca dan membuang yang lebih tua dari 90 hari.
func (s *Service) MarkRead(ctx context.Context, tenant, user uuid.UUID) error {
	return db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE push_inbox SET read_at = now() WHERE tenant_id = $1 AND user_id = $2 AND read_at IS NULL`, tenant, user); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM push_inbox WHERE tenant_id = $1 AND user_id = $2 AND created_at < now() - interval '90 days'`, tenant, user)
		return err
	})
}

// MarkOneRead menandai satu notifikasi terbaca; id milik pengguna lain/tak ada = no-op.
func (s *Service) MarkOneRead(ctx context.Context, tenant, user, id uuid.UUID) error {
	return db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE push_inbox SET read_at = now() WHERE tenant_id = $1 AND user_id = $2 AND id = $3 AND read_at IS NULL`, tenant, user, id)
		return err
	})
}

// Delete menghapus satu notifikasi (id != nil) atau seluruh notifikasi pengguna (id == nil).
func (s *Service) Delete(ctx context.Context, tenant, user uuid.UUID, id *uuid.UUID) error {
	return db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM push_inbox WHERE tenant_id = $1 AND user_id = $2 AND ($3::uuid IS NULL OR id = $3)`, tenant, user, id)
		return err
	})
}

func (h *Handler) markOneRead(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "VALIDATION", "ID notifikasi tidak valid.")
		return
	}
	a, _ := authz.ActorFrom(r.Context())
	if err := h.svc.MarkOneRead(r.Context(), a.TenantID, a.UserID, id); err != nil {
		h.log.Error("push: tandai satu terbaca gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteInbox: DELETE /push/inbox (bersihkan semua) atau /push/inbox/{id} (satu).
func (h *Handler) deleteInbox(w http.ResponseWriter, r *http.Request) {
	var id *uuid.UUID
	if p := chi.URLParam(r, "id"); p != "" {
		v, err := uuid.Parse(p)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "VALIDATION", "ID notifikasi tidak valid.")
			return
		}
		id = &v
	}
	a, _ := authz.ActorFrom(r.Context())
	if err := h.svc.Delete(r.Context(), a.TenantID, a.UserID, id); err != nil {
		h.log.Error("push: hapus notifikasi gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) inbox(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	res, err := h.svc.Inbox(r.Context(), a.TenantID, a.UserID)
	if err != nil {
		h.log.Error("push: baca kotak masuk gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (h *Handler) markRead(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	if err := h.svc.MarkRead(r.Context(), a.TenantID, a.UserID); err != nil {
		h.log.Error("push: tandai terbaca gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
