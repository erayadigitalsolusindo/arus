import { redirect } from '@sveltejs/kit';
import { homePath, posOnly, requireSession, waiterOnly } from '#lib/auth/session.svelte.ts';

// Wizard hanya untuk pengguna masuk; akun "Hanya Kasir" dan pelayan tidak ikut.
export async function load() {
  await requireSession();
  if (posOnly() || waiterOnly()) redirect(307, homePath());
}
