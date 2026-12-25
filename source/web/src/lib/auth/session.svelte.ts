// Status sesi di sisi klien: identitas (hanya untuk tampilan), pemulihan sesi saat load, refresh proaktif, logout.
// Otorisasi sebenarnya selalu di server (token akses/RLS); store ini bukan sumber kebenaran.
import { redirect } from '@sveltejs/kit';
import { goto } from '$app/navigation';
import { api, refreshSession, setAccessToken, setAuthListener, setImpersonating, setImpersonationEndListener, CSRF_HEADERS, type AuthResponse, type Identity, type Permissions } from '#lib/api/client.ts';
import { ERAYA_ISSUER, erayaEnabled } from '#lib/auth/eraya.ts';

type Status = 'unknown' | 'authed' | 'anon';

class SessionState {
  status = $state<Status>('unknown');
  user = $state<Identity | null>(null);
  tenant = $state<Identity | null>(null);
  outlet = $state<Identity | null>(null);
  permissions = $state<Permissions>({});
  emailVerified = $state(true); // true sebagai bawaan agar banner tidak berkedip sebelum sesi dimuat
  /** Platform Admin sedang "masuk sebagai" tenant (hanya-baca, tanpa refresh). */
  impersonating = $state(false);
  /** Tujuan setelah sesi berakhir (mis. kembali ke panel platform) menggantikan /login. */
  returnTo = $state<string | null>(null);
}

export const session = new SessionState();

/** Refresh dijadwalkan sekian detik sebelum token akses habis. */
const REFRESH_LEAD_S = 60;

let timer: ReturnType<typeof setTimeout> | undefined;
let expiresAt = 0;

function apply(res: AuthResponse | null) {
  clearTimeout(timer);
  if (!res) {
    session.status = 'anon';
    session.user = session.tenant = session.outlet = null;
    session.permissions = {};
    session.emailVerified = true;
    session.impersonating = false;
    return;
  }
  session.status = 'authed';
  session.user = res.user;
  session.tenant = res.tenant;
  session.outlet = res.outlet;
  session.permissions = res.permissions ?? {};
  session.emailVerified = res.email_verified ?? true;
  expiresAt = Date.now() + res.expires_in * 1000;
  session.impersonating = !!res.impersonating;
  if (res.impersonating) return; // tanpa cookie refresh: tidak ada yang dijadwalkan
  timer = setTimeout(() => void refreshSession().catch(() => {}), Math.max(res.expires_in - REFRESH_LEAD_S, 5) * 1000);
}

setAuthListener(apply);

/** Apakah pengguna punya izin `module.action` (hanya untuk menyaring UI; server tetap menegakkan). */
export function can(module: string, action = 'view'): boolean {
  const p = session.permissions;
  // `_locked` = modul di luar paket langganan tenant: menimpa izin role, termasuk Owner.
  if (Array.isArray(p._locked) && p._locked.includes(module)) return false;
  if (p["*"] === true) return true;
  const acts = p[module];
  return Array.isArray(acts) && acts.includes(action);
}

/** Modul yang izin role-nya ada tetapi terkunci paket langganan tenant (ditampilkan bergembok, bukan disembunyikan). */
export function isLocked(module: string): boolean {
  const l = session.permissions._locked;
  return Array.isArray(l) && l.includes(module);
}

/** Menandai email terverifikasi di UI (dipanggil halaman verifikasi bila pengguna sedang masuk). */
export function markEmailVerified() {
  session.emailVerified = true;
}

/** Pindah outlet: token akses baru dengan outlet baru; cookie refresh tidak berubah. */
/** `pos` = pindah dari layar kasir: server mewajibkan `approval` (PIN Owner/Supervisor) kecuali pelaku sendiri penyetuju. */
export async function switchOutlet(outletId: string, pos?: { approval?: { user_id: string; pin: string } }) {
  const body = pos ? { outlet_id: outletId, pos: true, approval: pos.approval } : { outlet_id: outletId };
  const res = await api<AuthResponse>('/auth/switch-outlet', { method: 'POST', headers: CSRF_HEADERS, body: JSON.stringify(body) });
  setAccessToken(res.access_token);
  apply(res);
}

/** Penanda mode "masuk sebagai" (sessionStorage, per tab): setelah reload kembali ke panel platform, bukan ke sesi tenant. */
const IMP_KEY = 'aciraba.impersonating';
const impFlag = {
  get: (): string | null => {
    try {
      return sessionStorage.getItem(IMP_KEY);
    } catch {
      return null;
    }
  },
  set: (v: string | null) => {
    try {
      if (v) sessionStorage.setItem(IMP_KEY, v);
      else sessionStorage.removeItem(IMP_KEY);
    } catch {
      /* penyimpanan diblokir: abaikan */
    }
  }
};

/** Platform Admin masuk sebagai tenant: token hanya di memori, tanpa refresh. `tenantId` = tujuan saat keluar mode. */
export function startImpersonation(res: AuthResponse, tenantId: string) {
  setAccessToken(res.access_token);
  setImpersonating(true);
  impFlag.set(tenantId);
  session.returnTo = null;
  apply({ ...res, impersonating: true });
}

/** Keluar dari mode "masuk sebagai": kembali ke halaman tenant di panel platform. */
export function exitImpersonation() {
  const tenantId = impFlag.get();
  setImpersonating(false);
  impFlag.set(null);
  session.returnTo = tenantId ? `/platform/tenants/${tenantId}` : '/platform/tenants';
  dropSession();
}

setImpersonationEndListener(exitImpersonation);

/** Dipanggil setelah login/register berhasil. */
export function startSession(res: AuthResponse) {
  setAccessToken(res.access_token);
  apply(res);
}

let booting: Promise<void> | null = null;

/** Memulihkan sesi dari cookie refresh (sekali per pemuatan halaman). Error jaringan membiarkan status `unknown`. */
export function bootstrap(): Promise<void> {
  if (session.status !== 'unknown') return Promise.resolve();
  if (impFlag.get()) {
    // Reload saat "masuk sebagai": token di memori sudah hilang. Jangan memulihkan sesi tenant asli browser ini.
    session.status = 'anon';
    return Promise.resolve();
  }
  booting ??= refreshSession()
    .then(() => {})
    .catch(() => {})
    .finally(() => (booting = null));
  return booting;
}

/**
 * Mode "Hanya Kasir": role yang diberi izin eksplisit `pos_only` (Owner `*` tidak pernah terkunci) dan bisa membuat nota
 * hanya melihat layar kasir. Ini pengunci tampilan; yang membatasi data tetap izin role di server.
 */
export function posOnly(): boolean {
  const p = session.permissions;
  return p['*'] !== true && Array.isArray(p.pos_only) && p.pos_only.includes('view') && can('sales_orders', 'create');
}

/** Role yang izinnya hanya `waiter`: seperti "Hanya Kasir", tidak punya halaman lain selain layar pelayan. */
export function waiterOnly(): boolean {
  const p = session.permissions;
  return p['*'] !== true && can('waiter') && Object.keys(p).every((k) => k === 'waiter' || k.startsWith('_') || !(p[k] as string[]).length);
}

/** Halaman awal setelah masuk: layar kasir untuk akun "Hanya Kasir", layar pelayan untuk akun pelayan, selain itu dasbor. */
export const homePath = () => (posOnly() ? '/kasir' : waiterOnly() ? '/pelayan' : '/dashboard');

/** Tujuan setelah login dari parameter `?next=`: hanya path internal (tolak `//host` dan skema) agar bukan open redirect. */
export function safeNext(raw: string | null | undefined): string | null {
  return raw && raw.startsWith('/') && !raw.startsWith('//') && !raw.includes(String.fromCharCode(92)) ? raw : null;
}

/** Penjaga route publik (login/register): pengguna yang sudah masuk diarahkan ke `?next=` atau halaman awalnya. */
export async function guestOnly(event?: { url: URL }) {
  await bootstrap();
  if (session.status === 'authed') redirect(307, safeNext(event?.url.searchParams.get('next')) ?? homePath());
}

/** Penjaga halaman yang butuh izin lihat suatu modul: tanpa izin diarahkan ke dasbor. */
export async function requirePermission(module: string, action = 'view') {
  await requireSession();
  if (!can(module, action)) redirect(307, homePath());
}

/** Penjaga route aplikasi: pengguna yang belum masuk diarahkan ke login. */
export async function requireSession() {
  await bootstrap();
  if (session.status !== 'authed') {
    const back = impFlag.get();
    if (back) {
      impFlag.set(null);
      redirect(307, `/platform/tenants/${back}`);
    }
    redirect(307, '/login');
  }
}

const channel = typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel('aciraba-auth');

function dropSession() {
  setAccessToken(null);
  apply(null);
}

export async function logout() {
  if (session.impersonating) {
    // Jangan menyentuh cookie/sesi tenant yang asli: cukup akhiri mode ini.
    exitImpersonation();
    return;
  }
  try {
    await api('/auth/offline', { method: 'POST' }).catch(() => {});
    await api('/auth/logout', { method: 'POST', headers: CSRF_HEADERS });
  } catch {
    // Server tak terjangkau: sesi lokal tetap dibuang; cookie refresh habis sendiri.
  }
  dropSession();
  channel?.postMessage('logout');
  // Akhiri juga sesi SSO Eraya; pengguna mendarat di /login lewat post_logout_redirect_uri.
  if (erayaEnabled) {
    const q = new URLSearchParams({ post_logout_redirect_uri: `${location.origin}/login` });
    location.href = `${ERAYA_ISSUER}/oauth/logout?${q}`;
    return;
  }
  await goto('/login');
}

// Tab lain keluar → tab ini ikut keluar (layout (app) mengarahkan ke /login saat status jadi anon).
if (channel) channel.onmessage = (e) => e.data === 'logout' && dropSession();

// Timer ditahan di tab latar belakang; segarkan segera saat tab kembali terlihat dan token hampir habis.
if (typeof document !== 'undefined') {
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible' && session.status === 'authed' && !session.impersonating && expiresAt - Date.now() < REFRESH_LEAD_S * 1000) {
      void refreshSession().catch(() => {});
    }
  });
}
