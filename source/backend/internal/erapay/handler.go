package erapay

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"aciraba/internal/authz"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/httpx"
)

var keyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,100}$`)

type Handler struct {
	svc      *Service
	resolver *authz.Resolver
	tokens   *pauth.TokenIssuer
	log      *slog.Logger
}

func NewHandler(svc *Service, resolver *authz.Resolver, tokens *pauth.TokenIssuer, log *slog.Logger) *Handler {
	return &Handler{svc: svc, resolver: resolver, tokens: tokens, log: log}
}

func (h *Handler) Routes(r chi.Router) {
	r.Route("/ecosystem/erapay", func(r chi.Router) {
		r.Use(httpx.RequireAuth(h.tokens), h.resolver.Authenticate)
		r.Get("/status", h.ecosystemStatus)
		r.Post("/activate", h.activateEcosystem)
		r.Post("/sso", h.ecosystemSSO)
		r.Get("/qris", h.qrisInfo)
		r.Put("/qris", h.saveQRIS)
		r.Post("/listener-link", h.listenerLink)
	})
	r.Route("/payments/erapay", func(r chi.Router) {
		r.Use(httpx.RequireAuth(h.tokens), h.resolver.Authenticate)
		sale := authz.Require("sales_orders", authz.ActCreate)
		r.With(sale).Get("/config", h.config)
		r.With(sale).Post("/charges", h.create)
		r.With(sale).Get("/charges/{id}", h.get)
		r.With(authz.Require("sales_reports", authz.ActView)).Get("/settlement", h.settlement)
		r.With(authz.Require("sales_reports", authz.ActView)).Post("/charges/{id}/check", h.checkCharge)
		pm := authz.Require("payment_methods", authz.ActUpdate)
		r.With(pm).Put("/key", h.saveKey)
		r.With(pm).Delete("/key", h.removeKey)
		r.With(pm).Put("/webhook-secret", h.saveWebhookSecret)
		r.With(pm).Delete("/webhook-secret", h.removeWebhookSecret)
	})
	// Publik (tanpa JWT): keamanannya tanda tangan HMAC dengan rahasia tenant pada URL.
	r.Post("/webhooks/erapay/{tenant}", h.webhook)
}

func actor(r *http.Request) authz.Actor {
	a, _ := authz.ActorFrom(r.Context())
	return a
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrDisabled):
		httpx.Error(w, http.StatusConflict, "ERAPAY_DISABLED", "Integrasi EraPay belum diaktifkan di server.")
	case errors.Is(err, ErrNotConfigured):
		httpx.Error(w, http.StatusConflict, "ERAPAY_NOT_CONFIGURED", "API key EraPay belum dipasang untuk toko ini.")
	case errors.Is(err, ErrPartnerDisabled):
		httpx.Error(w, http.StatusForbidden, "PARTNER_PAYMENT_DISABLED", "PARTNER PAYMENT belum diaktifkan untuk toko ini.")
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
	case errors.Is(err, ErrAmount):
		httpx.ValidationError(w, map[string]string{"amount": "INVALID"})
	case errors.Is(err, ErrKeyConflict):
		httpx.Error(w, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "Kunci sudah dipakai untuk nominal lain.")
	case errors.Is(err, ErrRejected):
		h.log.Warn("erapay menolak tagihan", "err", err, "req_id", middleware.GetReqID(r.Context()))
		httpx.Error(w, http.StatusUnprocessableEntity, "ERAPAY_REJECTED", "EraPay menolak tagihan QRIS ini.")
	case errors.Is(err, ErrBadKey):
		httpx.ValidationError(w, map[string]string{"api_key": "INVALID"})
	case errors.Is(err, ErrBadWebhookSecret):
		httpx.ValidationError(w, map[string]string{"secret": "INVALID"})
	case errors.Is(err, ErrWebhookSignature):
		httpx.Error(w, http.StatusUnauthorized, "INVALID_SIGNATURE", "Tanda tangan webhook tidak valid.")
	case errors.Is(err, ErrWebhookPayload):
		httpx.Error(w, http.StatusBadRequest, "INVALID_PAYLOAD", "Isi webhook tidak dapat dipakai.")
	case errors.Is(err, ErrKeyInvalid):
		httpx.Error(w, http.StatusUnprocessableEntity, "ERAPAY_KEY_INVALID", "API key ditolak EraPay (tidak dikenal, dicabut, atau kedaluwarsa).")
	case errors.Is(err, ErrKeyScope):
		httpx.Error(w, http.StatusUnprocessableEntity, "ERAPAY_KEY_SCOPE", "API key harus punya izin payment:create dan payment:read.")
	case errors.Is(err, ErrKeyEnvironment):
		httpx.Error(w, http.StatusUnprocessableEntity, "ERAPAY_KEY_SANDBOX", "API key sandbox tidak boleh dipakai di server production.")
	case errors.Is(err, ErrImpersonating):
		httpx.Error(w, http.StatusForbidden, "IMPERSONATING", "Tidak tersedia pada sesi masuk-sebagai.")
	case errors.Is(err, ErrUnavailable):
		h.log.Warn("erapay tidak tersedia", "err", err, "req_id", middleware.GetReqID(r.Context()))
		httpx.Error(w, http.StatusBadGateway, "ERAPAY_UNAVAILABLE", "EraPay tidak dapat dihubungi, coba lagi.")
	case errors.Is(err, ErrEcosystemNotConfigured):
		httpx.Error(w, http.StatusServiceUnavailable, "ERAPAY_ECOSYSTEM_UNAVAILABLE", "Koneksi Ekosistem EraPay belum dikonfigurasi di server.")
	case errors.Is(err, ErrEcosystemOwner):
		httpx.Error(w, http.StatusForbidden, "ECOSYSTEM_OWNER_REQUIRED", "Hanya Owner toko yang dapat mengaktifkan EraPay.")
	case errors.Is(err, ErrEcosystemEmail):
		httpx.Error(w, http.StatusConflict, "EMAIL_NOT_VERIFIED", "Verifikasi email akun Anda sebelum mengaktifkan EraPay.")
	case errors.Is(err, ErrEcosystemTerms):
		httpx.Error(w, http.StatusBadRequest, "ERAPAY_TERMS_REQUIRED", "Setujui syarat EraPay untuk melanjutkan.")
	case errors.Is(err, ErrQRISInvalid):
		httpx.Error(w, http.StatusUnprocessableEntity, "QRIS_INVALID", "QRIS tidak valid. Pindai QRIS statis toko Anda yang utuh (tanpa nominal).")
	case errors.Is(err, ErrEcosystemSSO):
		httpx.Error(w, http.StatusConflict, "ERAPAY_SSO_UNAVAILABLE", "Masuk otomatis tidak tersedia (akun EraPay belum tertaut). Masuk manual di EraPay.")
	case errors.Is(err, ErrEcosystemAmbiguous):
		httpx.Error(w, http.StatusConflict, "ERAPAY_ECOSYSTEM_AMBIGUOUS", "Lebih dari satu merchant EraPay cocok. Hubungi dukungan EraPay sebelum mengaktifkan.")
	default:
		h.log.Error("erapay gagal", "err", err, "req_id", middleware.GetReqID(r.Context()))
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
	}
}

func (h *Handler) ecosystemStatus(w http.ResponseWriter, r *http.Request) {
	status, err := h.svc.EcosystemStatus(r.Context(), actor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, status)
}

func (h *Handler) activateEcosystem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AcceptedTerms bool `json:"accepted_terms"`
	}
	if !httpx.DecodeJSONLimit(w, r, &in, 1024) {
		return
	}
	status, err := h.svc.ActivateEcosystem(r.Context(), actor(r), in.AcceptedTerms)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, status)
}

func (h *Handler) ecosystemSSO(w http.ResponseWriter, r *http.Request) {
	url, err := h.svc.EcosystemLogin(r.Context(), actor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"url": url})
}

func (h *Handler) config(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.svc.Config(r.Context(), actor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, cfg)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	if !keyPattern.MatchString(key) {
		httpx.Error(w, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "Header Idempotency-Key wajib (8–100 karakter).")
		return
	}
	var in struct {
		Amount   string `json:"amount"`
		Checkout string `json:"checkout"` // "" | "hosted"
	}
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	if in.Checkout != "" && in.Checkout != "hosted" {
		httpx.ValidationError(w, map[string]string{"checkout": "INVALID"})
		return
	}
	amount, err := decimal.NewFromString(in.Amount)
	if err != nil {
		httpx.ValidationError(w, map[string]string{"amount": "INVALID"})
		return
	}
	c, err := h.svc.CreateChargeMode(r.Context(), actor(r), key, amount, in.Checkout == "hosted")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, c)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
		return
	}
	c, err := h.svc.GetCharge(r.Context(), actor(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, c)
}

func (h *Handler) saveKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		APIKey string `json:"api_key"`
	}
	if !httpx.DecodeJSONLimit(w, r, &in, 4<<10) {
		return
	}
	cfg, err := h.svc.SaveKey(r.Context(), actor(r), in.APIKey)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, cfg)
}

func (h *Handler) removeKey(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.RemoveKey(r.Context(), actor(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) saveWebhookSecret(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Secret string `json:"secret"`
	}
	if !httpx.DecodeJSONLimit(w, r, &in, 4<<10) {
		return
	}
	cfg, err := h.svc.SaveWebhookSecret(r.Context(), actor(r), in.Secret)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, cfg)
}

func (h *Handler) removeWebhookSecret(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.RemoveWebhookSecret(r.Context(), actor(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// webhook menerima pengiriman EraPay. 2xx = diterima (juga untuk duplikat); 401 signature salah; 404 charge belum dikenal
// (EraPay mencoba lagi); 5xx galat sementara (EraPay mencoba lagi).
func (h *Handler) webhook(w http.ResponseWriter, r *http.Request) {
	tenant, err := uuid.Parse(chi.URLParam(r, "tenant"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		httpx.Error(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Isi webhook terlalu besar.")
		return
	}
	if err := h.svc.ReceiveWebhook(r.Context(), tenant, r.Header.Get("X-EraPay-Signature"), body); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) qrisInfo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, h.svc.QRISGate(r.Context(), actor(r)))
}

func (h *Handler) listenerLink(w http.ResponseWriter, r *http.Request) {
	link, err := h.svc.ListenerLink(r.Context(), actor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]string{"link": link})
}

func (h *Handler) saveQRIS(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Payload string `json:"payload"`
	}
	if !httpx.DecodeJSONLimit(w, r, &in, 8<<10) {
		return
	}
	name, err := h.svc.SaveQRISGateQRIS(r.Context(), actor(r), in.Payload)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"qris_name": name})
}
