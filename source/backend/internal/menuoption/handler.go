package menuoption

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"aciraba/internal/authz"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/httpx"
)

// module = izin yang dipakai: pilihan adalah bagian dari data barang, jadi tidak punya modul izin sendiri.
const module = "items"

type Handler struct {
	svc      *Service
	resolver *authz.Resolver
	tokens   *pauth.TokenIssuer
	log      *slog.Logger
}

func NewHandler(svc *Service, resolver *authz.Resolver, tokens *pauth.TokenIssuer, log *slog.Logger) *Handler {
	return &Handler{svc: svc, resolver: resolver, tokens: tokens, log: log}
}

// Routes: /option-groups  GET (daftar), GET /menu (kasir), GET /{id}/items, POST, PUT /{id}, PUT /{id}/active.
func (h *Handler) Routes(r chi.Router) {
	r.Route("/option-groups", func(r chi.Router) {
		r.Use(httpx.RequireAuth(h.tokens), h.resolver.Authenticate)
		r.With(authz.Require(module, authz.ActView)).Get("/", h.list)
		r.With(authz.RequireAny([2]string{module, authz.ActView}, [2]string{"sales_orders", authz.ActCreate}, authz.AsWaiter)).Get("/menu", h.menu)
		r.With(authz.Require(module, authz.ActView)).Get("/{id}/items", h.items)
		r.With(authz.Require(module, authz.ActUpdate)).Post("/", h.create)
		r.With(authz.Require(module, authz.ActUpdate)).Put("/{id}", h.update)
		r.With(authz.Require(module, authz.ActUpdate)).Put("/{id}/active", h.active)
	})
}

func actor(r *http.Request) authz.Actor {
	a, _ := authz.ActorFrom(r.Context())
	return a
}

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.List(r.Context(), actor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": list})
}

func (h *Handler) menu(w http.ResponseWriter, r *http.Request) {
	m, err := h.svc.Menu(r.Context(), actor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, m)
}

func (h *Handler) items(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	list, err := h.svc.Items(r.Context(), actor(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": list})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	h.save(w, r, nil, http.StatusCreated)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		h.save(w, r, &id, http.StatusOK)
	}
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request, id *uuid.UUID, status int) {
	var in Input
	if !httpx.DecodeJSONLimit(w, r, &in, 256<<10) {
		return
	}
	gid, err := h.svc.Save(r.Context(), actor(r), id, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, status, map[string]any{"id": gid})
}

func (h *Handler) active(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Active *bool `json:"active"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if req.Active == nil {
		httpx.ValidationError(w, map[string]string{"active": "REQUIRED"})
		return
	}
	if err := h.svc.SetActive(r.Context(), actor(r), id, *req.Active); err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"id": id, "active": *req.Active})
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var f FieldErrors
	switch {
	case errors.As(err, &f):
		httpx.ValidationError(w, f)
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
	case errors.Is(err, ErrNameTaken):
		httpx.Error(w, http.StatusConflict, "NAME_TAKEN", "Nama sudah dipakai.")
	case errors.Is(err, ErrTooMany):
		httpx.Error(w, http.StatusConflict, "OPTION_GROUP_LIMIT", "Jumlah kelompok pilihan sudah maksimal.")
	default:
		h.log.Error("menuoption", "err", err, "request_id", middleware.GetReqID(r.Context()))
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan di server.")
	}
}
