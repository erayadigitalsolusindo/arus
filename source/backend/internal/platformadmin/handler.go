package platformadmin

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"aciraba/internal/ai"
	"aciraba/internal/audit"
	"aciraba/internal/auth"
	"aciraba/internal/backup"
	"aciraba/internal/extapi"
	"aciraba/internal/live"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/httpx"
	"aciraba/internal/platform/sanitize"
	"aciraba/internal/platform/storage"
	"aciraba/internal/storefront"
)

const (
	refreshCookie = "platform_refresh"
	cookiePath    = "/platform/auth"
	maxPassword   = 128
	maxQuery      = 100
)

// HandlerDeps = ketergantungan HTTP.
type HandlerDeps struct {
	Service      *Service
	Log          *slog.Logger
	Redis        *redis.Client
	Lockout      *auth.Lockout // dipakai bersama login tenant; kunci hitungannya diberi awalan "platform:"
	Origins      []string      // untuk CSRFGuard (endpoint ber-cookie)
	SecureCookie bool
	APK          *storage.Local // penyimpanan APK Kasir; nil = fitur unggah APK nonaktif
	Ext          *extapi.Store  // kredensial API eksternal + white label; nil = fitur nonaktif
	ExtCatalog   *extapi.CatalogBuilder
	AI           *ai.Service         // uji aturan HalloArus (opsional; nil = fitur uji nonaktif)
	Storefront   *storefront.Service // pustaka template landing page (opsional; nil = fitur nonaktif)
	Backup       *backup.Service     // backup ke Google Drive (opsional; nil = fitur nonaktif)
	Live         *live.Hub           // pantauan penjualan real-time lintas tenant (opsional)
	Presence     *live.Presence
	Captcha      *httpx.Turnstile // nil = mati; berlaku untuk login platform (tanpa pengecualian)
	Auth         *auth.Service    // pendaftaran tenant massal oleh operator
	ERAPay       ERAPay           // pendaftaran tenant ke ERAPAY (opsional; nil = fitur nonaktif)
	Push         Pusher           // notifikasi push ke ARUS Mobile (opsional; nil = fitur nonaktif)
}

type Handler struct {
	HandlerDeps
	svc *Service
}

func NewHandler(d HandlerDeps) *Handler { return &Handler{HandlerDeps: d, svc: d.Service} }

func (h *Handler) Routes(r chi.Router) {
	csrf := httpx.CSRFGuard(h.Origins)
	authed := httpx.RequireAuth(h.svc.PTokens)

	r.Get("/platform/setup/status", h.SetupStatus)

	// APK Kasir: unduh publik (halaman login web); unggah/hapus khusus Platform Admin (di bawah).
	r.With(httpx.RateLimit(h.Redis, "public-apk-info", 600, time.Hour)).Get("/public/mobile/apk/info", h.APKInfoPublic)
	r.With(httpx.RateLimit(h.Redis, "public-apk", 60, time.Hour)).Get("/public/mobile/apk", h.APKDownload)
	// Domain kustom (white label): dipanggil reverse proxy (izin sertifikat TLS) dan halaman login di domain itu.
	r.With(httpx.RateLimit(h.Redis, "public-domain-check", 6000, time.Hour)).Get("/public/domain-check", h.DomainCheck)
	r.With(httpx.RateLimit(h.Redis, "public-domain-gate", 6000, time.Minute)).Get("/public/domain-gate", h.DomainGate)
	r.With(httpx.RateLimit(h.Redis, "public-domain-branding", 600, time.Hour)).Get("/public/branding", h.DomainBranding)
	r.With(httpx.RateLimit(h.Redis, "public-brand-asset", 3000, time.Hour)).Get("/public/brand-asset", h.BrandAsset)
	r.With(httpx.RateLimit(h.Redis, "platform-setup", 10, time.Hour)).Post("/platform/setup", h.Setup)
	r.With(h.Captcha.Guard(nil), httpx.RateLimit(h.Redis, "platform-login", 30, 15*time.Minute)).Post("/platform/auth/login", h.Login)
	r.With(httpx.RateLimit(h.Redis, "platform-login-mfa", 30, 15*time.Minute)).Post("/platform/auth/login/mfa", h.LoginMFA)
	r.With(csrf, httpx.RateLimit(h.Redis, "platform-refresh", 600, time.Hour)).Post("/platform/auth/refresh", h.Refresh)
	r.With(csrf).Post("/platform/auth/logout", h.Logout)

	r.Group(func(r chi.Router) {
		r.Use(authed, h.svc.Authenticate)
		r.Get("/platform/auth/me", h.Me)

		// Keamanan akun (2FA): satu-satunya area yang terbuka bagi admin yang belum mendaftarkan 2FA.
		r.Get("/platform/security", h.MFAStatus)
		r.Post("/platform/security/totp/begin", h.MFABegin)
		r.Post("/platform/security/totp/enable", h.MFAEnable)
		r.Post("/platform/security/totp/disable", h.MFADisable)
		r.Post("/platform/security/recovery-codes", h.MFARecovery)

		// Selebihnya wajib 2FA aktif (Platform Admin = akses ke semua data pelanggan).
		r.Group(func(r chi.Router) {
			r.Use(requireMFA, requirePerm, scopeGuard)
			r.Get("/platform/tenants", h.ListTenants)
			r.Get("/platform/tenant-types", h.TenantTypes)
			r.Get("/platform/tenant-locations", h.TenantLocations)
			r.Get("/platform/reports/sales", h.SalesReport)
			r.Get("/platform/reports/sales/payments", h.SalesPayments)
			r.Get("/platform/reports/sales/daily", h.SalesDaily)
			r.Get("/platform/reports/sales/{id}/monthly", h.SalesMonthly)
			r.Get("/platform/reports/sales/{id}/detail", h.SalesDetail)
			r.Get("/platform/reports/expiring", h.ExpiringReport)
			r.Get("/platform/reports/locations", h.OutletLocations)
			r.Post("/platform/tenants/bulk", h.BulkCreateTenants)
			r.Post("/platform/tenants/bulk-plan", h.BulkSetTenantPlan)
			r.Post("/platform/tenants/bulk-profile", h.BulkSetTenantProfile)
			r.Post("/platform/tenants/bulk-pin", h.BulkSetTenantPin)
			r.Get("/platform/tenants/{id}", h.GetTenant)
			r.Patch("/platform/tenants/{id}", h.PatchTenant)
			r.Patch("/platform/tenants/{id}/users/{userId}/email", h.ChangeUserEmail)
			r.Put("/platform/tenants/{id}/outlets/{outletId}/location", h.SetOutletLocation)
			r.Get("/platform/tenants/{id}/audit", h.TenantAudit)
			r.Post("/platform/tenants/{id}/impersonate", h.Impersonate)
			r.Get("/platform/tenants/{id}/erapay", h.ERAPayStatus)
			r.Post("/platform/tenants/{id}/erapay", h.ERAPayActivate)
			r.Put("/platform/tenants/{id}/erapay/key", h.ERAPaySaveKey)
			r.Put("/platform/tenants/{id}/erapay/partner", h.ERAPayPartner)
			r.Put("/platform/tenants/{id}/erapay/webhook-secret", h.ERAPayWebhookSecret)
			r.Delete("/platform/tenants/{id}/erapay/webhook-secret", h.ERAPayWebhookSecretDelete)
			r.Post("/platform/tenants/{id}/erapay/webhook", h.ERAPayWebhookRegister)
			r.Post("/platform/tenants/{id}/erapay/key/issue", h.ERAPayIssueKey)
			r.Post("/platform/tenants/{id}/erapay/quickstart", h.ERAPayQuickstart)
			r.Get("/platform/tenants/{id}/deletion", h.GetDeleteSchedule)
			r.Put("/platform/tenants/{id}/deletion", h.ScheduleDelete)
			r.Delete("/platform/tenants/{id}/deletion", h.CancelDelete)
			r.Post("/platform/tenants/{id}/purge", h.PurgeTenant)
			r.Post("/platform/tenants/{id}/outlets/{outletId}/purge", h.PurgeOutlet)

			r.Get("/platform/admins", h.ListAdmins)
			r.Post("/platform/admins", h.CreateAdmin)
			r.Get("/platform/admins/roles", h.AssignableRoles)
			r.With(h.guardTarget).Patch("/platform/admins/{id}", h.PatchAdmin)
			r.With(h.guardTarget).Put("/platform/admins/{id}/password", h.SetPassword)
			r.Put("/platform/admins/{id}/role", h.SetAdminRole)
			r.With(h.guardTarget).Put("/platform/admins/{id}/tenants", h.SetAdminScope)

			r.Get("/platform/roles", h.ListRoles)
			r.Get("/platform/roles/modules", h.RoleModules)
			r.Post("/platform/roles", h.CreateRole)
			r.Put("/platform/roles/{id}", h.UpdateRole)
			r.Delete("/platform/roles/{id}", h.DeleteRole)

			r.Get("/platform/audit", h.Audit)
			r.Get("/platform/live/summary", h.LiveSummary)
			r.Get("/platform/live/feed", h.LiveFeed)
			r.Get("/platform/live/stream", h.LiveStream)
			r.With(h.guardTarget).Post("/platform/admins/{id}/reset-2fa", h.ResetMFA)
			r.With(h.guardTarget).Post("/platform/admins/{id}/delete", h.DeleteAdmin)

			r.Put("/platform/mobile/apk", h.APKUpload)
			r.Delete("/platform/mobile/apk", h.APKDelete)
			r.Get("/platform/mobile/devices", h.DeviceList)
			r.Get("/platform/mobile/devices/summary", h.DeviceSummary)
			r.Post("/platform/mobile/devices/{id}/revoke", h.DeviceRevoke)
			r.Delete("/platform/mobile/devices/{id}", h.DeviceDelete)
			r.Put("/platform/mobile/min-version", h.MinVersionSet)
			r.Post("/platform/mobile/push", h.PushSend)

			r.Get("/platform/ext/credentials", h.ExtListCredentials)
			r.Post("/platform/ext/credentials", h.ExtCreateCredential)
			r.Patch("/platform/ext/credentials/{id}", h.ExtUpdateCredential)
			r.Post("/platform/ext/credentials/{id}/rotate", h.ExtRotateCredential)
			r.Delete("/platform/ext/credentials/{id}", h.ExtDeleteCredential)
			r.Get("/platform/ext/tenants/{id}/actors", h.ExtTenantActors)
			r.Get("/platform/ext/brands", h.ExtListBrands)
			r.Post("/platform/ext/brands", h.ExtCreateBrand)
			r.Put("/platform/ext/brands/{id}", h.ExtUpdateBrand)
			r.Delete("/platform/ext/brands/{id}", h.ExtDeleteBrand)

			r.Get("/platform/storefront-templates", h.ListStorefrontTemplates)
			r.Get("/platform/storefront-templates/{id}", h.GetStorefrontTemplate)
			r.Post("/platform/storefront-templates", h.CreateStorefrontTemplate)
			r.Put("/platform/storefront-templates/{id}", h.UpdateStorefrontTemplate)
			r.Delete("/platform/storefront-templates/{id}", h.DeleteStorefrontTemplate)
			r.Post("/platform/storefront-templates/preview", h.PreviewStorefrontTemplate)

			r.Get("/platform/plans", h.ListPlans)
			r.Get("/platform/plans/modules", h.PlanModules)
			r.Post("/platform/plans", h.CreatePlan)
			r.Put("/platform/plans/{id}", h.UpdatePlan)
			r.Get("/platform/tenants/{id}/plan", h.GetTenantPlan)
			r.Put("/platform/tenants/{id}/plan", h.SetTenantPlan)

			r.Get("/platform/ai/policies", h.ListAIPolicies)
			r.Put("/platform/ai/policies/global", h.SaveGlobalAIPolicy)
			r.Put("/platform/ai/policies/tenants/{id}", h.SaveTenantAIPolicy)
			r.Delete("/platform/ai/policies/tenants/{id}", h.DeleteTenantAIPolicy)
			r.Get("/platform/ai/provider", h.GetAIProvider)
			r.Put("/platform/ai/provider", h.SaveAIProvider)
			r.Delete("/platform/ai/provider", h.DeleteAIProvider)
			r.Get("/platform/ai/rules", h.GlobalAIRules)
			r.Put("/platform/ai/rules", h.SaveGlobalAIRules)
			r.Post("/platform/ai/rules/test", h.TestAIRules)
			r.Get("/platform/ai/rules/tenants", h.AIRulesTenants)
			r.Get("/platform/ai/rules/tenants/{id}", h.TenantAIRules)
			r.Put("/platform/ai/rules/tenants/{id}", h.SaveTenantAIRules)

			r.Get("/platform/domains", h.ListDomains)
			r.Post("/platform/domains", h.CreateDomain)
			r.Post("/platform/domains/{id}/verify", h.VerifyDomain)
			r.Patch("/platform/domains/{id}", h.PatchDomain)
			r.Delete("/platform/domains/{id}", h.DeleteDomain)
			r.Put("/platform/domains/{id}/brand/{kind}", h.PutDomainAsset)
			r.Delete("/platform/domains/{id}/brand/{kind}", h.DeleteDomainAsset)

			r.Get("/platform/qa/catalog", h.QACatalog)
			r.Get("/platform/qa/runs", h.ListQARuns)
			r.Post("/platform/qa/runs", h.CreateQARun)
			r.Patch("/platform/qa/runs/{id}", h.PatchQARun)
			r.Delete("/platform/qa/runs/{id}", h.DeleteQARun)
			r.Get("/platform/qa/runs/{id}/results", h.QAResults)
			r.Put("/platform/qa/runs/{id}/results", h.SetQAResult)

			r.Get("/platform/backup", h.GetBackup)
			r.Put("/platform/backup", h.SaveBackup)
			r.Post("/platform/backup/drive/auth-url", h.BackupAuthURL)
			r.Post("/platform/backup/drive/connect", h.BackupConnect)
			r.Delete("/platform/backup/drive", h.BackupDisconnect)
			r.Post("/platform/backup/passphrase", h.BackupPassphrase)
			r.Post("/platform/backup/run", h.BackupRun)
			r.Post("/platform/backup/restore-test", h.BackupRestoreTest)

			r.Get("/platform/languages", h.ListLanguages)
			r.Post("/platform/languages", h.CreateLanguage)
			r.Put("/platform/languages/{code}", h.UpdateLanguage)
			r.Delete("/platform/languages/{code}", h.DeleteLanguage)
		})
	})
}

func actor(r *http.Request) Actor {
	a, _ := ActorFrom(r.Context())
	return a
}

func (h *Handler) internal(w http.ResponseWriter, r *http.Request, msg string, err error) {
	h.Log.Error(msg, "err", err, "req_id", middleware.GetReqID(r.Context()))
	httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
}

func (h *Handler) setRefreshCookie(w http.ResponseWriter, s *Session) {
	if s.RefreshToken == "" {
		return
	}
	maxAge := 0
	if s.Remember {
		maxAge = int(pauth.RefreshTTLRemember.Seconds())
	}
	http.SetCookie(w, &http.Cookie{
		Name: refreshCookie, Value: s.RefreshToken, Path: cookiePath, MaxAge: maxAge,
		HttpOnly: true, Secure: h.SecureCookie, SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: refreshCookie, Value: "", Path: cookiePath, MaxAge: -1,
		HttpOnly: true, Secure: h.SecureCookie, SameSite: http.SameSiteLaxMode,
	})
}

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Tidak ditemukan.")
		return uuid.Nil, false
	}
	return id, true
}

// ---- setup & sesi ----

func (h *Handler) SetupStatus(w http.ResponseWriter, r *http.Request) {
	required, err := h.svc.SetupRequired(r.Context())
	if err != nil {
		h.internal(w, r, "status setup gagal", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"setup_required": required})
}

type setupRequest struct {
	SetupToken string `json:"setup_token"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	Password   string `json:"password"`
}

func validateAdmin(name, email, password string) (string, string, map[string]string) {
	f := map[string]string{}
	n, code := sanitize.Name(name, maxName)
	if code != "" {
		f["name"] = code
	}
	e, code := sanitize.Email(email)
	if code != "" {
		f["email"] = code
	}
	if code := sanitize.Password(password, e); code != "" {
		f["password"] = code
	}
	return n, e, f
}

func (h *Handler) Setup(w http.ResponseWriter, r *http.Request) {
	var req setupRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	name, email, fields := validateAdmin(req.Name, req.Email, req.Password)
	if len(req.SetupToken) > 256 {
		fields["setup_token"] = "TOO_LONG"
	}
	if req.SetupToken == "" {
		fields["setup_token"] = "REQUIRED"
	}
	if len(fields) > 0 {
		httpx.ValidationError(w, fields)
		return
	}
	sess, err := h.svc.Setup(r.Context(), req.SetupToken, name, email, req.Password)
	switch {
	case errors.Is(err, ErrSetupUnavailable):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Endpoint tidak ditemukan.")
		return
	case errors.Is(err, ErrBadSetupToken):
		httpx.Error(w, http.StatusForbidden, "INVALID_SETUP_TOKEN", "Token setup salah.")
		return
	case err != nil:
		h.internal(w, r, "setup gagal", err)
		return
	}
	h.setRefreshCookie(w, sess)
	httpx.JSON(w, http.StatusCreated, sess)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	email, code := sanitize.Email(req.Email)
	if code != "" || req.Password == "" || len(req.Password) > maxPassword {
		httpx.Error(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email atau password salah.")
		return
	}
	sum := sha256.Sum256([]byte("platform:" + email))
	emailHash, ip := hex.EncodeToString(sum[:]), httpx.ClientIP(r)
	locked, err := h.Lockout.Check(r.Context(), ip, emailHash)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Layanan sementara tidak tersedia.")
		return
	}
	if locked > 0 {
		httpx.Retry(w, "ACCOUNT_LOCKED", "Terlalu banyak percobaan gagal. Coba lagi nanti.", locked)
		return
	}
	sess, mfaToken, err := h.svc.Login(r.Context(), email, req.Password, req.Remember)
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		res, lerr := h.Lockout.RecordFailure(r.Context(), ip, emailHash)
		if lerr != nil {
			h.Log.Error("catat gagal login platform", "err", lerr)
		} else if res.LockedFor > 0 {
			httpx.Retry(w, "ACCOUNT_LOCKED", "Terlalu banyak percobaan gagal. Coba lagi nanti.", res.LockedFor)
			return
		}
		httpx.ErrorAttempts(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email atau password salah.", res.AttemptsLeft)
		return
	case errors.Is(err, ErrAccountDisabled):
		httpx.Error(w, http.StatusForbidden, "ACCOUNT_DISABLED", "Akun dinonaktifkan.")
		return
	case err != nil:
		h.internal(w, r, "login platform gagal", err)
		return
	}
	if err := h.Lockout.Reset(r.Context(), ip, emailHash); err != nil {
		h.Log.Error("reset kunci login platform", "err", err)
	}
	if mfaToken != "" {
		// Password benar, 2FA aktif: belum ada sesi. Klien melanjutkan ke /platform/auth/login/mfa.
		httpx.JSON(w, http.StatusOK, map[string]any{"mfa_required": true, "mfa_token": mfaToken})
		return
	}
	h.setRefreshCookie(w, sess)
	httpx.JSON(w, http.StatusOK, sess)
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(refreshCookie)
	if err != nil || c.Value == "" {
		httpx.Error(w, http.StatusUnauthorized, "SESSION_INVALID", "Sesi tidak ditemukan.")
		return
	}
	sess, err := h.svc.Refresh(r.Context(), c.Value)
	switch {
	case errors.Is(err, ErrInvalidSession):
		h.clearRefreshCookie(w)
		httpx.Error(w, http.StatusUnauthorized, "SESSION_INVALID", "Sesi berakhir. Silakan masuk kembali.")
		return
	case err != nil:
		h.internal(w, r, "refresh platform gagal", err)
		return
	}
	h.setRefreshCookie(w, sess)
	httpx.JSON(w, http.StatusOK, sess)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	h.clearRefreshCookie(w)
	if c, err := r.Cookie(refreshCookie); err == nil && c.Value != "" {
		if err := h.svc.Logout(r.Context(), c.Value); err != nil {
			h.internal(w, r, "logout platform gagal", err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.Me(r.Context(), actor(r))
	switch {
	case errors.Is(err, ErrInvalidSession):
		httpx.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid.")
	case err != nil:
		h.internal(w, r, "me platform gagal", err)
	default:
		httpx.JSON(w, http.StatusOK, p)
	}
}

// ---- tenant ----

func intParam(q map[string][]string, key string) (int, bool) {
	v := q[key]
	if len(v) == 0 || v[0] == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v[0])
	return n, err == nil && n >= 0
}

func (h *Handler) ListTenants(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, ok1 := intParam(q, "limit")
	offset, ok2 := intParam(q, "offset")
	search, _ := sanitize.Text(q.Get("q"))
	if !ok1 || !ok2 || len(search) > maxQuery {
		httpx.ValidationError(w, map[string]string{"q": "INVALID"})
		return
	}
	typ, okT := sanitize.Text(q.Get("type"))
	if !okT || len([]rune(typ)) > maxTenantType {
		httpx.ValidationError(w, map[string]string{"type": "INVALID"})
		return
	}
	loc, okL := sanitize.Text(q.Get("location"))
	if !okL || len([]rune(loc)) > maxTenantLocation {
		httpx.ValidationError(w, map[string]string{"location": "INVALID"})
		return
	}
	f := TenantFilter{Q: search, Status: q.Get("status"), Login: q.Get("login"), Type: typ, Location: loc}
	if f.Status != "" && f.Status != "active" && f.Status != "inactive" || f.Login != "" && f.Login != "never" && f.Login != "stale30" && f.Login != "recent7" {
		httpx.ValidationError(w, map[string]string{"filter": "INVALID"})
		return
	}
	if v := q.Get("plan"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			httpx.ValidationError(w, map[string]string{"plan": "INVALID"})
			return
		}
		f.PlanID = &id
	}
	// from/to = tanggal (YYYY-MM-DD, zona Asia/Jakarta); to inklusif.
	jkt := time.FixedZone("WIB", 7*3600)
	for k, dst := range map[string]**time.Time{"from": &f.From, "to": &f.To} {
		if v := q.Get(k); v != "" {
			d, err := time.ParseInLocation("2006-01-02", v, jkt)
			if err != nil {
				httpx.ValidationError(w, map[string]string{k: "INVALID"})
				return
			}
			if k == "to" {
				d = d.AddDate(0, 0, 1)
			}
			*dst = &d
		}
	}
	page, err := h.svc.ListTenants(r.Context(), actor(r), f, limit, offset)
	if err != nil {
		h.internal(w, r, "daftar tenant gagal", err)
		return
	}
	httpx.JSON(w, http.StatusOK, page)
}

func (h *Handler) TenantTypes(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.TenantTypes(r.Context(), actor(r))
	if err != nil {
		h.internal(w, r, "daftar jenis tenant gagal", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": list})
}

// BulkCreateTenants: POST /platform/tenants/bulk {"items":[{business_name,email,owner_name?,outlet_name?,phone?}]} (maks 100).
func (h *Handler) BulkCreateTenants(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items  []BulkTenantInput `json:"items"`
		DryRun bool              `json:"dry_run"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	res, err := h.svc.BulkCreateTenants(r.Context(), actor(r), h.Auth, req.Items, req.DryRun)
	switch {
	case errors.Is(err, ErrBulkLimit):
		httpx.ValidationError(w, map[string]string{"items": "INVALID"})
	case err != nil:
		h.internal(w, r, "daftar tenant massal gagal", err)
	default:
		httpx.JSON(w, http.StatusOK, map[string]any{"results": res})
	}
}

func (h *Handler) GetTenant(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	t, err := h.svc.Tenant(r.Context(), id)
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Tenant tidak ditemukan.")
	case err != nil:
		h.internal(w, r, "detail tenant gagal", err)
	default:
		httpx.JSON(w, http.StatusOK, t)
	}
}

type userEmailRequest struct {
	Email string `json:"email"`
}

// ChangeUserEmail: PATCH /platform/tenants/{id}/users/{userId}/email {"email": "..."}.
func (h *Handler) ChangeUserEmail(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	userID, err := uuid.Parse(chi.URLParam(r, "userId"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Pengguna tidak ditemukan.")
		return
	}
	var req userEmailRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	switch err := h.svc.ChangeUserEmail(r.Context(), actor(r), id, userID, req.Email); {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrInvalidEmail):
		httpx.ValidationError(w, map[string]string{"email": "INVALID"})
	case errors.Is(err, ErrEmailUnchanged):
		httpx.ValidationError(w, map[string]string{"email": "UNCHANGED"})
	case errors.Is(err, ErrEmailTaken):
		httpx.Error(w, http.StatusConflict, "EMAIL_TAKEN", "Email sudah dipakai akun lain.")
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Pengguna tidak ditemukan.")
	default:
		h.internal(w, r, "ubah email pengguna gagal", err)
	}
}

type activeRequest struct {
	Active *bool `json:"active"`
	// SaleEditWindowDays: batas hari edit/batal nota tenant (0–3650); boleh dikirim bersama atau tanpa active.
	SaleEditWindowDays *int `json:"sale_edit_window_days"`
	// Name + Code (slug) diganti bersamaan; keduanya wajib bila salah satunya dikirim.
	Name *string `json:"name"`
	Code *string `json:"code"`
	// TenantType + Location = penanda opsional (boleh string kosong); keduanya dikirim bersamaan.
	TenantType *string `json:"tenant_type"`
	Location   *string `json:"location"`
}

func (h *Handler) PatchTenant(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req activeRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if req.Active == nil && req.SaleEditWindowDays == nil && req.Name == nil && req.Code == nil && req.TenantType == nil && req.Location == nil {
		httpx.ValidationError(w, map[string]string{"active": "REQUIRED"})
		return
	}
	if req.TenantType != nil || req.Location != nil {
		if req.TenantType == nil || req.Location == nil {
			httpx.ValidationError(w, map[string]string{"tenant_type": "REQUIRED", "location": "REQUIRED"})
			return
		}
		switch err := h.svc.SetTenantProfile(r.Context(), actor(r), id, *req.TenantType, *req.Location); {
		case errors.Is(err, ErrInvalidTenantProfile):
			httpx.ValidationError(w, map[string]string{"tenant_type": "INVALID", "location": "INVALID"})
			return
		case errors.Is(err, ErrNotFound):
			httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Tenant tidak ditemukan.")
			return
		case err != nil:
			h.internal(w, r, "ubah jenis/lokasi tenant gagal", err)
			return
		}
		if req.Active == nil && req.SaleEditWindowDays == nil && req.Name == nil && req.Code == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	if req.Name != nil || req.Code != nil {
		if req.Name == nil || req.Code == nil {
			httpx.ValidationError(w, map[string]string{"name": "REQUIRED", "code": "REQUIRED"})
			return
		}
		switch err := h.svc.RenameTenant(r.Context(), actor(r), id, *req.Name, *req.Code); {
		case errors.Is(err, ErrInvalidTenantName):
			httpx.ValidationError(w, map[string]string{"name": "INVALID"})
			return
		case errors.Is(err, ErrInvalidTenantCode):
			httpx.ValidationError(w, map[string]string{"code": "INVALID"})
			return
		case errors.Is(err, ErrTenantCodeTaken):
			httpx.Error(w, http.StatusConflict, "TENANT_CODE_TAKEN", "Kode toko sudah dipakai toko lain.")
			return
		case errors.Is(err, ErrNotFound):
			httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Tenant tidak ditemukan.")
			return
		case err != nil:
			h.internal(w, r, "ubah nama toko gagal", err)
			return
		}
		if req.Active == nil && req.SaleEditWindowDays == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	if req.SaleEditWindowDays != nil {
		switch err := h.svc.SetSaleEditWindow(r.Context(), actor(r), id, *req.SaleEditWindowDays); {
		case errors.Is(err, ErrInvalidWindow):
			httpx.ValidationError(w, map[string]string{"sale_edit_window_days": "INVALID"})
			return
		case errors.Is(err, ErrNotFound):
			httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Tenant tidak ditemukan.")
			return
		case err != nil:
			h.internal(w, r, "ubah batas edit nota gagal", err)
			return
		}
		if req.Active == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	switch err := h.svc.SetTenantActive(r.Context(), actor(r), id, *req.Active); {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Tenant tidak ditemukan.")
	case err != nil:
		h.internal(w, r, "ubah status tenant gagal", err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) TenantAudit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, okL := intParam(q, "limit")
	if !okL {
		httpx.ValidationError(w, map[string]string{"limit": "INVALID"})
		return
	}
	page, err := h.svc.TenantAudit(r.Context(), id, audit.Filter{ActionPrefix: q.Get("action"), Cursor: q.Get("cursor"), Limit: limit})
	switch {
	case errors.Is(err, audit.ErrBadCursor):
		httpx.ValidationError(w, map[string]string{"cursor": "INVALID"})
	case err != nil:
		h.internal(w, r, "audit tenant gagal", err)
	default:
		httpx.JSON(w, http.StatusOK, page)
	}
}

type impersonateRequest struct {
	OutletID string `json:"outlet_id"`
}

func (h *Handler) Impersonate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req impersonateRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	outlet := uuid.Nil
	if req.OutletID != "" {
		var err error
		if outlet, err = uuid.Parse(req.OutletID); err != nil {
			httpx.ValidationError(w, map[string]string{"outlet_id": "INVALID"})
			return
		}
	}
	res, err := h.svc.Impersonate(r.Context(), actor(r), id, outlet)
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Tenant tidak ditemukan.")
	case errors.Is(err, ErrOutletNotFound):
		httpx.Error(w, http.StatusNotFound, "OUTLET_NOT_FOUND", "Outlet aktif tidak ditemukan.")
	case err != nil:
		h.internal(w, r, "masuk sebagai gagal", err)
	default:
		httpx.JSON(w, http.StatusOK, res)
	}
}

// ---- admin ----

func (h *Handler) ListAdmins(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListAdmins(r.Context())
	if err != nil {
		h.internal(w, r, "daftar admin gagal", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": list})
}

type createAdminRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	RoleID   string `json:"role_id"`
}

func (h *Handler) CreateAdmin(w http.ResponseWriter, r *http.Request) {
	var req createAdminRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	name, email, fields := validateAdmin(req.Name, req.Email, req.Password)
	if len(fields) > 0 {
		httpx.ValidationError(w, fields)
		return
	}
	roleID, perr := uuid.Parse(req.RoleID)
	if perr != nil {
		httpx.ValidationError(w, map[string]string{"role_id": "REQUIRED"})
		return
	}
	id, err := h.svc.CreateAdmin(r.Context(), actor(r), name, email, req.Password, roleID)
	switch {
	case errors.Is(err, ErrEscalation), errors.Is(err, ErrRoleNotFound):
		h.roleFail(w, r, err)
	case errors.Is(err, ErrEmailTaken):
		httpx.Error(w, http.StatusConflict, "EMAIL_TAKEN", "Email sudah terdaftar.")
	case errors.Is(err, ErrInvalidSession):
		httpx.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid.")
	case err != nil:
		h.internal(w, r, "buat admin gagal", err)
	default:
		httpx.JSON(w, http.StatusCreated, map[string]string{"id": id.String()})
	}
}

func (h *Handler) PatchAdmin(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req activeRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if req.Active == nil {
		httpx.ValidationError(w, map[string]string{"active": "REQUIRED"})
		return
	}
	switch err := h.svc.SetAdminActive(r.Context(), actor(r), id, *req.Active); {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Admin tidak ditemukan.")
	case errors.Is(err, ErrSelf):
		httpx.Error(w, http.StatusConflict, "CANNOT_DISABLE_SELF", "Tidak dapat menonaktifkan akun sendiri.")
	case errors.Is(err, ErrLastAdmin):
		httpx.Error(w, http.StatusConflict, "LAST_ADMIN", "Harus tersisa minimal satu Platform Admin aktif.")
	case errors.Is(err, ErrInvalidSession):
		httpx.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid.")
	case err != nil:
		h.internal(w, r, "ubah status admin gagal", err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// DeleteAdmin: hapus permanen; wajib verifikasi ulang password + TOTP baru milik admin yang menghapus.
func (h *Handler) DeleteAdmin(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !httpx.DecodeJSONLimit(w, r, &req, 2<<10) {
		return
	}
	a := actor(r)
	if !h.stepUp(w, r, a, req.Password, req.Code) {
		return
	}
	switch err := h.svc.DeleteAdmin(r.Context(), a, id); {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Admin tidak ditemukan.")
	case errors.Is(err, ErrSelf):
		httpx.Error(w, http.StatusConflict, "CANNOT_DELETE_SELF", "Tidak dapat menghapus akun sendiri.")
	case errors.Is(err, ErrLastAdmin):
		httpx.Error(w, http.StatusConflict, "LAST_ADMIN", "Harus tersisa minimal satu Platform Admin aktif.")
	case errors.Is(err, ErrAdminHasHistory):
		httpx.Error(w, http.StatusConflict, "ADMIN_HAS_HISTORY", "Admin ini punya riwayat checklist QA dan tidak bisa dihapus. Nonaktifkan saja.")
	case errors.Is(err, ErrInvalidSession):
		httpx.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid.")
	case err != nil:
		h.internal(w, r, "hapus admin gagal", err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

type passwordRequest struct {
	Password string `json:"password"`
}

func (h *Handler) SetPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req passwordRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	// Password tidak boleh sama dengan email target; email tidak dimuat di sini, cukup aturan umum (panjang/huruf+angka).
	if code := sanitize.Password(req.Password, ""); code != "" {
		httpx.ValidationError(w, map[string]string{"password": code})
		return
	}
	switch err := h.svc.SetAdminPassword(r.Context(), actor(r), id, req.Password); {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Admin tidak ditemukan.")
	case errors.Is(err, ErrInvalidSession):
		httpx.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid.")
	case err != nil:
		h.internal(w, r, "ganti password admin gagal", err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// ---- audit platform ----

func (h *Handler) Audit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bad := map[string]string{}
	f := AuditFilter{ActionPrefix: q.Get("action")}
	for _, p := range []struct {
		key string
		dst *uuid.UUID
	}{{"tenant_id", &f.TenantID}, {"admin_id", &f.AdminID}} {
		if v := q.Get(p.key); v != "" {
			id, err := uuid.Parse(v)
			if err != nil {
				bad[p.key] = "INVALID"
			}
			*p.dst = id
		}
	}
	if v := q.Get("before"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			bad["before"] = "INVALID"
		}
		f.BeforeID = n
	}
	if n, ok := intParam(q, "limit"); !ok {
		bad["limit"] = "INVALID"
	} else {
		f.Limit = n
	}
	if len(f.ActionPrefix) > 64 {
		bad["action"] = "INVALID"
	}
	if len(bad) > 0 {
		httpx.ValidationError(w, bad)
		return
	}
	page, err := h.svc.Audit(r.Context(), f)
	if err != nil {
		h.internal(w, r, "audit platform gagal", err)
		return
	}
	httpx.JSON(w, http.StatusOK, page)
}

// ---- languages ----

func (h *Handler) ListLanguages(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListLanguages(r.Context(), actor(r))
	if err != nil {
		h.internal(w, r, "daftar bahasa gagal", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": list})
}

type createLanguageRequest struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Short     string `json:"short"`
	Intl      string `json:"intl"`
	SortOrder int    `json:"sort_order"`
}

func (h *Handler) CreateLanguage(w http.ResponseWriter, r *http.Request) {
	var req createLanguageRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	// Validasi sederhana
	if len(req.Code) != 2 || req.Code != strings.ToLower(req.Code) {
		httpx.ValidationError(w, map[string]string{"code": "INVALID"})
		return
	}
	if len(req.Name) < 1 || len(req.Name) > 100 {
		httpx.ValidationError(w, map[string]string{"name": "INVALID"})
		return
	}
	if len(req.Short) < 2 || len(req.Short) > 6 {
		httpx.ValidationError(w, map[string]string{"short": "INVALID"})
		return
	}
	if len(req.Intl) != 5 || req.Intl[2] != '-' {
		httpx.ValidationError(w, map[string]string{"intl": "INVALID"})
		return
	}
	if req.SortOrder < 0 {
		httpx.ValidationError(w, map[string]string{"sort_order": "INVALID"})
		return
	}
	code, err := h.svc.CreateLanguage(r.Context(), actor(r), req.Code, req.Name, req.Short, req.Intl, req.SortOrder)
	if errors.Is(err, ErrLanguageTaken) {
		httpx.Error(w, http.StatusConflict, "CODE_TAKEN", "Kode bahasa sudah terpakai.")
		return
	} else if errors.Is(err, ErrInvalidSession) {
		httpx.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid.")
		return
	} else if err != nil {
		h.internal(w, r, "buat bahasa gagal", err)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]string{"code": code})
}

type updateLanguageRequest struct {
	Name      string `json:"name"`
	Active    bool   `json:"active"`
	SortOrder int    `json:"sort_order"`
}

func (h *Handler) UpdateLanguage(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if code == "" {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Kode bahasa tidak ditemukan.")
		return
	}
	var req updateLanguageRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if len(req.Name) < 1 || len(req.Name) > 100 {
		httpx.ValidationError(w, map[string]string{"name": "INVALID"})
		return
	}
	if req.SortOrder < 0 {
		httpx.ValidationError(w, map[string]string{"sort_order": "INVALID"})
		return
	}
	if err := h.svc.UpdateLanguage(r.Context(), actor(r), code, req.Name, req.Active, req.SortOrder); errors.Is(err, ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Kode bahasa tidak ditemukan.")
		return
	} else if errors.Is(err, ErrInvalidSession) {
		httpx.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid.")
		return
	} else if err != nil {
		h.internal(w, r, "ubah bahasa gagal", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) DeleteLanguage(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	if code == "" {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Kode bahasa tidak ditemukan.")
		return
	}
	if err := h.svc.DeleteLanguage(r.Context(), actor(r), code); errors.Is(err, ErrLanguageProtected) {
		httpx.Error(w, http.StatusConflict, "PROTECTED", "Bahasa dilindungi tidak dapat dihapus.")
		return
	} else if errors.Is(err, ErrInvalidSession) {
		httpx.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid.")
		return
	} else if err != nil {
		h.internal(w, r, "hapus bahasa gagal", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
