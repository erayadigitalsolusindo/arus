// Template struk bertag (diedit lewat kode di Desain struk). Satu baris template = satu baris struk:
//   {center}{bold}{big}{title}{right}{opt}{lr}  — awalan baris (boleh digabung: {center bold}); {lr}Kiri|Kanan = dua kolom
//   {store.name} {doc_no} {total} …              — variabel; tag tak dikenal dicetak apa adanya (editor memberi peringatan)
//   {opt}                                       — baris dibuang bila ada variabel di baris itu yang kosong
//   {rule} {logo} {@info} {@items} {@totals} {@payments} — garis, logo, dan blok bawaan aplikasi
//   {each items} … {/each} (juga payments)       — ulangi baris di dalamnya per barang / per pembayaran
// Font tetap bawaan printer; templat kosong = desain blok bawaan (receipt.ts).
import type { ReceiptLine } from '#lib/pos/receipt.ts';
import type { ReceiptStyle } from '#lib/pos/receiptStyle.ts';

export const DEFAULT_TEMPLATE = `{logo}
{center}{title}{store.name}
{center opt}{store.outlet}
{center opt}{store.address}
{center opt}{store.phone}
{center opt}{store.header}
{rule}
{@info}
{rule}
{@items}
{rule}
{@totals}
{rule}
{@payments}
{rule}
{center opt}{store.footer}
`;

export const TEMPLATE_VARS = [
  'store.name', 'store.outlet', 'store.code', 'store.address', 'store.phone', 'store.header', 'store.footer',
  'doc_no', 'queue_no', 'date', 'cashier', 'member', 'salesperson', 'note', 'status', 'copy',
  'subtotal', 'discount', 'service_charge', 'tax_store', 'tax_gov', 'other_cost', 'surcharge', 'total', 'paid', 'change', 'receivable', 'saved', 'points_earned'
] as const;
export const ITEM_VARS = ['item.name', 'item.sku', 'item.qty', 'item.unit', 'item.price', 'item.total', 'item.discount', 'item.options', 'item.payer'] as const;
export const PAYMENT_VARS = ['pay.method', 'pay.amount', 'pay.ref', 'pay.code', 'pay.payer', 'pay.total'] as const;
export const TEMPLATE_BLOCKS = ['info', 'items', 'totals', 'payments'] as const;
export const MAX_TEMPLATE = 4000;

type Flag = 'center' | 'right' | 'bold' | 'big' | 'title' | 'opt' | 'lr';
const FLAGS: readonly string[] = ['center', 'right', 'bold', 'big', 'title', 'opt', 'lr'];
const DIRECTIVE = /^\{((?:center|right|bold|big|title|opt|lr)(?: (?:center|right|bold|big|title|opt|lr))*)\}/;
const VAR = /\{([a-z_]+(?:\.[a-z_]+)?)\}/g;
const EACH = /^\{each (items|payments)\}$/;
const KNOWN_TAGS = new Set<string>([...TEMPLATE_VARS, ...ITEM_VARS, ...PAYMENT_VARS, 'rule', 'logo', ...TEMPLATE_BLOCKS.map((b) => `@${b}`), 'each items', 'each payments', '/each']);

export type TemplateCtx = {
  w: number;
  rule: string;
  style: ReceiptStyle;
  vars: Record<string, string>;
  /** Baris yang memakai variabel ini dibuang (tagihan sementara: nomor nota dan pembayaran). */
  drop?: readonly string[];
  rows: { items: Record<string, string>[]; payments: Record<string, string>[] };
  logo: () => ReceiptLine[];
  blocks: Record<(typeof TEMPLATE_BLOCKS)[number], () => ReceiptLine[]>;
  wrap: (s: string, w: number) => string[];
  center: (s: string, w: number) => string;
  lr: (l: string, r: string, w: number) => string;
};

/** Peringatan untuk editor: tag tak dikenal dan blok {each} yang tidak berpasangan. */
export function lintTemplate(tpl: string): { line: number; tag: string }[] {
  const out: { line: number; tag: string }[] = [];
  let open = 0;
  tpl.split(/\r\n?|\n/).forEach((text, i) => {
    let rest = text;
    for (let m = DIRECTIVE.exec(rest); m; m = DIRECTIVE.exec(rest)) rest = rest.slice(m[0].length);
    for (const m of rest.matchAll(/\{([^{}]*)\}/g)) {
      const tag = m[1];
      if (FLAGS.includes(tag.split(' ')[0]) && tag.split(' ').every((f) => FLAGS.includes(f))) continue; // awalan di tengah baris tak berlaku
      if (!KNOWN_TAGS.has(tag)) out.push({ line: i + 1, tag: m[0] });
    }
    const t = text.trim();
    if (EACH.test(t)) open++;
    else if (t === '{/each}') open--;
    if (open < 0 || open > 1) {
      out.push({ line: i + 1, tag: t });
      open = Math.max(0, Math.min(1, open));
    }
  });
  if (open > 0) out.push({ line: 0, tag: '{each …}' });
  return out;
}

export function renderTemplate(tpl: string, ctx: TemplateCtx): ReceiptLine[] {
  const out: ReceiptLine[] = [];
  const lines = tpl.replace(/\r\n?/g, '\n').split('\n');
  if (lines.at(-1) === '') lines.pop(); // baris kosong akibat newline penutup

  const emit = (line: string, vars: Record<string, string>) => {
    const trimmed = line.trim();
    if (trimmed === '{rule}') return void (ctx.rule && out.push({ text: ctx.rule.repeat(ctx.w) }));
    if (trimmed === '{logo}') return void out.push(...ctx.logo());
    const block = /^\{@(info|items|totals|payments)\}$/.exec(trimmed);
    if (block) return void out.push(...ctx.blocks[block[1] as keyof TemplateCtx['blocks']]());

    const flags = new Set<Flag>();
    let rest = line;
    for (let m = DIRECTIVE.exec(rest); m; m = DIRECTIVE.exec(rest)) {
      m[1].split(' ').forEach((f) => flags.add(f as Flag));
      rest = rest.slice(m[0].length);
    }
    let missing = false;
    let dropped = false;
    const text = rest.replace(VAR, (tag, key: string) => {
      if (ctx.drop?.includes(key)) dropped = true;
      if (!(key in vars)) return tag;
      if (!vars[key]) missing = true;
      return vars[key];
    });
    if (dropped) return;
    if (flags.has('opt') && (missing || !text.trim())) return;

    const bold = flags.has('bold') || flags.has('title');
    const base = { bold: bold || undefined, big: flags.has('big') || undefined };
    if (flags.has('lr')) {
      const cut = text.indexOf('|');
      const [l, r] = cut < 0 ? [text, ''] : [text.slice(0, cut), text.slice(cut + 1)];
      return void out.push({ text: ctx.lr(l.trimEnd(), r.trim(), ctx.w), ...base });
    }
    // Baris yang muat dicetak apa adanya (spasi awal/tengah dipertahankan); hanya yang kepanjangan dipecah per kata.
    for (const l of text.length <= ctx.w ? [text] : ctx.wrap(text, ctx.w)) {
      const placed = flags.has('center') ? ctx.center(l, ctx.w) : flags.has('right') ? l.padStart(ctx.w) : l;
      out.push({ text: placed, ...base, ...(flags.has('title') ? { title: ctx.style.title_size === 2, left: !flags.has('center') } : {}) });
    }
  };

  for (let i = 0; i < lines.length; i++) {
    const each = EACH.exec(lines[i].trim());
    if (!each) {
      emit(lines[i], ctx.vars);
      continue;
    }
    const body: string[] = [];
    for (i++; i < lines.length && lines[i].trim() !== '{/each}'; i++) body.push(lines[i]);
    for (const row of ctx.rows[each[1] as 'items' | 'payments']) for (const l of body) emit(l, { ...ctx.vars, ...row });
  }
  return out;
}
