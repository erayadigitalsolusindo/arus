// Klien API pilihan menu (varian & tambahan, FR-MD-05). Satu kelompok dipakai banyak menu; hanya berlaku di outlet ber-Mode Restoran.
import { api } from '#lib/api/client.ts';

export type OptionChoice = { id: string; name: string; price: string; active: boolean };
export type OptionGroup = { id: string; name: string; min_select: number; max_select: number; active: boolean; item_count: number; choices: OptionChoice[] };
export type OptionItem = { id: string; sku: string; name: string };
/** Pilihan aktif untuk layar kasir: kelompok sekali saja, lalu daftar id kelompok per barang. */
export type OptionMenu = { groups: OptionGroup[]; items: Record<string, string[]> };
export type OptionGroupInput = {
  name: string;
  min_select: number;
  max_select: number;
  /** id hilang = pilihan baru; pilihan lama yang tidak dikirim akan dihapus. */
  choices: { id?: string; name: string; price: string; active: boolean }[];
  item_ids: string[];
};

export const optionGroups = {
  list: () => api<{ data: OptionGroup[] }>('/option-groups').then((r) => r.data),
  menu: () => api<OptionMenu>('/option-groups/menu'),
  items: (id: string) => api<{ data: OptionItem[] }>(`/option-groups/${id}/items`).then((r) => r.data),
  save: (id: string | null, input: OptionGroupInput) => api<{ id: string }>(id ? `/option-groups/${id}` : '/option-groups', { method: id ? 'PUT' : 'POST', body: JSON.stringify(input) }),
  setActive: (id: string, active: boolean) => api<{ id: string }>(`/option-groups/${id}/active`, { method: 'PUT', body: JSON.stringify({ active }) })
};
