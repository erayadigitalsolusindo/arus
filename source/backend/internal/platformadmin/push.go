package platformadmin

// Notifikasi push dari Platform Admin ke ARUS Mobile: tingkat ALERT/WARNING/INFO, ke semua perangkat (broadcast) atau
// dipilih per tenant / per pengguna. Penerima dibatasi cakupan tenant admin oleh fungsi DB.

import (
	"context"
	"net/http"
	"unicode/utf8"

	"github.com/google/uuid"

	"aciraba/internal/platform/httpx"
	"aciraba/internal/push"
)

const ActionPushSend = "platform.push_send"

// Pusher dipenuhi *push.Service.
type Pusher interface {
	Deliver(ctx context.Context, targets []push.Target, m push.Message) (sent, failed int)
}

// Saluran Android per tingkat (dibuat di MainActivity); semuanya prioritas tinggi agar tampil seperti notifikasi chat.
var pushChannels = map[string]string{"alert": "arus_alert_v2", "warning": "arus_warning_v2", "info": "arus_info_v2"}

// PushSend: POST /platform/mobile/push {severity, title, body, tenant_ids?, user_ids?}; tanpa tenant_ids & user_ids = broadcast.
func (h *Handler) PushSend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Severity  string      `json:"severity"`
		Title     string      `json:"title"`
		Body      string      `json:"body"`
		TenantIDs []uuid.UUID `json:"tenant_ids"`
		UserIDs   []uuid.UUID `json:"user_ids"`
	}
	if !httpx.DecodeJSONLimit(w, r, &req, 64<<10) {
		return
	}
	ch, okSev := pushChannels[req.Severity]
	errs := map[string]string{}
	if !okSev {
		errs["severity"] = "INVALID"
	}
	if n := utf8.RuneCountInString(req.Title); n < 1 || n > 80 {
		errs["title"] = "INVALID"
	}
	if n := utf8.RuneCountInString(req.Body); n < 1 || n > 500 {
		errs["body"] = "INVALID"
	}
	if len(req.TenantIDs) > 500 || len(req.UserIDs) > 500 {
		errs["tenant_ids"] = "TOO_MANY"
	}
	if len(errs) > 0 {
		httpx.ValidationError(w, errs)
		return
	}
	if h.Push == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "PUSH_DISABLED", "Push belum aktif di server (FCM belum dikonfigurasi).")
		return
	}
	a := actor(r)
	rows, err := h.svc.Pool.Query(r.Context(), `SELECT tenant_id, token FROM platform_push_targets($1, $2, $3)`, a.ID, req.TenantIDs, req.UserIDs)
	if err != nil {
		h.internal(w, r, "ambil penerima push gagal", err)
		return
	}
	defer rows.Close()
	var targets []push.Target
	for rows.Next() {
		var t push.Target
		if err := rows.Scan(&t.Tenant, &t.Token); err != nil {
			h.internal(w, r, "baca penerima push gagal", err)
			return
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		h.internal(w, r, "ambil penerima push gagal", err)
		return
	}
	if _, err := h.svc.Pool.Exec(r.Context(), `SELECT platform_push_inbox_add($1, $2, $3, $4, $5, $6)`, a.ID, req.TenantIDs, req.UserIDs, req.Severity, req.Title, req.Body); err != nil {
		h.internal(w, r, "isi kotak masuk push gagal", err)
		return
	}
	sent, failed := h.Push.Deliver(r.Context(), targets, push.Message{
		Title: req.Title, Body: req.Body, Channel: ch,
		Data: map[string]string{"type": "platform_notice", "severity": req.Severity},
	})
	h.svc.record(r.Context(), a, ActionPushSend, uuid.Nil, "", map[string]any{
		"severity": req.Severity, "title": req.Title, "broadcast": len(req.TenantIDs)+len(req.UserIDs) == 0,
		"tenants": len(req.TenantIDs), "users": len(req.UserIDs), "sent": sent, "failed": failed,
	})
	httpx.JSON(w, http.StatusOK, map[string]int{"targets": len(targets), "sent": sent, "failed": failed})
}
