import { requirePermission } from '#lib/auth/session.svelte.ts';

export const load = () => requirePermission('simrs_resep');
