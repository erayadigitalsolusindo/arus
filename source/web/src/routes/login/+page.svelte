<script lang="ts">
  import BrandLogo from '#lib/components/BrandLogo.svelte';
  import { z } from 'zod';
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { api, API_URL, ApiError, isCustomDomain, request, type AuthResponse } from '#lib/api/client.ts';
  import { homePath, safeNext, startSession } from '#lib/auth/session.svelte.ts';
  import { t, type MessageKey } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';
  import TransactionFeed from '#lib/components/TransactionFeed.svelte';
  import LoginBackdrop from '#lib/components/LoginBackdrop.svelte';
  import BarcodeScanner from '#lib/components/BarcodeScanner.svelte';
  import LoginFooter from '#lib/components/LoginFooter.svelte';
  import GoogleButton from '#lib/components/GoogleButton.svelte';
  import ErayaMark from '#lib/components/ErayaMark.svelte';
  import { googleEnabled, initGoogleForHost, PENDING_KEY } from '#lib/auth/google.ts';
  import { autoErayaIfAsked, erayaEnabled, putErayaPending, startEraya, takeErayaPending } from '#lib/auth/eraya.ts';
  import Turnstile from '#lib/components/Turnstile.svelte';
  import ErrorAlert from '#lib/components/ErrorAlert.svelte';
  import { captchaHeaders, captchaOn } from '#lib/captcha.ts';

  // Respons login: sesi penuh, atau tantangan 2FA bila akun memakai TOTP (belum ada sesi).
  type LoginResponse = AuthResponse | { mfa_required: true; mfa_token: string };
  const isMfa = (r: LoginResponse): r is { mfa_required: true; mfa_token: string } => 'mfa_required' in r;

  let mfaToken = $state('');
  let mfaCode = $state('');
  let mfaError = $state('');

  const PLAY_URL = 'https://play.google.com/store/apps/details?id=id.co.erayadigital.arus';
  // Domain white label: tampilkan nama tenant pemilik domain (endpoint publik, hanya nama).
  let brand = $state('');
  // Tombol APK langsung (tanpa Google Play) hanya muncul bila APK sudah diunggah.
  let apkReady = $state(false);
  onMount(() => {
    void initGoogleForHost();
    request<{ available: boolean }>('/public/mobile/apk/info', {}, null).then((r) => (apkReady = r.available)).catch(() => {});
    const eraya = takeErayaPending('login');
    if (eraya) void erayaLogin(eraya.token);
    // Dibuka dari SIMRS (menu Farmasi) dengan ?eraya=1: langsung masuk lewat SSO, tanpa menekan tombol.
    else autoErayaIfAsked(safeNext(new URL(location.href).searchParams.get('next')) ?? '');
    if (isCustomDomain) {
      request<{ tenant_name: string }>(`/public/branding?host=${encodeURIComponent(location.hostname)}`, {}, null)
        .then((r) => (brand = r.tenant_name))
        .catch(() => (brand = ''));
    }
  });

  // Dibuat per submit agar pesan validasi mengikuti bahasa aktif.
  const makeSchema = () =>
    z.object({
      email: z.string().trim().min(1, t('auth.login.emailRequired')).pipe(z.email(t('auth.login.emailInvalid'))),
      password: z.string().min(1, t('auth.login.passwordRequired'))
    });

  const points: MessageKey[] = [
    'auth.promo.point1',
    'auth.promo.point2',
    'auth.promo.point3',
    'auth.promo.point4',
    'auth.promo.point5'
  ];

  let email = $state('');
  let password = $state('');
  let remember = $state(true);
  let showPassword = $state(false);
  let loading = $state(false);
  let cap = $state('');
  let capEl = $state<Turnstile>();
  let formError = $state('');
  let attemptsLeft = $state(0); // >0 hanya bila pesan kesalahan memuat sisa percobaan
  let fieldErrors = $state<{ email?: string; password?: string }>({});
  let lockedUntil = $state(0);
  let now = $state(Date.now());
  const lockedSeconds = $derived(Math.max(0, Math.ceil((lockedUntil - now) / 1000)));
  const lockedText = $derived(lockedSeconds > 0 ? t('errors.ACCOUNT_LOCKED', { count: Math.ceil(lockedSeconds / 60) }) : '');

  // Hitung mundur sampai kunci berakhir; tombol masuk dinonaktifkan selama itu.
  $effect(() => {
    if (lockedUntil <= Date.now()) return;
    const id = setInterval(() => {
      now = Date.now();
      if (now >= lockedUntil) clearInterval(id);
    }, 1000);
    return () => clearInterval(id);
  });

  async function googleLogin(credential: string) {
    formError = '';
    loading = true;
    try {
      const res = await api<LoginResponse>('/auth/google/login', { method: 'POST', body: JSON.stringify({ id_token: credential, remember }) });
      if (isMfa(res)) {
        mfaToken = res.mfa_token;
        return;
      }
      startSession(res);
      await goto(safeNext(new URL(location.href).searchParams.get('next')) ?? homePath());
    } catch (err) {
      if (err instanceof ApiError && err.code === 'GOOGLE_NOT_REGISTERED') {
        // Belum terdaftar: lanjutkan ke pendaftaran dengan kredensial yang sama.
        try {
          sessionStorage.setItem(PENDING_KEY, credential);
        } catch {
          /* sessionStorage diblokir: pengguna login ulang dari halaman daftar */
        }
        await goto('/register?google=1');
        return;
      }
      formError = errorMessage(err);
    } finally {
      loading = false;
    }
  }

  // id_token Eraya dari /auth/eraya/callback; belum terdaftar → lanjut ke pendaftaran dengan token yang sama.
  async function erayaLogin(token: string) {
    formError = '';
    loading = true;
    try {
      const res = await api<LoginResponse>('/auth/eraya/login', { method: 'POST', body: JSON.stringify({ id_token: token, remember }) });
      if (isMfa(res)) {
        mfaToken = res.mfa_token;
        return;
      }
      startSession(res);
      await goto(safeNext(new URL(location.href).searchParams.get('next')) ?? homePath());
    } catch (err) {
      if (err instanceof ApiError && err.code === 'ERAYA_NOT_REGISTERED') {
        putErayaPending({ token, mode: 'register', fromLogin: true });
        await goto('/register');
        return;
      }
      formError = errorMessage(err);
    } finally {
      loading = false;
    }
  }

  async function submitMfa(e: SubmitEvent) {
    e.preventDefault();
    mfaError = '';
    if (lockedSeconds > 0 || !mfaCode.trim()) return;
    loading = true;
    try {
      const res = await api<AuthResponse>('/auth/login/mfa', { method: 'POST', body: JSON.stringify({ mfa_token: mfaToken, code: mfaCode.trim() }) });
      startSession(res);
      await goto(safeNext(new URL(location.href).searchParams.get('next')) ?? homePath());
    } catch (err) {
      if (err instanceof ApiError && err.code === 'ACCOUNT_LOCKED' && err.retryAfter > 0) {
        now = Date.now();
        lockedUntil = now + err.retryAfter * 1000;
        return;
      }
      if (err instanceof ApiError && err.code === 'MFA_TOKEN_INVALID') {
        // Tantangan kedaluwarsa: kembali ke langkah password.
        backToLogin();
        formError = errorMessage(err);
        return;
      }
      mfaError = err instanceof ApiError && err.code === 'MFA_CODE_INVALID' && err.attemptsLeft > 0 ? t('errors.MFA_CODE_INVALID_LEFT', { count: err.attemptsLeft }) : errorMessage(err);
      mfaCode = '';
    } finally {
      loading = false;
    }
  }

  function backToLogin() {
    mfaToken = mfaCode = mfaError = '';
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    formError = '';
    fieldErrors = {};
    attemptsLeft = 0;
    if (lockedSeconds > 0) return;

    const parsed = makeSchema().safeParse({ email, password });
    if (!parsed.success) {
      for (const issue of parsed.error.issues) {
        const key = issue.path[0] as 'email' | 'password';
        fieldErrors[key] ??= issue.message;
      }
      return;
    }

    loading = true;
    try {
      const res = await api<LoginResponse>('/auth/login', { method: 'POST', headers: captchaHeaders(cap), body: JSON.stringify({ ...parsed.data, remember }) });
      if (isMfa(res)) {
        password = '';
        mfaToken = res.mfa_token;
        return;
      }
      startSession(res);
      password = '';
      await goto(safeNext(new URL(location.href).searchParams.get('next')) ?? homePath());
    } catch (err) {
      if (err instanceof ApiError && err.code === 'ACCOUNT_LOCKED' && err.retryAfter > 0) {
        now = Date.now();
        lockedUntil = now + err.retryAfter * 1000;
        return;
      }
      if (err instanceof ApiError && err.code === 'INVALID_CREDENTIALS' && err.attemptsLeft > 0) {
        // Beri tahu sisa percobaan sebelum akun dikunci; tinggal satu = peringatan.
        attemptsLeft = err.attemptsLeft;
        formError = t('errors.INVALID_CREDENTIALS_LEFT', { count: err.attemptsLeft });
        return;
      }
      formError = errorMessage(err);
    } finally {
      loading = false;
      capEl?.reset(); // token sekali pakai
    }
  }
</script>

<svelte:head><title>{t('auth.login.docTitle')}</title></svelte:head>

<div class="min-h-dvh grid lg:grid-cols-2 bg-base">
  <!-- Left: form -->
  <div class="relative flex flex-col px-6 sm:px-10 lg:px-16 py-6 sm:py-8 overflow-hidden">
    <LoginBackdrop />
    <div class="relative flex-1 flex flex-col justify-center w-full max-w-[400px] mx-auto">
      <BarcodeScanner />
      <h1 class="flex flex-col justify-center items-center text-center font-display font-bold text-[22px]">
        {t('auth.login.titleLine1')}
        <BrandLogo class="mt-1 h-20 w-auto" />
      </h1>
      <p class="flex justify-center items-center text-[12.5px] mt-1.5 text-tertiary">{t('auth.login.subtitle')}</p>
      {#if brand}<p class="flex justify-center items-center text-[13px] mt-1 font-semibold">{t('auth.login.brandedFor', { name: brand })}</p>{/if}

      {#if mfaToken}
        <form class="mt-8 space-y-4" onsubmit={submitMfa} novalidate>
          <div class="text-center space-y-1.5">
            <span class="inline-grid place-items-center size-12 rounded-full bg-[color-mix(in_oklab,var(--color-primary-600)_14%,transparent)] text-[var(--color-primary-600)]"><i class="icon-shield-check text-[22px]"></i></span>
            <h2 class="font-display font-bold text-[18px]">{t('auth.mfa.title')}</h2>
            <p class="text-[12.5px] text-tertiary">{t('auth.mfa.subtitle')}</p>
          </div>
          {#if lockedText || mfaError}
            <ErrorAlert message={lockedText || mfaError} />
          {/if}
          <div>
            <label for="mfa-code" class="text-[11.5px] font-semibold uppercase tracking-wide text-tertiary">{t('auth.mfa.code')}</label>
            <input id="mfa-code" bind:value={mfaCode} inputmode="text" autocomplete="one-time-code" maxlength="14" placeholder="123456" class="mt-1.5 w-full px-3 py-3 rounded-lg text-[18px] text-center tracking-[0.3em] font-mono outline-none bg-sunken-bordered" />
            <p class="text-[11.5px] mt-1.5 text-tertiary">{t('auth.mfa.hint')}</p>
          </div>
          <button type="submit" disabled={loading || lockedSeconds > 0 || !mfaCode.trim()} class="btn btn-primary w-full justify-center !text-[13px] disabled:opacity-60">
            {t('auth.mfa.submit')}<i class={loading ? 'icon-loader-circle animate-spin text-[13px]' : 'icon-arrow-right text-[13px]'}></i>
          </button>
          <button type="button" class="w-full text-center text-[12.5px] font-semibold text-primary-600" onclick={backToLogin}>{t('auth.mfa.back')}</button>
        </form>
      {:else}
      <div class="mt-6 grid gap-3 {erayaEnabled ? 'sm:grid-cols-2' : ''}">
        {#if erayaEnabled}
          <button type="button" class="btn btn-outline w-full h-10 !text-[12.5px] justify-center" disabled={loading} onclick={() => startEraya('login', safeNext(new URL(location.href).searchParams.get('next')) ?? '')}>
            <ErayaMark class="h-4 w-auto" />{t('auth.eraya.signIn')}
          </button>
        {/if}
        {#if erayaEnabled}
          <!-- SSO hidup: Google lewat SSO supaya sesinya sama dengan Eraya dan berlaku juga di SIMRS. -->
          <button type="button" class="btn btn-outline w-full h-10 !text-[12.5px] justify-center" disabled={loading} onclick={() => startEraya('login', safeNext(new URL(location.href).searchParams.get('next')) ?? '', 'google')}>
            <i class="fa-brands fa-google text-[13px]"></i>Google
          </button>
        {:else if $googleEnabled}
          <GoogleButton onCredential={googleLogin} />
        {:else}
          <button type="button" class="btn btn-outline w-full !text-[12.5px] justify-center"><i class="fa-brands fa-google text-[13px]"></i>Google</button>
        {/if}
      </div>

      <div class="flex items-center gap-3 my-6">
        <span class="flex-1 h-px bg-border-subtle"></span>
        <span class="text-[11px] font-medium text-tertiary">{t('auth.login.orEmail')}</span>
        <span class="flex-1 h-px bg-border-subtle"></span>
      </div>

      <form class="space-y-4" onsubmit={submit} novalidate>
        {#if lockedText || formError}
          <ErrorAlert message={lockedText || formError} />
        {/if}

        <div>
          <label for="email" class="text-[11.5px] font-semibold uppercase tracking-wide mb-1.5 text-tertiary">{t('auth.login.email')}</label>
          <div class="relative mt-1.5">
            <i class="icon-mail absolute top-1/2 -translate-y-1/2 start-3 text-[14px] text-tertiary"></i>
            <input
              id="email"
              type="email"
              bind:value={email}
              placeholder={t('auth.login.emailPlaceholder')}
              autocomplete="username"
              aria-invalid={!!fieldErrors.email}
              class="w-full ps-9 pe-3 py-2.5 rounded-lg text-[12.5px] outline-none bg-sunken-bordered"
            />
          </div>
          {#if fieldErrors.email}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{fieldErrors.email}</p>{/if}
        </div>

        <div>
          <div class="flex items-center justify-between">
            <label for="password" class="text-[11.5px] font-semibold uppercase tracking-wide mb-1.5 text-tertiary">{t('auth.login.password')}</label>
            <a href="/forgot-password" class="text-[11.5px] font-semibold text-primary-600">{t('auth.login.forgot')}</a>
          </div>
          <div class="relative mt-1.5">
            <i class="icon-lock absolute top-1/2 -translate-y-1/2 start-3 text-[14px] text-tertiary"></i>
            <input
              id="password"
              type={showPassword ? 'text' : 'password'}
              bind:value={password}
              placeholder="••••••••"
              autocomplete="current-password"
              aria-invalid={!!fieldErrors.password}
              class="w-full ps-9 pe-9 py-2.5 rounded-lg text-[12.5px] outline-none bg-sunken-bordered"
            />
            <button type="button" class="absolute top-1/2 -translate-y-1/2 end-3 text-tertiary" aria-label={showPassword ? t('auth.login.hidePassword') : t('auth.login.showPassword')} onclick={() => (showPassword = !showPassword)}>
              <i class={showPassword ? 'icon-eye-off text-[14px]' : 'icon-eye text-[14px]'}></i>
            </button>
          </div>
          {#if fieldErrors.password}<p class="text-[11.5px] mt-1 text-[var(--color-danger-600)]">{fieldErrors.password}</p>{/if}
        </div>

        <label class="flex items-center gap-2 text-[12px] font-medium">
          <input type="checkbox" class="size-3.5 rounded" bind:checked={remember} />
          {t('auth.login.remember')}
        </label>

        <Turnstile bind:this={capEl} bind:token={cap} />
        <button type="submit" disabled={loading || lockedSeconds > 0 || (captchaOn && !cap)} class="btn btn-primary w-full justify-center !text-[13px] disabled:opacity-60">
          {t('auth.login.submit')}<i class={loading ? 'icon-loader-circle animate-spin text-[13px]' : 'icon-arrow-right text-[13px]'}></i>
        </button>
      </form>
      {/if}

      <p class="text-center text-[12.5px] mt-6 text-tertiary">
        {t('auth.login.noAccount')} <a href="/register" class="font-semibold text-primary-600">{t('auth.login.createOne')}</a>
      </p>

      <div class="grid gap-3 mt-4 {apkReady ? 'sm:grid-cols-2' : ''}">
      {#if apkReady}
        <a href="{API_URL}/public/mobile/apk" download class="btn btn-outline w-full justify-center !text-[12.5px] font-bold tracking-wide">
          <BrandLogo kind="icon" class="h-4 w-4" />{t('auth.login.downloadApkDirect')}
        </a>
      {/if}
      <a
        href={PLAY_URL}
        target="_blank"
        rel="noopener noreferrer"
        class="btn btn-outline w-full justify-center !text-[12.5px] font-bold tracking-wide"
      >
        <svg class="w-[16px] h-[16px]" viewBox="0 0 24 24" aria-hidden="true"><path fill="#00D7FE" d="M3.6 1.6c-.3.3-.5.8-.5 1.4v18c0 .6.2 1.1.5 1.4l.1.1L13.8 12.4v-.2L3.7 1.5z"/><path fill="#FFCE00" d="M17.2 15.8l-3.4-3.4v-.2l3.4-3.4.1.1 4 2.3c1.1.6 1.1 1.7 0 2.4l-4 2.2z"/><path fill="#FF3A44" d="M17.3 15.7l-3.5-3.5L3.6 22.4c.4.4 1 .4 1.7.1l12-6.8"/><path fill="#00F076" d="M17.3 8.7L5.3 1.9c-.7-.4-1.3-.3-1.7.1l10.2 10.2z"/></svg>{t('auth.login.downloadApk')}
      </a>
      </div>
    </div>

    <div class="relative w-full max-w-[400px] mx-auto">
      <LoginFooter />
    </div>
  </div>

  <!-- Right: brand panel -->
  <div class="hidden lg:flex relative items-center justify-center p-12 overflow-hidden u-background-linear-gradient-150deg-color-primary-700-color-pr">
    <div class="absolute inset-0 opacity-10 u-background-image-radial-gradient-circle-at-20-20-white-1px-t"></div>
    <div class="relative max-w-[440px] w-full">
      <h2 class="font-display font-bold text-[24px] text-white">{t('auth.promo.headline')}</h2>
      <div class="space-y-3 mt-5">
        {#each points as key (key)}
          <div class="flex items-start gap-2 text-[12.5px] text-white">
            <i class="icon-check-circle-2 text-[15px] shrink-0 mt-px u-color-color-success-400"></i>{t(key)}
          </div>
        {/each}
      </div>

      <TransactionFeed />
    </div>
  </div>
</div>
