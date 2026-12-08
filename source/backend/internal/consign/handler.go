package consign

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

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

// Routes:
//
//	GET  /consignment/report?from=&to=                laporan per pemilik: penjualan, retur, setoran periode + saldo hutang (consignment.view)
//	GET  /consignment/owners/{id}/payouts?before=     riwayat setoran satu pemilik (consignment.view)
//	POST /consignment/owners/{id}/payouts             catat setoran ke pemilik (consignment.create, Idempotency-Key)
func (h *Handler) Routes(r chi.Router) {
	r.Route("/consignment", func(r chi.Router) {
		r.Use(httpx.RequireAuth(h.tokens), h.resolver.Authenticate)
		r.With(authz.Require(Module, authz.ActView)).Get("/report", h.report)
		r.With(authz.Require(Module, authz.ActView)).Get("/owners/{id}/payouts", h.payouts)
		r.With(authz.Require(Module, authz.ActCreate)).Post("/owners/{id}/payouts", h.createPayout)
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

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var fields FieldErrors
	switch {
	case errors.As(err, &fields):
		httpx.ValidationError(w, fields)
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
	case errors.Is(err, ErrKeyRequired):
		httpx.Error(w, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "Header Idempotency-Key wajib diisi.")
	case errors.Is(err, ErrKeyMismatch):
		httpx.Error(w, http.StatusUnprocessableEntity, "IDEMPOTENCY_MISMATCH", "Idempotency-Key sudah dipakai untuk isi yang berbeda.")
	case errors.Is(err, ErrOutletGone):
		httpx.Error(w, http.StatusConflict, "OUTLET_INACTIVE", "Outlet aktif tidak tersedia.")
	default:
		h.log.Error("konsinyasi gagal", "err", err, "req_id", middleware.GetReqID(r.Context()))
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
	}
}

func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Report(r.Context(), actor(r), r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": rows})
}

func (h *Handler) payouts(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, more, err := h.svc.Payouts(r.Context(), actor(r), id, max(before, 0), limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	next := int64(0)
	if more {
		next = list[len(list)-1].Seq
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": list, "has_more": more, "next_before": next})
}

func (h *Handler) createPayout(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in PayoutInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	p, replayed, err := h.svc.CreatePayout(r.Context(), actor(r), id, r.Header.Get("Idempotency-Key"), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	status := http.StatusCreated
	if replayed {
		w.Header().Set("Idempotent-Replay", "true")
		status = http.StatusOK
	}
	httpx.JSON(w, status, p)
}
