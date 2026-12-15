package main

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"aciraba/internal/ai"
	"aciraba/internal/approval"
	"aciraba/internal/audit"
	"aciraba/internal/auth"
	"aciraba/internal/authz"
	"aciraba/internal/backup"
	"aciraba/internal/catalog"
	"aciraba/internal/consign"
	"aciraba/internal/dangerzone"
	"aciraba/internal/dashboard"
	"aciraba/internal/erapay"
	"aciraba/internal/extapi"
	"aciraba/internal/iam"
	"aciraba/internal/ias"
	"aciraba/internal/item"
	"aciraba/internal/live"
	"aciraba/internal/member"
	"aciraba/internal/onboarding"
	"aciraba/internal/outlet"
	"aciraba/internal/payable"
	"aciraba/internal/paymentmethod"
	"aciraba/internal/pharmext"
	"aciraba/internal/plan"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/background"
	"aciraba/internal/platform/config"
	"aciraba/internal/platform/httpx"
	"aciraba/internal/platform/mailer"
	"aciraba/internal/platform/storage"
	"aciraba/internal/platformadmin"
	"aciraba/internal/posshortcut"
	"aciraba/internal/profile"
	"aciraba/internal/purchasing"
	"aciraba/internal/push"
	"aciraba/internal/receivable"
	reports_debt "aciraba/internal/reports/debt"
	reports_purchases "aciraba/internal/reports/purchases"
	reports_returns "aciraba/internal/reports/returns"
	reports_sales "aciraba/internal/reports/sales"
	reports_stock "aciraba/internal/reports/stock"
	"aciraba/internal/sales"
	"aciraba/internal/shift"
	"aciraba/internal/stock"
	"aciraba/internal/storefront"
	"aciraba/internal/subscription"
	"aciraba/internal/usermfa"
	"aciraba/internal/voucher"
	"aciraba/internal/wallet"
	"aciraba/internal/webhook"
)

// appDeps = infrastruktur bersama yang dirakit main() lalu diteruskan ke semua modul.
type appDeps struct {
	Cfg    config.Config
	Log    *slog.Logger
	Pool   *pgxpool.Pool
	Ctx    context.Context // umur proses: menghentikan langganan realtime saat shutdown
	Redis  *redis.Client
	Mailer mailer.Mailer
	Jobs   *background.Runner
}

// mountModules merakit tiap modul (layanan + handler) dan memasang rutenya. Modul baru = satu blok di sini.
// Urutan: authz (izin) → audit → modul yang memakainya.
func mountModules(r chi.Router, d appDeps) error {
	tokens := pauth.NewTokenIssuer(d.Cfg.JWTSecret)
	sessions := pauth.NewSessions(d.Redis)
	perms := authz.NewResolver(d.Pool)

	liveHub := live.NewHub(d.Redis, d.Log)
	presence := live.NewPresence(d.Redis)
	perms.WithPresence(presence.Touch)
	go liveHub.Run(d.Ctx)

	approvalSvc := approval.NewService(d.Pool, d.Redis, d.Cfg.JWTSecret)
	userTOTP, err := pauth.NewUserTOTPBox(d.Cfg.JWTSecret)
	if err != nil {
		return err
	}
	userMFA := usermfa.New(d.Pool, userTOTP, sessions)
	// Satu klien Eraya dipakai login SSO dan pembuatan akun SSO dari halaman pengguna.
	eraya := auth.NewEraya(d.Cfg.ErayaIssuer, d.Cfg.ErayaClientID, d.Cfg.ErayaClientSecret).WithProvisi(d.Cfg.ErayaProvisionToken)
	authSvc := auth.NewService(auth.Deps{
		Pool: d.Pool, Tokens: tokens, Sessions: sessions, OneTime: pauth.NewOneTime(d.Redis), Perms: perms,
		Mailer: d.Mailer, Jobs: d.Jobs, BaseURL: d.Cfg.AppBaseURL, Approvals: approvalSvc,
		Google: auth.NewGoogleVerifierWith(d.Cfg.GoogleClientIDs, domainGoogleIDs(d.Pool)), MFA: userMFA,
		Eraya: eraya,
	})
	auth.NewHandler(auth.HandlerDeps{
		Service: authSvc, Log: d.Log, Redis: d.Redis,
		Lockout:    auth.NewLockout(d.Redis, auth.NewPolicyLoader(d.Pool, d.Log)),
		RateLimits: auth.NewRateLimitLoader(d.Pool, d.Log), Captcha: httpx.NewTurnstile(d.Cfg.TurnstileSecret),
		Tokens: tokens, Perms: perms, Presence: presence, Origins: d.Cfg.CORSOrigins, OriginOK: domainOriginOK(d.Pool), SecureCookie: !d.Cfg.IsDev(),
	}).Routes(r)

	uploads, err := storage.NewLocal(d.Cfg.UploadDir)
	if err != nil {
		return err
	}

	// Platform Admin (operator ACIRABA): token & cookie terpisah; lockout login memakai kebijakan yang sama.
	totpBox, err := pauth.NewTOTPBox(d.Cfg.JWTSecret)
	if err != nil {
		return err
	}
	extStore, err := extapi.NewStore(d.Pool, d.Cfg.JWTSecret)
	if err != nil {
		return err
	}
	extCatalog := extapi.NewCatalogBuilder(r) // dibaca malas (saat dokumentasi dibuka), setelah semua rute terpasang
	platformSvc := platformadmin.NewService(platformadmin.Deps{
		Pool: d.Pool, Tokens: tokens, PTokens: pauth.NewPlatformTokenIssuer(d.Cfg.JWTSecret), Sessions: sessions,
		OneTime: pauth.NewOneTime(d.Redis), TOTP: totpBox, Perms: perms, SetupToken: d.Cfg.PlatformSetupToken,
		DomainTarget: d.Cfg.DomainTarget, Files: uploads, Approvals: approvalSvc,
	})
	go platformSvc.RunTenantPurger(d.Ctx, d.Log)
	perms.WithPlatform(platformSvc) // menerima token "masuk sebagai" (hanya-baca) milik Platform Admin
	storefrontSvc := storefront.NewService(d.Pool)
	if err := storefrontSvc.SeedTemplates(d.Ctx); err != nil {
		return err
	}
	backupSvc, err := backup.NewService(d.Pool, d.Redis, d.Cfg.JWTSecret, d.Cfg.OwnerDatabaseURL, d.Cfg.UploadDir, d.Cfg.AppBaseURL, d.Log)
	if err != nil {
		return err
	}
	go backupSvc.Scheduler(d.Ctx)
	platformHandler := platformadmin.NewHandler(platformadmin.HandlerDeps{
		Service: platformSvc, Log: d.Log, Redis: d.Redis,
		Lockout: auth.NewLockout(d.Redis, auth.NewPolicyLoader(d.Pool, d.Log)),
		Origins: d.Cfg.CORSOrigins, SecureCookie: !d.Cfg.IsDev(),
		APK: uploads, Ext: extStore, ExtCatalog: extCatalog, Storefront: storefrontSvc, Backup: backupSvc,
		Live: liveHub, Presence: presence, Captcha: httpx.NewTurnstile(d.Cfg.TurnstileSecret), Auth: authSvc,
	})
	platformHandler.Routes(r)
	// API eksternal bertanda tangan HMAC (/ext/v1/*) meneruskan ke router yang sama; portal dokumentasi publik.
	extapi.NewGateway(extStore, d.Redis, tokens, r, d.Log).Mount(r)
	extapi.NewDocsHandler(extStore, extCatalog, d.Redis, d.Log).Routes(r)
	// Webhook stok: peristiwa arus keluar dari trigger DB, dikirim ke URL tenant di latar belakang.
	whStore, err := webhook.NewStore(d.Pool, d.Cfg.JWTSecret)
	if err != nil {
		return err
	}
	go webhook.NewDispatcher(whStore, d.Log).Run(d.Ctx)
	webhook.NewHandler(whStore, perms, tokens, d.Log).Routes(r)

	iam.NewHandler(iam.NewService(d.Pool, perms, sessions).WithSSO(eraya), perms, tokens, d.Log).WithMFA(userMFA).Routes(r)
	outlet.NewHandler(outlet.NewService(d.Pool, perms), perms, tokens, d.Log).Routes(r)
	audit.NewHandler(audit.NewService(d.Pool), perms, tokens, d.Log).Routes(r)
	catalogSvc, itemSvc, memberSvc := catalog.NewService(d.Pool), item.NewService(d.Pool, uploads), member.NewService(d.Pool, uploads)
	catalog.NewHandler(catalogSvc, perms, tokens, d.Log).Routes(r)
	item.NewHandler(itemSvc, perms, tokens, d.Log).Routes(r)
	member.NewHandler(memberSvc, perms, tokens, d.Log).Routes(r)
	profile.NewHandler(profile.NewService(d.Pool, uploads, sessions, perms), perms, tokens, d.Redis, userMFA, d.Log).Routes(r)
	stock.NewHandler(stock.NewService(d.Pool), perms, tokens, d.Log).Routes(r)
	// Modul pharmext (paket SIMRS): lot/FEFO + pengeluaran stok ber-idempotensi + kotak masuk resep. Tenant tanpa simrs_tenant = 404.
	pharmext.DaftarBucket()
	resepHub := pharmext.NewNotifyHub(d.Redis, d.Log)
	go resepHub.Run(d.Ctx)
	(&pharmext.Handler{Pool: d.Pool, Perms: perms, Tokens: tokens, Log: d.Log, Notify: resepHub}).Routes(r)
	approval.NewHandler(approvalSvc, perms, tokens, d.Log).Routes(r)
	pmSvc := paymentmethod.NewService(d.Pool)
	eraSvc, err := erapay.NewService(d.Pool, d.Cfg.EraPayBaseURL, d.Cfg.JWTSecret, !d.Cfg.IsDev(), pmSvc)
	if err != nil {
		return err
	}
	eraSvc.WithProvisioningToken(d.Cfg.EraPayProvisionToken).WithKeyToken(d.Cfg.EraPayKeyToken).WithAPIBase(d.Cfg.APIBaseURL)
	platformHandler.ERAPay = eraSvc // rute platform sudah terpasang; handler membaca field ini saat request
	// Push FCM: tanpa FCM_PROJECT_ID + FCM_SERVICE_ACCOUNT_FILE pendaftaran token tetap diterima tetapi tidak ada yang dikirim.
	fcm, err := push.NewFCM(d.Cfg.FCMProjectID, d.Cfg.FCMServiceAccountFile)
	if err != nil {
		return err
	}
	var pushSender push.Sender
	if fcm != nil {
		pushSender = fcm
	} else {
		d.Log.Info("push FCM mati (FCM_PROJECT_ID / FCM_SERVICE_ACCOUNT_FILE belum diisi)")
	}
	pushSvc := push.NewService(d.Pool, pushSender, d.Log)
	eraSvc.WithPaidNotifier(pushSvc)
	platformHandler.Push = pushSvc
	push.NewHandler(pushSvc, perms, tokens, d.Log).Routes(r)
	salesSvc := sales.NewService(d.Pool, approvalSvc).WithShiftGuard(shift.Guard).WithPlanGuard(plan.ConsumeTx).WithPayVerifier(eraSvc)
	salesH := sales.NewHandler(salesSvc, perms, tokens, d.Log).WithNotifier(liveHub.Notify)
	live.NewHandler(live.NewService(d.Pool), liveHub, perms, tokens, d.Log).Routes(r)
	salesH.Routes(r)
	salesH.ReturnRoutes(r)
	receivableSvc := receivable.NewService(d.Pool)
	receivable.NewHandler(receivableSvc, perms, tokens, d.Log).Routes(r)
	posshortcut.NewHandler(posshortcut.NewService(d.Pool), perms, tokens, d.Log).Routes(r)
	voucherSvc := voucher.NewService(d.Pool)
	voucher.NewHandler(voucherSvc, perms, tokens, d.Log).Routes(r)
	storefront.NewHandler(storefrontSvc, perms, tokens, d.Redis, uploads, d.Log).WithDomainTarget(d.Cfg.DomainTarget).Routes(r)
	paymentmethod.NewHandler(pmSvc, perms, tokens, d.Log).Routes(r)
	erapay.NewHandler(eraSvc, perms, tokens, d.Log).Routes(r)
	dangerzone.NewHandler(dangerzone.NewService(d.Pool, eraSvc), perms, tokens, d.Redis, d.Log).Routes(r)
	subSvc := subscription.NewService(d.Pool, d.Cfg.EraPayBaseURL, d.Cfg.EraPayPlatformKey)
	subscription.NewHandler(subSvc, perms, tokens, d.Log).Routes(r)
	purchaseH := purchasing.NewHandler(purchasing.NewService(d.Pool), perms, tokens, d.Log)
	purchaseH.Routes(r)
	purchaseH.ReturnRoutes(r)
	payableSvc := payable.NewService(d.Pool)
	payable.NewHandler(payableSvc, perms, tokens, d.Log).Routes(r)
	dashboard.NewHandler(dashboard.NewService(d.Pool, receivableSvc, payableSvc), perms, tokens, d.Log).Routes(r)
	wallet.NewHandler(wallet.NewService(d.Pool), perms, tokens, d.Log).Routes(r)
	consign.NewHandler(consign.NewService(d.Pool), perms, tokens, d.Log).Routes(r)
	iasSvc, err := ias.NewService(d.Ctx, d.Pool, d.Cfg.IASBaseURL, d.Cfg.JWTSecret, d.Log)
	if err != nil {
		return err
	}
	go iasSvc.RunScheduler(d.Ctx)
	ias.NewHandler(iasSvc, perms, tokens, d.Log).Routes(r)
	shiftSvc := shift.NewService(d.Pool, approvalSvc)
	shift.NewHandler(shiftSvc, perms, tokens, d.Log).Routes(r)
	onboarding.NewHandler(onboarding.NewService(d.Pool), perms, tokens, d.Log).Routes(r)
	reportsSalesSvc := reports_sales.NewService(d.Pool)
	reports_sales.NewHandler(reportsSalesSvc, perms, tokens, d.Log).Routes(r)
	reports_stock.NewHandler(reports_stock.NewService(d.Pool), perms, tokens, d.Log).Routes(r)
	reports_purchases.NewHandler(reports_purchases.NewService(d.Pool), perms, tokens, d.Log).Routes(r)
	reports_returns.NewHandler(reports_returns.NewService(d.Pool), perms, tokens, d.Log).Routes(r)
	reports_debt.NewHandler(reports_debt.NewService(d.Pool), perms, tokens, d.Log).Routes(r)
	aiSvc, err := ai.NewService(d.Pool, d.Redis, d.Cfg.JWTSecret, ai.Free{Key: d.Cfg.AIPlatformKey, Limit: d.Cfg.AIFreeDailyLimit}, d.Log)
	if err != nil {
		return err
	}
	aiSvc.WithAPIBase(d.Cfg.APIBaseURL).WithActions(approvalSvc).WithMFA(userMFA).WithMasters(ai.Masters{Items: itemSvc, Members: memberSvc, Catalog: catalogSvc, Vouchers: voucherSvc, Storefront: storefrontSvc})
	histKey := d.Cfg.AIHistoryKey
	if histKey == "" {
		histKey = d.Cfg.JWTSecret
	}
	if _, err := aiSvc.WithHistory(histKey); err != nil {
		return err
	}
	platformHandler.AI = aiSvc // uji aturan HalloArus dari panel platform (dipasang setelah layanan AI ada; dipakai saat request)
	ai.NewHandler(aiSvc, perms, tokens, d.Log).Routes(r)
	ai.NewMCPHandler(aiSvc, perms, tokens, d.Redis, d.Log, d.Cfg.APIBaseURL, d.Cfg.AppBaseURL).Routes(r)
	if d.Cfg.EraPayReconcile {
		go subscription.NewReconciler(subSvc, d.Log).Run(d.Ctx) // aktivasi paket dari pembayaran QRIS yang lunas

		go sales.NewEraPayReconciler(salesSvc, d.Pool, d.Log).Run(d.Ctx) // verifikasi nota paksa ke EraPay; berhenti saat shutdown
	}
	return nil
}

// domainGoogleIDs membaca client ID Google milik domain kustom aktif (audience tambahan untuk verifikasi ID token).
func domainGoogleIDs(pool *pgxpool.Pool) auth.AudienceSource {
	return func(ctx context.Context) ([]string, error) {
		rows, err := pool.Query(ctx, `SELECT public_google_client_ids()`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			out = append(out, id)
		}
		return out, rows.Err()
	}
}

// domainOriginOK menerima Origin https://<host> bila host adalah domain kustom aktif milik tenant aktif (hasil di-cache
// semenit). Perlu agar refresh/logout di domain white label lolos CSRFGuard tanpa menambah CORS_ORIGINS per klien.
func domainOriginOK(pool *pgxpool.Pool) func(ctx context.Context, origin string) bool {
	type entry struct {
		ok bool
		at time.Time
	}
	var (
		mu    sync.Mutex
		cache = map[string]entry{}
	)
	return func(ctx context.Context, origin string) bool {
		host, found := strings.CutPrefix(origin, "https://")
		if !found || host == "" || strings.ContainsAny(host, "/:?#@ ") || len(host) > 253 {
			return false
		}
		host = strings.ToLower(host)
		mu.Lock()
		if e, hit := cache[host]; hit && time.Since(e.at) < time.Minute {
			mu.Unlock()
			return e.ok
		}
		mu.Unlock()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM public_domain_lookup($1)`, host).Scan(&n); err != nil {
			return false
		}
		mu.Lock()
		if len(cache) > 1000 {
			clear(cache)
		}
		cache[host] = entry{ok: n > 0, at: time.Now()}
		mu.Unlock()
		return n > 0
	}
}
