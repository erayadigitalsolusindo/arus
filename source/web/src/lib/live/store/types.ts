import type { LiveSummary } from '#lib/live/sales.svelte.ts';

/** Nota yang diperankan di adegan. outlet_name/tenant_name hanya terisi di pantauan lintas tenant. */
export type SceneSale = Omit<LiveSummary['recent'][number], 'cashier' | 'member'> & { outlet_name?: string; tenant_name?: string };
export type SceneData = { recent: SceneSale[] } & Partial<Pick<LiveSummary, 'timezone' | 'sales' | 'returns' | 'net'>>;
