// Klien API Platform Admin. Semua lewat token platform (papi); tidak pernah memakai token tenant.
import type { AuthResponse } from '#lib/api/client.ts';
import { papi, papiUpload } from './session.svelte.ts';

export type TenantRow = {
  id: string;
  code: string;
  name: string;
  active: boolean;
  created_at: string;
  outlet_count: number;
  user_count: number;
  last_login_at: string | null;
  owner_email: string;
  plan_id: string;
  plan_name: string;
  plan_expires_at: string | null;
  tenant_type: string;
  location: string;
};
export type TenantFilter = { status?: string; plan?: string; login?: string; from?: string; to?: string; type?: string; location?: string };
export type BulkTenantItem = { business_name: string; email: string; owner_name?: string; outlet_name?: string; phone?: string };
export type BulkTenantResult = { row: number; email: string; ok: boolean; tenant_id?: string; error?: string };
export type TenantPage = { items: TenantRow[]; total: number; limit: number; offset: number };

export type OutletRow = { id: string; code: string; name: string; active: boolean };
export type UserRow = {
  id: string;
  name: string;
  email: string;
  active: boolean;
  role_name: string;
  last_login_at: string | null;
  email_verified: boolean;
  created_at: string;
};
export type TenantDetail = { id: string; code: string; name: string; active: boolean; created_at: string; sale_edit_window_days: number; tenant_type: string; location: string; outlets: OutletRow[]; users: UserRow[] };

export type DeleteSchedule = { delete_at: string; requested_at: string; due: boolean };

export type AdminRow = { id: string; email: string; name: string; active: boolean; mfa_enabled: boolean; last_login_at: string | null; created_at: string; role_id: string | null; role_name: string; tenant_count: number | null };

export type PlatformModuleDef = { id: string; actions: string[] };
export type PlatformRole = { id: string; name: string; permissions: Record<string, string[] | true>; is_system: boolean; admin_count: number };

export type TenantAuditItem = {
  id: number;
  actor_name: string;
  action: string;
  entity: string;
  entity_id: string;
  details: Record<string, unknown>;
  ip: string;
  created_at: string;
};

export type PlatformAuditItem = {
  id: number;
  admin_id: string | null;
  admin_name: string;
  action: string;
  tenant_id: string | null;
  tenant_name: string;
  details: Record<string, unknown>;
  ip: string;
  created_at: string;
};

export type LanguageRow = {
  code: string;
  name: string;
  short: string;
  intl: string;
  protected: boolean;
  active: boolean;
  sort_order: number;
  created_at: string;
};

export type LiveSale = { id: string; created_at: string; doc_no: string; tenant_id: string; tenant_name: string; outlet_name: string; cashier: string; line_count: number; total: string };
export type LiveFeed = { items: LiveSale[]; next_at?: string; next_id?: string };
export type LivePerson = { tenant_id: string; tenant_name: string; user_id: string; user_name: string; seen_at: string; last_sale_at: string | null; selling: boolean };
export type LiveSummary = { since: string; sales_count: number; sales_total: string; tenant_count: number; online: LivePerson[] };

const json = (v: unknown) => JSON.stringify(v);

export type ExtCredential = {
  id: string;
  tenant_id: string;
  tenant_name: string;
  user_id: string;
  user_name: string;
  outlet_id: string;
  outlet_name: string;
  label: string;
  key_id: string;
  ip_allowlist: string[];
  rate_limit_min: number;
  active: boolean;
  expires_at: string | null;
  last_used_at: string | null;
  last_used_ip: string | null;
  rotating: boolean;
  created_at: string;
};
// bps: 100 = 1%; fixed dalam rupiah bulat; flat: transaksi <= flat_up_to dikenai MDR flat flat_fee.
export type ErapayFees = { mdr_bps: number; platform_bps: number; mdr_fixed: number; platform_fixed: number; mdr_flat_up_to: number; mdr_flat_fee: number };
export type ExtCreated = { id: string; key_id: string; secret: string };
export type ExtActors = { users: { id: string; name: string; email: string; role: string }[]; outlets: { id: string; name: string }[] };
export type ExtBrand = {
  id: string;
  slug: string;
  domain: string | null;
  is_default: boolean;
  active: boolean;
  name: string;
  tagline: string;
  logo_url: string;
  accent: string;
  support_email: string;
  support_url: string;
  footer: string;
  base_url: string;
  hidden_modules: string[];
  sandbox_note: string;
};
export type ExtBrandInput = Omit<ExtBrand, 'id'>;
export type ExtGroup = { id: string; title: string; count: number };

export type PlanRow = {
  id: string;
  code: string;
  name: string;
  description: string;
  price: string;
  duration_days: number | null;
  max_tx_per_day: number | null;
  max_users: number | null;
  /** Barang aktif; null = tanpa batas. */
  max_items: number | null;
  is_default: boolean;
  self_service: boolean;
  active: boolean;
  sort_order: number;
  /** Modul izin yang boleh dipakai paket; null = semua modul. */
  modules: string[] | null;
  /** Poin keunggulan bebas untuk kartu paket. */
  highlights: string[];
};
export type PlanInput = Omit<PlanRow, 'id' | 'is_default' | 'code'>;
export type TenantPlan = {
  effective: { plan_id: string; code: string; name: string; max_tx_per_day: number | null; max_users: number | null; max_items: number | null; expires_at: string | null; is_default: boolean };
  subscription: { plan_id: string; expires_at: string | null; expired: boolean; override_max_tx_per_day: number | null; override_max_users: number | null; override_max_items: number | null; note: string } | null;
  usage: { tx_today: number; users: number; items: number };
};
export type TenantPlanInput = { plan_id: string | null; expires_at: string | null; override_max_tx_per_day: number | null; override_max_users: number | null; override_max_items: number | null; note: string };

/** Kebijakan HalloArus (null pada pengecualian tenant = ikut aturan global). */
export type AiPolicyValues = {
  enabled: boolean | null;
  domains: string[] | null;
  allow_write: boolean | null;
  allow_cost: boolean | null;
  allow_byok: boolean | null;
  allow_custom: boolean | null;
  allow_images: boolean | null;
  allow_history: boolean | null;
  allow_mcp: boolean | null;
  free_enabled: boolean | null;
  free_daily_limit: number | null;
  free_model: string | null;
  chat_limit: number | null;
  max_range_days: number | null;
  topic_strict: boolean | null;
};
export type AiPolicyRow = AiPolicyValues & { tenant_id: string | null; tenant_code?: string; tenant_name?: string; note: string; updated_at: string };
export type AiProvider = { configured: boolean; base_url: string; model: string; key_hint: string; updated_at: string; author: string };
export type AiPolicies = { global: AiPolicyRow; tenants: AiPolicyRow[]; domains: string[]; domain_tools: Record<string, string[]>; free_models: string[] };
export type AiRuleTest = { reply: string; model: string; elapsed_ms: number; rules_chars: number; input_tokens: number; output_tokens: number };

export type AiRuleVersion = { version: number; body: string; created_at: string; author: string };
export type AiRuleTenant = { tenant_id: string; tenant_code: string; tenant_name: string; version: number; size: number; updated_at: string };

export type ApkInfo = { available: boolean; size?: number; version?: string; sha256?: string; uploaded_at?: string };

export type MobileDevice = {
  id: string; tenant_id: string; tenant_name: string; user_id: string; user_name: string; device_id: string;
  model: string; os: string; app_version: string; app_build: number; last_ip: string;
  first_seen: string; last_seen: string; revoked_at: string | null;
};
/** version: undefined = semua; '' = aplikasi lama tanpa versi. */
export type MobileDeviceFilter = { tenant_id?: string; q?: string; status?: string; seen?: string; version?: string };
export type MobileDevicePage = { items: MobileDevice[]; next_at?: string; next_id?: string };
export type MobileVersionCount = { app_version: string; devices: number; tenants: number; last_seen: string };
export type PushSeverity = 'alert' | 'warning' | 'info';
export type PushSendInput = { severity: PushSeverity; title: string; body: string; tenant_ids?: string[]; user_ids?: string[] };
export type PushSendResult = { targets: number; sent: number; failed: number };
export type MobileDeviceSummary = { versions: MobileVersionCount[]; latest: string; min_version: string };

export type QAStatus = 'pass' | 'fail' | 'skip';
export type QAItem = { key: string; title: string };
export type QAGroup = { key: string; title: string; items: QAItem[] };
export type QAApp = { key: string; title: string; groups: QAGroup[] };
export type QARun = {
  id: string;
  name: string;
  created_by: string;
  created_at: string;
  closed_at: string | null;
  pass: number;
  fail: number;
  skip: number;
};
export type QAResult = { key: string; status: QAStatus; note: string; updated_by: string; updated_at: string };

export type DomainRow = {
  id: string;
  tenant_id: string;
  tenant_code: string;
  tenant_name: string;
  host: string;
  status: 'pending' | 'active' | 'disabled';
  verified_at: string | null;
  last_check_at: string | null;
  last_check_error: string;
  created_at: string;
  landing: boolean;
  app: boolean;
  google_client_id: string;
  brand_name: string;
  brand_footer: string;
  brand_ver: number;
  has_logo: boolean;
  has_icon: boolean;
};

export type TemplateRow = { id: string; code: string; name: string; description: string; category: string; active: boolean; sort_order: number; bytes: number; updated_at: string };
export type TemplateDetail = TemplateRow & { html: string; css: string };
export type TemplateInput = { code?: string; name: string; description: string; category: string; html: string; css: string; active: boolean; sort_order: number };

export type BackupConfig = {
  client_id: string;
  has_secret: boolean;
  connected: boolean;
  account: string;
  has_passphrase: boolean;
  enabled: boolean;
  run_hour: number;
  keep_count: number;
  include_uploads: boolean;
  redirect_uri: string;
  pg_dump: boolean;
  pg_restore: boolean;
  owner_url: boolean;
};
export type BackupRun = {
  id: string;
  kind: 'auto' | 'manual' | 'restore_test';
  status: 'running' | 'ok' | 'failed';
  started_at: string;
  finished_at: string | null;
  db_name: string;
  db_bytes: number;
  uploads_bytes: number;
  deleted: boolean;
  detail: string;
};
export type BackupSave = { client_id: string; client_secret: string; enabled: boolean; run_hour: number; keep_count: number; include_uploads: boolean };

export type SalesReportRow = {
  tenant_id: string; code: string; name: string; active: boolean; plan_name: string; outlet_count: number;
  sales_count: number; revenue: string; prev_count: number; prev_revenue: string; active_days: number; last_sale_at: string | null; tenant_type: string; location: string;
  /** Pembanding hanya hari penuh: omzet tanpa hari ini, dan jumlah hari yang dibandingkan (0 = belum ada). */
  cmp_revenue: string; cmp_days: number;
};
export type SalesDetail = {
  payments: { name: string; kind: 'cash' | 'debit' | 'credit_card' | 'ewallet' | 'transfer'; erapay: boolean; count: number; amount: number }[];
  outlets: { name: string; count: number; revenue: number }[];
  items: { name: string; qty: number; revenue: number }[];
  summary: { voids: number; discount: number; max_ticket: number; peak_hour: number | null };
};
export type SalesMonth = { month: string; sales_count: number; revenue: string };
export type ExpiringRow = {
  tenant_id: string; code: string; name: string; active: boolean; owner_email: string; plan_name: string; plan_price: string;
  expires_at: string; note: string; outlet_count: number; user_count: number; last_login_at: string | null; revenue_30d: string;
};
export type OutletLocation = {
  tenant_id: string; tenant_name: string; outlet_id: string; outlet_name: string; address: string; active: boolean;
  latitude: number | null; longitude: number | null;
};

export const platformApi = {
  salesReport: (from: string, to: string) =>
    papi<{ items: SalesReportRow[]; from: string; to: string }>(`/platform/reports/sales?${new URLSearchParams({ from, to })}`),
  salesPayments: (from: string, to: string) =>
    papi<{ items: { tenant_id: string; kind: SalesDetail['payments'][number]['kind']; erapay: boolean; sales_count: number; amount: string }[] }>(`/platform/reports/sales/payments?${new URLSearchParams({ from, to })}`).then((r) => r.items),
  salesDaily: (from: string, to: string) =>
    papi<{ items: { tenant_id: string; day: string; sales_count: number; revenue: string }[] }>(`/platform/reports/sales/daily?${new URLSearchParams({ from, to })}`).then((r) => r.items),
  salesDetail: (id: string, from: string, to: string) =>
    papi<SalesDetail>(`/platform/reports/sales/${id}/detail?${new URLSearchParams({ from, to })}`),
  salesMonthly: (id: string) => papi<{ items: SalesMonth[] }>(`/platform/reports/sales/${id}/monthly`).then((r) => r.items),
  expiringReport: (days: number) => papi<{ items: ExpiringRow[] }>(`/platform/reports/expiring?days=${days}`).then((r) => r.items),
  setOutletLocation: (tenantId: string, outletId: string, latitude: number | null, longitude: number | null) =>
    papi<void>(`/platform/tenants/${tenantId}/outlets/${outletId}/location`, { method: 'PUT', body: json({ latitude, longitude }) }),
  outletLocations: (f: { q?: string; status?: string; loc?: string; after?: string; map?: boolean }) => {
    const p = new URLSearchParams();
    for (const [k, v] of Object.entries(f)) if (v) p.set(k, v === true ? '1' : String(v));
    return papi<{ items: OutletLocation[]; next: string; total?: number; located?: number }>(`/platform/reports/locations?${p}`);
  },
  backup: () => papi<{ config: BackupConfig; runs: BackupRun[] }>('/platform/backup'),
  saveBackup: (body: BackupSave) => papi<{ ok: boolean }>('/platform/backup', { method: 'PUT', body: json(body) }),
  backupAuthUrl: () => papi<{ url: string }>('/platform/backup/drive/auth-url', { method: 'POST' }),
  backupConnect: (code: string, state: string) => papi<{ account: string }>('/platform/backup/drive/connect', { method: 'POST', body: json({ code, state }) }),
  backupDisconnect: () => papi<void>('/platform/backup/drive', { method: 'DELETE' }),
  backupPassphrase: () => papi<{ passphrase: string }>('/platform/backup/passphrase', { method: 'POST' }),
  backupRun: () => papi<{ id: string }>('/platform/backup/run', { method: 'POST' }),
  backupRestoreTest: () => papi<{ id: string }>('/platform/backup/restore-test', { method: 'POST' }),
  storefrontTemplates: () => papi<{ items: TemplateRow[] }>('/platform/storefront-templates').then((r) => r.items),
  storefrontTemplate: (id: string) => papi<TemplateDetail>(`/platform/storefront-templates/${id}`),
  createStorefrontTemplate: (body: TemplateInput) => papi<{ id: string; warnings: string[] }>('/platform/storefront-templates', { method: 'POST', body: json(body) }),
  updateStorefrontTemplate: (id: string, body: TemplateInput) => papi<{ id: string; warnings: string[] }>(`/platform/storefront-templates/${id}`, { method: 'PUT', body: json(body) }),
  deleteStorefrontTemplate: (id: string) => papi<void>(`/platform/storefront-templates/${id}`, { method: 'DELETE' }),
  previewStorefrontTemplate: (body: { html: string; css: string }) => papi<{ html: string }>('/platform/storefront-templates/preview', { method: 'POST', body: json(body) }),
  apkInfo: () => papi<ApkInfo>('/public/mobile/apk/info'),
  /** Unggah APK Kasir (multipart; versi harus dikirim sebelum berkas). */
  uploadApk: (file: File, version: string, onProgress: (pct: number) => void) => {
    const form = new FormData();
    if (version) form.append('version', version);
    form.append('file', file);
    return papiUpload<ApkInfo>('/platform/mobile/apk', form, onProgress);
  },
  mobileDevices: (f: MobileDeviceFilter, cursor?: { at: string; id: string }) => {
    const qs = new URLSearchParams();
    for (const k of ['tenant_id', 'q', 'status', 'seen'] as const) if (f[k]) qs.set(k, f[k]!);
    if (f.version !== undefined) qs.set('version', f.version);
    if (cursor) {
      qs.set('before_at', cursor.at);
      qs.set('before_id', cursor.id);
    }
    return papi<MobileDevicePage>(`/platform/mobile/devices?${qs}`);
  },
  mobileDeviceSummary: (tenantId: string) => papi<MobileDeviceSummary>(`/platform/mobile/devices/summary${tenantId ? `?tenant_id=${tenantId}` : ''}`),
  revokeMobileDevice: (id: string, revoked: boolean) => papi<void>(`/platform/mobile/devices/${id}/revoke`, { method: 'POST', body: json({ revoked }) }),
  deleteMobileDevice: (id: string, days: number) => papi<void>(`/platform/mobile/devices/${id}?days=${days}`, { method: 'DELETE' }),
  setMobileMinVersion: (version: string) => papi<void>('/platform/mobile/min-version', { method: 'PUT', body: json({ version }) }),
  sendPush: (input: PushSendInput) => papi<PushSendResult>('/platform/mobile/push', { method: 'POST', body: json(input) }),
  deleteApk: () => papi<void>('/platform/mobile/apk', { method: 'DELETE' }),
  tenants: (q: string, limit: number, offset: number, f: TenantFilter = {}) =>
    papi<TenantPage>(`/platform/tenants?${new URLSearchParams({ q, limit: String(limit), offset: String(offset), ...Object.fromEntries(Object.entries(f).filter(([, v]) => v)) })}`),
  bulkSetPlan: (tenantIds: string[], planId: string | null, expiresAt: string | null) =>
    papi<{ updated: number; failed: string[] }>('/platform/tenants/bulk-plan', { method: 'POST', body: json({ tenant_ids: tenantIds, plan_id: planId, expires_at: expiresAt }) }),
  /** Field undefined = tidak diubah; string kosong = dikosongkan. */
  bulkSetProfile: (tenantIds: string[], tenantType?: string, location?: string) =>
    papi<{ updated: number; failed: string[] }>('/platform/tenants/bulk-profile', { method: 'POST', body: json({ tenant_ids: tenantIds, tenant_type: tenantType, location }) }),
  /** Satu PIN Penyetuju (6 digit) untuk Owner banyak tenant sekaligus. */
  bulkSetPin: (tenantIds: string[], pin: string) =>
    papi<{ updated: number; failed: string[] }>('/platform/tenants/bulk-pin', { method: 'POST', body: json({ tenant_ids: tenantIds, pin }) }),
  bulkCreateTenants: (items: BulkTenantItem[], dryRun = false) =>
    papi<{ results: BulkTenantResult[] }>('/platform/tenants/bulk', { method: 'POST', body: json({ items, dry_run: dryRun }) }),
  tenant: (id: string) => papi<TenantDetail>(`/platform/tenants/${id}`),
  /** Batas hari edit/batal nota tenant (0 = hanya hari nota dibuat, maks 3650). Hanya operator platform yang boleh mengubah. */
  setSaleEditWindow: (id: string, days: number) => papi<void>(`/platform/tenants/${id}`, { method: 'PATCH', body: json({ sale_edit_window_days: days }) }),
  /** Ganti nama dan kode (slug) tenant; keduanya dikirim bersamaan. */
  renameTenant: (id: string, name: string, code: string) => papi<void>(`/platform/tenants/${id}`, { method: 'PATCH', body: json({ name, code }) }),
  /** Ganti email login pengguna tenant (belum terverifikasi, sesi dicabut, tautan Google dilepas). */
  changeUserEmail: (tenantId: string, userId: string, email: string) =>
    papi<void>(`/platform/tenants/${tenantId}/users/${userId}/email`, { method: 'PATCH', body: json({ email }) }),
  /** Jadwal hapus permanen tenant (null = tidak dijadwalkan). */
  deleteSchedule: (id: string) => papi<{ schedule: DeleteSchedule | null }>(`/platform/tenants/${id}/deletion`),
  /** Jadwalkan hapus permanen setelah `days` hari (0-365; 0 = langsung boleh dihapus). Tenant wajib nonaktif. */
  scheduleDelete: (id: string, days: number) => papi<{ delete_at: string }>(`/platform/tenants/${id}/deletion`, { method: 'PUT', body: json({ days }) }),
  cancelDelete: (id: string) => papi<void>(`/platform/tenants/${id}/deletion`, { method: 'DELETE' }),
  /** Hapus permanen sekarang (hanya bila jatuh tempo); `confirmName` harus sama persis dengan nama tenant. */
  purgeTenant: (id: string, confirmName: string) => papi<{ deleted: boolean }>(`/platform/tenants/${id}/purge`, { method: 'POST', body: json({ confirm_name: confirmName }) }),
  /** Hapus permanen satu outlet nonaktif beserta datanya; `confirmName` = nama outlet. */
  purgeOutlet: (id: string, outletId: string, confirmName: string) =>
    papi<{ deleted: boolean }>(`/platform/tenants/${id}/outlets/${outletId}/purge`, { method: 'POST', body: json({ confirm_name: confirmName }) }),
  erapayStatus: (id: string) => papi<{ active: boolean; merchant_status?: string; key_configured: boolean; key_hint: string; environment: string; partner_payment?: boolean; webhook_path?: string; webhook_hint?: string }>(`/platform/tenants/${id}/erapay`),
  erapayWebhookSave: (id: string, secret: string, password: string, code: string) => papi<{ webhook_path: string; webhook_hint: string }>(`/platform/tenants/${id}/erapay/webhook-secret`, { method: 'PUT', body: json({ secret, password, code }) }),
  erapayWebhookRegister: (id: string, password: string, code: string) => papi<{ webhook_path: string; webhook_hint: string }>(`/platform/tenants/${id}/erapay/webhook`, { method: 'POST', body: json({ password, code }) }),
  erapayWebhookRemove: (id: string, password: string, code: string) => papi<void>(`/platform/tenants/${id}/erapay/webhook-secret`, { method: 'DELETE', body: json({ password, code }) }),
  erapayPartner: (id: string, enabled: boolean) => papi<{ partner_payment: boolean }>(`/platform/tenants/${id}/erapay/partner`, { method: 'PUT', body: json({ enabled }) }),
  erapayActivate: (id: string) => papi<{ active: boolean }>(`/platform/tenants/${id}/erapay`, { method: 'POST', body: json({ owner_agreed: true }) }),
  erapaySaveKey: (id: string, apiKey: string, password: string, code: string) => papi<{ key_configured: boolean; key_hint: string }>(`/platform/tenants/${id}/erapay/key`, { method: 'PUT', body: json({ api_key: apiKey, password, code }) }),
  erapayIssueKey: (id: string, password: string, code: string, fees?: ErapayFees) => papi<{ key_configured: boolean; key_hint: string }>(`/platform/tenants/${id}/erapay/key/issue`, { method: 'POST', body: json({ password, code, fees }) }),
  erapayQuickstart: (id: string, password: string, code: string) => papi<{ active: boolean; key_configured: boolean; key_hint: string; webhook_hint?: string }>(`/platform/tenants/${id}/erapay/quickstart`, { method: 'POST', body: json({ owner_agreed: true, password, code }) }),
  setTenantActive: (id: string, active: boolean) => papi<void>(`/platform/tenants/${id}`, { method: 'PATCH', body: json({ active }) }),
  tenantAudit: (id: string, cursor = '') =>
    papi<{ items: TenantAuditItem[]; next_cursor: string }>(`/platform/tenants/${id}/audit?${new URLSearchParams({ limit: '30', ...(cursor ? { cursor } : {}) })}`),
  impersonate: (id: string, outletId = '') =>
    papi<AuthResponse>(`/platform/tenants/${id}/impersonate`, { method: 'POST', body: json(outletId ? { outlet_id: outletId } : {}) }),

  admins: () => papi<{ items: AdminRow[] }>('/platform/admins'),
  createAdmin: (body: { name: string; email: string; password: string; role_id: string }) => papi<{ id: string }>('/platform/admins', { method: 'POST', body: json(body) }),
  assignableRoles: () => papi<{ roles: PlatformRole[] }>('/platform/admins/roles').then((r) => r.roles),
  setAdminRole: (id: string, roleId: string) => papi<void>(`/platform/admins/${id}/role`, { method: 'PUT', body: json({ role_id: roleId }) }),
  roles: () => papi<{ roles: PlatformRole[] }>('/platform/roles').then((r) => r.roles),
  roleModules: () => papi<{ modules: PlatformModuleDef[] }>('/platform/roles/modules').then((r) => r.modules),
  createRole: (name: string, permissions: Record<string, string[]>) => papi<PlatformRole>('/platform/roles', { method: 'POST', body: json({ name, permissions }) }),
  updateRole: (id: string, name: string, permissions: Record<string, string[]>) => papi<PlatformRole>(`/platform/roles/${id}`, { method: 'PUT', body: json({ name, permissions }) }),
  deleteRole: (id: string) => papi<void>(`/platform/roles/${id}`, { method: 'DELETE' }),
  tenantLocations: () => papi<{ items: { location: string; count: number }[] }>('/platform/tenant-locations').then((r) => r.items),
  setAdminScope: (id: string, mode: 'all' | 'set' | 'add' | 'remove', tenantIds: string[] = []) => papi<void>(`/platform/admins/${id}/tenants`, { method: 'PUT', body: json({ mode, tenant_ids: tenantIds }) }),
  tenantTypes: () => papi<{ items: { type: string; count: number }[] }>('/platform/tenant-types').then((r) => r.items),
  /** Jenis & lokasi tenant (penanda opsional, boleh kosong); keduanya dikirim bersamaan. */
  setTenantProfile: (id: string, tenantType: string, location: string) =>
    papi<void>(`/platform/tenants/${id}`, { method: 'PATCH', body: json({ tenant_type: tenantType, location }) }),
  setAdminActive: (id: string, active: boolean) => papi<void>(`/platform/admins/${id}`, { method: 'PATCH', body: json({ active }) }),
  deleteAdmin: (id: string, password: string, code: string) => papi<void>(`/platform/admins/${id}/delete`, { method: 'POST', body: json({ password, code }) }),
  setAdminPassword: (id: string, password: string) => papi<void>(`/platform/admins/${id}/password`, { method: 'PUT', body: json({ password }) }),

  liveSummary: () => papi<LiveSummary>('/platform/live/summary'),
  liveFeed: (before?: { at: string; id: string }) =>
    papi<LiveFeed>(`/platform/live/feed${before ? `?${new URLSearchParams({ before_at: before.at, before_id: before.id })}` : ''}`),

  audit: (f: { tenant_id?: string; admin_id?: string; action?: string; before?: number }) => {
    const q = new URLSearchParams({ limit: '50' });
    for (const [k, v] of Object.entries(f)) if (v !== undefined && v !== '') q.set(k, String(v));
    return papi<{ items: PlatformAuditItem[]; next_before?: number }>(`/platform/audit?${q}`);
  },

  extCredentials: (tenantId = '') => papi<{ items: ExtCredential[] }>(`/platform/ext/credentials${tenantId ? `?tenant_id=${tenantId}` : ''}`),
  extActors: (tenantId: string) => papi<ExtActors>(`/platform/ext/tenants/${tenantId}/actors`),
  extCreateCredential: (body: { tenant_id: string; user_id: string; outlet_id: string; label: string; ip_allowlist: string[]; rate_limit_min: number; expires_at: string | null }) =>
    papi<ExtCreated>('/platform/ext/credentials', { method: 'POST', body: json(body) }),
  extUpdateCredential: (id: string, body: { label: string; ip_allowlist: string[]; rate_limit_min: number; active: boolean; expires_at: string | null }) =>
    papi<void>(`/platform/ext/credentials/${id}`, { method: 'PATCH', body: json(body) }),
  extRotateCredential: (id: string, graceMinutes: number) => papi<ExtCreated>(`/platform/ext/credentials/${id}/rotate`, { method: 'POST', body: json({ grace_minutes: graceMinutes }) }),
  extDeleteCredential: (id: string) => papi<void>(`/platform/ext/credentials/${id}`, { method: 'DELETE' }),
  extBrands: () => papi<{ items: ExtBrand[]; groups: ExtGroup[] }>('/platform/ext/brands'),
  extCreateBrand: (body: ExtBrandInput) => papi<{ id: string }>('/platform/ext/brands', { method: 'POST', body: json(body) }),
  extUpdateBrand: (id: string, body: ExtBrandInput) => papi<{ id: string }>(`/platform/ext/brands/${id}`, { method: 'PUT', body: json(body) }),
  extDeleteBrand: (id: string) => papi<void>(`/platform/ext/brands/${id}`, { method: 'DELETE' }),

  plans: () => papi<{ items: PlanRow[] }>('/platform/plans'),
  planModules: () => papi<{ modules: { id: string; actions: string[] }[] }>('/platform/plans/modules').then((r) => r.modules),
  createPlan: (body: PlanInput & { code: string }) => papi<{ id: string }>('/platform/plans', { method: 'POST', body: json(body) }),
  updatePlan: (id: string, body: PlanInput) => papi<{ id: string }>(`/platform/plans/${id}`, { method: 'PUT', body: json(body) }),
  tenantPlan: (id: string) => papi<TenantPlan>(`/platform/tenants/${id}/plan`),
  setTenantPlan: (id: string, body: TenantPlanInput) => papi<void>(`/platform/tenants/${id}/plan`, { method: 'PUT', body: json(body) }),

  aiPolicies: () => papi<AiPolicies>('/platform/ai/policies'),
  saveAiGlobalPolicy: (body: AiPolicyValues & { note: string }) => papi<{ ok: boolean }>('/platform/ai/policies/global', { method: 'PUT', body: json(body) }),
  saveAiTenantPolicy: (tenantId: string, body: AiPolicyValues & { note: string }) => papi<{ ok: boolean }>(`/platform/ai/policies/tenants/${tenantId}`, { method: 'PUT', body: json(body) }),
  deleteAiTenantPolicy: (tenantId: string) => papi<void>(`/platform/ai/policies/tenants/${tenantId}`, { method: 'DELETE' }),

  aiProvider: () => papi<AiProvider>('/platform/ai/provider'),
  saveAiProvider: (body: { base_url: string; model: string; api_key: string }) => papi<{ ok: boolean }>('/platform/ai/provider', { method: 'PUT', body: json(body) }),
  deleteAiProvider: () => papi<void>('/platform/ai/provider', { method: 'DELETE' }),

  aiRuleTenants: () => papi<{ items: AiRuleTenant[]; max_chars: number }>('/platform/ai/rules/tenants'),
  aiRules: (tenantId = '') => papi<{ items: AiRuleVersion[] }>(tenantId ? `/platform/ai/rules/tenants/${tenantId}` : '/platform/ai/rules'),
  testAiRules: (body: { tenant_id: string; draft: string; message: string }) => papi<AiRuleTest>('/platform/ai/rules/test', { method: 'POST', body: json(body) }),
  saveAiRules: (tenantId: string, body: string) => papi<{ version: number }>(tenantId ? `/platform/ai/rules/tenants/${tenantId}` : '/platform/ai/rules', { method: 'PUT', body: json({ body }) }),

  languages: () => papi<{ items: LanguageRow[] }>('/platform/languages'),
  createLanguage: (body: { code: string; name: string; short: string; intl: string; sort_order: number }) =>
    papi<{ code: string }>('/platform/languages', { method: 'POST', body: json(body) }),
  updateLanguage: (code: string, body: { name: string; active: boolean; sort_order: number }) =>
    papi<void>(`/platform/languages/${code}`, { method: 'PUT', body: json(body) }),
  deleteLanguage: (code: string) => papi<void>(`/platform/languages/${code}`, { method: 'DELETE' }),

  domains: () => papi<{ items: DomainRow[]; target: string }>('/platform/domains'),
  createDomain: (body: { tenant_id: string; host: string }) => papi<{ id: string }>('/platform/domains', { method: 'POST', body: json(body) }),
  verifyDomain: (id: string) => papi<DomainRow>(`/platform/domains/${id}/verify`, { method: 'POST' }),
  setDomainDisabled: (id: string, disabled: boolean) => papi<void>(`/platform/domains/${id}`, { method: 'PATCH', body: json({ disabled }) }),
  setDomainApp: (id: string, app: boolean) => papi<void>(`/platform/domains/${id}`, { method: 'PATCH', body: json({ app }) }),
  setDomainLanding: (id: string, landing: boolean) => papi<void>(`/platform/domains/${id}`, { method: 'PATCH', body: json({ landing }) }),
  setDomainGoogle: (id: string, google_client_id: string) => papi<void>(`/platform/domains/${id}`, { method: 'PATCH', body: json({ google_client_id }) }),
  setDomainBrand: (id: string, body: { brand_name?: string; brand_footer?: string }) => papi<void>(`/platform/domains/${id}`, { method: 'PATCH', body: json(body) }),
  /** Unggah logo/ikon domain (badan = berkas gambar mentah, maks 512 KB). */
  uploadDomainAsset: (id: string, kind: 'logo' | 'icon', file: File) =>
    papi<void>(`/platform/domains/${id}/brand/${kind}`, { method: 'PUT', body: file, headers: { 'Content-Type': file.type || 'application/octet-stream' } }),
  deleteDomainAsset: (id: string, kind: 'logo' | 'icon') => papi<void>(`/platform/domains/${id}/brand/${kind}`, { method: 'DELETE' }),
  deleteDomain: (id: string) => papi<void>(`/platform/domains/${id}`, { method: 'DELETE' }),

  qaCatalog: () => papi<{ apps: QAApp[]; total: number }>('/platform/qa/catalog'),
  qaRuns: () => papi<{ items: QARun[]; total: number }>('/platform/qa/runs'),
  createQARun: (name: string) => papi<{ id: string }>('/platform/qa/runs', { method: 'POST', body: json({ name }) }),
  closeQARun: (id: string, closed: boolean) => papi<void>(`/platform/qa/runs/${id}`, { method: 'PATCH', body: json({ closed }) }),
  deleteQARun: (id: string) => papi<void>(`/platform/qa/runs/${id}`, { method: 'DELETE' }),
  qaResults: (id: string) => papi<{ items: QAResult[] }>(`/platform/qa/runs/${id}/results`),
  setQAResult: (id: string, body: { key: string; status: QAStatus | 'todo'; note: string }) =>
    papi<void>(`/platform/qa/runs/${id}/results`, { method: 'PUT', body: json(body) })
};
