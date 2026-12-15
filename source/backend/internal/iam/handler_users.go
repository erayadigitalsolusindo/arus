package iam

import (
	"errors"
	"net/http"

	"aciraba/internal/platform/httpx"
)

type createUserRequest struct {
	Name      string   `json:"name"`
	Email     string   `json:"email"`
	Phone     string   `json:"phone"`
	Password  string   `json:"password"`
	RoleID    string   `json:"role_id"`
	OutletIDs []string `json:"outlet_ids"`
}

type updateUserRequest struct {
	Name   string `json:"name"`
	Phone  string `json:"phone"`
	RoleID string `json:"role_id"`
	// Pointer: field yang hilang harus ditolak, bukan dianggap false (menonaktifkan akun tanpa sengaja).
	Active    *bool    `json:"active"`
	OutletIDs []string `json:"outlet_ids"`
}

type passwordRequest struct {
	Password string `json:"password"`
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.svc.ListUsers(r.Context(), actor(r).TenantID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"users": users})
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	user, err := h.svc.CreateUser(r.Context(), actor(r), CreateUserInput{
		Name: req.Name, Email: req.Email, Phone: req.Phone, Password: req.Password,
		RoleID: parseUUID(req.RoleID), OutletIDs: parseUUIDs(req.OutletIDs),
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, user)
}

func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req updateUserRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if req.Active == nil {
		httpx.ValidationError(w, map[string]string{"active": "REQUIRED"})
		return
	}
	user, err := h.svc.UpdateUser(r.Context(), actor(r), id, UpdateUserInput{
		Name: req.Name, Phone: req.Phone, RoleID: parseUUID(req.RoleID), Active: *req.Active, OutletIDs: parseUUIDs(req.OutletIDs),
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, user)
}

func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req passwordRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if err := h.svc.ResetPassword(r.Context(), actor(r), id, req.Password); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// LinkSSO membuat akun SSO Eraya dari nama + email pengguna ini lalu menautkannya.
// Sandi sementara hanya kembali untuk akun SSO baru.
func (h *Handler) LinkSSO(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sandi, baru, err := h.svc.TautkanSSO(r.Context(), actor(r), id)
	switch {
	case errors.Is(err, ErrSSOMati):
		httpx.Error(w, http.StatusServiceUnavailable, "SSO_DISABLED", "Pembuatan akun SSO belum diaktifkan di server.")
		return
	case errors.Is(err, ErrSSOTakAktif):
		httpx.Error(w, http.StatusConflict, "ACCOUNT_DISABLED", "Akun dinonaktifkan. Hubungi administrator.")
		return
	case errors.Is(err, ErrSSOSudahLain):
		httpx.Error(w, http.StatusConflict, "SSO_LINKED_OTHER", "Akun ini sudah tertaut ke akun Eraya lain.")
		return
	case errors.Is(err, ErrSSOGagal):
		h.log.Error("taut sso gagal", "err", err)
		httpx.Error(w, http.StatusBadGateway, "SSO_FAILED", "SSO tidak menjawab atau menolak permintaan. Coba lagi.")
		return
	case err != nil:
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"akun_baru": baru, "sandi_sementara": sandi})
}

// VerifyEmail menandai email pengguna lain sebagai terverifikasi (manual, mis. saat email macet atau tanpa internet).
func (h *Handler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := h.svc.VerifyEmail(r.Context(), actor(r), id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
