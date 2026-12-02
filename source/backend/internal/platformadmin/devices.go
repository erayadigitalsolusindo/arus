package platformadmin

// Inventaris perangkat ARUS Mobile: daftar per tenant, sebaran versi, pencabutan perangkat, dan versi minimum.
// Data diisi saat login/refresh klien native (internal/auth/device.go); pembacaan hanya lewat fungsi DB yang
// memverifikasi admin dan cakupan tenantnya.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aciraba/internal/auth"
	"aciraba/internal/platform/httpx"
)

const (
	ActionDeviceRevoke     = "platform.device_revoke"
	ActionDeviceRestore    = "platform.device_restore"
	ActionDeviceDelete     = "platform.device_delete"
	ActionMobileMinVersion = "platform.mobile_min_version"
	devicePage             = 50
)

var minVersionRe = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,3}(\+[0-9]+)?$`)

type Device struct {
	ID         uuid.UUID  `json:"id"`
	TenantID   uuid.UUID  `json:"tenant_id"`
	TenantName string     `json:"tenant_name"`
	UserID     uuid.UUID  `json:"user_id"`
	UserName   string     `json:"user_name"`
	DeviceID   string     `json:"device_id"`
	Model      string     `json:"model"`
	OS         string     `json:"os"`
	AppVersion string     `json:"app_version"`
	AppBuild   int        `json:"app_build"`
	LastIP     string     `json:"last_ip"`
	FirstSeen  time.Time  `json:"first_seen"`
	LastSeen   time.Time  `json:"last_seen"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

type DeviceList struct {
	Items  []Device   `json:"items"`
	NextAt *time.Time `json:"next_at,omitempty"`
	NextID *uuid.UUID `json:"next_id,omitempty"`
}

type VersionCount struct {
	AppVersion string    `json:"app_version"` // kosong = aplikasi lama yang belum mengirim versi
	Devices    int64     `json:"devices"`
	Tenants    int64     `json:"tenants"`
	LastSeen   time.Time `json:"last_seen"`
}

type DeviceSummary struct {
	Versions   []VersionCount `json:"versions"`
	Latest     string         `json:"latest"`      // versi APK terunggah
	MinVersion string         `json:"min_version"` // kosong = tanpa batas
}

// DeviceFilter = filter lanjutan daftar perangkat. Status "active"|"revoked"; Seen "7d"|"30d"|"stale"; Version nil = semua
// (string kosong = aplikasi lama tanpa versi).
type DeviceFilter struct {
	Tenant  *uuid.UUID
	Q       string
	Status  string
	Version *string
	Seen    string
}

func (s *Service) ListDevices(ctx context.Context, a Actor, f DeviceFilter, beforeAt *time.Time, beforeID *uuid.UUID) (DeviceList, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, tenant_id, tenant_name, user_id, user_name, device_id, model, os, app_version,
		app_build, last_ip, first_seen, last_seen, revoked_at FROM platform_devices($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		a.ID, f.Tenant, beforeAt, beforeID, devicePage, f.Q, f.Status, f.Version, f.Seen)
	if err != nil {
		return DeviceList{}, err
	}
	defer rows.Close()
	out := DeviceList{Items: []Device{}}
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.TenantID, &d.TenantName, &d.UserID, &d.UserName, &d.DeviceID, &d.Model, &d.OS,
			&d.AppVersion, &d.AppBuild, &d.LastIP, &d.FirstSeen, &d.LastSeen, &d.RevokedAt); err != nil {
			return DeviceList{}, err
		}
		out.Items = append(out.Items, d)
	}
	if err := rows.Err(); err != nil {
		return DeviceList{}, err
	}
	if n := len(out.Items); n == devicePage {
		l := out.Items[n-1]
		out.NextAt, out.NextID = &l.LastSeen, &l.ID
	}
	return out, nil
}

func (s *Service) DeviceSummary(ctx context.Context, a Actor, tenant *uuid.UUID, latest string) (DeviceSummary, error) {
	out := DeviceSummary{Versions: []VersionCount{}, Latest: latest}
	rows, err := s.Pool.Query(ctx, `SELECT app_version, devices, tenants, last_seen FROM platform_device_versions($1, $2)`, a.ID, tenant)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var v VersionCount
		if err := rows.Scan(&v.AppVersion, &v.Devices, &v.Tenants, &v.LastSeen); err != nil {
			return out, err
		}
		out.Versions = append(out.Versions, v)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	var raw []byte
	if err := s.Pool.QueryRow(ctx, `SELECT value FROM app_settings WHERE key = $1`, auth.SettingMobileMinVersion).Scan(&raw); err == nil {
		_ = json.Unmarshal(raw, &out.MinVersion)
	}
	return out, nil
}

func tenantParam(w http.ResponseWriter, v string) (*uuid.UUID, bool) {
	if v == "" {
		return nil, true
	}
	u, err := uuid.Parse(v)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "VALIDATION", "Tenant tidak valid.")
		return nil, false
	}
	return &u, true
}

// DeviceList: GET /platform/mobile/devices?tenant_id=&before_at=&before_id=
func (h *Handler) DeviceList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tenant, ok := tenantParam(w, q.Get("tenant_id"))
	if !ok {
		return
	}
	f := DeviceFilter{Tenant: tenant, Q: q.Get("q"), Status: q.Get("status"), Seen: q.Get("seen")}
	if len(f.Q) > 100 || (f.Status != "" && f.Status != "active" && f.Status != "revoked") ||
		(f.Seen != "" && f.Seen != "7d" && f.Seen != "30d" && f.Seen != "stale") || len(q.Get("version")) > 32 {
		httpx.Error(w, http.StatusBadRequest, "VALIDATION", "Filter tidak valid.")
		return
	}
	if q.Has("version") {
		v := q.Get("version")
		f.Version = &v
	}
	var at *time.Time
	var id *uuid.UUID
	if v := q.Get("before_at"); v != "" {
		t, err1 := time.Parse(time.RFC3339Nano, v)
		u, err2 := uuid.Parse(q.Get("before_id"))
		if err1 != nil || err2 != nil {
			httpx.Error(w, http.StatusBadRequest, "VALIDATION", "Cursor tidak valid.")
			return
		}
		at, id = &t, &u
	}
	res, err := h.svc.ListDevices(r.Context(), actor(r), f, at, id)
	if err != nil {
		h.internal(w, r, "daftar perangkat gagal", err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

// DeviceSummary: GET /platform/mobile/devices/summary
func (h *Handler) DeviceSummary(w http.ResponseWriter, r *http.Request) {
	latest := ""
	if h.APK != nil {
		latest = (&apkStore{h.APK}).info(r.Context()).Version
	}
	tenant, ok := tenantParam(w, r.URL.Query().Get("tenant_id"))
	if !ok {
		return
	}
	res, err := h.svc.DeviceSummary(r.Context(), actor(r), tenant, latest)
	if err != nil {
		h.internal(w, r, "ringkasan perangkat gagal", err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

// DeviceRevoke: POST /platform/mobile/devices/{id}/revoke {"revoked": bool}
func (h *Handler) DeviceRevoke(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "VALIDATION", "Perangkat tidak valid.")
		return
	}
	var req struct {
		Revoked bool `json:"revoked"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	a := actor(r)
	var tid uuid.UUID
	var tname, devID string
	err = h.svc.Pool.QueryRow(r.Context(), `SELECT tenant_id, tenant_name, device_id FROM platform_device_revoke($1, $2, $3)`,
		a.ID, id, req.Revoked).Scan(&tid, &tname, &devID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Perangkat tidak ditemukan.")
		return
	}
	if err != nil {
		h.internal(w, r, "cabut perangkat gagal", err)
		return
	}
	action := ActionDeviceRestore
	if req.Revoked {
		action = ActionDeviceRevoke
	}
	h.svc.record(r.Context(), a, action, tid, tname, map[string]any{"device_id": devID})
	w.WriteHeader(http.StatusNoContent)
}

// DeviceDelete: DELETE /platform/mobile/devices/{id}?days=30 — hanya perangkat tidak dicabut yang tidak aktif > days hari (0 = semua).
func (h *Handler) DeviceDelete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	days, derr := strconv.Atoi(r.URL.Query().Get("days"))
	if err != nil || derr != nil || days < 0 || days > 3650 {
		httpx.Error(w, http.StatusBadRequest, "VALIDATION", "Perangkat atau jumlah hari tidak valid.")
		return
	}
	a := actor(r)
	var tid uuid.UUID
	var tname, devID string
	err = h.svc.Pool.QueryRow(r.Context(), `SELECT tenant_id, tenant_name, device_id FROM platform_device_delete($1, $2, $3)`,
		a.ID, id, days).Scan(&tid, &tname, &devID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Perangkat tidak ditemukan, dicabut, atau belum cukup lama tidak aktif.")
		return
	}
	if err != nil {
		h.internal(w, r, "hapus perangkat gagal", err)
		return
	}
	h.svc.record(r.Context(), a, ActionDeviceDelete, tid, tname, map[string]any{"device_id": devID, "inactive_days": days})
	w.WriteHeader(http.StatusNoContent)
}

// MinVersionSet: PUT /platform/mobile/min-version {"version": "1.0.3+7"}; kosong = cabut batas.
func (h *Handler) MinVersionSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if req.Version != "" && !minVersionRe.MatchString(req.Version) {
		httpx.Error(w, http.StatusUnprocessableEntity, "INVALID_VERSION", "Format versi a.b.c atau a.b.c+build.")
		return
	}
	a := actor(r)
	if _, err := h.svc.Pool.Exec(r.Context(), `SELECT platform_set_mobile_min($1, $2)`, a.ID, req.Version); err != nil {
		h.internal(w, r, "simpan versi minimum gagal", err)
		return
	}
	h.svc.record(r.Context(), a, ActionMobileMinVersion, uuid.Nil, "", map[string]any{"version": req.Version})
	w.WriteHeader(http.StatusNoContent)
}
