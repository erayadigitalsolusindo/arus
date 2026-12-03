package erapay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aciraba/internal/authz"
	"aciraba/internal/platform/db"
)

type ProvisioningClient struct {
	baseURL  string
	token    string
	keyToken string // token terpisah khusus penerbitan API key; kosong = fitur mati
	http     *http.Client
}

type remoteTenantLink struct {
	Linked         bool      `json:"linked"`
	TenantID       uuid.UUID `json:"tenant_id"`
	MerchantID     uuid.UUID `json:"merchant_id"`
	MerchantStatus string    `json:"merchant_status"`
	OwnerRole      string    `json:"owner_role"`
	Created        bool      `json:"created"`
}

type EcosystemStatus struct {
	Active         bool   `json:"active"`
	MerchantStatus string `json:"merchant_status,omitempty"`
	OwnerRole      string `json:"owner_role,omitempty"`
}

func NewProvisioningClient(baseURL, token string) *ProvisioningClient {
	baseURL, token = strings.TrimRight(strings.TrimSpace(baseURL), "/"), strings.TrimSpace(token)
	if baseURL == "" || token == "" {
		return nil
	}
	return &ProvisioningClient{baseURL: baseURL, token: token, http: &http.Client{Timeout: 12 * time.Second}}
}

// logRemote mencatat penolakan EraPay (status + potongan body, tanpa token) agar
// ErrUnavailable di sisi klien tetap bisa didiagnosis dari log server.
func logRemote(op string, resp *http.Response) {
	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	slog.Warn("erapay provisioning ditolak", "op", op, "status", resp.StatusCode, "body", string(snippet))
}

func (c *ProvisioningClient) Status(ctx context.Context, tenantID uuid.UUID) (remoteTenantLink, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/v1/integrations/arus/tenants/%s", c.baseURL, tenantID), nil)
	if err != nil {
		return remoteTenantLink{}, ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return remoteTenantLink{}, ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return remoteTenantLink{}, nil
	}
	if resp.StatusCode != http.StatusOK {
		logRemote("status", resp)
		return remoteTenantLink{}, ErrUnavailable
	}
	var link remoteTenantLink
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&link); err != nil {
		slog.Warn("erapay provisioning: body status tak terbaca", "err", err)
		return remoteTenantLink{}, ErrUnavailable
	}
	return link, nil
}

func (c *ProvisioningClient) Ensure(ctx context.Context, tenantID uuid.UUID, business, owner, email, phone string) (remoteTenantLink, error) {
	body, err := json.Marshal(map[string]any{
		"tenant_id": tenantID, "business_name": business, "owner_name": owner,
		"owner_email": email, "owner_phone": phone, "accepted_terms": true,
	})
	if err != nil {
		return remoteTenantLink{}, ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/integrations/arus/tenants", bytes.NewReader(body))
	if err != nil {
		return remoteTenantLink{}, ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		slog.Warn("erapay provisioning: koneksi gagal", "op", "ensure", "err", err)
		return remoteTenantLink{}, ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		if resp.StatusCode == http.StatusConflict {
			var envelope struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&envelope) == nil && envelope.Error.Code == "MERCHANT_LINK_AMBIGUOUS" {
				return remoteTenantLink{}, ErrEcosystemAmbiguous
			}
		}
		logRemote("ensure", resp)
		return remoteTenantLink{}, ErrUnavailable
	}
	var link remoteTenantLink
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&link); err != nil || !link.Linked || link.OwnerRole != "merchant_owner" {
		slog.Warn("erapay provisioning: respons ensure tak valid", "status", resp.StatusCode, "err", err,
			"linked", link.Linked, "owner_role", link.OwnerRole)
		return remoteTenantLink{}, ErrUnavailable
	}
	return link, nil
}

// SSO meminta URL masuk-sekali (berlaku 60 detik) ke dashboard EraPay untuk Owner tenant ini.
func (c *ProvisioningClient) SSO(ctx context.Context, tenantID uuid.UUID) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/v1/integrations/arus/tenants/%s/sso", c.baseURL, tenantID), nil)
	if err != nil {
		return "", ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", ErrEcosystemSSO
	}
	var out struct {
		URL string `json:"url"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out) != nil || out.URL == "" {
		logRemote("sso", resp)
		return "", ErrUnavailable
	}
	return out.URL, nil
}

func (s *Service) WithProvisioningToken(token string) *Service {
	s.provisioner = NewProvisioningClient(s.baseURL, token)
	return s
}

// WithKeyToken mengaktifkan penerbitan API key otomatis; butuh provisioning aktif.
func (s *Service) WithKeyToken(token string) *Service {
	if s.provisioner != nil {
		s.provisioner.keyToken = strings.TrimSpace(token)
	}
	return s
}

func (s *Service) EcosystemStatus(ctx context.Context, a authz.Actor) (EcosystemStatus, error) {
	if a.Impersonator != uuid.Nil {
		return EcosystemStatus{}, ErrImpersonating
	}
	return s.StatusForTenant(ctx, a.TenantID)
}

// StatusForTenant juga dipakai Platform Admin (otorisasi dilakukan pemanggil).
func (s *Service) StatusForTenant(ctx context.Context, tenant uuid.UUID) (EcosystemStatus, error) {
	if s.provisioner == nil {
		return EcosystemStatus{}, ErrEcosystemNotConfigured
	}
	link, err := s.provisioner.Status(ctx, tenant)
	if err != nil {
		return EcosystemStatus{}, err
	}
	return EcosystemStatus{
		Active:         link.Linked && link.OwnerRole == "merchant_owner",
		MerchantStatus: link.MerchantStatus,
		OwnerRole:      link.OwnerRole,
	}, nil
}

func (s *Service) ActivateEcosystem(ctx context.Context, a authz.Actor, acceptedTerms bool) (EcosystemStatus, error) {
	if a.Impersonator != uuid.Nil {
		return EcosystemStatus{}, ErrImpersonating
	}
	if !a.Perms.All {
		return EcosystemStatus{}, ErrEcosystemOwner
	}
	if !acceptedTerms {
		return EcosystemStatus{}, ErrEcosystemTerms
	}
	return s.activate(ctx, a.TenantID, a.UserID)
}

// ActivateForTenant: jalur Platform Admin (persetujuan syarat dikonfirmasi pemanggil). Pemilik = pengguna aktif
// tertua berperan sistem, sama dengan kolom "owner" di daftar tenant platform.
func (s *Service) ActivateForTenant(ctx context.Context, tenant uuid.UUID) (EcosystemStatus, error) {
	return s.activate(ctx, tenant, uuid.Nil)
}

func (s *Service) activate(ctx context.Context, tenant, user uuid.UUID) (EcosystemStatus, error) {
	if s.provisioner == nil {
		return EcosystemStatus{}, ErrEcosystemNotConfigured
	}
	var business, owner, email, phone string
	var verified bool
	err := db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT t.name, u.name, u.email, COALESCE(u.phone, ''), u.email_verified_at IS NOT NULL
			FROM tenants t JOIN users u ON u.tenant_id = t.id
			JOIN roles r ON r.tenant_id = u.tenant_id AND r.id = u.role_id
			WHERE t.id = $1 AND t.active AND u.active AND ($2 = u.id OR ($2 = '00000000-0000-0000-0000-000000000000'::uuid AND r.is_system))
			ORDER BY u.created_at LIMIT 1`, tenant, user).
			Scan(&business, &owner, &email, &phone, &verified)
	})
	if err != nil {
		return EcosystemStatus{}, err
	}
	if !verified {
		return EcosystemStatus{}, ErrEcosystemEmail
	}
	link, err := s.provisioner.Ensure(ctx, tenant, business, owner, email, phone)
	if err != nil {
		return EcosystemStatus{}, err
	}
	return EcosystemStatus{Active: true, MerchantStatus: link.MerchantStatus, OwnerRole: link.OwnerRole}, nil
}

// EcosystemLogin: hanya Owner (Perms.All), karena sesi EraPay yang dibuka berperan Merchant Owner.
func (s *Service) EcosystemLogin(ctx context.Context, a authz.Actor) (string, error) {
	if a.Impersonator != uuid.Nil {
		return "", ErrImpersonating
	}
	if !a.Perms.All {
		return "", ErrEcosystemOwner
	}
	if s.provisioner == nil {
		return "", ErrEcosystemNotConfigured
	}
	return s.provisioner.SSO(ctx, a.TenantID)
}

// ConfigForTenant: status key untuk Platform Admin (otorisasi oleh pemanggil).
func (s *Service) ConfigForTenant(ctx context.Context, tenant uuid.UUID) (Config, error) {
	return s.Config(ctx, authz.Actor{TenantID: tenant})
}

// SetPartnerPaymentForTenant menyalakan/mematikan PARTNER PAYMENT (otorisasi oleh pemanggil: Platform Admin). Butuh key terpasang.
func (s *Service) SetPartnerPaymentForTenant(ctx context.Context, tenant uuid.UUID, on bool) (Config, error) {
	err := db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE erapay_settings SET partner_payment = $2, updated_at = now() WHERE tenant_id = $1`, tenant, on)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotConfigured
		}
		return nil
	})
	if err != nil {
		return Config{}, err
	}
	return s.ConfigForTenant(ctx, tenant)
}

// IssueKey meminta ERAPAY menerbitkan API key pembayaran (tanpa payout) untuk tenant. Secret hanya ada di respons ini.
func (c *ProvisioningClient) IssueKey(ctx context.Context, tenantID uuid.UUID) (string, error) {
	if c.keyToken == "" {
		return "", ErrEcosystemNotConfigured
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/v1/integrations/arus/tenants/%s/api-key", c.baseURL, tenantID), nil)
	if err != nil {
		return "", ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+c.keyToken)
	resp, err := c.http.Do(req)
	if err != nil {
		slog.Warn("erapay provisioning: koneksi gagal", "op", "issue-key", "err", err)
		return "", ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		var envelope struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&envelope)
		switch {
		case resp.StatusCode == http.StatusNotFound:
			return "", ErrEcosystemSSO // belum tertaut: pakai pesan "tidak tersedia untuk akun ini"
		case envelope.Error.Code == "MERCHANT_NOT_APPROVED":
			return "", ErrMerchantNotApproved
		case envelope.Error.Code == "API_KEY_EXISTS":
			return "", ErrKeyExists
		}
		slog.Warn("erapay provisioning ditolak", "op", "issue-key", "status", resp.StatusCode, "code", envelope.Error.Code) // tanpa body: bisa memuat secret
		return "", ErrUnavailable
	}
	var out struct {
		Secret string `json:"secret"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out) != nil || out.Secret == "" {
		return "", ErrUnavailable
	}
	return out.Secret, nil
}

// Fees: tarif yang ditetapkan saat merchant disetujui (bps: 100 = 1%; fixed: rupiah bulat).
// Aturan transaksi kecil: transaksi <= FlatUpTo dikenai MDR flat FlatFee (0/0 = tidak dipakai).
type Fees struct {
	MDRBPS        int   `json:"mdr_bps"`
	PlatformBPS   int   `json:"platform_bps"`
	MDRFixed      int64 `json:"mdr_fixed"`
	PlatformFixed int64 `json:"platform_fixed"`
	MDRFlatUpTo   int64 `json:"mdr_flat_up_to"`
	MDRFlatFee    int64 `json:"mdr_flat_fee"`
}

// Approve meminta ERAPAY menyetujui merchant tertaut (cek email/KYC dilewati ERAPAY untuk jalur ini).
func (c *ProvisioningClient) Approve(ctx context.Context, tenantID uuid.UUID, f Fees, adminName string) error {
	if c.keyToken == "" {
		return ErrEcosystemNotConfigured
	}
	body, _ := json.Marshal(struct {
		Fees
		Admin string `json:"admin"`
	}{f, adminName})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/v1/integrations/arus/tenants/%s/approve", c.baseURL, tenantID), bytes.NewReader(body))
	if err != nil {
		return ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+c.keyToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		slog.Warn("erapay provisioning: koneksi gagal", "op", "approve", "err", err)
		return ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&envelope)
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrEcosystemSSO
	case envelope.Error.Code == "INVALID_STATE":
		return ErrMerchantState
	case envelope.Error.Code == "VALIDATION_ERROR":
		return ErrBadFees
	}
	logRemote("approve", resp)
	return ErrUnavailable
}

// IssueKeyForTenant: jalur Platform Admin (otorisasi + verifikasi ulang 2FA oleh pemanggil). Key diterbitkan ERAPAY lalu
// langsung dipasang untuk tenant; tidak pernah dikembalikan ke pemanggil. fees != nil: merchant yang belum disetujui
// disetujui dulu dengan tarif itu (ACC dari platform); sudah disetujui = langkah ini dilewati.
// shortcut: bila pemasangan gagal setelah key terbit, key itu tertinggal di ERAPAY (retry dijawab ErrKeyExists); cabut dari dashboard ERAPAY.
func (s *Service) IssueKeyForTenant(ctx context.Context, tenant uuid.UUID, adminName string, fees *Fees) (Config, error) {
	if s.provisioner == nil {
		return Config{}, ErrEcosystemNotConfigured
	}
	if fees != nil {
		link, err := s.provisioner.Status(ctx, tenant)
		if err != nil {
			return Config{}, err
		}
		if link.MerchantStatus != "approved" {
			if err := s.provisioner.Approve(ctx, tenant, *fees, adminName); err != nil {
				return Config{}, err
			}
		}
	}
	secret, err := s.provisioner.IssueKey(ctx, tenant)
	if err != nil {
		return Config{}, err
	}
	return s.SaveKeyForTenant(ctx, tenant, adminName, secret)
}

// QRISGateInfo = kartu "QRIS toko": tampil hanya bila Active (jalur pembayaran tenant sekarang ke QRISGate EraPay).
type QRISGateInfo struct {
	Active      bool   `json:"active"`
	HasQRIS     bool   `json:"has_qris"`
	QRISName    string `json:"qris_name,omitempty"`
	QRISPayload string `json:"qris_payload,omitempty"`
	// ListenerSeenAt: denyut terakhir app EraPay Listener di HP toko (nil = belum pernah).
	ListenerSeenAt *time.Time `json:"listener_seen_at"`
}

// QRISGate membaca status QRIS statis tenant dan apakah jalurnya ke QRISGate (GET, token key).
func (c *ProvisioningClient) QRISGate(ctx context.Context, tenantID uuid.UUID) (QRISGateInfo, error) {
	var out QRISGateInfo
	status, err := c.tenantDo(ctx, http.MethodGet, tenantID, "/qrisgate", nil, &out)
	if err != nil {
		return QRISGateInfo{}, err
	}
	if status == http.StatusNotFound {
		return QRISGateInfo{}, ErrEcosystemSSO // belum tertaut ke EraPay
	}
	return out, nil
}

// MerchantFees membaca tarif MDR merchant di EraPay (GET .../fees, token key). found=false bila endpoint/merchant belum ada.
func (c *ProvisioningClient) MerchantFees(ctx context.Context, tenantID uuid.UUID) (f Fees, found bool, err error) {
	status, err := c.tenantDo(ctx, http.MethodGet, tenantID, "/fees", nil, &f)
	if err != nil {
		return Fees{}, false, err
	}
	return f, status == http.StatusOK, nil
}

// SaveQRISGateQRIS mengganti QRIS statis tenant di EraPay (divalidasi di sana). Mengembalikan nama merchant di QRIS.
func (c *ProvisioningClient) SaveQRISGateQRIS(ctx context.Context, tenantID uuid.UUID, payload string) (string, error) {
	body, _ := json.Marshal(map[string]string{"payload": payload})
	var out struct {
		Name string `json:"qris_name"`
	}
	status, err := c.tenantDo(ctx, http.MethodPut, tenantID, "/qrisgate/qris", body, &out)
	switch {
	case err != nil:
		return "", err
	case status == http.StatusNotFound:
		return "", ErrEcosystemSSO
	case status == http.StatusUnprocessableEntity:
		return "", ErrQRISInvalid
	}
	return out.Name, nil
}

// EnableQRISGate menyalakan gateway qrisgate + mengarahkan jalur pembayaran merchant ke sana (idempoten, token key).
func (c *ProvisioningClient) EnableQRISGate(ctx context.Context, tenantID uuid.UUID) error {
	var out struct {
		Active bool `json:"active"`
	}
	status, err := c.tenantDo(ctx, http.MethodPost, tenantID, "/qrisgate/enable", nil, &out)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return ErrEcosystemSSO
	case status != http.StatusOK || !out.Active:
		return ErrUnavailable // 422: QRISGate belum bisa disiapkan untuk akun ini
	}
	return nil
}

// EnableQRISGateForTenant: jalur Platform Admin (otorisasi oleh pemanggil).
func (s *Service) EnableQRISGateForTenant(ctx context.Context, tenant uuid.UUID) error {
	if s.provisioner == nil {
		return ErrEcosystemNotConfigured
	}
	return s.provisioner.EnableQRISGate(ctx, tenant)
}

// tenantDo mengirim permintaan (token key) ke /v1/integrations/arus/tenants/{id}{path}; 200 diurai ke out, 404 dan 422
// dikembalikan sebagai status agar pemanggil memberi arti. Isi QRIS tidak dicatat di log.
func (c *ProvisioningClient) tenantDo(ctx context.Context, method string, tenantID uuid.UUID, path string, body []byte, out any) (int, error) {
	if c.keyToken == "" {
		return 0, ErrEcosystemNotConfigured
	}
	req, err := http.NewRequestWithContext(ctx, method, fmt.Sprintf("%s/v1/integrations/arus/tenants/%s%s", c.baseURL, tenantID, path), bytes.NewReader(body))
	if err != nil {
		return 0, ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+c.keyToken)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		slog.Warn("erapay provisioning: koneksi gagal", "op", "tenant", "err", err)
		return 0, ErrUnavailable
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		if json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(out) != nil {
			return 0, ErrUnavailable
		}
	case http.StatusNotFound, http.StatusUnprocessableEntity:
	default:
		slog.Warn("erapay provisioning ditolak", "op", "tenant", "status", resp.StatusCode) // tanpa body
		return 0, ErrUnavailable
	}
	return resp.StatusCode, nil
}

// RegisterWebhook mendaftarkan URL penerima webhook merchant di EraPay (idempoten; panggilan ulang memutar rahasia).
// Mengembalikan rahasia whsec_… (jangan dicatat di log).
func (c *ProvisioningClient) RegisterWebhook(ctx context.Context, tenantID uuid.UUID, hookURL string) (string, error) {
	body, _ := json.Marshal(map[string]string{"url": hookURL})
	var out struct {
		Secret string `json:"secret"`
	}
	status, err := c.tenantDo(ctx, http.MethodPost, tenantID, "/webhook-endpoint", body, &out)
	switch {
	case err != nil:
		return "", err
	case status == http.StatusNotFound:
		return "", ErrEcosystemSSO
	case status != http.StatusOK || out.Secret == "":
		return "", ErrUnavailable
	}
	return out.Secret, nil
}

// WithAPIBase memasang alamat publik API ARUS (tanpa slash akhir) untuk membentuk URL webhook yang didaftarkan di EraPay.
func (s *Service) WithAPIBase(u string) *Service {
	s.apiBase = strings.TrimRight(strings.TrimSpace(u), "/")
	return s
}

// RegisterWebhookForTenant: jalur Platform Admin. Mendaftarkan endpoint di EraPay lalu langsung menyimpan rahasianya;
// rahasia tidak pernah keluar dari server. Butuh API key tenant terpasang.
// shortcut: bila penyimpanan gagal setelah EraPay memutar rahasia, rahasia lama di ARUS sudah tidak cocok; ulangi langkah ini.
func (s *Service) RegisterWebhookForTenant(ctx context.Context, tenant uuid.UUID) (Config, error) {
	if s.provisioner == nil || s.apiBase == "" {
		return Config{}, ErrEcosystemNotConfigured
	}
	secret, err := s.provisioner.RegisterWebhook(ctx, tenant, s.apiBase+"/webhooks/erapay/"+tenant.String())
	if err != nil {
		return Config{}, err
	}
	return s.SaveWebhookSecretForTenant(ctx, tenant, secret)
}

// ListenerLink meminta tautan erapaylistener://setup (memuat rahasia; jangan dicatat di log) untuk tenant.
func (c *ProvisioningClient) ListenerLink(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var out struct {
		Link string `json:"link"`
	}
	status, err := c.tenantDo(ctx, http.MethodPost, tenantID, "/listener-setup", nil, &out)
	switch {
	case err != nil:
		return "", err
	case status == http.StatusNotFound:
		return "", ErrEcosystemSSO
	case status != http.StatusOK || out.Link == "":
		return "", ErrUnavailable // 422: QRISGate belum bisa disiapkan untuk akun ini
	}
	return out.Link, nil
}

// ListenerLink: hanya Owner (tautan memuat rahasia penerima pembayaran).
func (s *Service) ListenerLink(ctx context.Context, a authz.Actor) (string, error) {
	if a.Impersonator != uuid.Nil {
		return "", ErrImpersonating
	}
	if !a.Perms.All {
		return "", ErrEcosystemOwner
	}
	if s.provisioner == nil {
		return "", ErrEcosystemNotConfigured
	}
	return s.provisioner.ListenerLink(ctx, a.TenantID)
}

// QRISGate: kartu QRIS toko. Hanya Owner yang melihatnya; bagi yang lain, belum tertaut, atau EraPay tak terjangkau
// jawabannya "tidak aktif" supaya kartu tersembunyi tanpa galat di pengaturan.
func (s *Service) QRISGate(ctx context.Context, a authz.Actor) QRISGateInfo {
	if a.Impersonator != uuid.Nil || !a.Perms.All || s.provisioner == nil {
		return QRISGateInfo{}
	}
	info, err := s.provisioner.QRISGate(ctx, a.TenantID)
	if err != nil {
		return QRISGateInfo{}
	}
	return info
}

// SaveQRISGateQRIS: hanya Owner; QRIS menentukan ke rekening mana uang pelanggan masuk.
func (s *Service) SaveQRISGateQRIS(ctx context.Context, a authz.Actor, payload string) (string, error) {
	if a.Impersonator != uuid.Nil {
		return "", ErrImpersonating
	}
	if !a.Perms.All {
		return "", ErrEcosystemOwner
	}
	if s.provisioner == nil {
		return "", ErrEcosystemNotConfigured
	}
	return s.provisioner.SaveQRISGateQRIS(ctx, a.TenantID, strings.TrimSpace(payload))
}
