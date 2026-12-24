import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig, loadEnv } from 'vite';

// Dev server tidak melayani index.html di dalam folder static/; nginx produksi sudah melakukannya.
const landingDir = {
  name: 'landing-dir-index',
  configureServer(server: import('vite').ViteDevServer) {
    server.middlewares.use((req, _res, next) => {
      if (req.url === '/landing' || req.url === '/landing/') req.url = '/landing/index.html';
      next();
    });
  }
};

// Ditulis SvelteKit sebagai <meta> di index.html (hash skrip bootstrap ikut build), jadi berlaku di semua server web.
// frame-ancestors tidak sah di <meta>: dipasang lewat header server (deploy/). Iframe srcdoc (struk, pratinjau landing)
// mewarisi kebijakan ini. Layanan luar baru di web = tambahkan di sini.
type KitCsp = NonNullable<NonNullable<Parameters<typeof sveltekit>[0]>['csp']>['directives'];
function csp(api: `http://${string}.${string}`, dev: boolean) {
  const google = 'https://accounts.google.com/gsi/';
  const turnstile = 'https://challenges.cloudflare.com';
  return {
    'default-src': ['self'],
    'script-src': ['self', `${google}client`, turnstile, ...(dev ? ['unsafe-inline' as const] : [])], // dev: CSP lewat header, ikut mengenai skrip tema di app.html
    'style-src': ['self', 'unsafe-inline', 'https://fonts.googleapis.com', `${google}style`, api], // api: CSS pratinjau landing
    'font-src': ['self', 'https://fonts.gstatic.com', api],
    'img-src': ['self', 'data:', 'blob:', 'https:', api], // https: = petak peta dan gambar bebas di landing tenant
    'connect-src': ['self', api, google, 'http://127.0.0.1:*', 'http://localhost:*'], // 127.0.0.1/localhost = print-agent
    'frame-src': [google, turnstile],
    'worker-src': ['self', 'blob:'], // blob: = pembuka berkas Excel (fflate)
    'object-src': ['none'],
    'base-uri': ['none'],
    'form-action': ['self']
  } satisfies KitCsp;
}

export default defineConfig(({ mode, command }) => ({
  plugins: [
    landingDir,
    tailwindcss(),
    sveltekit({
      // Mode SPA: semua route di-render di browser, fallback ke index.html.
      adapter: adapter({ fallback: 'index.html' }),
      csp: { directives: csp(new URL(loadEnv(mode, process.cwd()).VITE_API_URL || 'http://localhost:8080').origin as `http://${string}.${string}`, command === 'serve') }
    })
  ],
  server: { port: 5200, strictPort: true }
}));
