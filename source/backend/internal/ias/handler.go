package ias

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

type Handler struct {
	svc      *Service
	resolver *authz.Resolver
	tokens   *pauth.TokenIssuer
	log      *slog.Logger
}

func NewHandler(svc *Service, resolver *authz.Resolver, tokens *pauth.TokenIssuer, log *slog.Logger) *Handler {
	return &Handler{svc: svc, resolver: resolver, tokens: tokens, log: log}
}

// Routes (izin ias.view untuk baca, ias.update untuk mengubah dan mengirim):
//
//	GET    /ias/settings                          jadwal, status terakhir, perusahaan + pemetaan akunnya, arah outlet
//	PUT    /ias/settings {active,run_time,start_date}  jadwal kirim otomatis
//	POST   /ias/companies {key_id,secret}         hubungkan perusahaan / ganti kuncinya (diuji dulu)
//	DELETE /ias/companies/{id}                    putuskan satu perusahaan
//	GET    /ias/companies/{id}/accounts           akun IAS yang bisa dipilih + nama perusahaan terbaru
//	PUT    /ias/companies/{id}/mappings           {items: {kunci: kode akun}}
//	PUT    /ias/outlets/{id} {company_id}         arahkan jurnal outlet ke perusahaan
//	GET    /ias/journals?from=&to=&cursor=        jurnal yang sudah dikirim
//	POST   /ias/sync {group,from,to}              kirim satu jenis (mis. sales) sekarang di latar belakang (maks 31 hari)
//	POST   /ias/journals/{id}/resend              kirim ulang satu jurnal
func (h *Handler) Routes(r chi.Router) {
	r.Route("/ias", func(r chi.Router) {
		r.Use(httpx.RequireAuth(h.tokens), h.resolver.Authenticate)
		view, update := authz.Require(Module, authz.ActView), authz.Require(Module, authz.ActUpdate)
		r.With(view).Get("/settings", h.settings)
		r.With(update).Put("/settings", h.saveSchedule)
		r.With(update).Post("/companies", h.connect)
		r.With(update).Delete("/companies/{id}", h.disconnect)
		r.With(view).Get("/companies/{id}/accounts", h.accounts)
		r.With(update).Put("/companies/{id}/mappings", h.saveMap)
		r.With(update).Put("/outlets/{id}", h.setOutlet)
		r.With(view).Get("/journals", h.journals)
		r.With(update).Post("/sync", h.sync)
		r.With(update).Post("/journals/{id}/resend", h.resend)
	})
}

func actor(r *http.Request) authz.Actor {
	a, _ := authz.ActorFrom(r.Context())
	return a
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var fields FieldErrors
	switch {
	case errors.As(err, &fields):
		httpx.ValidationError(w, fields)
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
	case errors.Is(err, ErrDisabled):
		httpx.Error(w, http.StatusServiceUnavailable, "IAS_DISABLED", "Integrasi IAS belum diaktifkan di server.")
	case errors.Is(err, ErrNotConnected):
		httpx.Error(w, http.StatusConflict, "IAS_NOT_CONNECTED", "Belum terhubung ke IAS.")
	case errors.Is(err, ErrBusy):
		httpx.Error(w, http.StatusConflict, "IAS_BUSY", "Pengiriman jurnal masih berjalan.")
	default:
		code, detail := errorCode(err)
		if code == "INTERNAL" {
			h.log.Error("ias gagal", "err", err, "req_id", middleware.GetReqID(r.Context()))
			httpx.Error(w, http.StatusInternalServerError, code, "Terjadi kesalahan pada server.")
			return
		}
		h.log.Warn("ias ditolak", "err", err)
		// Selalu 422: 401/403 dari IAS bukan masalah sesi ARUS.
		httpx.Error(w, http.StatusUnprocessableEntity, code, "IAS: "+detail)
	}
}

// reply menulis v, atau galatnya.
func (h *Handler) reply(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, status, v)
}

func (h *Handler) settings(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Settings(r.Context(), actor(r))
	h.reply(w, r, http.StatusOK, v, err)
}

// pathID membaca {id}; id tak sah dijawab 404.
func (h *Handler) pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, ErrNotFound)
	}
	return id, err == nil
}

func (h *Handler) saveSchedule(w http.ResponseWriter, r *http.Request) {
	var in ScheduleInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.SaveSchedule(r.Context(), actor(r), in); err != nil {
		h.fail(w, r, err)
		return
	}
	h.settings(w, r)
}

func (h *Handler) setOutlet(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CompanyID uuid.UUID `json:"company_id"`
	}
	id, ok := h.pathID(w, r)
	if !ok || !httpx.DecodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.SetOutlet(r.Context(), actor(r), id, in.CompanyID); err != nil {
		h.fail(w, r, err)
		return
	}
	h.settings(w, r)
}

func (h *Handler) connect(w http.ResponseWriter, r *http.Request) {
	var in ConnectInput
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.Connect(r.Context(), actor(r), in); err != nil {
		h.fail(w, r, err)
		return
	}
	h.settings(w, r)
}

func (h *Handler) disconnect(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Disconnect(r.Context(), actor(r), id); err != nil {
		h.fail(w, r, err)
		return
	}
	h.settings(w, r)
}

func (h *Handler) accounts(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	v, name, err := h.svc.Accounts(r.Context(), actor(r), id)
	h.reply(w, r, http.StatusOK, map[string]any{"data": v, "company_name": name}, err)
}

func (h *Handler) saveMap(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Items map[string]string `json:"items"`
	}
	id, ok := h.pathID(w, r)
	if !ok || !httpx.DecodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.SaveMap(r.Context(), actor(r), id, in.Items); err != nil {
		h.fail(w, r, err)
		return
	}
	h.settings(w, r)
}

func (h *Handler) journals(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, next, err := h.svc.Journals(r.Context(), actor(r), q.Get("from"), q.Get("to"), q.Get("cursor"))
	h.reply(w, r, http.StatusOK, map[string]any{"data": list, "next_cursor": next}, err)
}

func (h *Handler) sync(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Group string `json:"group"`
		From  string `json:"from"`
		To    string `json:"to"`
	}
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	err := h.svc.Start(r.Context(), actor(r), in.Group, in.From, in.To)
	h.reply(w, r, http.StatusAccepted, map[string]bool{"running": true}, err)
}

func (h *Handler) resend(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	action, err := h.svc.Resend(r.Context(), actor(r), id)
	h.reply(w, r, http.StatusOK, map[string]string{"action": action}, err)
}
