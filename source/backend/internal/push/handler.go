package push

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"aciraba/internal/authz"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/httpx"
)

type Handler struct {
	svc      *Service
	resolver *authz.Resolver
	tokens   *pauth.TokenIssuer
	log      *slog.Logger
}

func NewHandler(svc *Service, resolver *authz.Resolver, tokens *pauth.TokenIssuer, log *slog.Logger) *Handler {
	return &Handler{svc: svc, resolver: resolver, tokens: tokens, log: log}
}

// Routes: pendaftaran token push perangkat. Pengguna, tenant, dan cabang SELALU dari sesi, tidak dari body.
func (h *Handler) Routes(r chi.Router) {
	r.Route("/push/token", func(r chi.Router) {
		r.Use(httpx.RequireAuth(h.tokens), h.resolver.Authenticate)
		r.Put("/", h.register)
		r.Delete("/", h.unregister)
	})
	r.Route("/push/inbox", func(r chi.Router) {
		r.Use(httpx.RequireAuth(h.tokens), h.resolver.Authenticate)
		r.Get("/", h.inbox)
		r.Post("/read", h.markRead)
		r.Delete("/", h.deleteInbox)
		r.Post("/{id}/read", h.markOneRead)
		r.Delete("/{id}", h.deleteInbox)
	})
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !httpx.DecodeJSONLimit(w, r, &in, 8<<10) {
		return
	}
	a, _ := authz.ActorFrom(r.Context())
	if err := h.svc.Register(r.Context(), a.TenantID, a.UserID, a.OutletID, in.Token); err != nil {
		if errors.Is(err, ErrBadToken) {
			httpx.ValidationError(w, map[string]string{"token": "INVALID"})
			return
		}
		h.log.Error("push: daftar token gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) unregister(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !httpx.DecodeJSONLimit(w, r, &in, 8<<10) {
		return
	}
	a, _ := authz.ActorFrom(r.Context())
	if err := h.svc.Unregister(r.Context(), a.TenantID, a.UserID, in.Token); err != nil {
		h.log.Error("push: hapus token gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
