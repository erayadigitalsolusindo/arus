package webhook

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"aciraba/internal/authz"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/httpx"
)

// Handler memasang pendaftaran webhook. Hanya pengguna dengan izin kelola outlet (praktisnya Owner) yang boleh
// mengubah tujuan, karena isi webhook memuat data stok tenant.
type Handler struct {
	store    *Store
	resolver *authz.Resolver
	tokens   *pauth.TokenIssuer
	log      *slog.Logger
}

func NewHandler(store *Store, resolver *authz.Resolver, tokens *pauth.TokenIssuer, log *slog.Logger) *Handler {
	return &Handler{store: store, resolver: resolver, tokens: tokens, log: log}
}

func (h *Handler) Routes(r chi.Router) {
	r.Route("/webhooks/stok", func(r chi.Router) {
		r.Use(httpx.RequireAuth(h.tokens), h.resolver.Authenticate)
		r.With(authz.Require("outlets", authz.ActView)).Get("/", h.ambil)
		r.With(authz.Require("outlets", authz.ActUpdate)).Put("/", h.simpan)
		r.With(authz.Require("outlets", authz.ActUpdate)).Post("/rotasi", h.rotasi)
		r.With(authz.Require("outlets", authz.ActUpdate)).Post("/rotasi/aktifkan", h.aktifkan)
		r.With(authz.Require("outlets", authz.ActUpdate)).Delete("/", h.hapus)
	})
}

func (h *Handler) ambil(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	p, err := h.store.Ambil(r.Context(), a.TenantID)
	switch {
	case errors.Is(err, ErrTidakAda):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Webhook belum didaftarkan.")
	case err != nil:
		h.log.Error("webhook: baca gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
	default:
		httpx.JSON(w, http.StatusOK, p)
	}
}

func (h *Handler) simpan(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL string `json:"url"`
	}
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	a, _ := authz.ActorFrom(r.Context())
	secret, dibuat, err := h.store.Simpan(r.Context(), a.TenantID, in.URL)
	if err != nil {
		h.log.Error("webhook: simpan gagal", "err", err)
		httpx.Error(w, http.StatusUnprocessableEntity, "URL_INVALID", "URL webhook tidak valid.")
		return
	}
	// Secret hanya ada di jawaban saat webhook pertama kali dibuat. URL berubah tidak merotasi secret.
	balasan := map[string]any{"url": in.URL, "dibuat": dibuat, "peristiwa": []string{PeristiwaStok}}
	if dibuat {
		balasan["secret"] = secret
	}
	httpx.JSON(w, http.StatusOK, balasan)
}

// rotasi menyiapkan secret baru. Pengiriman tetap memakai secret lama sampai aktifkan dipanggil.
func (h *Handler) rotasi(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	secret, err := h.store.Rotasi(r.Context(), a.TenantID)
	switch {
	case errors.Is(err, ErrTidakAda):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Webhook belum didaftarkan.")
	case err != nil:
		h.log.Error("webhook: rotasi gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
	default:
		httpx.JSON(w, http.StatusOK, map[string]any{"secret": secret, "aktif": false})
	}
}

// aktifkan memakai secret calon. Panggil setelah penerima menyimpan secret baru.
func (h *Handler) aktifkan(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	ok, err := h.store.Aktifkan(r.Context(), a.TenantID)
	switch {
	case err != nil:
		h.log.Error("webhook: aktifkan gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
	case !ok:
		httpx.Error(w, http.StatusConflict, "TIDAK_ADA_ROTASI", "Tidak ada secret calon; jalankan rotasi dulu.")
	default:
		httpx.JSON(w, http.StatusOK, map[string]any{"aktif": true})
	}
}

func (h *Handler) hapus(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	ok, err := h.store.Hapus(r.Context(), a.TenantID)
	switch {
	case err != nil:
		h.log.Error("webhook: hapus gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
	case !ok:
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Webhook belum didaftarkan.")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
