package kitchen

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"aciraba/internal/authz"
	"aciraba/internal/live"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/httpx"
)

// Module = izin layar dapur (authz.Modules): view = lihat tiket, update = ubah status.
const Module = "kitchen"

type Handler struct {
	svc      *Service
	hub      *live.Hub
	resolver *authz.Resolver
	tokens   *pauth.TokenIssuer
	log      *slog.Logger
}

func NewHandler(svc *Service, hub *live.Hub, resolver *authz.Resolver, tokens *pauth.TokenIssuer, log *slog.Logger) *Handler {
	return &Handler{svc: svc, hub: hub, resolver: resolver, tokens: tokens, log: log}
}

func (h *Handler) Routes(r chi.Router) {
	r.Route("/kitchen", func(r chi.Router) {
		r.Use(httpx.RequireAuth(h.tokens), h.resolver.Authenticate)
		// Kasir/pelayan membaca tiket yang sama supaya tahu apa yang siap diantar; batas perubahannya ada di SetStatus.
		cashier, manage := [2]string{"sales_orders", authz.ActCreate}, authz.Require("outlets", authz.ActUpdate)
		view := authz.RequireAny([2]string{Module, authz.ActView}, cashier, authz.AsWaiter)
		r.With(view).Get("/tickets", h.Tickets)
		r.With(view).Get("/stream", func(w http.ResponseWriter, r *http.Request) { h.hub.Serve(w, r, "kitchen") })
		r.With(view).Get("/menus", h.Menus)
		update := authz.RequireAny([2]string{Module, authz.ActUpdate}, cashier)
		r.With(update).Put("/sold-out/{id}", h.SetSoldOut)
		r.With(authz.RequireAny([2]string{Module, authz.ActUpdate}, cashier, authz.AsWaiter)).Post("/lines/status", h.SetStatus)
		r.With(authz.RequireAny([2]string{Module, authz.ActView}, [2]string{"outlets", authz.ActView})).Get("/stations", h.Stations)
		r.With(manage).Post("/stations", h.SaveStation)
		r.With(manage).Put("/stations/{id}", h.SaveStation)
		r.With(manage).Put("/routes/{id}", h.SetRoute)
	})
}

func actor(r *http.Request) authz.Actor {
	a, _ := authz.ActorFrom(r.Context())
	return a
}

// changed tidak ditunggu: Redis yang lambat atau mati tidak menahan jawaban ke layar.
func (h *Handler) changed(r *http.Request) {
	a := actor(r)
	go h.hub.Notify(a.TenantID, a.OutletID)
}

func (h *Handler) Tickets(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.Board(r.Context(), actor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, b)
}

func (h *Handler) SetStatus(w http.ResponseWriter, r *http.Request) {
	var req StatusInput
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	n, err := h.svc.SetStatus(r.Context(), actor(r), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if n > 0 {
		h.changed(r)
	}
	httpx.JSON(w, http.StatusOK, map[string]int64{"changed": n})
}

func (h *Handler) Menus(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Menus(r.Context(), actor(r), r.URL.Query().Get("q"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": list})
}

// SetSoldOut: {id} = barang; {"sold_out": true} = habis, false = tersedia lagi.
func (h *Handler) SetSoldOut(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		SoldOut bool `json:"sold_out"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if err := h.svc.SetSoldOut(r.Context(), actor(r), id, req.SoldOut); err != nil {
		h.fail(w, r, err)
		return
	}
	h.changed(r)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Stations(w http.ResponseWriter, r *http.Request) {
	stations, routes, err := h.svc.Stations(r.Context(), actor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"stations": stations, "routes": routes})
}

// SaveStation: POST tanpa {id} = stasiun baru, PUT dengan {id} = ubah.
func (h *Handler) SaveStation(w http.ResponseWriter, r *http.Request) {
	var id *uuid.UUID
	status := http.StatusCreated
	if chi.URLParam(r, "id") != "" {
		v, ok := pathID(w, r)
		if !ok {
			return
		}
		id, status = &v, http.StatusOK
	}
	var req StationInput
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	st, err := h.svc.SaveStation(r.Context(), actor(r), id, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.changed(r)
	httpx.JSON(w, status, st)
}

// SetRoute: {id} = kategori barang; station_id null = lepas dari stasiunnya.
func (h *Handler) SetRoute(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		StationID *uuid.UUID `json:"station_id"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if err := h.svc.SetRoute(r.Context(), actor(r), id, req.StationID); err != nil {
		h.fail(w, r, err)
		return
	}
	h.changed(r)
	w.WriteHeader(http.StatusNoContent)
}

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
	}
	return id, err == nil
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var fields FieldErrors
	switch {
	case errors.As(err, &fields):
		httpx.ValidationError(w, fields)
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
	case errors.Is(err, ErrNameTaken):
		httpx.Error(w, http.StatusConflict, "STATION_NAME_TAKEN", "Nama stasiun sudah dipakai di outlet ini, mungkin oleh stasiun yang diarsipkan.")
	case errors.Is(err, ErrFnbDisabled):
		httpx.Error(w, http.StatusConflict, "FNB_DISABLED", "Mode Restoran tidak aktif di outlet ini.")
	case errors.Is(err, ErrForbidden):
		httpx.Error(w, http.StatusForbidden, "FORBIDDEN", "Anda tidak memiliki izin untuk tindakan ini.")
	default:
		h.log.Error("dapur gagal", "err", err, "req_id", middleware.GetReqID(r.Context()))
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
	}
}
