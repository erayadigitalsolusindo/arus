// Desain struk per outlet: tata letak/ukuran + logo 1-bit. Font tetap bawaan printer. Server menyimpan & memvalidasi
// (outlet/receipt_style.go); di sini hanya bentuk datanya, nilai bawaan, dan pengolah logo (bit ↔ gambar ↔ ESC/POS).

export const BLOCKS = ['logo', 'store', 'info', 'items', 'totals', 'payments', 'footer'] as const;
export type ReceiptBlock = (typeof BLOCKS)[number];
export type RuleKind = 'dash' | 'equal' | 'dot' | 'none';

export type ReceiptStyle = {
  /** Urutan blok yang dicetak; blok yang tidak ada = disembunyikan. */
  blocks: ReceiptBlock[];
  title_size: 1 | 2;
  total_size: 1 | 2;
  rule: RuleKind;
  item_style: 'two' | 'one';
  align: 'center' | 'left';
  /** Lebar logo, persen lebar kertas (20..100). */
  logo_pct: number;
};

export const DEFAULT_STYLE: ReceiptStyle = { blocks: [...BLOCKS], title_size: 2, total_size: 2, rule: 'dash', item_style: 'two', align: 'center', logo_pct: 60 };

const RULE_CHAR: Record<Exclude<RuleKind, 'none'>, string> = { dash: '-', equal: '=', dot: '.' };
export const ruleChar = (r: RuleKind) => (r === 'none' ? '' : RULE_CHAR[r]);

/** Gaya dari server (bisa `{}`/rusak) → gaya lengkap yang aman dipakai; nilai tak dikenal jatuh ke bawaan. */
export function normalizeStyle(raw: unknown): ReceiptStyle {
  const r = (raw && typeof raw === 'object' ? raw : {}) as Partial<Record<keyof ReceiptStyle, unknown>>;
  const d = DEFAULT_STYLE;
  const pick = <T>(v: unknown, ok: readonly T[], fallback: T) => (ok.includes(v as T) ? (v as T) : fallback);
  const blocks = Array.isArray(r.blocks) ? [...new Set(r.blocks.filter((b): b is ReceiptBlock => BLOCKS.includes(b as ReceiptBlock)))] : [...d.blocks];
  const pct = typeof r.logo_pct === 'number' && r.logo_pct >= 20 && r.logo_pct <= 100 ? Math.round(r.logo_pct) : d.logo_pct;
  return {
    blocks,
    title_size: pick(r.title_size, [1, 2] as const, d.title_size),
    total_size: pick(r.total_size, [1, 2] as const, d.total_size),
    rule: pick(r.rule, ['dash', 'equal', 'dot', 'none'] as const, d.rule),
    item_style: pick(r.item_style, ['two', 'one'] as const, d.item_style),
    align: pick(r.align, ['center', 'left'] as const, d.align),
    logo_pct: pct
  };
}

/** Logo 1-bit: `bits` = baris demi baris, tiap baris dibulatkan ke 8 titik (w kelipatan 8), bit 1 = hitam, MSB dulu. */
export type Logo = { w: number; h: number; bits: Uint8Array };

export const MAX_LOGO_W = 576;
export const MAX_LOGO_H = 300;
/** Titik cetak efektif: kertas 58 mm = 384, 80 mm = 576 (huruf 12×24 → 32/48 kolom). */
export const paperDots = (paper: 58 | 80) => (paper === 80 ? 576 : 384);

/** "LEBARxTINGGI:base64" → Logo; null bila kosong/rusak. */
export function parseLogo(s: string): Logo | null {
  const m = /^(\d{1,3})x(\d{1,3}):([A-Za-z0-9+/]+={0,2})$/.exec(s);
  if (!m) return null;
  const w = Number(m[1]);
  const h = Number(m[2]);
  try {
    const bits = Uint8Array.from(atob(m[3]), (c) => c.charCodeAt(0));
    return w >= 8 && w <= MAX_LOGO_W && w % 8 === 0 && h >= 1 && h <= MAX_LOGO_H && bits.length === (w / 8) * h ? { w, h, bits } : null;
  } catch {
    return null;
  }
}

export function encodeLogo(l: Logo): string {
  let s = '';
  for (const b of l.bits) s += String.fromCharCode(b);
  return `${l.w}x${l.h}:${btoa(s)}`;
}

const isBlack = (l: Logo, x: number, y: number) => ((l.bits[y * (l.w / 8) + (x >> 3)] >> (7 - (x & 7))) & 1) === 1;

/** Skala ke lebar `w` (kelipatan 8) dengan rata-rata area lalu ambang 50% — cukup untuk logo garis/teks. */
export function scaleLogo(l: Logo, w: number): Logo {
  w = Math.max(8, Math.round(w / 8) * 8);
  if (w === l.w) return l;
  const h = Math.max(1, Math.round((l.h * w) / l.w));
  const bits = new Uint8Array((w / 8) * h);
  const k = l.w / w;
  for (let y = 0; y < h; y++) {
    const y0 = Math.floor(y * k);
    const y1 = Math.min(l.h, Math.max(y0 + 1, Math.ceil((y + 1) * k)));
    for (let x = 0; x < w; x++) {
      const x0 = Math.floor(x * k);
      const x1 = Math.min(l.w, Math.max(x0 + 1, Math.ceil((x + 1) * k)));
      let dark = 0;
      for (let yy = y0; yy < y1; yy++) for (let xx = x0; xx < x1; xx++) if (isBlack(l, xx, yy)) dark++;
      if (dark * 2 >= (y1 - y0) * (x1 - x0)) bits[y * (w / 8) + (x >> 3)] |= 0x80 >> (x & 7);
    }
  }
  return { w, h, bits };
}

/** Logo yang dicetak di kertas `paper` pada lebar `pct` persen. */
export const logoForPaper = (l: Logo, paper: 58 | 80, pct: number) => scaleLogo(l, (paperDots(paper) * pct) / 100);

/** Piksel RGBA (hasil canvas) → Logo: abu-abu (transparan dianggap putih) lalu ambang `threshold` 0..255. */
export function logoFromPixels(rgba: Uint8ClampedArray, w: number, h: number, threshold: number): Logo {
  const bytesPerRow = w / 8;
  const bits = new Uint8Array(bytesPerRow * h);
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      const i = (y * w + x) * 4;
      const a = rgba[i + 3] / 255;
      const gray = (0.299 * rgba[i] + 0.587 * rgba[i + 1] + 0.114 * rgba[i + 2]) * a + 255 * (1 - a);
      if (gray < threshold) bits[y * bytesPerRow + (x >> 3)] |= 0x80 >> (x & 7);
    }
  }
  return { w, h, bits };
}

/** Ukuran logo hasil unggah: lebar kelipatan 8 (≤ MAX_LOGO_W), tinggi ≤ MAX_LOGO_H, rasio dipertahankan. */
export function fitLogoSize(srcW: number, srcH: number): { w: number; h: number } {
  const scale = Math.min(1, MAX_LOGO_W / srcW, MAX_LOGO_H / srcH);
  const w = Math.max(8, Math.floor((srcW * scale) / 8) * 8);
  return { w, h: Math.max(1, Math.round((srcH * w) / srcW)) };
}

/** Logo → PNG data URL (hanya browser) untuk pratinjau dan cetak lewat browser. */
export function logoDataUrl(l: Logo): string {
  const canvas = document.createElement('canvas');
  canvas.width = l.w;
  canvas.height = l.h;
  const ctx = canvas.getContext('2d')!;
  const img = ctx.createImageData(l.w, l.h);
  for (let y = 0; y < l.h; y++) {
    for (let x = 0; x < l.w; x++) {
      const v = isBlack(l, x, y) ? 0 : 255;
      const i = (y * l.w + x) * 4;
      img.data[i] = img.data[i + 1] = img.data[i + 2] = v;
      img.data[i + 3] = 255;
    }
  }
  ctx.putImageData(img, 0, 0);
  return canvas.toDataURL('image/png');
}
