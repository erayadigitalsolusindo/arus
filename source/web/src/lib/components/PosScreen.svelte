<script lang="ts">
  import Select from '#lib/components/Select.svelte';
  import { onMount, untrack } from 'svelte';
  import { goto } from '$app/navigation';
  import { can, logout, posOnly, session, switchOutlet, waiterOnly } from '#lib/auth/session.svelte.ts';
  import OutletApprovalModal from '#lib/components/OutletApprovalModal.svelte';
  import { t, formatCurrency, formatDate, formatDateTime, type MessageKey } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';
  import { items, type Row, type BarcodeMatch } from '#lib/items/api.ts';
  import { optionGroups, type OptionChoice, type OptionGroup, type OptionMenu } from '#lib/items/options.ts';
  import { accessibleOutlets, activeFnbService, refreshOutlets } from '#lib/outlets/store.svelte.ts';
  import { afterDeposit, toCents, toMilli, centsToNumber, lineTotal } from '#lib/pos/money.ts';
  import { cartStorageKey, loadCart, saveCart, type CostEntry, type StoredCart, type StoredMember, type StoredOption, type StoredSalesperson } from '#lib/pos/cart-store.ts';
  import { erapay, eraFinal, type EraPayCharge } from '#lib/pos/erapay.ts';
  import { payChime } from '#lib/pos/chime.ts';
  import { loadPending, savePending, nextPendingNo, pendingStorageKey, MAX_PENDING, MAX_LABEL, type PendingNote } from '#lib/pos/pending-store.ts';
  import MemberPicker from '#lib/components/MemberPicker.svelte';
  import MemberCover from '#lib/components/MemberCover.svelte';
  import type { Lookup } from '#lib/members/api.ts';
  import { ApiError } from '#lib/api/client.ts';
  import { fieldMessage } from '#lib/i18n/errors.ts';
  import { formatNumber } from '#lib/i18n/index.ts';
  import AuthImage from '#lib/components/AuthImage.svelte';
  import Modal from '#lib/components/Modal.svelte';
  import TodaySalesModal from '#lib/components/TodaySalesModal.svelte';
  import Combobox from '#lib/components/Combobox.svelte';
  import { salespeopleLookup } from '#lib/catalog/api.ts';
  import PayModal from '#lib/components/PayModal.svelte';
  import ShiftOpenModal from '#lib/components/ShiftOpenModal.svelte';
  import ShiftCloseModal from '#lib/components/ShiftCloseModal.svelte';
  import { shifts, type Shift } from '#lib/shift/api.ts';
  import MenuOptionsModal from '#lib/components/MenuOptionsModal.svelte';
  import OrdersModal from '#lib/components/OrdersModal.svelte';
  import SplitBillModal from '#lib/components/SplitBillModal.svelte';
  import OrderStatusModal from '#lib/components/OrderStatusModal.svelte';
  import SoldOutModal from '#lib/components/SoldOutModal.svelte';
  import CancelModal, { type CancelInput } from '#lib/components/CancelModal.svelte';
  import { KitchenBoard } from '#lib/kitchen/board.svelte.ts';
  import { loadFloor, orders, type ItemCancel, type Order, type ServiceType } from '#lib/orders/api.ts';
  import type { FnbTable } from '#lib/outlets/api.ts';
  import VoucherModal from '#lib/components/VoucherModal.svelte';
  import MoneyInput from '#lib/components/MoneyInput.svelte';
  import { fitText } from '#lib/fitText.ts';
  import { focusOnMount } from '#lib/focus.ts';
  import { shortcuts as slotApi, SHORTCUT_SLOTS, type Shortcut } from '#lib/pos/shortcuts.ts';
  import PriceOverrideModal from '#lib/components/PriceOverrideModal.svelte';
  import type { Approver } from '#lib/approval/api.ts';
  import { newIdempotencyKey, sales, type Quote, type SaleInput } from '#lib/sales/api.ts';
  import { approvals as approvalApi } from '#lib/approval/api.ts';
  import { members as memberApi } from '#lib/members/api.ts';
  import { page } from '$app/state';
  import LanguageSwitcher from '#lib/components/LanguageSwitcher.svelte';
  import { initials } from '#lib/auth/initials.ts';

  /** Gambar pengganti kartu barang: 2 huruf (kata 1+2; satu kata → dua huruf awal), sama seperti mobile. */
  function itemInitials(name: string): string {
    const w = name.trim().split(/\s+/).filter(Boolean);
    return (w.length > 1 ? w[0]![0]! + w[1]![0]! : Array.from(w[0] ?? '').slice(0, 2).join('')).toUpperCase();
  }
  import { loadReceiptSettings, printErrorMessage, printLines, receiptLines } from '#lib/pos/receipt.ts';
  import { setPosLayout, posPath, type PosLayout } from '#lib/pos/layout.ts';

  // modern = tiga kolom (/kasir); classic = layar bergaya aplikasi desktop (/kasirb). Logika & dialognya sama.
  // waiter = mode pelayan (/pelayan): layar modern tanpa bayar, pelanggan, dan shift; server menolak semua jalur uang untuk izin pelayan.
  let { variant = 'modern', waiter = false }: { variant?: 'modern' | 'classic'; waiter?: boolean } = $props();
  const classic = $derived(variant === 'classic');
  const basePath = $derived(waiter ? '/pelayan' : classic ? '/kasirb' : '/kasir');

  // Satu baris keranjang. `price` = harga per satuan baris (string desimal dari API); `qty` = string yang diketik pengguna.
  type Line = { key: string; id: string; override: string | null; disc: string | null; discTotal: boolean; unitId: string | null; sku: string; name: string; unit: string; price: string; qty: string; goods: boolean; imageId: string | null; options?: StoredOption[]; note?: string; /** Sudah tersimpan di pesanan server: hanya dilihat. */ sent?: boolean; lineId?: string };

  const PAGE = 24;
  // Daftar shortcut yang ditampilkan di bantuan (F1); urutan = urutan kerja kasir.
  const KEY_GROUPS: { title: MessageKey; keys: [string, MessageKey][] }[] = [
    {
      title: 'pos.keys.groupMain',
      keys: [
        ['F1', 'pos.keys.help'],
        ['F2', 'pos.keys.search'],
        ['F3', 'pos.keys.qty'],
        ['F4', 'pos.keys.member'],
        ['F6', 'pos.keys.salesperson'],
        ['Ctrl+K', 'pos.keys.voucher'],
        ['F7', 'pos.keys.hold'],
        ['F8', 'pos.keys.pending'],
        ['F9', 'pos.keys.today'],
        ['F10 / Ctrl+Enter', 'pos.keys.pay'],
        ['Esc', 'pos.keys.escape']
      ]
    },
    {
      title: 'pos.keys.groupCart',
      keys: [
        ['Ctrl+↑ / Ctrl+↓', 'pos.keys.select'],
        ['Ctrl++ / Ctrl+-', 'pos.keys.qtyStep'],
        ['Ctrl+E', 'pos.keys.editPrice'],
        ['Ctrl+Del', 'pos.keys.remove']
      ]
    },
    {
      title: 'pos.keys.groupPay',
      keys: [
        ['F1', 'pos.mode.cash'],
        ['F2', 'pos.mode.credit'],
        ['F3', 'pos.mode.noncash'],
        ['F4', 'pos.mode.split'],
        ['End', 'pos.keys.save']
      ]
    }
  ];
  const money = (c: bigint) => formatCurrency(centsToNumber(c), { minimumFractionDigits: 2, maximumFractionDigits: 2 });

  // ---------- Katalog ----------
  let q = $state('');
  let rows = $state<Row[]>([]);
  let exact = $state<Row[]>([]); // kode/barcode persis dari halaman pertama (Enter langsung memasukkannya)
  let cursor = $state(''); // kosong = tidak ada halaman berikutnya
  let loading = $state(false);
  let loadError = $state('');
  let searchEl = $state<HTMLInputElement>();
  /** Pelayan memakai HP/tablet: jangan memunculkan papan ketik sebelum kolom cari diketuk. */
  const focusSearch = () => {
    if (!waiter || !matchMedia('(pointer: coarse)').matches) searchEl?.focus();
  };
  let seq = 0; // hanya respons terbaru yang dipakai (pencarian cepat berurutan)

  async function load(reset: boolean) {
    const mine = ++seq;
    loading = true;
    loadError = '';
    try {
      const res = await items.search(q.trim(), reset ? '' : cursor, PAGE);
      if (mine !== seq) return;
      if (reset) exact = res.exact;
      rows = mergeRows(reset ? exact : rows, res.data);
      cursor = res.next_cursor;
    } catch (e) {
      if (mine === seq) loadError = errorMessage(e);
    } finally {
      if (mine === seq) loading = false;
    }
  }

  /** Tambahkan baris baru tanpa duplikat (barang kode persis tampil paling atas dan bisa muncul lagi di daftar). */
  function mergeRows(base: Row[], more: Row[]): Row[] {
    const ids = new Set(base.map((r) => r.id));
    return [...base, ...more.filter((r) => !ids.has(r.id))];
  }

  let debounce: ReturnType<typeof setTimeout>;
  function onSearchInput() {
    clearTimeout(debounce);
    debounce = setTimeout(() => {
      typing = false;
      void load(true);
    }, 300);
  }

  onMount(() => {
    void load(true);
    void refreshOutlets();
    const editId = waiter ? null : page.url.searchParams.get('edit');
    if (!waiter) {
      void loadSlots();
      void loadShift(!editId);
    }
    focusSearch();
    if (editId) {
      void goto(basePath, { replaceState: true });
      void startEdit(editId);
    } else if (restored) flash(t('pos.restored', { count: restored.lines.length }));
    return () => clearTimeout(debounce);
  });

  // ---------- Keranjang ----------
  // Keranjang disimpan di browser (per tenant+outlet+kasir) agar selamat dari tab tertutup / mati lampu.
  // Mode pelayan punya simpanan sendiri: member, kupon, dan nota pending kasir tidak ikut terbawa.
  const storeUser = $derived(session.user && (waiter ? `${session.user.id}:waiter` : session.user.id));
  const storeKey = $derived(session.tenant && session.outlet && storeUser ? cartStorageKey(session.tenant.id, session.outlet.id, storeUser) : '');
  const restored = untrack(() => (storeKey ? loadCart(storeKey) : null));
  let cart = $state<Line[]>(restored ? restored.lines.map((l) => ({ ...l, override: null, disc: null, discTotal: false })) : []);

  const cartSnapshot = (): StoredCart => ({ lines: cart.map(({ override: _o, disc: _d, discTotal: _t, sent: _s, ...l }) => l), otherCost, costs: $state.snapshot(costs), taxOn, note, member: $state.snapshot(member), redeem, salesperson: $state.snapshot(salesperson), vouchers: $state.snapshot(vouchers) });

  $effect(() => {
    const snapshot = cartSnapshot();
    // shortcut: item yang belum dikirim ke pesanan terbuka hilang bila tab ditutup; simpan bersama id pesanannya bila ternyata mengganggu.
    if (storeKey && !editSale) saveCart(storeKey, order ? { ...snapshot, lines: [] } : snapshot);
  });

  // ---------- Nota pending ----------
  // Keranjang diparkir di browser (per tenant+outlet+kasir); dibuka lagi kapan saja. Harga & stok dihitung ulang oleh quote.
  const pendingKey = $derived(session.tenant && session.outlet && storeUser ? pendingStorageKey(session.tenant.id, session.outlet.id, storeUser) : '');
  let pending = $state<PendingNote[]>([]); // diisi efek di bawah
  let pendingOpen = $state(false);
  let todayOpen = $state(false);
  $effect(() => {
    const k = pendingKey; // pindah outlet/kasir = daftar lain
    untrack(() => (pending = k ? loadPending(k) : []));
  });
  function setPending(list: PendingNote[]) {
    pending = list;
    if (pendingKey) savePending(pendingKey, $state.snapshot(list));
  }
  /** Memarkir keranjang sekarang ke `list`; mengembalikan daftar baru + nomornya (null bila keranjang kosong). */
  function parkInto(list: PendingNote[], label = '', era?: EraPayCharge): { list: PendingNote[]; no: number } | null {
    if (!cart.length) return null;
    const no = nextPendingNo(list);
    const n: PendingNote = { ...cartSnapshot(), id: crypto.randomUUID(), no, at: Date.now(), label: label.trim().slice(0, MAX_LABEL), total: fresh ? centsToNumber(grand).toFixed(2) : null, ...(era ? { era } : {}) };
    return { list: [n, ...list], no };
  }
  let holdAsk = $state(false);
  let holdLabel = $state('');
  function askHold() {
    if (!cart.length || order) return;
    if (pending.length >= MAX_PENDING) return flash(t('pos.pendingFull', { max: MAX_PENDING }));
    holdLabel = member?.name ?? ''; // usulan: nama member bila ada
    holdAsk = true;
  }
  function holdCart() {
    holdAsk = false;
    if (pending.length >= MAX_PENDING) return flash(t('pos.pendingFull', { max: MAX_PENDING }));
    const r = parkInto(pending, holdLabel);
    if (!r) return;
    setPending(r.list);
    resetCart();
    flash(t('pos.pendingSaved', { no: r.no }));
  }
  function openPending(n: PendingNote) {
    if (order && !leaveOrder()) return;
    // Keranjang yang sedang berisi otomatis diparkir dulu (menggantikan slot nota yang dibuka).
    // Nota dengan tagihan QRISGate tetap di daftar sampai nota tersimpan, supaya tagihannya tidak hilang bila modal bayar ditutup.
    const resumable = !!n.era && !editSale;
    const rest = resumable ? pending : pending.filter((p) => p.id !== n.id);
    const parked = parkInto(rest);
    setPending(parked ? parked.list : rest);
    cart = n.lines.map((l) => ({ ...l, override: null, disc: null, discTotal: false }));
    otherCost = n.otherCost;
    costs = n.costs ?? [];
    taxOn = n.taxOn;
    note = n.note;
    member = n.member ?? null;
    redeem = n.redeem ?? '';
    salesperson = n.salesperson ?? null;
    vouchers = n.vouchers ?? [];
    approval = null;
    pendingOpen = false;
    flash(parked ? t('pos.pendingOpenedSwapped', { no: n.no, saved: parked.no }) : t('pos.pendingOpened', { no: n.no }));
    searchEl?.focus();
    if (resumable && n.era) {
      resumeEra = { noteId: n.id, charge: n.era };
      startPay();
    }
  }
  // ---------- Tunggu bayar QRISGate di latar belakang ----------
  // QRISGate tidak punya webhook: keranjang + tagihannya diparkir, lalu status tagihan dicek berkala selama nota pending masih ada.
  let resumeEra = $state<{ noteId: string; charge: EraPayCharge } | undefined>();
  function waitEra(c: EraPayCharge) {
    const base = resumeEra ? pending.filter((p) => p.id !== resumeEra!.noteId) : pending; // dibuka dari pending lalu ditunggu lagi: ganti, bukan gandakan
    if (base.length >= MAX_PENDING) return flash(t('pos.pendingFull', { max: MAX_PENDING }));
    const r = parkInto(base, member?.name ?? '', c);
    if (!r) return;
    setPending(r.list);
    resumeEra = undefined;
    paying = false;
    resetCart();
    eraFlash(t('pos.erapay.bgParked', { no: r.no }));
  }
  // Notifikasi QRIS dan pesanan siap tampil di atas layar (tidak menutupi tombol/tabel di bawah).
  let eraToast = $state('');
  let eraToastTimer: ReturnType<typeof setTimeout>;
  function eraFlash(msg: string) {
    eraToast = msg;
    clearTimeout(eraToastTimer);
    eraToastTimer = setTimeout(() => (eraToast = ''), 6000);
  }
  /** Batas tunggu bayar yang disarankan; hanya penanda di daftar, nota pending tidak pernah dihapus otomatis (kasir yang memutuskan). */
  const ERA_WAIT_MS = 10 * 60_000;
  const eraDeadline = (n: PendingNote) => (n.era?.started ?? n.at) + ERA_WAIT_MS;
  let nowMs = $state(Date.now()); // hitung mundur di daftar pending
  $effect(() => {
    if (!pendingOpen) return;
    nowMs = Date.now();
    const id = setInterval(() => (nowMs = Date.now()), 1000);
    return () => clearInterval(id);
  });
  const eraLeft = (n: PendingNote) => {
    const s = Math.max(0, Math.ceil((eraDeadline(n) - nowMs) / 1000));
    return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
  };
  let eraChecking = $state<string[]>([]); // id nota yang sedang dicek
  async function checkEra(n: PendingNote, manual = false) {
    if (!n.era || eraFinal(n.era.status) || eraChecking.includes(n.id)) return;
    eraChecking = [...eraChecking, n.id];
    try {
      let c: EraPayCharge;
      try {
        c = await erapay.get(n.era.id);
      } catch {
        if (manual) eraFlash(t('pos.erapay.bgCheckFailed'));
        return; // jaringan putus: status tidak diketahui, jangan dihapus; dicek lagi nanti
      }
      const no = n.label || t('pos.pendingNo', { no: n.no });
      if (c.status === n.era.status) {
        if (manual) eraFlash(t('pos.erapay.bgNotYet', { no }));
        return;
      }
      setPending(pending.map((p) => (p.id === n.id && p.era ? { ...p, era: { ...p.era, ...c } } : p)));
      if (c.status === 'succeeded') {
        payChime();
        eraFlash(t('pos.erapay.bgPaidToast', { no, amount: formatCurrency(Number(c.pay_amount ?? c.amount), 'IDR', { minimumFractionDigits: 2, maximumFractionDigits: 2 }) }));
      }
    } finally {
      eraChecking = eraChecking.filter((x) => x !== n.id);
    }
  }
  let eraPolling = false;
  $effect(() => {
    if (!pending.some((p) => p.era && !eraFinal(p.era.status))) return;
    const id = setInterval(async () => {
      if (eraPolling) return;
      eraPolling = true;
      try {
        for (const n of pending) {
          if (paying && resumeEra?.noteId === n.id) continue; // yang sedang dibayar di modal dipoll modalnya sendiri
          await checkEra(n);
        }
      } finally {
        eraPolling = false;
      }
    }, 4000);
    return () => clearInterval(id);
  });
  function renamePending(n: PendingNote, label: string) {
    const v = label.trim().slice(0, MAX_LABEL);
    if (v !== n.label) setPending(pending.map((p) => (p.id === n.id ? { ...p, label: v } : p)));
  }
  function deletePending(n: PendingNote) {
    if (!confirm(n.era && n.era.status !== 'failed' && n.era.status !== 'cancelled' ? t('pos.erapay.bgDeleteAsk', { no: n.no }) : t('pos.pendingDeleteAsk', { no: n.no }))) return;
    setPending(pending.filter((p) => p.id !== n.id));
  }

  // ---------- Pilihan menu (varian & tambahan), hanya outlet ber-Mode Restoran ----------
  type NewLine = Omit<Line, 'qty' | 'key' | 'override' | 'disc' | 'discTotal'>;
  let optionMenu = $state.raw<OptionMenu | null>(null);
  let choosing = $state.raw<{ line: NewLine; qty: string; groups: OptionGroup[] } | null>(null);
  async function loadOptions() {
    try {
      optionMenu = await optionGroups.menu();
    } catch (e) {
      flash(errorMessage(e));
    }
  }
  $effect(() => {
    if (activeFnbService()) untrack(() => void loadOptions());
  });
  function optionsFor(id: string): OptionGroup[] {
    if (!optionMenu || !activeFnbService()) return [];
    const ids = optionMenu.items[id] ?? [];
    return ids.flatMap((g) => optionMenu!.groups.find((x) => x.id === g) ?? []);
  }
  function pickOptions(choices: OptionChoice[]) {
    if (!choosing) return;
    const { line, qty } = choosing;
    const extra = choices.reduce((s, c) => s + toCents(c.price), 0n);
    add({ ...line, price: centsStr(toCents(line.price) + extra), options: choices.map(({ id, name }) => ({ id, name })) }, qty);
    choosing = null;
  }
  /** Menu sama dengan pilihan berbeda = baris berbeda. */
  const lineKey = (id: string, unit: string, options: StoredOption[] = []) => [id, unit, ...options.map((o) => o.id).sort()].join(':');
  const optionText = (l: { options?: StoredOption[] }) => (l.options ?? []).map((o) => o.name).join(', ');

  /** `qty` (string desimal, opsional) = jumlah yang langsung masuk; kosong/tak valid = 1. */
  function add(l: NewLine, qty = '') {
    if (soldOut.has(l.id)) return flash(`${l.name}: ${t('pos.issue.soldOut')}`);
    if (!l.options) {
      const groups = optionsFor(l.id);
      if (groups.length) return void (choosing = { line: l, qty, groups });
    }
    if (orderBusy) return flash(t('pos.orders.busy'));
    const base = lineKey(l.id, l.unit, l.options);
    const m = toMilli(qty) > 0n ? toMilli(qty) : 1000n;
    // Baris yang sudah terkirim atau bercatatan tidak digabung: catatannya hanya untuk porsi itu.
    const existing = cart.find((x) => !x.sent && !x.note?.trim() && lineKey(x.id, x.unit, x.options) === base);
    const key = existing?.key ?? (cart.some((x) => x.key === base) ? `${base}#${crypto.randomUUID()}` : base);
    if (existing) {
      existing.qty = fmtMilli(toMilli(existing.qty) + m);
      // Barang yang baru ditambah selalu naik ke paling atas supaya kasir langsung melihatnya.
      cart = [existing, ...cart.filter((x) => x !== existing)];
    } else {
      cart.unshift({ ...l, key, qty: fmtMilli(m), override: null, disc: null, discTotal: false });
    }
    highlight(key);
  }

  let cartEl = $state<HTMLElement>();
  let hotKey = $state('');
  let selKey = $state(''); // baris keranjang terpilih untuk shortcut Ctrl+↑/↓, Ctrl+±, Ctrl+Del, Ctrl+E
  let hotTimer: ReturnType<typeof setTimeout>;
  function highlight(key: string) {
    hotKey = key;
    selKey = key;
    cartEl?.scrollTo({ top: 0, behavior: 'smooth' });
    clearTimeout(hotTimer);
    hotTimer = setTimeout(() => (hotKey = ''), 1400);
  }

  function addRow(r: Row, qty = '') {
    add({ id: r.id, unitId: null, sku: r.sku, name: r.name, unit: r.unit, price: r.price, goods: r.kind === 'goods', imageId: r.main_image_id }, qty);
  }

  /** Tambah/kurangi qty memakai per-mil agar tidak ada galat float (mis. 0.1 + 0.2). */
  function bump(qty: string, by: number): string {
    const next = toMilli(qty) + BigInt(by * 1000);
    return next > 0n ? fmtMilli(next) : '1';
  }

  function fmtMilli(m: bigint): string {
    const i = m / 1000n;
    const f = (m % 1000n).toString().padStart(3, '0').replace(/0+$/, '');
    return f ? `${i}.${f}` : `${i}`;
  }

  const locked = (l: Line) => !!l.sent || orderBusy;
  const remove = (key: string) => {
    cart = cart.filter((l) => l.key !== key || locked(l));
    if (!needsApproval()) approval = null;
  };

  function normalizeQty(l: Line) {
    const m = toMilli(l.qty);
    l.qty = m > 0n ? fmtMilli(m) : '1';
  }

  // Harga, grosir, satuan, dan pajak dihitung SERVER (POST /sales/quote); layar hanya menampilkannya.
  let otherCost = $state(restored?.otherCost ?? '');
  // Rincian biaya lain-lain: bila ada, totalnya menggantikan isian tunggal `otherCost`.
  let costs = $state<CostEntry[]>(restored?.costs ?? []);
  let costsOpen = $state(false);
  const costsCents = $derived(costs.reduce((s, c) => s + toCents(c.amount), 0n));
  const centsStr = (c: bigint) => `${c / 100n}.${String(c % 100n).padStart(2, '0')}`;
  const otherCostValue = $derived(costs.length ? (costsCents > 0n ? centsStr(costsCents) : '') : otherCost.trim().replace(',', '.'));
  const otherCostCents = $derived(toCents(otherCostValue));
  function openCosts() {
    if (!costs.length) {
      // Isian tunggal yang sudah ada menjadi baris pertama rincian agar tidak hilang.
      costs = [{ label: '', amount: otherCostCents > 0n ? otherCostValue : '' }];
      otherCost = '';
    }
    costsOpen = true;
  }
  function closeCosts() {
    costs = costs.filter((c) => c.label.trim() !== '' || toCents(c.amount) > 0n);
    costsOpen = false;
  }
  /** Keterangan nota apa adanya; rincian biaya lain-lain dikirim terstruktur lewat `other_costs` (bukan ditempel ke teks). */
  const saleNote = () => note.trim();
  /** Rincian biaya lain-lain yang dikirim ke server; kosong = pakai isian tunggal `other_cost`. */
  const costRows = $derived(costs.filter((c) => toCents(c.amount) > 0n).map((c) => ({ name: c.label.trim(), amount: centsStr(toCents(c.amount)) })));
  const outletTax = $derived(accessibleOutlets.items.find((o) => o.id === session.outlet?.id));
  let taxOn = $state(restored?.taxOn ?? false);
  const pct = (v: string | number) => formatNumber(Number(v), { maximumFractionDigits: 2 });
  const calcTax = () => (taxOn = true);
  const cancelTax = () => (taxOn = false);

  let note = $state(restored?.note ?? '');

  // Member terpilih + poin yang ditukar. Saldo poin SELALU dari quote server (quote.member.points), bukan dari penyimpanan lokal.
  let member = $state<StoredMember | null>(restored?.member ?? null);
  let redeem = $state(restored?.redeem ?? '');
  // Salesman nota (opsional; kosong = Umum). Hanya label untuk laporan/komisi.
  let salesperson = $state<StoredSalesperson | null>(restored?.salesperson ?? null);
  // Kupon belanja (kode); potongan dihitung server pada quote. Dipakai sebelum pajak.
  let vouchers = $state<string[]>(restored?.vouchers ?? []);
  let voucherOpen = $state(false);
  let pickingSalesperson = $state(false);
  let spValue = $state('');
  let spLabel = $state('');
  function openSalesperson() {
    spValue = salesperson?.id ?? '';
    spLabel = salesperson?.name ?? '';
    pickingSalesperson = true;
  }
  function applySalesperson() {
    salesperson = spValue ? { id: spValue, name: spLabel } : null;
    pickingSalesperson = false;
    searchEl?.focus();
  }
  let pickingMember = $state(false);
  const redeemPoints = $derived(Math.max(0, Math.min(Number.parseInt(redeem, 10) || 0, 10_000_000)));
  function pickMember(m: Lookup) {
    member = { id: m.id, code: m.code, name: m.name, level: m.level, spend_per_point: m.spend_per_point, point_value: m.point_value, cover_image_id: m.cover_image_id };
    redeem = '';
    pickingMember = false;
    searchEl?.focus();
  }
  let redeemOpen = $state(false);
  function clearMember() {
    member = null;
    redeem = '';
  }
  const cartQty = $derived(cart.length);
  const totalQty = $derived(cart.reduce((s, l) => s + toMilli(l.qty), 0n));
  // Layar klasik: daftar barang hasil cari yang muncul di bawah kolom Kode Item.
  let suggestOpen = $state(false);
  const EXPAND_KEY = 'pos.classicExpanded';
  let expanded = $state(window.innerHeight < 700); // belum pernah dipilih: layar pendek langsung diperluas
  try {
    const saved = localStorage.getItem(EXPAND_KEY);
    if (saved === '0' || saved === '1') expanded = saved === '1';
  } catch {
    /* penyimpanan diblokir: abaikan */
  }
  /** Pindah tampilan kasir; pilihan diingat sehingga login berikutnya langsung ke tampilan itu. Keranjang ikut (tersimpan di peramban). */
  function switchLayout(to: PosLayout) {
    if (order && !leaveOrder()) return;
    setPosLayout(to);
    void goto(posPath(to));
  }
  function toggleExpanded() {
    expanded = !expanded;
    try {
      localStorage.setItem(EXPAND_KEY, expanded ? '1' : '0');
    } catch {
      /* penyimpanan diblokir: abaikan */
    }
  } // keranjang diperluas: kepala & isian nota disembunyikan
  let active = $state(-1); // baris hasil yang disorot (panah atas/bawah)
  let typing = $state(false); // true selama hasil pencarian belum menyusul ketikan terakhir
  // Hasil baru = sorotan kembali ke baris pertama (kode persis selalu paling atas).
  $effect(() => {
    active = rows.length ? 0 : -1;
  });
  $effect(() => {
    if (active >= 0) document.getElementById(`cl-opt-${active}`)?.scrollIntoView({ block: 'nearest' });
  });
  async function classicEnter() {
    await onEnter();
    if (!q.trim()) suggestOpen = false;
  }
  function classicKeydown(e: KeyboardEvent) {
    const open = suggestOpen && rows.length > 0;
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      if (!open) suggestOpen = true;
      else active = (active + 1) % rows.length;
    } else if (e.key === 'ArrowUp' && open) {
      e.preventDefault();
      active = active <= 0 ? rows.length - 1 : active - 1;
    } else if (e.key === 'Enter') {
      e.preventDefault();
      // Pindai barcode (hasil belum menyusul) tetap lewat jalur Enter biasa; selain itu sorotan yang dimasukkan.
      if (open && !typing && !loading && q.trim() && rows[active]) pickSuggest(rows[active]);
      else void classicEnter();
    } else if (e.key === 'Escape') suggestOpen = false;
  }
  function pickSuggest(r: Row) {
    addRow(r, qtyIn);
    q = '';
    qtyIn = '';
    typing = false;
    suggestOpen = false;
    void load(true);
    searchEl?.focus();
  }

  // forPay: sertakan persetujuan (PIN) untuk dikirim saat simpan nota; quote TIDAK pernah membawa PIN.
  const buildSale = (withNote = true, forPay = false): Omit<SaleInput, 'payments'> => ({
    lines: cart.filter((l) => !l.sent).map((l) => ({ item_id: l.id, ...(l.unitId ? { unit_id: l.unitId } : {}), qty: fmtMilli(toMilli(l.qty)), ...(l.override ? { unit_price: l.override } : {}), ...(l.disc ? { discount: discountOf(l) } : {}), ...(l.options?.length ? { options: l.options.map((o) => o.id) } : {}), ...(withNote && l.note?.trim() ? { note: l.note.trim() } : {}) })),
    ...(forPay && editSale && editApproverId ? { approval: { user_id: editApproverId, pin: editPin } } : forPay && approval && needsApproval() ? { approval: { user_id: approval.id, pin: approval.pin } } : {}),
    ...(costRows.length ? { other_costs: costRows } : otherCostValue && !costs.length ? { other_cost: otherCostValue } : {}),
    apply_tax: taxOn,
    ...(salesperson ? { salesperson_id: salesperson.id } : {}),
    ...(vouchers.length ? { voucher_codes: vouchers } : {}),
    ...(member ? { member_id: member.id, ...(redeemPoints > 0 ? { redeem_points: redeemPoints } : {}) } : {}),
    ...(withNote && saleNote() ? { note: saleNote() } : {}),
    // Jenis pesanan ikut di quote karena menentukan biaya layanan.
    ...(activeFnbService() && !order && !editSale ? { service_type: orderService, ...(forPay && newTable && orderService === 'dine_in' ? { table_id: newTable.id } : {}) } : {})
  });

  // Persetujuan ubah harga: penyetuju + PIN hanya di memori halaman ini; dibuang saat nota selesai/keranjang dikosongkan.
  let approval = $state<{ id: string; name: string; pin: string } | null>(null);
  let editing = $state<number | null>(null); // indeks baris yang sedang diubah harganya

  // ---------- Mode EDIT nota ----------
  // Nota diedit lewat revisi: keranjang diisi dari nota lama, quote memakai /sales/{id}/quote (harga baris lama dipertahankan,
  // stok/poin/kupon nota lama sudah diperhitungkan), simpan = PUT /sales/{id}. Penyetuju (PIN) hanya di memori halaman ini.
  type EditCtx = { id: string; docNo: string; revision: number; outletId: string };
  let editSale = $state<EditCtx | null>(null);
  let editReason = $state('');
  let editApprovers = $state<Approver[]>([]);
  let editApproverId = $state('');
  let editPin = $state('');
  const editReady = $derived(!editSale || (editReason.trim().length >= 3 && editApproverId !== '' && /^[0-9]{6}$/.test(editPin)));
  const approverOptions = $derived([{ value: '', label: t('pos.edit.approverPlaceholder'), disabled: true }, ...editApprovers.map((a) => ({ value: a.id, label: a.name }))]);

  function clearEdit() {
    editSale = null;
    editReason = '';
    editApproverId = '';
    editPin = '';
    editApprovers = [];
  }
  async function startEdit(id: string) {
    try {
      const s = await sales.get(id);
      if (s.status !== 'completed') return flash(errorMessage(new ApiError(409, 'SALE_NOT_EDITABLE', '')));
      if (s.outlet_id !== session.outlet?.id) return flash(errorMessage(new ApiError(409, 'OUTLET_MISMATCH', '')));
      // Keranjang yang sedang berisi diparkir dulu (tidak hilang).
      const parked = parkInto(pending, '');
      if (parked) setPending(parked.list);
      cart = s.lines.map((l, i) => {
        const hasDisc = Number(l.discount) > 0;
        // Nota dari pesanan bisa punya baris kembar.
        return { key: `${lineKey(l.item_id, l.unit, l.options)}#${i}`, note: l.note, options: l.options?.map(({ id, name }) => ({ id, name })), id: l.item_id, override: null, disc: hasDisc ? l.discount : null, discTotal: hasDisc, unitId: l.unit_id, sku: l.sku, name: l.name, unit: l.unit, price: l.unit_price, qty: l.qty, goods: true, imageId: null };
      });
      costs = s.other_costs.map((c) => ({ label: c.name, amount: c.amount }));
      otherCost = costs.length === 0 && Number(s.other_cost) > 0 ? s.other_cost : '';
      taxOn = Number(s.tax_store_pct) > 0 || Number(s.tax_gov_pct) > 0;
      note = s.note;
      salesperson = s.salesperson ?? null;
      vouchers = s.vouchers.map((v) => v.code);
      redeem = s.points_redeemed > 0 ? String(s.points_redeemed) : '';
      member = null;
      if (s.member) {
        const found = (await memberApi.lookup(s.member.code).catch(() => [])).find((m) => m.id === s.member?.id);
        member = found
          ? { id: found.id, code: found.code, name: found.name, level: found.level, spend_per_point: found.spend_per_point, point_value: found.point_value, cover_image_id: found.cover_image_id }
          : { id: s.member.id, code: s.member.code, name: s.member.name, level: '', spend_per_point: '0', point_value: '0', cover_image_id: null };
      }
      approval = null;
      editSale = { id: s.id, docNo: s.doc_no, revision: s.revision, outletId: s.outlet_id };
      editApprovers = await approvalApi.approvers('sale_edit').catch(() => []);
    } catch (e) {
      flash(t('pos.edit.loadFailed') + ' ' + errorMessage(e));
    }
  }
  function cancelEdit() {
    if (!confirm(t('pos.edit.cancelAsk'))) return;
    clearEdit();
    resetCart();
    if (can('sales_list', 'view')) void goto('/sales');
  }
  // Pindah outlet saat mengedit = edit batal (nota hanya bisa diedit dari outletnya).
  $effect(() => {
    const oid = editSale?.outletId;
    if (oid && session.outlet?.id && session.outlet.id !== oid) {
      untrack(() => {
        clearEdit();
        resetCart();
      });
    }
  });

  // ---------- Pesanan terbuka di server (Mode Restoran) ----------
  // Keranjang = item yang belum dikirim di depan, disusul isi pesanan dari server (sent). Urutannya sama dengan quote.lines.
  type OrderCtx = { id: string; no: number; label: string; service: ServiceType; table: string; outletId: string; cancels: ItemCancel[]; /** jumlah tagihan split bill yang sudah dibayar; '' = belum ada */ paid: string; /** DP reservasi yang memotong tagihan berikutnya; '' = tidak ada */ deposit: string };
  let order = $state<OrderCtx | null>(null);
  let orderBusy = $state(false); // sedang mengirim: keranjang dikunci supaya item yang baru diketik tidak tertimpa jawaban server
  let orderTick = $state(0); // naik = hitung ulang dan ambil isi pesanan terbaru
  let ordersMode = $state<'open' | 'move' | 'merge' | null>(null); // dialog meja & pesanan
  let newTable = $state<{ id: string; name: string } | null>(null); // meja kosong yang dipilih untuk pesanan berikutnya
  let orderTable = $state(''); // pilihan di dialog simpan; '' = tanpa meja
  let freeTables = $state.raw<FnbTable[]>([]);
  let orderAsk = $state(false);
  let orderLabel = $state('');
  let orderService = $state<ServiceType>('dine_in');
  const unsent = $derived(cart.filter((l) => !l.sent));
  const orderTitle = (o: OrderCtx) => [t('pos.orders.no', { no: o.no }), o.table || t(`pos.orders.${o.service}`), o.label].filter(Boolean).join(' · ');
  const ctxOf = (o: Order): OrderCtx => ({ id: o.id, no: o.queue_no, label: o.label, service: o.service_type, table: o.table_name ?? '', outletId: session.outlet?.id ?? '', cancels: o.cancels ?? [], paid: o.paid ?? '', deposit: o.deposit ?? '' });
  const closedError = () => new ApiError(409, 'ORDER_CLOSED', '');
  // Kirim ulang isi yang sama setelah gagal memakai kunci yang sama, jadi tidak tersimpan dua kali.
  let sendKey = { body: '', key: '' };
  function keyFor(body: string) {
    if (sendKey.body !== body) sendKey = { body, key: newIdempotencyKey() };
    return sendKey.key;
  }
  const sentLines = (q: Quote): Line[] =>
    q.lines.map((l, i) => ({ key: `sent:${l.line_id ?? i}`, sent: true, lineId: l.line_id, id: l.item_id, unitId: l.unit_id, sku: l.sku, name: l.name, unit: l.unit, price: l.unit_price, qty: l.qty, note: l.note, options: l.options?.map(({ id, name }) => ({ id, name })), goods: true, imageId: null, override: null, disc: null, discTotal: false }));
  /** Pesanan dibayar/dibatalkan dari perangkat lain: item yang belum dikirim tetap ada sebagai keranjang biasa. */
  function orderFailed(e: unknown) {
    if (order && e instanceof ApiError && (e.code === 'ORDER_CLOSED' || e.code === 'NOT_FOUND')) {
      cart = unsent;
      order = null;
    }
    orderTick++;
    flash(e instanceof ApiError && e.code === 'VALIDATION' ? validationText(e) : errorMessage(e));
  }
  function askOrder() {
    if (cart.some((l) => l.override || l.disc)) return flash(t('pos.orders.noOverride'));
    if (order) return void saveItems();
    orderLabel = '';
    orderTable = newTable?.id ?? '';
    orderAsk = true;
    void loadFreeTables();
  }
  async function loadFreeTables() {
    try {
      const f = await loadFloor();
      const taken = new Set(f.orders.map((o) => o.table_id));
      freeTables = f.areas.flatMap(([, list]) => list).filter((x) => !taken.has(x.id) && !f.booked.get(x.id)?.held);
    } catch {
      /* pesanan tetap bisa disimpan tanpa meja atau dengan meja yang sudah dipilih */
    }
  }
  const tableOptions = $derived([
    { value: '', label: t('pos.orders.noTable') },
    ...(newTable && !freeTables.some((x) => x.id === newTable?.id) ? [{ value: newTable.id, label: newTable.name }] : []),
    ...freeTables.map((x) => ({ value: x.id, label: x.area ? `${x.name} · ${x.area}` : x.name }))
  ]);
  /** Meja kosong diketuk: pesanan berikutnya untuk meja itu. Item yang sudah ada di keranjang biasa ikut. */
  function startAt(x: FnbTable) {
    if (order && !leaveOrder()) return;
    newTable = { id: x.id, name: x.name };
    orderService = 'dine_in';
    mobileTab = 'items';
    closeOrders();
    focusSearch();
  }
  async function moveOrder(x: FnbTable) {
    if (!order || orderBusy) return;
    orderBusy = true;
    try {
      const o = await orders.move(order.id, x.id);
      if (o.status !== 'open') throw closedError();
      order = ctxOf(o);
      closeOrders();
      flash(t('pos.orders.moved', { table: x.name }));
    } catch (e) {
      orderFailed(e);
    } finally {
      orderBusy = false;
    }
  }
  function askMerge() {
    if (unsent.length) return flash(t('pos.orders.mergeUnsaved'));
    ordersMode = 'merge';
  }
  /** Tagihan sementara: isinya dari server, hanya item yang sudah tersimpan di pesanan. */
  async function printBill() {
    if (!order || orderBusy) return;
    if (unsent.length) return flash(t('pos.orders.billUnsaved'));
    const title = orderTitle(order);
    orderBusy = true;
    try {
      const rc = await orders.bill(order.id, buildSale());
      const settings = loadReceiptSettings();
      await printLines(receiptLines(rc, settings.paper), settings);
      flash(t('pos.orders.billPrinted', { order: title }));
    } catch (e) {
      if (e instanceof ApiError) orderFailed(e);
      else flash(printErrorMessage(e));
    } finally {
      orderBusy = false;
    }
  }
  async function mergeOrder(into: Order) {
    if (!order || orderBusy) return;
    const target = orderTitle(ctxOf(into));
    if (!confirm(t('pos.orders.mergeAsk', { from: orderTitle(order), into: target }))) return;
    orderBusy = true;
    try {
      const o = await orders.merge(order.id, into.id);
      if (!o.quote) throw closedError();
      order = ctxOf(o);
      cart = sentLines(o.quote);
      closeOrders();
      flash(t('pos.orders.merged', { into: target }));
    } catch (e) {
      orderFailed(e);
    } finally {
      orderBusy = false;
    }
  }
  async function createOrder() {
    if (orderBusy) return;
    orderBusy = true;
    try {
      const input = { service_type: orderService, label: orderLabel.trim(), ...(orderService === 'dine_in' && orderTable ? { table_id: orderTable } : {}), lines: buildSale().lines };
      const o = await orders.create(input, keyFor(JSON.stringify(input)));
      sendKey = { body: '', key: '' };
      orderAsk = false;
      resetCart();
      if (waiter) ordersMode = 'open'; // pelayan lanjut ke meja berikutnya
      flash(t('pos.orders.saved', { no: o.queue_no }));
    } catch (e) {
      orderFailed(e);
      void loadFreeTables(); // mejanya mungkin baru saja dipakai perangkat lain
    } finally {
      orderBusy = false;
    }
  }
  /** Kirim item baru ke pesanan yang sedang dibuka, lalu tampilkan isi terbarunya. */
  async function sendItems(ctx: OrderCtx) {
    const lines = buildSale().lines;
    if (!lines.length) return;
    const o = await orders.add(ctx.id, lines, keyFor(ctx.id + JSON.stringify(lines)));
    sendKey = { body: '', key: '' };
    if (!o.quote) {
      cart = [];
      order = null;
      throw closedError();
    }
    cart = sentLines(o.quote);
  }
  async function saveItems() {
    if (!order || orderBusy) return;
    const { no } = order;
    orderBusy = true;
    try {
      await sendItems(order);
      resetCart();
      if (waiter) ordersMode = 'open';
      flash(t('pos.orders.saved', { no }));
    } catch (e) {
      orderFailed(e);
    } finally {
      orderBusy = false;
    }
  }
  let splitting = $state(false); // dialog split bill terbuka
  async function payOrder(split = false) {
    if (!order || orderBusy) return;
    const { id } = order;
    orderBusy = true;
    try {
      await sendItems(order);
      if (split || order.paid) return void (splitting = true); // yang sudah dibayar sebagian hanya bisa dilunasi per tagihan
      const o = await orders.quote(id, buildSale(false)); // total terbaru: perangkat lain mungkin baru menambah item
      if (!o.quote) throw closedError();
      cart = sentLines(o.quote);
      quote = o.quote;
      quoteError = '';
      quoteFor = cartKey;
      if (order) order.deposit = o.deposit ?? '';
      if (!o.quote.lines.some((l) => l.issue)) paying = true;
    } catch (e) {
      orderFailed(e);
    } finally {
      orderBusy = false;
    }
  }
  function splitClosed(done: boolean) {
    splitting = false;
    if (order && done) {
      flash(t('pos.split.done', { order: orderTitle(order) }));
      return saleDone();
    }
    // Isian ini tidak berlaku begitu ada tagihan yang dibayar.
    if (order) void orders.get(order.id).then((o) => o.paid && ((member = null), (redeem = ''), (vouchers = []), (otherCost = ''), (costs = []))).catch(() => {});
    orderTick++;
    void load(true);
  }
  async function openOrder(id: string) {
    if (orderBusy) return;
    if (order?.id === id) return closeOrders();
    if (order && !leaveOrder()) return;
    const carry = newTable || waiter ? unsent : []; // item untuk meja yang ternyata sudah dibuka perangkat lain ikut ke pesanannya
    orderBusy = true;
    try {
      const o: Order = await orders.get(id);
      if (!o.quote) throw closedError();
      const joins = carry.length > 0 && (waiter || (o.table_id === newTable?.id && !needsApproval())); // pelayan tidak punya nota pending: itemnya ikut ke pesanan yang dibuka
      if (!joins && cart.length && pending.length >= MAX_PENDING) return flash(t('pos.pendingFull', { max: MAX_PENDING }));
      const parked = joins ? null : parkInto(pending); // keranjang yang sedang berisi tidak hilang
      if (parked) setPending(parked.list);
      resetCart();
      order = ctxOf(o);
      cart = [...(joins ? carry : []), ...sentLines(o.quote)];
      ordersMode = null;
      mobileTab = 'cart';
      if (parked) flash(t('pos.pendingSaved', { no: parked.no }));
    } catch (e) {
      orderFailed(e);
    } finally {
      orderBusy = false;
    }
  }
  // ---------- Batal item yang sudah tersimpan (FR-RES-08) ----------
  let cancelId = $state<string | null>(null); // line_id yang dialognya terbuka
  const cancelLine = $derived(order ? cart.find((l) => l.lineId === cancelId) : undefined);
  let cancelKey = { body: '', key: '' };
  async function cancelItem({ reason, approval }: CancelInput, qty: string) {
    if (!order || !cancelLine?.lineId) return;
    const { id } = order;
    const input = { line_id: cancelLine.lineId, qty, from_qty: cancelLine.qty, reason };
    const body = JSON.stringify(input);
    if (cancelKey.body !== body) cancelKey = { body, key: newIdempotencyKey() };
    let o: Order;
    try {
      o = await orders.cancelItem(id, { ...input, approval }, cancelKey.key);
    } finally {
      orderTick++; // gagal bisa berarti pesanannya baru diubah perangkat lain: ambil isi terbarunya
    }
    cancelId = null;
    if (order?.id !== id) return;
    cart = o.quote ? [...unsent, ...sentLines(o.quote)] : unsent;
    order = o.quote ? ctxOf(o) : null;
    if (!order) flash(o.status === 'paid' ? t('pos.split.done', { order: t('pos.orders.no', { no: o.queue_no }) }) : t('pos.orders.cancelledAll'));
  }
  const sentKey = (lines: Line[]) => lines.map((l) => (l.sent ? `${l.lineId}=${l.qty};` : '')).join('');
  /** Perangkat lain mungkin mengubah pesanan yang sedang dibuka; hitung ulang hanya bila isinya memang beda. */
  async function syncOrder() {
    if (!order || paying || splitting || orderBusy) return;
    const { id } = order;
    const o = await orders.get(id).catch(() => null);
    if (!o || order?.id !== id || paying || splitting || orderBusy) return;
    if (!o.quote || sentKey(sentLines(o.quote)) !== sentKey(cart)) orderTick++;
  }
  function closeOrders() {
    ordersMode = null;
    orderTick++; // pesanan yang sedang dibuka mungkin baru dibatalkan dari daftar
  }
  /** Tutup tampilan pesanan (pesanannya tetap terbuka di server). false = kasir membatalkan karena ada item belum dikirim. */
  function leaveOrder(): boolean {
    if (orderBusy || (unsent.length > 0 && !confirm(t('pos.orders.leaveAsk')))) return false;
    resetCart();
    return true;
  }
  /** Kosongkan isian; isi pesanan yang sudah tersimpan tidak ikut terhapus. */
  function clearCart() {
    if (orderBusy) return;
    cart = cart.filter((l) => l.sent);
    approval = null;
    redeem = '';
    vouchers = [];
  }
  // ---------- Dapur: apa yang siap diantar ----------
  let statusOpen = $state(false);
  let soldOutOpen = $state(false);
  let floorTick = $state(0); // naik = ada pesanan yang berubah di perangkat mana pun
  const board = new KitchenBoard((next, prev) => {
    floorTick++;
    void syncOrder();
    const readyLines = (b: typeof next) => b.tickets.filter((x) => !x.cancelled).flatMap((x) => x.lines.filter((l) => l.status === 'ready' && !l.cancelled).map((l) => ({ l, x })));
    const known = new Set(readyLines(prev).map(({ l }) => l.id));
    const fresh = readyLines(next).filter(({ l }) => !known.has(l.id));
    if (!fresh.length) return;
    payChime([1175, 1568, 1175]);
    const { x } = fresh[0];
    eraFlash(t('kitchen.nowReady', { order: [t('pos.orders.no', { no: x.queue_no }), x.table_name].filter(Boolean).join(' · '), items: fresh.filter((f) => f.x === x).map(({ l }) => l.name).join(', ') }));
  });
  const readyCount = $derived(board.data?.tickets.filter((x) => !x.cancelled).reduce((n, x) => n + x.lines.filter((l) => l.status === 'ready' && !l.cancelled).length, 0) ?? 0);
  const fnb = $derived(activeFnbService() !== null);
  const soldOut = $derived(new Set(fnb ? board.data?.sold_out : []));
  $effect(() => {
    void session.outlet?.id;
    if (!fnb) return;
    board.restart();
    return () => board.stop();
  });

  // Pelayan mulai dari meja, kecuali masih ada item yang belum terkirim.
  $effect(() => {
    void session.outlet?.id;
    if (waiter && fnb) untrack(() => !cart.length && !order && (ordersMode = 'open'));
  });

  // Meja milik outlet: pindah outlet = pilihannya lepas.
  $effect(() => {
    void session.outlet?.id;
    untrack(() => (newTable = null));
  });
  // Pindah outlet: pesanan hanya bisa dibuka dari outletnya.
  $effect(() => {
    if (order && session.outlet?.id && session.outlet.id !== order.outletId) untrack(resetCart);
  });

  // Potongan manual disimpan per satuan (Rp) agar ikut menyesuaikan saat qty diubah; server menerima total potongan baris.
  function discountOf(l: Line): string {
    const c = l.discTotal ? toCents(l.disc ?? '0') : lineTotal(toCents(l.disc ?? '0'), toMilli(l.qty));
    return `${c / 100n}.${String(c % 100n).padStart(2, '0')}`;
  }
  const needsApproval = () => cart.some((l) => l.override || l.disc);
  function applyChange(i: number, patch: { override?: string | null; disc?: string | null; discTotal?: boolean }, ap: Approver, pin: string) {
    if (patch.override !== undefined) cart[i].override = patch.override;
    if (patch.disc !== undefined) cart[i].disc = patch.disc;
    if (patch.discTotal !== undefined) cart[i].discTotal = patch.discTotal;
    approval = { id: ap.id, name: ap.name, pin };
    editing = null;
  }
  function resetOverride(i: number) {
    cart[i].override = null;
    if (!needsApproval()) approval = null;
  }
  function resetDiscount(i: number) {
    cart[i].disc = null;
    cart[i].discTotal = false;
    if (!needsApproval()) approval = null;
  }

  let quote = $state<Quote | null>(null);
  let quoteFor = $state(''); // isi keranjang yang dihitung quote; beda dengan keranjang sekarang = quote basi
  let quoteError = $state('');
  let quoting = $state(false);
  const liveMember = $derived(quote?.member ?? null);
  const pointValue = $derived(Number(member?.point_value ?? 0));
  // Maksimum yang boleh ditukar: saldo poin, dan tidak melebihi nilai belanja (selain potongan lain).
  const redeemCap = $derived.by(() => {
    if (!quote || !liveMember || pointValue <= 0) return 0;
    const base = toCents(quote.subtotal) - (toCents(quote.discount) - toCents(quote.redeem_amount));
    return Math.max(0, Math.min(liveMember.points, Math.floor(Number(base) / 100 / pointValue)));
  });
  let qseq = 0;
  const saleBody = $derived(JSON.stringify(buildSale(false)));
  const cartKey = $derived(`${order?.id ?? ''}:${orderTick}:${cart.length - unsent.length}:${unsent.filter((l) => soldOut.has(l.id)).length}|${saleBody}`);
  async function quoteOrder(id: string, body: Omit<SaleInput, 'payments'>): Promise<Quote> {
    const o = await orders.quote(id, body);
    if (!o.quote) throw closedError();
    if (order?.id === id) {
      order.cancels = o.cancels ?? [];
      order.paid = o.paid ?? '';
      order.deposit = o.deposit ?? '';
    }
    return o.quote;
  }
  const fresh = $derived(quote !== null && quoteFor === cartKey && !quoteError);
  const grand = $derived(quote ? toCents(quote.total) : 0n);
  const due = $derived(afterDeposit(grand, toCents(order?.deposit ?? ''))); // yang masih harus dibayar tamu
  const serviceCharge = $derived(quote ? toCents(quote.service_charge) : 0n);
  const taxStore = $derived(quote ? toCents(quote.tax_store) : 0n);
  const taxGov = $derived(quote ? toCents(quote.tax_gov) : 0n);
  const issueTextOf = (r: Quote, i: number) => {
    const l = r.lines[i];
    if (l.issue === 'SOLD_OUT') return t('pos.issue.soldOut');
    if (l.issue === 'BELOW_COST') return t('pos.issue.belowCost');
    return toMilli(l.available ?? '0') <= 0n ? t('pos.issue.stockNone') : t('pos.issue.stock', { available: l.available ?? '0' });
  };
  const issueOf = (i: number) => (fresh ? (quote?.lines[i]?.issue ?? null) : null);
  const issueText = (i: number) => (quote?.lines[i]?.issue ? issueTextOf(quote, i) : '');
  /** Pesan galat validasi quote: kupon yang tak lagi sah disebut dengan kodenya agar kasir tahu mana yang harus dilepas. */
  function validationText(e: ApiError): string {
    if (Object.values(e.fields).includes('SPLIT_UNSUPPORTED')) return fieldMessage('SPLIT_UNSUPPORTED') ?? '';
    for (const [k, c] of Object.entries(e.fields)) {
      if (!k.startsWith('voucher_codes')) continue;
      const code = vouchers[Number(k.split('.')[1])];
      const msg = fieldMessage(c) ?? errorMessage(e);
      return code ? t('vouchers.pos.stale', { code, reason: msg }) : msg;
    }
    for (const [k, c] of Object.entries(e.fields)) {
      const m = /^lines\.(\d+)\.(options|item_id)$/.exec(k);
      if (m) return `${t('pos.lineError', { n: Number(m[1]) + 1, name: cart[Number(m[1])]?.name ?? '' })}: ${fieldMessage(c)}`;
    }
    if (e.fields.discount === 'BELOW_COST') return t('pos.issue.discountBelowCost');
    return fieldMessage(e.fields.redeem_points ?? e.fields.member_id) ?? errorMessage(e);
  }
  const hasIssue = $derived(fresh && !!quote?.lines.some((l) => l.issue));
  const lineTotalOf = (i: number) => (fresh && quote?.lines[i] ? toCents(quote.lines[i].line_total) : null);

  // Keranjang kosong = transaksi baru: biaya lain, pajak, dan keterangan sisa nota sebelumnya tidak ikut terbawa.
  $effect(() => {
    if (cart.length === 0) {
      untrack(() => {
        otherCost = '';
        costs = [];
        taxOn = false;
        note = '';
      });
    }
  });

  $effect(() => {
    const key = cartKey;
    if (!cart.length) {
      quote = null;
      quoteFor = key;
      quoteError = '';
      return;
    }
    const mine = ++qseq;
    const raw = saleBody;
    const orderId = order?.id;
    quoting = true;
    const timer = setTimeout(async () => {
      try {
        const body = JSON.parse(raw);
        const r = editSale ? await sales.quoteEdit(editSale.id, body) : orderId ? await quoteOrder(orderId, body) : await sales.quote(body);
        if (mine !== qseq) return;
        // Perangkat lain menambah atau membatalkan item: tampilkan, lalu efek ini menghitung ulang.
        const stored = orderId ? sentLines({ ...r, lines: r.lines.slice(unsent.length) }) : [];
        if (sentKey(stored) !== sentKey(cart)) cart = [...unsent, ...stored];
        const before = quote?.lines.filter((l) => l.issue).length ?? 0;
        quote = r;
        quoteError = '';
        const bad = r.lines.findIndex((l) => l.issue);
        if (bad >= 0 && r.lines.filter((l) => l.issue).length > before) flash(`${cart[bad]?.name ?? ''}: ${issueTextOf(r, bad)}`);
      } catch (e) {
        if (mine !== qseq) return;
        if (orderId && e instanceof ApiError && (e.code === 'ORDER_CLOSED' || e.code === 'NOT_FOUND')) return orderFailed(e);
        quote = null;
        quoteError = e instanceof ApiError && e.code === 'VALIDATION' ? validationText(e) : errorMessage(e);
        // Pilihan baru saja diubah atau habis: muat ulang supaya barang bisa ditambahkan lagi dengan pilihan terbaru.
        if (e instanceof ApiError && Object.keys(e.fields).some((k) => k.endsWith('.options'))) void loadOptions();
      } finally {
        if (mine === qseq) {
          quoteFor = key;
          quoting = false;
        }
      }
    }, 200);
    return () => clearTimeout(timer);
  });

  // ---------- Bayar ----------
  let paying = $state(false);

  // ---------- Shift kasir ----------
  // Nota baru hanya bisa disimpan bila kasir punya shift terbuka di outlet aktif (server menegakkan: SHIFT_REQUIRED).
  // undefined = belum dimuat; null = belum ada shift terbuka.
  let shift = $state<Shift | null | undefined>(undefined);
  let shiftOpenDlg = $state(false);
  let shiftCloseId = $state<string | null>(null); // dipegang terpisah: layar "shift ditutup" tetap tampil setelah shift = null
  async function loadShift(ask: boolean) {
    try {
      shift = await shifts.current();
      if (!shift && ask && !editSale) shiftOpenDlg = true;
    } catch (e) {
      flash(errorMessage(e));
    }
  }
  /** Bayar: tanpa shift terbuka, buka shift dulu (edit nota tidak butuh shift). */
  function startPay(split = false) {
    if (!editSale && shift === null) {
      shiftOpenDlg = true;
      return;
    }
    if (order) return void payOrder(split);
    paying = true;
  }
  function shiftOpened(s: Shift) {
    shift = s;
    shiftOpenDlg = false;
    flash(t('shift.open.done', { doc: s.doc_no }));
    searchEl?.focus();
  }
  function resetCart() {
    cart = [];
    order = null;
    newTable = null;
    orderService = 'dine_in';
    approval = null;
    note = '';
    otherCost = '';
    costs = [];
    taxOn = false;
    member = null;
    redeem = '';
    salesperson = null;
    vouchers = [];
    focusSearch();
  }
  function saleDone() {
    paying = false;
    const wasEdit = editSale !== null;
    clearEdit();
    resetCart();
    void load(true); // stok berubah
    if (wasEdit && can('sales_list', 'view')) void goto('/sales');
  }

  // ---------- Pindai / Enter ----------
  let picks = $state<BarcodeMatch[] | null>(null);
  let toast = $state('');
  let toastTimer: ReturnType<typeof setTimeout>;
  function flash(msg: string) {
    toast = msg;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => (toast = ''), 3500);
  }

  function addMatch(m: BarcodeMatch, qty = '') {
    add({ id: m.id, unitId: m.matched === 'unit' ? m.unit_id : null, sku: m.sku, name: m.name, unit: m.unit, price: m.price, goods: true, imageId: null }, qty);
  }

  // Kolom QTY di sebelah pencarian: jumlah yang langsung masuk keranjang saat Enter (kosong = 1).
  let qtyIn = $state('');
  const focusQty = () => document.getElementById('pos-qty')?.focus();

  async function onEnter() {
    const code = q.trim();
    if (!code) {
      focusQty(); // dua-duanya kosong: Enter memindahkan fokus ke QTY
      return;
    }
    clearTimeout(debounce);
    const qty = qtyIn;
    try {
      const matches = (await items.byBarcode(code)).filter((m) => m.active);
      if (matches.length === 1) {
        addMatch(matches[0], qty);
        q = '';
        qtyIn = '';
        void load(true);
      } else if (matches.length > 1) {
        picks = matches;
      } else {
        // Bukan barcode: kode barang persis, atau pencarian nama yang menyisakan tepat satu barang, langsung ditambahkan.
        await load(true);
        const only = exact.length === 1 ? exact[0] : rows.length === 1 ? rows[0] : null;
        if (only) {
          addRow(only, qty);
          q = '';
          qtyIn = '';
          void load(true);
        } else if (rows.length === 0) flash(t('pos.notFound', { code }));
      }
    } catch (e) {
      flash(errorMessage(e));
    }
  }

  function onQtyEnter() {
    if (q.trim()) void onEnter();
    else searchEl?.focus(); // QTY terisi/kosong tanpa kode: kembali ke pencarian
  }

  function pickMatch(m: BarcodeMatch) {
    addMatch(m, qtyIn);
    picks = null;
    q = '';
    qtyIn = '';
    void load(true);
    searchEl?.focus();
  }

  // ---------- Tabel keranjang (hanya lihat) ----------
  let tableOpen = $state(false);
  let tableQ = $state('');
  const tableRows = $derived.by(() => {
    const s = tableQ.trim().toLowerCase();
    return cart.map((l, i) => ({ l, i })).filter(({ l }) => !s || l.name.toLowerCase().includes(s) || l.sku.toLowerCase().includes(s));
  });

  // ---------- Slot pintasan barang (16 slot per kasir, tersimpan di server) ----------
  let slots = $state<(Shortcut | null)[]>(Array(SHORTCUT_SLOTS).fill(null));
  function applySlots(list: Shortcut[]) {
    const next: (Shortcut | null)[] = Array(SHORTCUT_SLOTS).fill(null);
    for (const s of list) if (s.slot >= 1 && s.slot <= SHORTCUT_SLOTS) next[s.slot - 1] = s;
    slots = next;
  }
  async function loadSlots() {
    try {
      applySlots((await slotApi.list()).data);
    } catch (e) {
      flash(errorMessage(e));
    }
  }
  function addSlot(s: Shortcut) {
    if (!s.active) return flash(t('pos.slots.inactive'));
    add({ id: s.item_id, unitId: null, sku: s.sku, name: s.name, unit: s.unit, price: s.price, goods: s.kind === 'goods', imageId: s.main_image_id });
  }

  // Klik slot terisi = masuk keranjang; klik kanan / tekan lama (layar sentuh) = menu ganti/kosongkan; slot kosong = pilih barang.
  let slotsOpen = $state(false); // popup 16 tombol
  let slotMenu = $state<number | null>(null); // indeks slot (0-based) yang menunya terbuka
  let pressTimer: ReturnType<typeof setTimeout>;
  let longPressed = false;
  function slotPointerDown(e: PointerEvent, i: number) {
    longPressed = false;
    if (e.pointerType === 'mouse' || !slots[i]) return;
    pressTimer = setTimeout(() => ((longPressed = true), (slotMenu = i)), 550);
  }
  const slotPointerEnd = () => clearTimeout(pressTimer);
  function slotClick(i: number) {
    if (longPressed) return (longPressed = false);
    const s = slots[i];
    if (!s) return openAssign(i);
    addSlot(s);
    if (s.active) {
      slotsOpen = false; // satu klik = barang masuk keranjang, popup menutup
      searchEl?.focus();
    }
  }
  function slotContext(e: MouseEvent, i: number) {
    e.preventDefault();
    if (slots[i]) slotMenu = i;
    else openAssign(i);
  }
  async function clearSlot(i: number) {
    slotMenu = null;
    try {
      applySlots((await slotApi.clear(i + 1)).data);
    } catch (e) {
      flash(errorMessage(e));
    }
  }

  // Pemilih barang untuk mengisi slot.
  let assign = $state<number | null>(null); // indeks slot yang sedang diisi
  let quickQ = $state('');
  let quickRows = $state<Row[]>([]);
  let quickCursor = $state('');
  let quickLoading = $state(false);
  let quickSeq = 0;
  async function loadQuick(reset: boolean) {
    const mine = ++quickSeq;
    quickLoading = true;
    try {
      const res = await items.search(quickQ.trim(), reset ? '' : quickCursor, 24);
      if (mine !== quickSeq) return;
      quickRows = mergeRows(reset ? res.exact : quickRows, res.data);
      quickCursor = res.next_cursor;
    } catch (e) {
      if (mine === quickSeq) flash(errorMessage(e));
    } finally {
      if (mine === quickSeq) quickLoading = false;
    }
  }
  let quickDebounce: ReturnType<typeof setTimeout>;
  function openAssign(i: number) {
    slotMenu = null;
    assign = i;
    quickQ = '';
    void loadQuick(true);
  }
  function closeAssign() {
    assign = null;
    clearTimeout(quickDebounce);
    searchEl?.focus();
  }
  async function assignItem(r: Row) {
    const i = assign;
    if (i === null) return;
    try {
      applySlots((await slotApi.set(i + 1, r.id)).data);
      closeAssign();
    } catch (e) {
      flash(errorMessage(e));
    }
  }

  // ---------- Header / pemilih outlet / tema ----------
  let now = $state(new Date());
  $effect(() => {
    const id = setInterval(() => (now = new Date()), 1000);
    return () => clearInterval(id);
  });

  let outletBusy = $state(false);
  let outletSel = $state(session.outlet?.id ?? '');
  // Pindah outlet dari kasir butuh PIN Owner/Supervisor, kecuali pelakunya sendiri pemegang izin penyetuju.
  // Server memverifikasi ulang; modal hanya mengumpulkan penyetuju + PIN.
  let outletAsk = $state<{ id: string; name: string } | null>(null);
  async function changeOutlet(id: string) {
    if (!id || id === session.outlet?.id) return;
    if (can('outlet_switch', 'approve')) {
      await doSwitch(id);
      return;
    }
    outletAsk = { id, name: outletOptions.find((o) => o.id === id)?.name ?? '' };
  }
  function cancelOutletAsk() {
    outletAsk = null;
    outletSel = session.outlet?.id ?? '';
  }
  /** Melempar galat agar modal bisa menampilkannya; tanpa modal (penyetuju sendiri) galat jadi toast. */
  async function doSwitch(id: string, ap?: { user_id: string; pin: string }, rethrow = false) {
    outletBusy = true;
    try {
      await switchOutlet(id, { approval: ap });
      cart = []; // harga & stok berbeda per cabang: keranjang tidak dibawa pindah
      approval = null;
      cancelTax();
      await load(true);
      if (waiter) return;
      void loadSlots(); // harga efektif mengikuti outlet
      void loadShift(true); // shift berlaku per outlet
    } catch (err) {
      outletSel = session.outlet?.id ?? '';
      if (rethrow) throw err;
      flash(errorMessage(err));
    } finally {
      outletBusy = false;
    }
  }
  async function approveSwitch(approver: Approver, pin: string) {
    if (!outletAsk) return;
    await doSwitch(outletAsk.id, { user_id: approver.id, pin }, true);
    outletAsk = null;
  }
  const outletOptions = $derived(
    accessibleOutlets.items.length ? accessibleOutlets.items : session.outlet ? [{ id: session.outlet.id, name: session.outlet.name }] : []
  );

  let theme = $state<'light' | 'dark'>(document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light');
  function toggleTheme() {
    theme = theme === 'dark' ? 'light' : 'dark';
    document.documentElement.dataset.theme = theme;
    try {
      localStorage.setItem('theme', theme);
    } catch {
      /* penyimpanan diblokir: abaikan */
    }
  }

  const SIDE_KEY = 'pos.sideCollapsed';
  let sideCollapsed = $state(true); // awalnya tertutup; pilihan pengguna (buka) diingat
  try {
    sideCollapsed = localStorage.getItem(SIDE_KEY) !== '0';
  } catch {
    /* penyimpanan diblokir: abaikan */
  }
  function toggleSide() {
    sideCollapsed = !sideCollapsed;
    try {
      localStorage.setItem(SIDE_KEY, sideCollapsed ? '1' : '0');
    } catch {
      /* penyimpanan diblokir: abaikan */
    }
  }

  // Di bawah 1024 px layar dibagi tiga tab (Main / Barang / Keranjang); di atasnya tiga kolom berdampingan.
  type MobileTab = 'main' | 'items' | 'cart';
  const TAB_KEY = 'pos.mobileTab';
  let mobileTab = $state<MobileTab>('items');
  try {
    const saved = sessionStorage.getItem(TAB_KEY);
    if (saved === 'main' || saved === 'items' || saved === 'cart') mobileTab = saved;
  } catch {
    /* penyimpanan diblokir: abaikan */
  }
  function setTab(tab: MobileTab) {
    mobileTab = tab;
    try {
      sessionStorage.setItem(TAB_KEY, tab);
    } catch {
      /* penyimpanan diblokir: abaikan */
    }
  }
  const tabs: { id: MobileTab; label: MessageKey; icon: string }[] = [
    { id: 'main', label: 'pos.tabs.main', icon: 'icon-layout-dashboard' },
    { id: 'items', label: 'pos.tabs.items', icon: 'icon-package' },
    { id: 'cart', label: 'pos.tabs.cart', icon: 'icon-shopping-cart' }
  ];

  function toggleFullscreen() {
    if (document.fullscreenElement) void document.exitFullscreen();
    else void document.documentElement.requestFullscreen?.();
  }

  // ---------- Shortcut keyboard (daftar lengkap: F1) ----------
  let keysOpen = $state(false);
  const payDisabled = $derived(waiter || !fresh || quoting || hasIssue || grand <= 0n || !editReady || orderBusy);
  const orderSaveDisabled = $derived(!unsent.length || !fresh || quoting || hasIssue || orderBusy);

  /** QTY di baris keranjang: Enter / ↓ ke QTY baris berikutnya (baris terakhir → kolom cari), ↑ ke baris sebelumnya. */
  function qtyNav(e: KeyboardEvent, key: string) {
    if (e.key !== 'Enter' && e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    e.preventDefault();
    const inputs = [...document.querySelectorAll<HTMLInputElement>('input[data-cart-qty]')];
    const at = inputs.indexOf(e.currentTarget as HTMLInputElement);
    const next = e.key === 'ArrowUp' ? at - 1 : at + 1;
    selKey = key;
    if (next < 0) return;
    if (next >= inputs.length) return void searchEl?.focus();
    inputs[next].focus();
  }

  function selectLine(step: number) {
    if (!cart.length) return;
    const i = cart.findIndex((l) => l.key === selKey);
    const next = i < 0 ? 0 : (i + step + cart.length) % cart.length;
    selKey = cart[next].key;
    document.getElementById(`cart-line-${next}`)?.scrollIntoView({ block: 'nearest' });
  }

  function onkeydown(e: KeyboardEvent) {
    // Dialog terbuka (bayar, member, pending, …): biarkan dialog yang menangani tombolnya sendiri.
    if (document.querySelector('[role="dialog"][aria-modal="true"]')) {
      if (e.key === 'F1') e.preventDefault(); // F1 = bantuan peramban
      return;
    }
    const ctrl = e.ctrlKey || e.metaKey;
    if (waiter && (ctrl ? ['k', 'e'].includes(e.key.toLowerCase()) : ['F1', 'F4', 'F6', 'F7', 'F8', 'F9'].includes(e.key))) return e.preventDefault(); // tombol khusus kasir
    const sel = cart.findIndex((l) => l.key === selKey);
    const act = (fn: () => void) => {
      e.preventDefault();
      fn();
    };
    switch (e.key) {
      case 'F1':
        return act(() => (keysOpen = true));
      case 'F5':
        if (classic) return act(() => void load(true));
        return;
      case 'F2':
        return act(() => {
          searchEl?.focus();
          searchEl?.select();
        });
      case 'F3':
        return act(() => (document.getElementById('pos-qty') as HTMLInputElement | null)?.select());
      case 'F4':
        return act(() => (pickingMember = true));
      case 'F6':
        return act(openSalesperson);
      case 'F7':
        return act(() => {
          if (cart.length && !editSale && !order) askHold();
        });
      case 'F8':
        return act(() => (pendingOpen = true));
      case 'F9':
        return act(() => (todayOpen = true));
      case 'F10':
        return act(() => {
          if (!payDisabled) startPay();
        });
      case 'Escape':
        if (q) act(() => ((q = ''), void load(true), searchEl?.focus()));
        return;
    }
    if (!ctrl) return;
    if (e.key === 'Enter' || e.key.toLowerCase() === 's') return act(() => !payDisabled && startPay());
    if (e.key.toLowerCase() === 'k') return act(() => (voucherOpen = true));
    if (classic && e.key.toLowerCase() === 'f') return act(() => document.getElementById('cl-cart-search')?.focus());
    if (e.key === 'ArrowUp') return act(() => selectLine(-1));
    if (e.key === 'ArrowDown') return act(() => selectLine(1));
    if (sel < 0) return;
    const line = cart[sel];
    const change = (fn: () => void) => act(() => !locked(line) && fn());
    if (e.code === 'Equal' || e.code === 'NumpadAdd') return change(() => issueOf(sel) !== 'STOCK_INSUFFICIENT' && (line.qty = bump(line.qty, 1)));
    if (e.code === 'Minus' || e.code === 'NumpadSubtract') return change(() => (line.qty = bump(line.qty, -1)));
    if (e.key === 'Delete') return change(() => {
      remove(line.key);
      selKey = cart[Math.min(sel, cart.length - 1)]?.key ?? '';
    });
    if (e.key.toLowerCase() === 'e') return change(() => !order && (editing = sel));
  }

  // Item pertama yang ditambahkan tidak perlu memicu muat ulang katalog; efek ini hanya menjaga fokus setelah modal.
  $effect(() => {
    if (!picks && !choosing) untrack(focusSearch);
  });
</script>

<svelte:head><title>{t(waiter ? 'pos.waiter.docTitle' : 'pos.docTitle')}</title></svelte:head>
<svelte:window {onkeydown} />

{#snippet orderBanner(btn: string)}
  {#if order}
    <div class="mx-3 mt-2 flex shrink-0 flex-wrap items-center gap-2 rounded-lg border border-[var(--color-primary-500)] bg-[color-mix(in_oklab,var(--color-primary-500)_10%,transparent)] px-3 py-2">
      <i class="icon-utensils text-[15px] text-[var(--color-primary-600)]"></i>
      <span class="min-w-32 grow truncate text-[13px] font-bold">{orderTitle(order)}{#if order.paid || order.deposit}<span class="block text-wrap text-[12px] font-semibold tabular-nums text-[var(--color-success-600)]">{[order.paid && `${t('pos.split.paid')} ${money(toCents(order.paid))}`, order.deposit && t('pos.reserve.dp', { amount: money(toCents(order.deposit)) }), t('pos.reserve.rest', { amount: money(due) })].filter(Boolean).join(' · ')}</span>{/if}</span>
      <div class="ms-auto flex flex-wrap justify-end gap-1.5">
        {#if order.service === 'dine_in'}<button type="button" class={btn} disabled={orderBusy} onclick={() => (ordersMode = 'move')}>{t('pos.orders.move')}</button>{/if}
        <button type="button" class={btn} disabled={orderBusy} onclick={printBill}><i class="icon-printer"></i> {t('pos.orders.bill')}</button>
        <button type="button" class={btn} disabled={orderBusy || !cart.length} onclick={() => startPay(true)}><i class="icon-users"></i> {t('pos.split.button')}</button>
        {#if !order.paid}<button type="button" class={btn} disabled={orderBusy} onclick={askMerge}>{t('pos.orders.merge')}</button>{/if}
        <button type="button" class={btn} disabled={orderBusy} onclick={leaveOrder}>{t('pos.orders.leave')}</button>
      </div>
    </div>
  {:else if newTable}
    <div class="mx-3 mt-2 flex shrink-0 items-center gap-2 rounded-lg border border-dashed border-[var(--color-primary-500)] px-3 py-2">
      <i class="icon-armchair text-[15px] text-[var(--color-primary-600)]"></i>
      <span class="min-w-0 grow truncate text-[13px] font-bold">{t('pos.orders.newAt', { table: newTable.name })}</span>
      <button type="button" class="{btn} shrink-0" onclick={() => (newTable = null)}>{t('pos.pendingCancel')}</button>
    </div>
  {:else if fnb && !editSale}
    <div class="mx-3 mt-2 flex shrink-0 gap-1.5" role="group" aria-label={t('pos.orders.service')}>
      {#each ['dine_in', 'takeaway'] as const as s (s)}
        <button type="button" class="{btn} grow {orderService === s ? '!border-[var(--color-primary-500)] !bg-[color-mix(in_oklab,var(--color-primary-500)_12%,transparent)] font-bold' : ''}" aria-pressed={orderService === s} onclick={() => (orderService = s)}><i class={s === 'dine_in' ? 'icon-utensils' : 'icon-shopping-bag'}></i> {t(`pos.orders.${s}`)}</button>
      {/each}
    </div>
  {/if}
{/snippet}

{#snippet lineNote(l: Line)}
  {#if activeFnbService() && !l.sent}
    <input bind:value={l.note} disabled={orderBusy} maxlength="200" autocomplete="off" aria-label={t('pos.orders.lineNote')} placeholder={t('pos.orders.lineNotePh')} class="mt-1.5 block h-8 w-full max-w-md rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-2 text-[12px] outline-none focus:border-[var(--color-primary-500)]" />
  {:else if l.note}
    <span class="block text-[12px] italic text-[var(--text-secondary)]">{l.note}</span>
  {/if}
{/snippet}

{#snippet cancelList()}
  {#if order?.cancels.length}
    <div class="rounded-md border border-dashed border-[var(--color-danger-500)] p-2.5 text-start text-[12.5px]">
      <p class="font-bold text-[var(--color-danger-600)]">{t('pos.orders.cancelledItems')}</p>
      <ul class="mt-1 space-y-1">
        {#each order.cancels as c, i (i)}
          <li class="leading-snug">
            <span class="font-semibold line-through">{formatNumber(Number(c.qty))}× {c.name}</span>
            <span class="block text-[11.5px] text-[var(--text-secondary)]">{c.reason} · {t('pos.orders.cancelledBy', { by: c.by, approver: c.approved_by })} · {formatDateTime(new Date(c.at), { timeStyle: 'short' })}</span>
          </li>
        {/each}
      </ul>
    </div>
  {/if}
{/snippet}

{#if !classic}
<div class="flex flex-col h-dvh overflow-hidden bg-[var(--surface-sunken)] text-[var(--text-primary)]">
  <!-- Bilah atas -->
  <header class="flex items-center gap-2 h-12 px-3 shrink-0 bg-[var(--surface-card)] border-b border-[var(--border-subtle)]">
    {#if posOnly() || waiterOnly()}
      <button type="button" class="header-icon-btn" aria-label={t('pos.logout')} title={t('pos.logout')} onclick={logout}><i class="icon-log-out text-[18px]"></i></button>
    {:else}
      <a href="/dashboard" class="header-icon-btn" aria-label={t('pos.back')} title={t('pos.back')}><i class="icon-arrow-left text-[18px]"></i></a>
    {/if}
    <span class="font-display font-extrabold tracking-tight text-[15px] uppercase text-[var(--color-primary-600)] truncate">{session.tenant?.name}</span>
    <span class="grow"></span>
    {#if activeFnbService() && !editSale}
      <!-- Di HP satu-satunya petunjuk meja mana yang sedang dilayani selama tab Barang terbuka. -->
      <button type="button" class="btn btn-sm max-w-40 shrink-0" title={t('pos.orders.button')} onclick={() => (ordersMode = 'open')}>
        <i class="icon-utensils text-[14px]"></i><span class="truncate">{order ? order.table || t('pos.orders.no', { no: order.no }) : (newTable?.name ?? t('pos.orders.tables'))}</span>
      </button>
      <button type="button" class="btn btn-sm shrink-0 {readyCount ? '!bg-[var(--color-success-600)] !text-white' : ''}" aria-label={`${t('kitchen.order')} (${readyCount})`} title={t('kitchen.order')} onclick={() => (statusOpen = true)}><i class="icon-concierge-bell text-[14px]"></i>{#if readyCount}<b class="tabular-nums">{readyCount}</b>{/if}</button>
      {#if !waiter}<button type="button" class="btn btn-sm shrink-0" aria-label={`${t('kitchen.soldOut.title')} (${soldOut.size})`} title={t('kitchen.soldOut.title')} onclick={() => (soldOutOpen = true)}><i class="icon-ban text-[14px]"></i>{#if soldOut.size}<b class="tabular-nums">{soldOut.size}</b>{/if}</button>{/if}
    {/if}
    {#if !waiter}
    <button type="button" class="header-icon-btn hidden sm:inline-flex" aria-label={t('pos.keys.title')} title={`${t('pos.keys.title')} (F1)`} onclick={() => (keysOpen = true)}>
      <i class="icon-keyboard text-[17px]"></i>
    </button>
    {/if}
    <LanguageSwitcher />
    <button type="button" class="header-icon-btn hidden sm:inline-flex" aria-label={t('pos.fullscreen')} title={t('pos.fullscreen')} onclick={toggleFullscreen}>
      <i class="icon-maximize text-[16px]"></i>
    </button>
    <button type="button" class="header-icon-btn" aria-label={t('pos.toggleTheme')} title={t('pos.toggleTheme')} onclick={toggleTheme}>
      <i class="{theme === 'dark' ? 'icon-sun' : 'icon-moon'} text-[16px]"></i>
    </button>
    <span class="flex items-center gap-2 ps-1">
      <span class="grid place-items-center size-8 rounded-full bg-[var(--color-primary-600)] text-white text-[12px] font-bold">{initials(session.user?.name)}</span>
      <span class="hidden sm:block text-[12.5px] font-semibold max-w-40 truncate">{session.user?.name}</span>
    </span>
  </header>

  <div class="flex-1 min-h-0 flex flex-col lg:grid {sideCollapsed ? 'lg:grid-cols-[48px_minmax(0,1fr)_400px]' : 'lg:grid-cols-[270px_minmax(0,1fr)_400px]'}">
    <!-- Kolom kiri: informasi outlet (bisa diciutkan agar katalog lebih lebar) -->
    {#if sideCollapsed}
      <aside class="hidden lg:flex flex-col items-center gap-3 py-3 min-h-0 bg-[var(--surface-card)] border-e border-[var(--border-subtle)]">
        <button type="button" class="header-icon-btn" aria-label={t('pos.expandInfo')} title={t('pos.expandInfo')} onclick={toggleSide}>
          <i class="icon-chevrons-right text-[18px]"></i>
        </button>
        <span class="text-[11px] font-bold uppercase tracking-wide text-[var(--text-secondary)] [writing-mode:vertical-rl] rotate-180">{session.outlet?.code}</span>
      </aside>
    {/if}
    <aside class="{mobileTab === 'main' ? 'flex' : 'max-lg:hidden'} {sideCollapsed ? 'lg:hidden' : 'lg:flex'} max-lg:flex-1 flex-col gap-3 p-3 min-h-0 overflow-y-auto bg-[var(--surface-card)] border-e border-[var(--border-subtle)]">
      <div class="flex items-center gap-1">
        <div class="grow text-center text-[11px] font-bold uppercase tracking-wide">{t('pos.info')} : {session.outlet?.code}</div>
        <button type="button" class="header-icon-btn max-lg:hidden" aria-label={t('pos.collapseInfo')} title={t('pos.collapseInfo')} onclick={toggleSide}>
          <i class="icon-chevrons-left text-[18px]"></i>
        </button>
      </div>
      <Select
        ariaLabel={t('pos.switchOutlet')}
        disabled={outletBusy || outletOptions.length < 2}
        bind:value={outletSel}
        onchange={changeOutlet}
        options={outletOptions.map((o) => ({ value: o.id, label: o.name }))}
      />

      {#if waiter}
        <p class="text-[12.5px] text-[var(--text-secondary)]">{t('pos.waiter.hint')}</p>
      {:else}
      <section class="rounded-lg border border-[var(--border-subtle)] p-3 space-y-2">
        <div class="text-[15px] font-bold text-[var(--color-primary-600)]">{t('pos.newReceipt')}</div>
        <dl class="text-[12px] space-y-0.5 text-[var(--text-secondary)]">
          <div>{formatDateTime(now, { dateStyle: 'short', timeStyle: 'medium' })}</div>
          <div>{t('pos.cashier')} : {session.user?.name}</div>
          {#if shift}
            <div title={t('shift.openAt', { time: shift.opened_local })}>{t('shift.button')} : <span class="font-semibold">{shift.doc_no}</span></div>
          {:else if shift === null}
            <div class="font-semibold text-[var(--color-danger-600)]">{t('shift.none')}</div>
          {/if}
          <div>
            {t('pos.salesperson')} :
            <button type="button" class="font-semibold underline decoration-dotted underline-offset-2 hover:text-[var(--color-primary-600)]" title={t('pos.salespersonPick')} onclick={openSalesperson}>{salesperson?.name ?? t('pos.salespersonNone')}</button>
          </div>
        </dl>
        <div class="flex gap-2 pt-1">
          <button type="button" class="btn btn-primary btn-sm" onclick={() => (pendingOpen = true)}>
            {t('pos.pendingReceipt')}{#if pending.length}<span class="ms-1.5 min-w-5 px-1 rounded-full bg-white/25 text-[11px] tabular-nums">{pending.length}</span>{/if}
          </button>
          {#if shift}
            <button type="button" class="btn btn-sm" onclick={() => (shiftCloseId = shift?.id ?? null)}><i class="icon-lock"></i> {t('shift.close')}</button>
          {:else if shift === null}
            <button type="button" class="btn btn-sm" onclick={() => (shiftOpenDlg = true)}><i class="icon-lock-open"></i> {t('shift.open.submit')}</button>
          {/if}
        </div>
      </section>

      <button type="button" class="flex items-start gap-3 p-2.5 rounded-lg border border-[var(--border-subtle)] text-start hover:bg-[var(--surface-sunken)]" onclick={() => (todayOpen = true)}>
        <span class="grid place-items-center size-8 shrink-0 rounded-full text-[11px] font-bold bg-[color-mix(in_oklab,var(--color-success-500)_18%,transparent)] text-[var(--color-success-700)]">PH</span>
        <span class="min-w-0">
          <span class="block text-[12px] font-semibold">{t('pos.shortcuts.today')}</span>
          <span class="block text-[10.5px] leading-snug text-[var(--text-tertiary)]">{t('pos.shortcuts.todayDesc')}</span>
        </span>
      </button>

      {#if !editSale}
        <button type="button" class="flex items-start gap-3 p-2.5 rounded-lg border border-[var(--border-subtle)] text-start hover:bg-[var(--surface-sunken)]" onclick={() => switchLayout('classic')}>
          <span class="grid place-items-center size-8 shrink-0 rounded-full text-[11px] font-bold bg-[color-mix(in_oklab,var(--color-primary-500)_16%,transparent)] text-[var(--color-primary-600)]">KB</span>
          <span class="min-w-0">
            <span class="block text-[12px] font-semibold">{t('pos.layout.toClassic')}</span>
            <span class="block text-[10.5px] leading-snug text-[var(--text-tertiary)]">{t('pos.layout.toClassicDesc')}</span>
          </span>
        </button>
      {/if}
      {/if}

      <span class="grow"></span>
      <button type="button" class="btn btn-sm w-full" disabled={!fnb} title={fnb ? undefined : t('pos.soon')} onclick={() => (statusOpen = true)}>{t('pos.orderStatus')}</button>
    </aside>

    <!-- Kolom tengah: pencarian + katalog -->
    <main class="{mobileTab === 'items' ? 'flex' : 'max-lg:hidden'} lg:flex max-lg:flex-1 flex-col min-h-0 min-w-0">
      <div class="flex items-center gap-2 p-2.5 shrink-0 bg-[var(--surface-card)] border-b border-[var(--border-subtle)]">
        <!-- HP pelayan: kolom cari butuh lebarnya; jumlah diatur di keranjang. -->
        {#if !waiter}
        <MoneyInput
          id="pos-qty"
          bind:value={qtyIn}
          decimals={3}
          pad={false}
          placeholder={t('pos.qtyField')}
          title={t('pos.qtyFieldHint')}
          aria-label={t('pos.qtyField')}
          onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), onQtyEnter())}
          class="w-20 h-10 px-2 text-center rounded-md text-[14px] font-bold tabular-nums border border-[var(--border-default)] bg-[var(--surface-base)] text-[var(--color-primary-600)] outline-none focus:border-[var(--color-primary-500)]"
        />
        {/if}
        <label class="relative grow">
          <span class="sr-only">{t('pos.search')}</span>
          <i class="icon-search absolute start-3 top-1/2 -translate-y-1/2 text-[14px] text-[var(--color-primary-600)] pointer-events-none"></i>
          <input
            bind:this={searchEl}
            bind:value={q}
            oninput={onSearchInput}
            onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), void onEnter())}
            type="search"
            enterkeyhint="search"
            autocomplete="off"
            placeholder={t('pos.search')}
            title={t('pos.searchHint')}
            class="w-full h-10 ps-9 pe-3 rounded-md text-[13px] border border-[var(--border-default)] bg-[var(--surface-base)] outline-none focus:border-[var(--color-primary-500)]"
          />
        </label>
        {#if !waiter}
        <button type="button" class="header-icon-btn relative" aria-label={t('pos.cartTable.button')} title={t('pos.cartTable.button')} onclick={() => ((tableQ = ''), (tableOpen = true))}>
          <i class="icon-table text-[16px]"></i>
          {#if cartQty}<span class="absolute -top-1 -end-1 min-w-4 h-4 px-1 rounded-full grid place-items-center text-[10px] font-bold text-white bg-[var(--color-primary-600)]">{cartQty}</span>{/if}
        </button>
        {/if}
        <button type="button" class="header-icon-btn" aria-label={t('pos.refresh')} title={t('pos.refresh')} onclick={() => load(true)}>
          <i class="icon-refresh-cw text-[16px] {loading ? 'animate-spin' : ''}"></i>
        </button>
        {#if !waiter}
        <button type="button" class="header-icon-btn" aria-label={t('pos.scan')} title={t('pos.scan')} onclick={() => searchEl?.focus()}>
          <i class="icon-scan-barcode text-[18px]"></i>
        </button>
        {/if}
      </div>

      <div class="flex-1 min-h-0 overflow-y-auto p-3">
        {#if waiter && accessibleOutlets.items.length && !fnb}
          <p role="alert" class="mb-3 text-[13px] font-semibold text-[var(--color-danger-600)]">{t('errors.FNB_DISABLED')}</p>
        {/if}
        {#if loadError}
          <p role="alert" class="text-[13px] text-[var(--color-danger-600)]">{t('pos.loadFailed')} {loadError}</p>
        {:else if !loading && rows.length === 0}
          <p class="text-center text-[13px] text-[var(--text-tertiary)] py-10">{t('pos.noItems')}</p>
        {/if}

        <div class="grid gap-3 grid-cols-[repeat(auto-fill,minmax(250px,1fr))]">
          {#each rows as r (r.id)}
            <div class="flex flex-col rounded-md overflow-hidden bg-[var(--surface-card)] border border-[var(--border-subtle)] shadow-[var(--shadow-sm)]">
              <div class="flex min-h-[150px]">
                <div class="w-[38%] shrink-0 bg-[var(--surface-sunken)]">
                  {#if r.main_image_id}
                    <AuthImage itemId={r.id} imageId={r.main_image_id} alt={r.name} class="size-full object-cover" />
                  {:else}
                    <span class="grid place-items-center size-full bg-[color-mix(in_oklab,var(--color-primary-600)_14%,transparent)] font-display text-[34px] font-extrabold text-[var(--color-primary-600)]" aria-hidden="true">{itemInitials(r.name)}</span>
                  {/if}
                </div>
                <div class="flex flex-col min-w-0 grow p-2.5 text-[12px]">
                  <h3 class="font-bold uppercase leading-tight text-[13px] line-clamp-3">{r.name}</h3>
                  <p class="mt-1.5 text-[11px] leading-snug text-[var(--text-secondary)] break-all"><b>{t('pos.itemCode')} :</b> {r.sku}</p>
                  <p class="text-[11px] font-semibold {r.kind === 'goods' && Number(r.stock.display) <= 0 ? 'text-[var(--color-danger-600)]' : 'text-[var(--text-secondary)]'}">
                    {t('pos.stock')} : {r.kind === 'goods' ? r.stock.display : t('pos.service')}
                  </p>
                </div>
              </div>
              {#if soldOut.has(r.id)}
                <p class="flex h-8 items-center justify-center text-[12px] font-bold text-white bg-[var(--color-danger-600)]">{t('pos.issue.soldOutShort')}</p>
              {:else}
              <button type="button" class="flex items-center justify-center gap-1.5 h-8 text-[11.5px] font-semibold text-white bg-[var(--color-primary-600)] hover:bg-[var(--color-primary-700)] transition-colors" onclick={() => addRow(r)}>
                <i class="icon-circle-plus text-[13px]"></i>{t('pos.addToCart')}
              </button>
              {/if}
              <div class="py-1.5 text-center font-display font-extrabold text-[17px] tabular-nums bg-[var(--surface-sunken)]">
                {t('pos.price')}: {money(toCents(r.price))}
              </div>
            </div>
          {/each}
        </div>

        {#if cursor}
          <div class="text-center py-4">
            <button type="button" class="btn btn-sm" disabled={loading} onclick={() => load(false)}>{loading ? t('pos.loading') : t('pos.loadMore')}</button>
          </div>
        {/if}
      </div>

      {#if !waiter}
      <div class="shrink-0 flex items-center gap-2 p-2.5 bg-[var(--surface-card)] border-t border-[var(--border-subtle)]">
        <button type="button" class="grid place-items-center size-12 shrink-0 rounded-md text-white bg-[var(--color-primary-600)] hover:bg-[var(--color-primary-700)] transition-colors" aria-label={t('pos.slots.button')} title={t('pos.slots.button')} onclick={() => (slotsOpen = true)}>
          <i class="icon-layout-grid text-[20px]"></i>
        </button>
        <label class="block grow">
          <span class="sr-only">{t('pos.noteLabel')}</span>
          <input
            bind:value={note}
            maxlength="500"
            placeholder={t('pos.note')}
            class="w-full h-12 px-4 rounded-md text-[16px] border border-[var(--border-default)] bg-[var(--surface-base)] outline-none focus:border-[var(--color-primary-500)]"
          />
        </label>
      </div>
      {/if}
    </main>

    <!-- Kolom kanan: pelanggan, keranjang, total, bayar -->
    <section class="{mobileTab === 'cart' ? 'flex' : 'max-lg:hidden'} lg:flex max-lg:flex-1 flex-col min-h-0 overflow-y-auto lg:overflow-visible bg-[var(--surface-card)] lg:border-s border-[var(--border-subtle)]">
      <div class="flex items-center gap-2 p-3 shrink-0 border-b border-[var(--border-subtle)]">
        {#if waiter}
        <span class="grow text-[13px] font-bold">{t('pos.tabs.cart')}</span>
        {:else}
        <button type="button" class="header-icon-btn" aria-label={t('pos.pickCustomer')} title={t('members.pos.choose')} onclick={() => (pickingMember = true)}><i class="icon-user text-[16px]"></i></button>
        {#if member}
          <!-- Foto member menggantikan tombol daftar nota pending selama member terpilih; klik = ganti/lepas member. -->
          <button type="button" class="shrink-0 rounded-full" aria-label={t('members.pos.change')} title={t('members.pos.change')} onclick={() => (pickingMember = true)}>
            <MemberCover memberId={member.id} coverId={member.cover_image_id ?? null} name={member.name} class="size-9 rounded-full object-cover text-[12px] ring-2 ring-[var(--color-primary-600)]" />
          </button>
        {:else}
          <button type="button" class="header-icon-btn relative" aria-label={t('pos.pendingReceipt')} title={t('pos.pendingReceipt')} onclick={() => (pendingOpen = true)}>
            <i class="icon-list text-[16px]"></i>
            {#if pending.length}<span class="absolute -top-1 -end-1 min-w-4 h-4 px-1 grid place-items-center rounded-full bg-[var(--color-warning-500)] text-[10px] font-bold tabular-nums">{pending.length}</span>{/if}
          </button>
        {/if}
        <div class="min-w-0 ps-1 leading-tight">
          <div class="text-[11.5px] font-semibold">{t('pos.customer')}</div>
          <div class="text-[11px] truncate {member ? 'font-bold uppercase text-[var(--text-secondary)]' : 'text-[var(--text-tertiary)]'}">{member ? `${member.name} [${member.code}]` : t('pos.customerGeneral')}</div>
          {#if member}
            <div class="text-[10.5px] truncate text-[var(--text-tertiary)]">
              {member.level}{liveMember ? ` · ${t('members.pos.points', { points: formatNumber(liveMember.points) })}` : ''}{#if fresh && quote && quote.points_earn > 0}<span class="font-semibold text-[var(--color-success-600)]"> · {t('members.pos.earned', { points: formatNumber(quote.points_earn) })}</span>{/if}
            </div>
          {/if}
        </div>
        {#if member && cart.length}
          <button
            type="button"
            class="relative ms-auto header-icon-btn"
            aria-label={t('members.pos.redeem')}
            title={t('members.pos.redeem')}
            onclick={() => (redeemOpen = true)}
          >
            <i class="icon-gift text-[15px]"></i>
            {#if redeemPoints > 0}<span class="absolute -top-1 -end-1 rounded-full bg-[var(--color-success-600)] px-1 text-[9.5px] font-bold leading-4 text-white">−{formatNumber(redeemPoints)}</span>{/if}
          </button>
        {/if}
        {#if cart.length}
          <button type="button" class="relative {member ? '' : 'ms-auto '}header-icon-btn" aria-label={t('vouchers.pos.button')} title={t('vouchers.pos.button')} onclick={() => (voucherOpen = true)}>
            <i class="icon-ticket-percent text-[15px]"></i>
            {#if vouchers.length}<span class="absolute -top-1 -end-1 min-w-4 h-4 px-1 grid place-items-center rounded-full bg-[var(--color-success-600)] text-[9.5px] font-bold leading-4 text-white">{vouchers.length}</span>{/if}
          </button>
        {/if}
        {/if}
        {#if cart.length}
          <button type="button" class="header-icon-btn" aria-label={t('pos.clearCart')} title={t('pos.clearCart')} onclick={clearCart}>
            <i class="icon-trash-2 text-[15px]"></i>
          </button>
        {/if}
      </div>

      {#if editSale}
        <div class="mx-3 mt-2 shrink-0 space-y-2 rounded-lg border border-[var(--color-warning-500)] bg-[color-mix(in_oklab,var(--color-warning-500)_12%,transparent)] p-3 text-[12px]">
          <div class="flex items-start gap-2">
            <i class="icon-pencil mt-0.5 text-[15px] text-[var(--color-warning-600)]"></i>
            <div class="min-w-0 grow">
              <div class="truncate text-[13px] font-bold">{t('pos.edit.banner', { docNo: editSale.docNo })}</div>
              <div class="text-[11.5px] text-[var(--text-secondary)]">{t('pos.edit.revisionNext', { n: editSale.revision + 1 })}</div>
            </div>
            <button type="button" class="btn btn-sm shrink-0" onclick={cancelEdit}>{t('pos.edit.cancel')}</button>
          </div>
          <p class="text-[11.5px] leading-snug text-[var(--text-secondary)]">{t('pos.edit.hint')}</p>
          <input bind:value={editReason} maxlength="200" autocomplete="off" aria-label={t('pos.edit.reason')} placeholder={t('pos.edit.reasonPlaceholder')} class="h-9 w-full rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-2 text-[12.5px] outline-none focus:border-[var(--color-primary-500)]" />
          {#if editApprovers.length === 0}
            <p class="text-[11.5px] text-[var(--color-danger-600)]">{t('pos.edit.noApprover')}</p>
          {:else}
            <div class="grid grid-cols-[minmax(0,1fr)_112px] gap-2">
              <Select bind:value={editApproverId} options={approverOptions} ariaLabel={t('pos.edit.approver')} />
              <input type="password" inputmode="numeric" autocomplete="off" maxlength="6" bind:value={editPin} aria-label={t('pos.edit.pin')} placeholder={t('pos.edit.pin')} class="h-9 min-w-0 rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-2 text-center text-[12.5px] tracking-widest outline-none focus:border-[var(--color-primary-500)]" />
            </div>
          {/if}
        </div>
      {/if}

      {@render orderBanner('btn btn-sm')}

      <!-- Total besar -->
      <div class="px-4 py-3 text-end shrink-0" aria-live="polite">
        <span use:fitText={{ max: 44, min: 16, text: money(grand) }} class="inline-block whitespace-nowrap font-mono font-extrabold tabular-nums text-[44px] leading-none tracking-tight text-[var(--color-danger-600)] [text-shadow:0_0_1px_currentColor]">{money(grand)}</span>
        {#if quoteError}<p role="alert" class="mt-1 text-[11.5px] font-normal text-[var(--color-danger-600)] text-start">{quoteError}</p>{/if}
      </div>

      <!-- Baris keranjang -->
      <div bind:this={cartEl} class="flex-1 min-h-[140px] overflow-y-auto px-3 pb-2 space-y-2">
        {#if cart.length === 0}
          <div class="flex flex-col items-center justify-center gap-4 py-8 px-4 text-center">
            <div class="empty-scan relative flex h-24 w-24 items-center justify-center rounded-2xl border-2 border-dashed border-[var(--color-primary-500)] text-[var(--color-primary-500)]">
              <svg viewBox="0 0 24 24" class="h-12 w-12" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <circle cx="9" cy="20" r="1.4" /><circle cx="18" cy="20" r="1.4" />
                <path d="M2.5 3h2.8l2.2 11.2a1.6 1.6 0 0 0 1.6 1.3h8.1a1.6 1.6 0 0 0 1.6-1.2L20.5 7H6.2" />
              </svg>
              <span class="empty-scan-line absolute left-2 right-2 h-0.5 rounded bg-[var(--color-primary-500)]"></span>
            </div>
            <p class="empty-text text-[16px] font-semibold leading-snug text-[var(--text-secondary)]">{t('pos.emptyCart')}</p>
            <span class="empty-arrow text-[var(--color-primary-500)]" aria-hidden="true">
              <svg viewBox="0 0 24 24" class="h-7 w-7" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M19 12H5M11 6l-6 6 6 6" /></svg>
            </span>
          </div>
        {/if}
        {#each cart as l, i (l.key)}
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
          <div id={`cart-line-${i}`} onclick={() => (selKey = l.key)} class="rounded-md border p-2.5 transition-shadow {hotKey === l.key ? 'ring-2 ring-[var(--color-primary-500)] shadow-[var(--shadow-md)]' : selKey === l.key ? 'ring-1 ring-[var(--color-primary-400)]' : ''} {issueOf(i) ? 'border-[var(--color-danger-500)] bg-[color-mix(in_oklab,var(--color-danger-500)_6%,transparent)]' : 'border-[var(--border-subtle)]'}">
            <div class="flex items-start gap-2">
              <span class="grid place-items-center size-8 shrink-0 rounded bg-[var(--surface-sunken)] text-[var(--text-tertiary)]"><i class="icon-package text-[14px]"></i></span>
              <div class="min-w-0 grow leading-tight">
                <div class="text-[12px] font-bold uppercase truncate">{l.name}</div>
                {#if l.options?.length}<div class="text-[11.5px] text-[var(--text-secondary)]">{optionText(l)}</div>{/if}
                <div class="text-[11px] text-[var(--text-tertiary)]">{t('pos.unitPrice', { price: money(toCents(fresh && quote?.lines[i] ? quote.lines[i].unit_price : l.price)) })} / {l.unit}</div>
              </div>
              {#if !order && !waiter}
              <button type="button" class="grid place-items-center size-7 rounded bg-[var(--surface-sunken)] text-[var(--text-secondary)]" aria-label={t('pos.override.button')} title={t('pos.override.button')} onclick={() => (editing = i)}>
                <i class="icon-pencil text-[13px]"></i>
              </button>
              {/if}
              {#if !l.sent}
              <button type="button" class="grid place-items-center size-7 rounded bg-[color-mix(in_oklab,var(--color-danger-500)_14%,transparent)] text-[var(--color-danger-600)]" aria-label={t('pos.remove')} title={t('pos.remove')} onclick={() => remove(l.key)}>
                <i class="icon-trash-2 text-[13px]"></i>
              </button>
              {/if}
            </div>
            {@render lineNote(l)}
            {#if l.override}
              <p class="mt-1.5 flex items-center gap-1.5 text-[11.5px] font-semibold text-[var(--color-warning-600)]">
                <i class="icon-badge-check"></i>{t('pos.override.badge')}{approval ? ` · ${t('pos.override.approvedBy', { name: approval.name })}` : ''}
                <button type="button" class="ms-auto underline font-normal" onclick={() => resetOverride(i)}>{t('pos.override.reset')}</button>
              </p>
            {/if}
            {#if l.disc}
              <p class="mt-1.5 flex items-center gap-1.5 text-[11.5px] font-semibold text-[var(--color-warning-600)]">
                <i class="icon-badge-percent"></i>{t(l.discTotal ? 'pos.discountBadgeTotal' : 'pos.discountBadge', { amount: money(toCents(l.disc)) })}{!l.override && approval ? ` · ${t('pos.override.approvedBy', { name: approval.name })}` : ''}
                <button type="button" class="ms-auto underline font-normal" onclick={() => resetDiscount(i)}>{t('pos.discountReset')}</button>
              </p>
            {/if}
            {#if issueOf(i)}<p role="alert" class="mt-1.5 text-[11.5px] font-semibold text-[var(--color-danger-600)]"><i class="icon-triangle-alert me-1"></i>{issueText(i)}</p>{/if}
            <div class="mt-2 flex items-end justify-between gap-2">
              {#if locked(l)}
              <span class="text-[13px] font-semibold tabular-nums">{l.qty} {l.unit}{#if l.sent}<span class="ms-2 text-[11px] font-normal text-[var(--color-success-600)]"><i class="icon-check me-0.5"></i>{t('pos.orders.sent')}</span>{/if}</span>
              {#if l.lineId}<button type="button" class="btn btn-sm !h-[2.5rem] !text-[var(--color-danger-600)]" disabled={orderBusy} onclick={() => (cancelId = l.lineId ?? null)}>{t('pos.orders.cancel')}</button>{/if}
              {:else}
              <div class="flex items-stretch h-8 rounded overflow-hidden border border-[var(--border-default)]">
                <button type="button" class="w-8 grid place-items-center text-white bg-[var(--color-primary-600)]" aria-label={t('pos.qtyDec')} onclick={() => (l.qty = bump(l.qty, -1))}><i class="icon-minus text-[13px]"></i></button>
                <MoneyInput
                  bind:value={l.qty}
                  decimals={3}
                  pad={false}
                  data-cart-qty
                  onfocus={(e) => ((selKey = l.key), e.currentTarget.select())}
                  onkeydown={(e) => qtyNav(e, l.key)}
                  onblur={() => normalizeQty(l)}
                  aria-label={t('pos.qty')}
                  class="w-16 text-center text-[13px] font-semibold tabular-nums bg-[var(--surface-base)] outline-none"
                />
                <button type="button" class="w-8 grid place-items-center text-white bg-[var(--color-primary-600)]" aria-label={t('pos.qtyInc')} disabled={issueOf(i) === 'STOCK_INSUFFICIENT'} onclick={() => (l.qty = bump(l.qty, 1))}><i class="icon-plus text-[13px]"></i></button>
              </div>
              {/if}
              <div class="text-end text-[11px] leading-tight">
                <div class="font-semibold text-[var(--text-secondary)]">{t('pos.subtotal')} : <span class="tabular-nums">{lineTotalOf(i) !== null ? money(lineTotalOf(i) ?? 0n) : '…'}</span></div>
                <div class="text-[var(--text-tertiary)]">{t('pos.discount')} : {money(fresh && quote?.lines[i]?.discount ? toCents(quote.lines[i].discount) : 0n)}</div>
              </div>
            </div>
          </div>
        {/each}
        {@render cancelList()}
      </div>

      <!-- Biaya & pajak -->
      <div class="shrink-0 px-3 pt-2 space-y-1.5 border-t border-[var(--border-subtle)] text-[12px]">
        {#if !waiter}
        <div class="flex items-center gap-2">
          <span class="w-28 shrink-0">{t('pos.otherCosts')}</span>
          {#if costs.length}
            <output class="grow h-8 px-2 flex items-center justify-end tabular-nums rounded border border-[var(--border-default)] bg-[var(--surface-sunken)]">{money(costsCents)}</output>
          {:else}
            <MoneyInput bind:value={otherCost} aria-label={t('pos.otherCosts')} placeholder="0" class="grow h-8 px-2 text-end tabular-nums rounded border border-[var(--border-default)] bg-[var(--surface-base)] outline-none focus:border-[var(--color-primary-500)]" />
          {/if}
          <button type="button" class="grid place-items-center size-8 shrink-0 rounded border border-[var(--border-default)] text-[var(--color-primary-600)] bg-[var(--surface-base)]" aria-label={t('pos.costs.button')} title={t('pos.costs.button')} onclick={openCosts}>
            <i class="icon-list-plus text-[14px]"></i>
          </button>
        </div>
        {/if}
        {#if costs.length}
          <ul class="ms-[7.5rem] me-10 space-y-0.5 text-[11px] text-[var(--text-secondary)]">
            {#each costs as c, ci (ci)}
              {#if toCents(c.amount) > 0n}
                <li class="flex justify-between gap-2"><span class="truncate">{c.label.trim() || t('pos.costs.unnamed')}</span><span class="tabular-nums">{money(toCents(c.amount))}</span></li>
              {/if}
            {/each}
          </ul>
        {/if}
        {#if fresh && quote && quote.vouchers.length}
          <div class="flex items-center gap-2">
            <span class="w-28 shrink-0">{t('vouchers.pos.row')}</span>
            <output class="grow h-8 px-2 flex items-center justify-end tabular-nums rounded border border-[var(--border-default)] bg-[var(--surface-sunken)] text-[var(--color-success-600)] font-semibold" title={quote.vouchers.map((v) => v.code).join(', ')}>−{money(toCents(quote.voucher_amount))}</output>
          </div>
        {/if}
        {#if serviceCharge > 0n && quote}
          <div class="flex items-center gap-2">
            <span class="w-28 shrink-0 leading-tight">{t('pos.serviceCharge')}<span class="block text-[10.5px] text-[var(--text-tertiary)]">{pct(quote.service_pct)}%</span></span>
            <output class="grow h-8 px-2 flex items-center justify-end tabular-nums rounded border border-[var(--border-default)] bg-[var(--surface-sunken)]">{money(serviceCharge)}</output>
          </div>
        {/if}
        <label class="flex items-center gap-2">
          <span class="w-28 shrink-0 leading-tight">{t('pos.storeTax')}{#if outletTax}<span class="block text-[10.5px] text-[var(--text-tertiary)]">{pct(outletTax.tax_store_pct)}%</span>{/if}</span>
          <output class="grow h-8 px-2 flex items-center justify-end tabular-nums rounded border border-[var(--border-default)] bg-[var(--surface-sunken)]" title={t('pos.taxPreview')}>{money(taxStore)}</output>
        </label>
        <label class="flex items-center gap-2">
          <span class="w-28 shrink-0 leading-tight">{t('pos.govTax')}{#if outletTax}<span class="block text-[10.5px] text-[var(--text-tertiary)]">{pct(outletTax.tax_gov_pct)}%</span>{/if}</span>
          <output class="grow h-8 px-2 flex items-center justify-end tabular-nums rounded border border-[var(--border-default)] bg-[var(--surface-sunken)]" title={t('pos.taxPreview')}>{money(taxGov)}</output>
        </label>
        <div class="grid grid-cols-2 gap-2 pt-1">
          <button type="button" class="h-8 rounded text-[11.5px] font-bold text-white bg-[var(--color-danger-600)] disabled:opacity-50" disabled={!cart.length || !outletTax} onclick={calcTax}>
            <i class="icon-calculator me-1 text-[12px]"></i>{t('pos.calcTax')}
          </button>
          <button type="button" class="h-8 rounded text-[11.5px] font-bold text-white bg-[var(--color-success-600)]" onclick={cancelTax}>
            <i class="icon-x me-1 text-[12px]"></i>{t('pos.cancelCalc')}
          </button>
        </div>
      </div>

      {#if waiter}
      <div class="shrink-0 p-3 max-lg:sticky max-lg:bottom-0 max-lg:bg-[var(--surface-card)] max-lg:border-t max-lg:border-[var(--border-subtle)]">
        <button type="button" class="h-12 w-full rounded text-[16px] font-extrabold text-white bg-[var(--color-primary-600)] disabled:opacity-60" disabled={orderSaveDisabled || !fnb} onclick={askOrder}>
          <i class="icon-utensils me-1.5"></i>{t('pos.waiter.send')}{unsent.length ? ` (${unsent.length})` : ''}
        </button>
      </div>
      {:else}
      <div class="shrink-0 grid {activeFnbService() && !editSale ? 'grid-cols-[80px_92px_1fr]' : 'grid-cols-[96px_1fr]'} gap-2 p-3 max-lg:sticky max-lg:bottom-0 max-lg:bg-[var(--surface-card)] max-lg:border-t max-lg:border-[var(--border-subtle)]">
        <button type="button" class="h-12 rounded text-[12px] font-bold bg-[var(--color-warning-500)] disabled:opacity-60" disabled={!cart.length || !!editSale || !!order} onclick={askHold}>
          <i class="icon-pause block mx-auto mb-0.5 text-[13px]"></i>{t('pos.pending')}
        </button>
        {#if activeFnbService() && !editSale}
          <button type="button" class="h-12 rounded text-[11.5px] font-bold leading-tight text-white bg-[var(--color-primary-600)] disabled:opacity-60" disabled={orderSaveDisabled} onclick={askOrder}>
            <i class="icon-utensils block mx-auto mb-0.5 text-[13px]"></i>{t('pos.orders.save')}
          </button>
        {/if}
        <button type="button" class="h-12 rounded text-[16px] font-extrabold text-white bg-[var(--color-success-600)] disabled:opacity-60 tabular-nums" disabled={payDisabled} title={editReady ? '' : t('pos.edit.notReady')} onclick={() => startPay()}>
          <i class="{editSale ? 'icon-save' : 'icon-wallet'} me-1.5"></i>{editSale ? t('pos.edit.save') : t('pos.pay')} : {money(due)}
        </button>
      </div>
      {/if}
    </section>
  </div>

  <!-- Tab bawah (HP/tablet kecil) -->
  <nav class="lg:hidden shrink-0 grid grid-cols-3 bg-[var(--surface-card)] border-t border-[var(--border-subtle)] pb-[env(safe-area-inset-bottom)]" aria-label={t('pos.tabs.label')}>
    {#each tabs as tab (tab.id)}
      <button
        type="button"
        class="relative flex flex-col items-center justify-center gap-0.5 h-14 text-[11.5px] font-semibold transition-colors {mobileTab === tab.id ? 'text-[var(--color-primary-600)] border-t-2 border-[var(--color-primary-600)] -mt-px' : 'text-[var(--text-secondary)]'}"
        aria-current={mobileTab === tab.id ? 'page' : undefined}
        onclick={() => setTab(tab.id)}
      >
        <i class="{tab.icon} text-[20px]"></i>
        {t(tab.label)}
        {#if tab.id === 'cart' && cartQty}
          <span class="absolute top-1.5 start-1/2 ms-2 min-w-4 h-4 px-1 rounded-full grid place-items-center text-[10px] font-bold text-white bg-[var(--color-danger-600)]">{cartQty}</span>
        {/if}
      </button>
    {/each}
  </nav>
</div>
{:else}
  <div class="cl-root flex flex-col h-dvh overflow-y-auto gap-1.5 p-1.5 text-[14px] text-[var(--text-primary)]">
    <!-- Kepala -->
    {#if !expanded}
    <header class="cl-card flex shrink-0 items-center gap-3 px-3 py-1.5">
      <div class="min-w-0 grow leading-tight">
        <h1 class="truncate font-display text-[19px] font-extrabold uppercase tracking-tight text-[var(--color-primary-600)]">{session.tenant?.name}</h1>
        <p class="truncate text-[12.5px] text-[var(--text-secondary)]">{session.outlet?.name} · {session.outlet?.code}</p>
      </div>
      <div class="hidden text-end leading-tight sm:block">
        <div class="font-mono text-[19px] font-bold tabular-nums">{formatDateTime(now, { timeStyle: 'medium' })}</div>
        <div class="text-[12px] text-[var(--text-secondary)]">{formatDate(now, { dateStyle: 'full' })}</div>
      </div>
      <span class="h-9 w-px bg-[var(--border-subtle)]"></span>
      <LanguageSwitcher />
      <button type="button" class="header-icon-btn" aria-label={t('pos.fullscreen')} title={t('pos.fullscreen')} onclick={toggleFullscreen}><i class="icon-maximize text-[16px]"></i></button>
      <button type="button" class="header-icon-btn" aria-label={t('pos.toggleTheme')} title={t('pos.toggleTheme')} onclick={toggleTheme}><i class="{theme === 'dark' ? 'icon-sun' : 'icon-moon'} text-[16px]"></i></button>
      <span class="flex items-center gap-2">
        <span class="grid size-8 place-items-center rounded-full bg-[var(--color-primary-600)] text-[12px] font-bold text-white">{initials(session.user?.name)}</span>
        <span class="hidden leading-tight md:block">
          <span class="block text-[11px] text-[var(--text-tertiary)]">{t('pos.classic.loggedInAs')}</span>
          <span class="block max-w-40 truncate text-[13px] font-semibold">{session.user?.name}</span>
        </span>
      </span>
    </header>
    {/if}

    <!-- Isian nota + scan + daftar shortcut -->
    <div class="cl-card shrink-0 space-y-2 px-3 py-2">
      {#if !expanded}
      <div class="grid gap-x-5 gap-y-1.5 xl:grid-cols-[minmax(0,1fr)_auto]">
        <div class="grid grid-cols-[auto_minmax(0,1fr)_auto_minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-x-2 gap-y-1.5">
          <span class="cl-label">{t('pos.customer')}</span>
          <div class="flex min-w-0 items-center gap-1">
            <button type="button" class="cl-field min-w-0 grow truncate text-start {member ? 'font-semibold uppercase' : ''}" title={`${t('members.pos.choose')} (F4)`} onclick={() => (pickingMember = true)}>
              {member ? `${member.name} [${member.code}]` : t('pos.customerGeneral')}
            </button>
            {#if member && cart.length}
              <button type="button" class="cl-btn relative" style="width:2.25rem;padding-inline:0" aria-label={t('members.pos.redeem')} title={t('members.pos.redeem')} onclick={() => (redeemOpen = true)}>
                <i class="icon-gift text-[14px]"></i>
                {#if redeemPoints > 0}<span class="absolute -top-1 -end-1 rounded-full bg-[var(--color-success-600)] px-1 text-[9px] font-bold leading-3.5 text-white">−{formatNumber(redeemPoints)}</span>{/if}
              </button>
            {/if}
            {#if cart.length}
              <button type="button" class="cl-btn relative" style="width:2.25rem;padding-inline:0" aria-label={t('vouchers.pos.button')} title={`${t('vouchers.pos.button')} (Ctrl+K)`} onclick={() => (voucherOpen = true)}>
                <i class="icon-ticket-percent text-[14px]"></i>
                {#if vouchers.length}<span class="absolute -top-1 -end-1 rounded-full bg-[var(--color-success-600)] px-1 text-[9px] font-bold leading-3.5 text-white">{vouchers.length}</span>{/if}
              </button>
            {/if}
          </div>
          <span class="cl-label">{t('pos.salesperson')}</span>
          <button type="button" class="cl-field truncate text-start" title={`${t('pos.salespersonPick')} (F6)`} onclick={openSalesperson}>{salesperson?.name ?? t('pos.salespersonNone')}</button>
          <span class="cl-label">{t('pos.classic.outlet')}</span>
          <Select ariaLabel={t('pos.switchOutlet')} disabled={outletBusy || outletOptions.length < 2} bind:value={outletSel} onchange={changeOutlet} options={outletOptions.map((o) => ({ value: o.id, label: o.name }))} />

          <span class="cl-label">{t('pos.classic.docNo')}</span>
          <output class="cl-field cl-readonly truncate">{editSale ? editSale.docNo : t('pos.newReceipt')}</output>
          <span class="cl-label">{t('pos.date')}</span>
          <output class="cl-field cl-readonly">{formatDate(now, { day: '2-digit', month: 'long', year: 'numeric' })}</output>
          <span></span>
          <div class="truncate text-[12.5px] text-[var(--text-secondary)]">
            {#if member}{member.level}{liveMember ? ` · ${t('members.pos.points', { points: formatNumber(liveMember.points) })}` : ''}{/if}
          </div>
        </div>

      </div>
      {/if}

      <!-- Kode item: panah atas/bawah memilih hasil, Enter memasukkan (sama seperti pembelian) -->
      <div class="flex items-center gap-2" onfocusout={(e) => { if (!e.currentTarget.contains(e.relatedTarget as Node | null)) suggestOpen = false; }}>
        <span class="cl-label">{t('pos.qtyField')}</span>
        <MoneyInput
          id="pos-qty"
          bind:value={qtyIn}
          decimals={3}
          pad={false}
          title={t('pos.qtyFieldHint')}
          aria-label={t('pos.qtyField')}
          onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), onQtyEnter())}
          class="cl-field w-24 text-center font-bold tabular-nums text-[var(--color-primary-600)]"
        />
        <span class="cl-label">{t('pos.itemCode')}</span>
        <div class="relative grow">
          <i class="icon-scan-barcode pointer-events-none absolute start-2.5 top-1/2 -translate-y-1/2 text-[16px] text-[var(--color-primary-600)]"></i>
          <input
            bind:this={searchEl}
            bind:value={q}
            oninput={() => ((suggestOpen = true), (typing = true), onSearchInput())}
            onkeydown={classicKeydown}
            autocomplete="off"
            placeholder={t('pos.search')}
            title={t('pos.searchHint')}
            class="cl-field w-full" style="padding-inline-start:2.25rem"
            role="combobox"
            aria-expanded={suggestOpen && rows.length > 0}
            aria-controls="cl-suggest"
          />
          {#if suggestOpen && (rows.length || loadError)}
            <ul id="cl-suggest" class="absolute start-0 top-full z-30 mt-1 max-h-80 w-full min-w-[560px] overflow-y-auto rounded-md border border-[var(--border-default)] bg-[var(--surface-base)] shadow-lg" role="listbox">
              {#if loadError}<li class="p-2 text-[12.5px] text-[var(--color-danger-600)]" role="alert">{t('pos.loadFailed')} {loadError}</li>{/if}
              {#each rows as r, ri (r.id)}
                <li id={`cl-opt-${ri}`} role="option" aria-selected={ri === active}>
                  <button type="button" tabindex="-1" class="grid w-full grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-3 px-3 py-1.5 text-start text-[13.5px] {ri === active ? 'bg-[color-mix(in_oklab,var(--color-primary-500)_14%,transparent)]' : 'hover:bg-[var(--surface-sunken)]'}" onmouseenter={() => (active = ri)} onclick={() => pickSuggest(r)}>
                    <span class="min-w-0"><span class="block truncate font-semibold uppercase">{#if soldOut.has(r.id)}<span class="me-1.5 rounded bg-[var(--color-danger-600)] px-1.5 text-[11px] text-white">{t('pos.issue.soldOutShort')}</span>{/if}{r.name}</span><span class="block truncate font-mono text-[11.5px] text-[var(--text-tertiary)]">{r.sku} · {r.unit}</span></span>
                    <span class="text-end text-[12px] tabular-nums {r.kind === 'goods' && Number(r.stock.display) <= 0 ? 'text-[var(--color-danger-600)]' : 'text-[var(--text-secondary)]'}">{t('pos.stock')} : {r.kind === 'goods' ? r.stock.display : t('pos.service')}</span>
                    <span class="min-w-28 text-end font-bold tabular-nums">{money(toCents(r.price))}</span>
                  </button>
                </li>
              {/each}
              {#if cursor}
                <li class="p-1 text-center"><button type="button" tabindex="-1" class="cl-btn" disabled={loading} onclick={() => load(false)}>{loading ? t('pos.loading') : t('pos.loadMore')}</button></li>
              {/if}
            </ul>
          {/if}
        </div>
        <button type="button" class="cl-btn cl-btn-primary" title={`${t('pos.classic.itemList')} (F2)`} onclick={() => ((suggestOpen = true), searchEl?.focus())}><i class="icon-list"></i> {t('pos.classic.itemList')}</button>
        <button type="button" class="cl-btn" style="width:2.25rem;padding-inline:0" aria-label={t('pos.slots.button')} title={t('pos.slots.button')} onclick={() => (slotsOpen = true)}><i class="icon-layout-grid"></i></button>
        {#if !editSale}
          <button type="button" class="cl-btn" title={t('pos.layout.toModern')} onclick={() => switchLayout('modern')}><i class="icon-layout-dashboard"></i> {t('pos.layout.toModern')}</button>
        {/if}
      </div>
    </div>

    {#if editSale}
      <div class="mx-3 mt-2 shrink-0 space-y-2 border border-[var(--color-warning-500)] bg-[color-mix(in_oklab,var(--color-warning-500)_12%,transparent)] p-2 text-[12px]">
        <div class="flex items-center gap-2">
          <i class="icon-pencil text-[14px] text-[var(--color-warning-600)]"></i>
          <div class="min-w-0 grow">
            <span class="font-bold">{t('pos.edit.banner', { docNo: editSale.docNo })}</span>
            <span class="ms-2 text-[var(--text-secondary)]">{t('pos.edit.revisionNext', { n: editSale.revision + 1 })}</span>
          </div>
          <button type="button" class="cl-btn" onclick={cancelEdit}>{t('pos.edit.cancel')}</button>
        </div>
        <p class="text-[11.5px] text-[var(--text-secondary)]">{t('pos.edit.hint')}</p>
        <div class="flex flex-wrap items-center gap-2">
          <input bind:value={editReason} maxlength="200" autocomplete="off" aria-label={t('pos.edit.reason')} placeholder={t('pos.edit.reasonPlaceholder')} class="cl-field grow min-w-48" />
          {#if editApprovers.length === 0}
            <span class="text-[11.5px] text-[var(--color-danger-600)]">{t('pos.edit.noApprover')}</span>
          {:else}
            <div class="w-48"><Select bind:value={editApproverId} options={approverOptions} ariaLabel={t('pos.edit.approver')} /></div>
            <input type="password" inputmode="numeric" autocomplete="off" maxlength="6" bind:value={editPin} aria-label={t('pos.edit.pin')} placeholder={t('pos.edit.pin')} class="cl-field w-28 text-center tracking-widest" />
          {/if}
        </div>
      </div>
    {/if}

    {@render orderBanner('cl-btn')}

    <!-- Total -->
    <div class="cl-card flex shrink-0 items-center justify-between gap-4 px-4 py-2" aria-live="polite">
      <span class="font-display text-[15px] font-bold uppercase tracking-wide text-[var(--text-secondary)]">{t('pos.classic.total')}</span>
      <div class="me-auto ms-4 flex items-stretch gap-1.5 text-center text-[11px]">
        <div class="cl-stat"><span>{t('pos.classic.pointsEarned')}</span><b>{fresh && quote ? formatNumber(quote.points_earn) : 0}</b></div>
        <div class="cl-stat"><span>{t('pos.classic.itemCount')}</span><b>{cartQty}</b></div>
        <div class="cl-stat"><span>{t('pos.classic.qtyCount')}</span><b>{fmtMilli(totalQty)}</b></div>
      </div>
      <div class="min-w-0 text-end">
        <span use:fitText={{ max: 44, min: 16, text: money(grand) }} class="inline-block whitespace-nowrap font-mono text-[44px] font-extrabold leading-none tracking-tight tabular-nums text-[var(--color-danger-600)] [text-shadow:0_0_1px_currentColor]">{money(grand)}</span>
        {#if quoteError}<p role="alert" class="text-[11.5px] text-[var(--color-danger-600)]">{quoteError}</p>{/if}
      </div>
    </div>

    <!-- Tabel keranjang -->
    <div class="cl-card cl-cartcard flex flex-1 flex-col overflow-hidden">
      <div class="flex shrink-0 items-center gap-2 border-b border-[var(--border-subtle)] bg-[var(--surface-sunken)] px-2 py-1.5">
        <span class="inline-flex h-8 items-center gap-1.5 rounded-full border border-[var(--border-default)] bg-[var(--surface-base)] px-3 text-[12.5px] font-semibold text-[var(--text-secondary)]"><i class="icon-shopping-cart text-[14px]"></i>{cartQty}</span>
        <div class="relative max-w-md grow">
          <i class="icon-search pointer-events-none absolute start-2.5 top-1/2 -translate-y-1/2 text-[14px] text-[var(--text-tertiary)]"></i>
          <input
            id="cl-cart-search"
            bind:value={tableQ}
            onkeydown={(e) => {
              if (e.key === 'Escape') (e.preventDefault(), (tableQ = ''), searchEl?.focus());
              else if (e.key === 'Enter') (e.preventDefault(), searchEl?.focus());
            }}
            type="search"
            autocomplete="off"
            placeholder={t('pos.cartTable.search')}
            aria-label={t('pos.cartTable.search')}
            class="cl-field w-full" style="padding-inline-start:2rem"
          />
        </div>
        <kbd class="rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-1.5 py-px font-mono text-[10.5px] text-[var(--text-secondary)]">Ctrl+F</kbd>
        <button type="button" class="cl-btn ms-auto" aria-label={t('pos.cartTable.button')} title={t('pos.cartTable.button')} onclick={() => ((tableQ = ''), (tableOpen = true))}><i class="icon-table"></i> {t('pos.cartTable.title')}</button>
        <button type="button" class="cl-btn" aria-pressed={expanded} title={expanded ? t('pos.classic.collapse') : t('pos.classic.expand')} onclick={toggleExpanded}>
          <i class={expanded ? 'icon-minimize-2' : 'icon-maximize-2'}></i> {expanded ? t('pos.classic.collapse') : t('pos.classic.expand')}
        </button>
      </div>
      <div bind:this={cartEl} class="min-h-0 flex-1 overflow-auto">
        <table class="w-full border-collapse text-[14.5px]">
          <thead class="sticky top-0 z-10 bg-[var(--surface-sunken)] text-[12px] uppercase tracking-wide text-[var(--text-secondary)]">
            <tr class="[&>th]:border-b [&>th]:border-[var(--border-default)] [&>th]:px-2.5 [&>th]:py-1.5 [&>th]:font-semibold [&>th]:text-start [&>th:nth-child(n+3):not(:nth-child(4)):not(:last-child)]:text-end">
              <th class="w-52" style="padding-inline-start:1.25rem">{t('pos.classic.code')}</th>
              <th>{t('pos.classic.name')}</th>
              <th class="w-36" style="padding-inline-end:0.75rem">{t('pos.qtyField')}</th>
              <th class="w-24" style="padding-inline-start:1rem">{t('pos.classic.unit')}</th>
              <th class="w-36">{t('pos.classic.price')}</th>
              <th class="w-36">{t('pos.classic.discount')}</th>
              <th class="w-44">{t('pos.classic.subTotal')}</th>
              <th class="w-20"></th>
            </tr>
          </thead>
          <tbody class="[&>tr>td]:border-b [&>tr>td]:border-[var(--border-subtle)] [&>tr>td]:px-2.5 [&>tr>td]:py-2">
            {#each tableRows as { l, i } (l.key)}
              <tr id={`cart-line-${i}`} onclick={() => (selKey = l.key)} class="transition-colors {hotKey === l.key ? 'bg-[color-mix(in_oklab,var(--color-primary-500)_20%,transparent)]' : selKey === l.key ? 'bg-[color-mix(in_oklab,var(--color-primary-500)_9%,transparent)] shadow-[inset_3px_0_0_var(--color-primary-500)]' : 'hover:bg-[var(--surface-sunken)]'} {issueOf(i) ? 'bg-[color-mix(in_oklab,var(--color-danger-500)_6%,transparent)] text-[var(--color-danger-600)]' : ''}">
                <td class="break-all font-mono text-[14.5px]" style="padding-inline-start:1.25rem">{l.sku}</td>
                <td>
                  <span class="text-[14.5px] font-semibold uppercase leading-snug">{l.name}</span>
                  {#if l.options?.length}<span class="block text-[12.5px] text-[var(--text-secondary)]">{optionText(l)}</span>{/if}
                  {@render lineNote(l)}
                  {#if l.override}
                    <span class="block text-[12px] font-semibold text-[var(--color-warning-600)]">{t('pos.override.badge')}{approval ? ` · ${t('pos.override.approvedBy', { name: approval.name })}` : ''} <button type="button" class="ms-1 font-normal underline" onclick={() => resetOverride(i)}>{t('pos.override.reset')}</button></span>
                  {/if}
                  {#if l.disc}
                    <span class="block text-[12px] font-semibold text-[var(--color-warning-600)]">{t(l.discTotal ? 'pos.discountBadgeTotal' : 'pos.discountBadge', { amount: money(toCents(l.disc)) })}{!l.override && approval ? ` · ${t('pos.override.approvedBy', { name: approval.name })}` : ''} <button type="button" class="ms-1 font-normal underline" onclick={() => resetDiscount(i)}>{t('pos.discountReset')}</button></span>
                  {/if}
                  {#if issueOf(i)}<span role="alert" class="block text-[12px] font-semibold"><i class="icon-triangle-alert me-1"></i>{issueText(i)}</span>{/if}
                </td>
                <td class="" style="padding-block:0.375rem">
                  {#if locked(l)}<span class="block text-end font-bold tabular-nums">{l.qty}{#if l.sent}<span class="block text-[11.5px] font-normal text-[var(--color-success-600)]">{t('pos.orders.sent')}</span>{/if}</span>{:else}
                  <MoneyInput bind:value={l.qty} decimals={3} pad={false} data-cart-qty onfocus={(e) => (selKey = l.key, e.currentTarget.select())} onkeydown={(e) => qtyNav(e, l.key)} onblur={() => normalizeQty(l)} aria-label={t('pos.qty')} class="cl-field ms-auto w-24 text-end font-bold tabular-nums" style="height:2.25rem;font-size:14.5px" />
                  {/if}
                </td>
                <td class="" style="padding-inline-start:1rem">{l.unit}</td>
                <td class="text-end tabular-nums">{money(toCents(fresh && quote?.lines[i] ? quote.lines[i].unit_price : l.price))}</td>
                <td class="text-end tabular-nums">{money(fresh && quote?.lines[i]?.discount ? toCents(quote.lines[i].discount) : 0n)}</td>
                <td class="text-end text-[15px] font-bold tabular-nums">{lineTotalOf(i) !== null ? money(lineTotalOf(i) ?? 0n) : '…'}</td>
                <td class="whitespace-nowrap text-center">
                  {#if l.lineId}<button type="button" class="cl-btn !text-[var(--color-danger-600)]" disabled={orderBusy} onclick={() => (cancelId = l.lineId ?? null)}>{t('pos.orders.cancel')}</button>{/if}
                  {#if !order}<button type="button" class="px-1.5 text-[var(--text-secondary)]" aria-label={t('pos.override.button')} title={`${t('pos.override.button')} (Ctrl+E)`} onclick={() => (editing = i)}><i class="icon-pencil text-[15px]"></i></button>{/if}
                  {#if !l.sent}<button type="button" class="px-1.5 text-[var(--color-danger-600)]" aria-label={t('pos.remove')} title={`${t('pos.remove')} (Ctrl+Del)`} onclick={() => remove(l.key)}><i class="icon-trash-2 text-[15px]"></i></button>{/if}
                </td>
              </tr>
            {/each}
            {#if cart.length === 0}
              <tr><td colspan="8" class="text-center text-[var(--text-tertiary)]" style="border-bottom-width:0;padding-block:2.5rem"><i class="icon-scan-barcode mb-1 block text-[30px]"></i>{t('pos.classic.empty')}</td></tr>
            {:else if tableRows.length === 0}
              <tr><td colspan="8" class="text-center text-[var(--text-tertiary)]" style="border-bottom-width:0;padding-block:2rem">{t('pos.cartTable.noMatch')}</td></tr>
            {/if}
            {#if order?.cancels.length}<tr><td colspan="8" style="border-bottom-width:0">{@render cancelList()}</td></tr>{/if}
          </tbody>
        </table>
      </div>
    </div>

    <!-- Biaya, pajak, keterangan + tombol bawah (menempel di dasar layar agar selalu terlihat) -->
    <div class="sticky bottom-0 z-20 -mx-1.5 -mb-1.5 flex shrink-0 flex-col gap-1.5 bg-[var(--surface-sunken)] px-1.5 pb-1.5">
    {#if !expanded}
    <div class="cl-card flex shrink-0 flex-wrap items-start gap-x-4 gap-y-2 px-3 py-2">
      <div class="min-w-[17rem] grow basis-[17rem]">
        <div class="cl-label mb-1">{t('pos.otherCosts')}</div>
        <div class="flex items-center gap-1.5">
          {#if costs.length}
            <output class="cl-field cl-readonly grow text-end font-semibold tabular-nums">{money(costsCents)}</output>
          {:else}
            <MoneyInput bind:value={otherCost} aria-label={t('pos.otherCosts')} placeholder="0" class="cl-field grow text-end font-semibold tabular-nums" />
          {/if}
          <button type="button" class="cl-btn" style="width:2.25rem;padding-inline:0" aria-label={t('pos.costs.button')} title={t('pos.costs.button')} onclick={openCosts}><i class="icon-list-plus"></i></button>
        </div>
        {#if fresh && quote && quote.vouchers.length}
          <p class="mt-1.5 text-[13px] font-semibold text-[var(--color-success-600)]" title={quote.vouchers.map((v) => v.code).join(', ')}>{t('vouchers.pos.row')} : −{money(toCents(quote.voucher_amount))}</p>
        {/if}
      </div>
      {#if serviceCharge > 0n && quote}
        <div class="min-w-[11rem] grow basis-[11rem]">
          <div class="cl-label mb-1">{t('pos.serviceCharge')} · {pct(quote.service_pct)}%</div>
          <output class="cl-field cl-readonly w-full text-end font-semibold tabular-nums">{money(serviceCharge)}</output>
        </div>
      {/if}
      <div class="min-w-[11rem] grow basis-[11rem]">
        <div class="cl-label mb-1">{t('pos.storeTax')}{#if outletTax} · {pct(outletTax.tax_store_pct)}%{/if}</div>
        <output class="cl-field cl-readonly w-full text-end font-semibold tabular-nums" title={t('pos.taxPreview')}>{money(taxStore)}</output>
      </div>
      <div class="min-w-[11rem] grow basis-[11rem]">
        <div class="cl-label mb-1">{t('pos.govTax')}{#if outletTax} · {pct(outletTax.tax_gov_pct)}%{/if}</div>
        <output class="cl-field cl-readonly w-full text-end font-semibold tabular-nums" title={t('pos.taxPreview')}>{money(taxGov)}</output>
      </div>
      <div class="flex shrink-0 items-end gap-1.5 self-end">
        <button type="button" class="cl-btn cl-btn-danger" disabled={!cart.length || !outletTax} onclick={calcTax}><i class="icon-calculator"></i> {t('pos.calcTax')}</button>
        <button type="button" class="cl-btn cl-btn-success" onclick={cancelTax}><i class="icon-x"></i> {t('pos.cancelCalc')}</button>
      </div>
      <div class="cl-note">
        <input bind:value={note} maxlength="500" aria-label={t('pos.noteLabel')} placeholder={t('pos.note')} class="cl-field w-full" />
      </div>
    </div>
    {:else}
    <!-- Mode diperluas: biaya & pajak dipadatkan jadi satu baris -->
    <div class="cl-card flex shrink-0 flex-wrap items-center gap-x-4 gap-y-1 px-3 py-1.5 text-[13.5px]">
      <span class="flex items-center gap-1.5">
        <span class="cl-label">{t('pos.otherCosts')}</span>
        {#if costs.length}
          <output class="cl-field cl-readonly w-36 text-end font-semibold tabular-nums">{money(costsCents)}</output>
        {:else}
          <MoneyInput bind:value={otherCost} aria-label={t('pos.otherCosts')} placeholder="0" class="cl-field w-36 text-end font-semibold tabular-nums" />
        {/if}
        <button type="button" class="cl-btn" style="width:2.25rem;padding-inline:0" aria-label={t('pos.costs.button')} title={t('pos.costs.button')} onclick={openCosts}><i class="icon-list-plus"></i></button>
      </span>
      {#if serviceCharge > 0n}<span class="flex items-center gap-1.5"><span class="cl-label">{t('pos.serviceCharge')}</span><output class="cl-field cl-readonly w-36 text-end font-semibold tabular-nums">{money(serviceCharge)}</output></span>{/if}
      <span class="flex items-center gap-1.5"><span class="cl-label">{t('pos.storeTax')}</span><output class="cl-field cl-readonly w-36 text-end font-semibold tabular-nums">{money(taxStore)}</output></span>
      <span class="flex items-center gap-1.5"><span class="cl-label">{t('pos.govTax')}</span><output class="cl-field cl-readonly w-36 text-end font-semibold tabular-nums">{money(taxGov)}</output></span>
      <span class="flex items-center gap-1.5">
        <button type="button" class="cl-btn cl-btn-danger" disabled={!cart.length || !outletTax} onclick={calcTax}><i class="icon-calculator"></i> {t('pos.calcTax')}</button>
        <button type="button" class="cl-btn cl-btn-success" onclick={cancelTax}><i class="icon-x"></i> {t('pos.cancelCalc')}</button>
      </span>
    </div>
    {/if}

    <!-- Tombol bawah -->
    <footer class="cl-card flex shrink-0 flex-wrap items-center justify-between gap-2 px-3 py-1.5">
      <div class="flex flex-wrap items-center gap-1.5">
        <button type="button" class="cl-btn cl-btn-lg cl-btn-success font-bold" disabled={payDisabled} title={editReady ? 'Ctrl + S' : t('pos.edit.notReady')} onclick={() => startPay()}>
          <i class={editSale ? 'icon-save' : 'icon-wallet'}></i> Ctrl + S - {editSale ? t('pos.edit.save') : t('pos.classic.save')}
        </button>
        {#if activeFnbService() && !editSale}
          <button type="button" class="cl-btn cl-btn-lg cl-btn-primary" disabled={orderSaveDisabled} onclick={askOrder}><i class="icon-utensils"></i> {t('pos.orders.save')}</button>
          <button type="button" class="cl-btn cl-btn-lg" onclick={() => (ordersMode = 'open')}><i class="icon-clipboard-list"></i> {t('pos.orders.button')}</button>
          <button type="button" class="cl-btn cl-btn-lg {readyCount ? 'cl-btn-success' : ''}" onclick={() => (statusOpen = true)}><i class="icon-concierge-bell"></i> {t('kitchen.order')}{#if readyCount}<b class="ms-1 tabular-nums">{readyCount}</b>{/if}</button>
          <button type="button" class="cl-btn cl-btn-lg" onclick={() => (soldOutOpen = true)}><i class="icon-ban"></i> {t('kitchen.soldOut.title')}{soldOut.size ? ` (${soldOut.size})` : ''}</button>
        {/if}
        <button type="button" class="cl-btn cl-btn-lg cl-btn-warning" disabled={!cart.length || !!editSale || !!order} onclick={askHold}><i class="icon-pause"></i> F7 - {t('pos.pending')}</button>
        <button type="button" class="cl-btn cl-btn-lg" onclick={() => (pendingOpen = true)}>
          <i class="icon-list"></i> F8 - {t('pos.pendingReceipt')}{#if pending.length}<span class="ms-1 min-w-4 rounded-full bg-[var(--color-warning-500)] px-1 text-[10.5px] tabular-nums">{pending.length}</span>{/if}
        </button>
        <button type="button" class="cl-btn cl-btn-lg" onclick={() => (todayOpen = true)}><i class="icon-receipt"></i> F9 - {t('pos.shortcuts.today')}</button>
        <button type="button" class="cl-btn cl-btn-lg" onclick={() => load(true)}><i class="icon-refresh-cw {loading ? 'animate-spin' : ''}"></i> F5 - {t('pos.classic.refresh')}</button>
        {#if shift}
          <button type="button" class="cl-btn cl-btn-lg" title={t('shift.openAt', { time: shift.opened_local })} onclick={() => (shiftCloseId = shift?.id ?? null)}><i class="icon-lock"></i> {t('shift.close')}</button>
        {:else if shift === null}
          <button type="button" class="cl-btn cl-btn-lg text-[var(--color-danger-600)]" onclick={() => (shiftOpenDlg = true)}><i class="icon-lock-open"></i> {t('shift.open.submit')}</button>
        {/if}
        {#if posOnly()}
          <button type="button" class="cl-btn cl-btn-lg" onclick={logout}><i class="icon-log-out"></i> {t('pos.classic.exit')}</button>
        {:else}
          <a href="/dashboard" class="cl-btn cl-btn-lg"><i class="icon-arrow-left"></i> {t('pos.classic.exit')}</a>
        {/if}
        {#if cart.length}
          <button type="button" class="cl-btn cl-btn-lg cl-icon" aria-label={t('pos.clearCart')} title={t('pos.clearCart')} onclick={clearCart}><i class="icon-trash-2"></i></button>
        {/if}
      </div>
    </footer>
    </div>
  </div>
{/if}

{#if editing !== null && cart[editing]}
  {@const ei = editing}
  <PriceOverrideModal
    name={cart[ei].name}
    discount={cart[ei].disc ?? ''}
    discountTotal={cart[ei].discTotal}
    listPrice={fresh && quote?.lines[ei]?.list_price ? quote.lines[ei].list_price : cart[ei].price}
    current={cart[ei].override ?? ''}
    onclose={() => (editing = null)}
    onapply={(patch, ap, pin) => applyChange(ei, patch, ap, pin)}
  />
{/if}

{#if outletAsk}
  <OutletApprovalModal outletId={outletAsk.id} outletName={outletAsk.name} onclose={cancelOutletAsk} onapprove={approveSwitch} />
{/if}

{#if pickingSalesperson}
  <Modal title={t('pos.salespersonPick')} onclose={() => (pickingSalesperson = false)}>
    <div class="space-y-3">
      <Combobox bind:value={spValue} bind:label={spLabel} search={salespeopleLookup.search} placeholder={t('pos.salespersonNone')} />
      <p class="text-[11.5px] text-[var(--text-tertiary)]">{t('pos.salespersonHint')}</p>
      <div class="flex justify-end">
        <button type="button" class="btn btn-primary !text-[12.5px]" onclick={applySalesperson}>{t('pos.salespersonDone')}</button>
      </div>
    </div>
  </Modal>
{/if}

{#if pickingMember}
  <MemberPicker onpick={pickMember} onclose={() => (pickingMember = false)} current={member?.name ?? ''} onclear={member ? () => { clearMember(); pickingMember = false; } : undefined} />
{/if}

{#if voucherOpen}
  <VoucherModal
    codes={vouchers}
    applied={fresh && quote ? quote.vouchers : []}
    money={(a) => money(toCents(a))}
    check={(codes) => {
      const body = { ...JSON.parse(saleBody), voucher_codes: codes };
      return order ? quoteOrder(order.id, body) : sales.quote(body);
    }}
    onadd={(c) => (vouchers = [...vouchers, c])}
    onremove={(c) => (vouchers = vouchers.filter((x) => x !== c))}
    onclose={() => {
      voucherOpen = false;
      searchEl?.focus();
    }}
  />
{/if}

{#if redeemOpen && member}
  <Modal title={t('members.pos.redeem')} onclose={() => (redeemOpen = false)}>
    <div class="space-y-3">
      <p class="text-[12.5px] text-[var(--text-secondary)]">
        {member.name} [{member.code}]{liveMember ? ` · ${t('members.pos.points', { points: formatNumber(liveMember.points) })}` : ''}
      </p>
      {#if pointValue > 0}
        <p class="text-[12px] text-[var(--text-tertiary)]">{t('members.pos.redeemAvailable', { points: formatNumber(redeemCap), value: money(toCents(member.point_value)) })}</p>
        <div class="flex items-center gap-2">
          <input
            inputmode="numeric"
            maxlength="8"
            placeholder={t('members.pos.redeemPlaceholder')}
            aria-label={t('members.pos.redeem')}
            class="h-10 w-32 rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-3 text-end tabular-nums outline-none focus:border-[var(--color-primary-500)]"
            value={redeem}
            oninput={(e) => (redeem = e.currentTarget.value.replace(/\D/g, ''))}
            use:focusOnMount
          />
          <button type="button" class="h-10 rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-3 font-semibold disabled:opacity-50" disabled={redeemCap <= 0} onclick={() => (redeem = String(redeemCap))}>{t('members.pos.redeemAll')}</button>
          {#if redeemPoints > 0 && fresh && quote}<span class="ms-auto font-semibold text-[var(--color-success-600)]">{t('members.pos.redeemValue', { amount: money(toCents(quote.redeem_amount)) })}</span>{/if}
        </div>
        {#if quoteError}<p role="alert" class="text-[12px] text-[var(--color-danger-600)]">{quoteError}</p>{/if}
      {:else}
        <p class="text-[12.5px] text-[var(--text-tertiary)]">{t('members.pos.redeemNone')}</p>
      {/if}
      <div class="flex justify-end gap-2 pt-1">
        {#if redeemPoints > 0}<button type="button" class="btn !text-[12.5px]" onclick={() => (redeem = '')}>{t('members.pos.redeemReset')}</button>{/if}
        <button type="button" class="btn btn-primary !text-[12.5px]" onclick={() => (redeemOpen = false)}>{t('members.pos.redeemDone')}</button>
      </div>
    </div>
  </Modal>
{/if}

{#if keysOpen}
  <Modal title={t('pos.keys.title')} onclose={() => (keysOpen = false)}>
    <p class="text-[12.5px] text-[var(--text-secondary)] mb-3">{t('pos.keys.hint')}</p>
    {#each KEY_GROUPS as g (g.title)}
      <h3 class="mt-3 mb-1 text-[11px] font-semibold uppercase tracking-wide text-[var(--text-tertiary)]">{t(g.title)}</h3>
      <dl class="text-[13px] divide-y divide-[var(--border-subtle)]">
        {#each g.keys as [k, label] (k)}
          <div class="flex items-center justify-between gap-3 py-1.5">
            <dt>{t(label)}</dt>
            <dd class="flex gap-1">{#each k.split(' / ') as part (part)}<kbd class="px-1.5 py-0.5 rounded border border-[var(--border-default)] bg-[var(--surface-sunken)] font-mono text-[11.5px] whitespace-nowrap">{part}</kbd>{/each}</dd>
          </div>
        {/each}
      </dl>
    {/each}
  </Modal>
{/if}

{#if shiftOpenDlg}
  <ShiftOpenModal {classic} onclose={() => (shiftOpenDlg = false)} onopened={shiftOpened} />
{/if}

{#if shiftCloseId}
  <ShiftCloseModal
    shiftId={shiftCloseId}
    onclose={() => ((shiftCloseId = null), searchEl?.focus())}
    onclosed={() => (shift = null)}
    onopennew={() => ((shiftCloseId = null), (shiftOpenDlg = true))}
  />
{/if}

{#if splitting && order}
  <SplitBillModal {waiter} order={{ id: order.id, title: orderTitle(order) }} tax={taxOn} extras={!!member || vouchers.length > 0 || costsCents > 0n || toCents(otherCost) > 0n} note={saleNote()} salesperson={salesperson?.id} onclose={splitClosed} />
{/if}

{#if paying}
  <PayModal order={order?.id} total={grand} deposit={toCents(order?.deposit ?? '')} edit={editSale ? { id: editSale.id, reason: editReason.trim() } : undefined} build={() => buildSale(true, true)} lineName={(i) => cart[i]?.name ?? ''} onclose={() => ((paying = false), (resumeEra = undefined), order && orderTick++)} ondone={saleDone} onwait={order ? undefined : waitEra} resume={resumeEra?.charge} onsaved={() => { if (resumeEra) setPending(pending.filter((p) => p.id !== resumeEra!.noteId)); resumeEra = undefined; }} member={quote?.member ?? null} credit={quote?.credit ?? null} />
{/if}

{#if costsOpen}
  <Modal title={t('pos.costs.title')} onclose={closeCosts}>
    <p class="text-[12.5px] text-[var(--text-secondary)] mb-3">{t('pos.costs.hint')}</p>
    <div class="space-y-2">
      {#each costs as c, ci (ci)}
        <div class="flex items-center gap-2">
          <input
            bind:value={c.label}
            maxlength="40"
            aria-label={t('pos.costs.name')}
            placeholder={t('pos.costs.namePlaceholder')}
            class="grow min-w-0 h-9 px-2.5 rounded border border-[var(--border-default)] bg-[var(--surface-base)] text-[13px] outline-none focus:border-[var(--color-primary-500)]"
          />
          <MoneyInput bind:value={c.amount} aria-label={t('pos.costs.amount')} placeholder="0" class="w-32 h-9 px-2 text-end tabular-nums rounded border border-[var(--border-default)] bg-[var(--surface-base)] text-[13px] outline-none focus:border-[var(--color-primary-500)]" />
          <button type="button" class="grid place-items-center size-9 shrink-0 rounded bg-[color-mix(in_oklab,var(--color-danger-500)_14%,transparent)] text-[var(--color-danger-600)]" aria-label={t('pos.costs.remove')} title={t('pos.costs.remove')} onclick={() => (costs = costs.filter((_, k) => k !== ci))}>
            <i class="icon-trash-2 text-[14px]"></i>
          </button>
        </div>
      {/each}
    </div>
    <button type="button" class="btn btn-sm mt-3" disabled={costs.length >= 20} onclick={() => (costs = [...costs, { label: '', amount: '' }])}><i class="icon-plus me-1 text-[12px]"></i>{t('pos.costs.add')}</button>
    <div class="flex items-center justify-between mt-4 pt-3 border-t border-[var(--border-subtle)] text-[13px] font-bold">
      <span>{t('pos.costs.total')}</span><span class="tabular-nums">{money(costsCents)}</span>
    </div>
    <div class="flex justify-between gap-2 mt-4">
      <button type="button" class="btn btn-sm" onclick={() => ((costs = []), (costsOpen = false))}>{t('pos.costs.clear')}</button>
      <button type="button" class="btn btn-primary btn-sm" onclick={closeCosts}>{t('pos.costs.done')}</button>
    </div>
  </Modal>
{/if}

{#if tableOpen}
  <Modal title={t('pos.cartTable.title')} wide onclose={() => (tableOpen = false)}>
    <input
      bind:value={tableQ}
      type="search"
      autocomplete="off"
      placeholder={t('pos.cartTable.search')}
      aria-label={t('pos.cartTable.search')}
      class="w-full h-9 px-3 mb-3 rounded border border-[var(--border-default)] bg-[var(--surface-base)] text-[13px] outline-none focus:border-[var(--color-primary-500)]"
    />
    {#if cart.length === 0}
      <p class="text-center text-[13px] text-[var(--text-tertiary)] py-8">{t('pos.cartTable.empty')}</p>
    {:else}
      <div class="rounded border border-[var(--border-subtle)]">
        <table class="w-full table-fixed text-[12.5px] tabular-nums">
          <thead class="bg-[var(--surface-sunken)] text-[var(--text-secondary)] uppercase text-[10.5px] tracking-wide">
            <tr>
              <th class="w-9 px-2 py-2 text-start">{t('pos.cartTable.no')}</th>
              <th class="px-2 py-2 text-start">{t('pos.cartTable.name')} / {t('pos.cartTable.code')}</th>
              <th class="w-28 px-2 py-2 text-end">{t('pos.qty')} / {t('pos.cartTable.unit')}</th>
              <th class="w-28 px-2 py-2 text-end">{t('pos.cartTable.price')}</th>
              <th class="w-24 px-2 py-2 text-end">{t('pos.discount')}</th>
              <th class="w-32 px-2 py-2 text-end">{t('pos.cartTable.total')}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-[var(--border-subtle)]">
            {#each tableRows as { l, i } (l.key)}
              <tr class={issueOf(i) ? 'bg-[color-mix(in_oklab,var(--color-danger-500)_8%,transparent)]' : ''}>
                <td class="px-2 py-1.5 align-top">{i + 1}</td>
                <td class="px-2 py-1.5 align-top">
                  <span class="block break-words font-semibold uppercase leading-snug">{l.name}</span>
                  {#if l.options?.length}<span class="block text-[11.5px] text-[var(--text-secondary)]">{optionText(l)}</span>{/if}
                  {#if l.note}<span class="block text-[11.5px] italic text-[var(--text-secondary)]">{l.note}</span>{/if}
                  <span class="block break-all font-mono text-[11px] text-[var(--text-tertiary)]">{l.sku}</span>
                  {#if issueOf(i)}<span class="block text-[11px] font-normal text-[var(--color-danger-600)]">{issueText(i)}</span>{/if}
                </td>
                <td class="px-2 py-1.5 text-end align-top"><span class="font-semibold">{l.qty}</span> <span class="text-[var(--text-secondary)]">{l.unit}</span></td>
                <td class="px-2 py-1.5 text-end align-top">{money(toCents(fresh && quote?.lines[i] ? quote.lines[i].unit_price : l.price))}</td>
                <td class="px-2 py-1.5 text-end align-top">{money(fresh && quote?.lines[i]?.discount ? toCents(quote.lines[i].discount) : 0n)}</td>
                <td class="px-2 py-1.5 text-end align-top font-semibold">{lineTotalOf(i) !== null ? money(lineTotalOf(i) ?? 0n) : '…'}</td>
              </tr>
            {:else}
              <tr><td colspan="6" class="px-2 py-6 text-center text-[var(--text-tertiary)]">{t('pos.cartTable.noMatch')}</td></tr>
            {/each}
          </tbody>
          {#if fresh && quote}
            <tfoot class="border-t-2 border-[var(--border-default)] text-[12px]">
              <tr><td colspan="5" class="px-2 pt-2 text-end text-[var(--text-secondary)]">{t('pos.subtotal')}</td><td class="px-2 pt-2 text-end">{money(toCents(quote.subtotal))}</td></tr>
              <tr><td colspan="5" class="px-2 text-end text-[var(--text-secondary)]">{t('pos.discount')}</td><td class="px-2 text-end">{money(toCents(quote.discount))}</td></tr>
              <tr><td colspan="5" class="px-2 text-end text-[var(--text-secondary)]">{t('pos.otherCosts')}</td><td class="px-2 text-end">{money(toCents(quote.other_cost))}</td></tr>
              {#if serviceCharge > 0n}<tr><td colspan="5" class="px-2 text-end text-[var(--text-secondary)]">{t('pos.serviceCharge')} {pct(quote.service_pct)}%</td><td class="px-2 text-end">{money(serviceCharge)}</td></tr>{/if}
              <tr><td colspan="5" class="px-2 text-end text-[var(--text-secondary)]">{t('pos.storeTax')} + {t('pos.govTax')}</td><td class="px-2 text-end">{money(taxStore + taxGov)}</td></tr>
              <tr class="font-extrabold text-[14px]"><td colspan="5" class="px-2 py-2 text-end">{t('pos.payTotalLabel')}</td><td class="px-2 py-2 text-end text-[var(--color-danger-600)]">{money(grand)}</td></tr>
            </tfoot>
          {/if}
        </table>
      </div>
    {/if}
  </Modal>
{/if}

{#if slotsOpen}
  <Modal title={t('pos.slots.title')} wide onclose={() => (slotsOpen = false)}>
    <p class="text-[11.5px] text-[var(--text-tertiary)] mb-3">{t('pos.slots.hint')}</p>
    <div class="grid grid-cols-2 sm:grid-cols-4 gap-2">
      {#each slots as sc, i (i)}
        <button
          type="button"
          class="relative h-20 px-2 rounded-md text-[12px] font-bold uppercase leading-tight text-center transition-colors {sc
            ? sc.active
              ? 'text-white bg-[var(--color-primary-600)] hover:bg-[var(--color-primary-700)]'
              : 'text-[var(--text-tertiary)] bg-[var(--surface-sunken)] line-through'
            : 'normal-case font-semibold text-[var(--text-tertiary)] border-2 border-dashed border-[var(--border-default)] hover:border-[var(--color-primary-500)] hover:text-[var(--color-primary-600)]'}"
          title={sc ? t('pos.slots.filled', { name: sc.name }) : t('pos.slots.empty', { n: i + 1 })}
          aria-label={sc ? sc.name : t('pos.slots.empty', { n: i + 1 })}
          onclick={() => slotClick(i)}
          oncontextmenu={(e) => slotContext(e, i)}
          onpointerdown={(e) => slotPointerDown(e, i)}
          onpointerup={slotPointerEnd}
          onpointerleave={slotPointerEnd}
          onpointercancel={slotPointerEnd}
        >
          <span class="absolute top-1 start-1.5 text-[10px] font-semibold opacity-70">{i + 1}</span>
          <span class="line-clamp-3">{sc ? sc.name : '+'}</span>
        </button>
      {/each}
    </div>
  </Modal>
{/if}

{#if slotMenu !== null && slots[slotMenu]}
  {@const mi = slotMenu}
  <Modal title={t('pos.slots.menuTitle', { n: mi + 1 })} onclose={() => (slotMenu = null)}>
    <p class="text-[13px] font-bold uppercase mb-3">{slots[mi]?.name}</p>
    <div class="flex flex-col gap-2">
      <button type="button" class="btn btn-primary btn-sm" onclick={() => openAssign(mi)}>{t('pos.slots.replace')}</button>
      <button type="button" class="btn btn-sm" onclick={() => clearSlot(mi)}>{t('pos.slots.clear')}</button>
    </div>
  </Modal>
{/if}

{#if assign !== null}
  <Modal title={t('pos.slots.assignTitle', { n: assign + 1 })} wide onclose={closeAssign}>
    <input
      bind:value={quickQ}
      oninput={() => (clearTimeout(quickDebounce), (quickDebounce = setTimeout(() => void loadQuick(true), 300)))}
      use:focusOnMount
      type="search"
      autocomplete="off"
      placeholder={t('pos.slots.search')}
      aria-label={t('pos.slots.search')}
      class="w-full h-10 px-3 rounded border border-[var(--border-default)] bg-[var(--surface-base)] text-[13px] outline-none focus:border-[var(--color-primary-500)]"
    />
    <p class="mt-2 mb-3 text-[11.5px] text-[var(--text-tertiary)]">{t('pos.slots.assignHint')}</p>
    {#if !quickLoading && quickRows.length === 0}
      <p class="text-center text-[13px] text-[var(--text-tertiary)] py-8">{t('pos.noItems')}</p>
    {/if}
    <div class="grid gap-2 grid-cols-[repeat(auto-fill,minmax(190px,1fr))]">
      {#each quickRows as r (r.id)}
        <button type="button" class="text-start rounded-md border border-[var(--border-default)] p-2.5 hover:border-[var(--color-primary-500)] hover:bg-[var(--surface-sunken)] transition-colors" onclick={() => assignItem(r)}>
          <span class="block text-[12.5px] font-bold uppercase leading-tight line-clamp-2">{r.name}</span>
          <span class="block mt-1 text-[11px] text-[var(--text-tertiary)] break-all">{r.sku} · {r.unit}</span>
          <span class="block mt-1 text-[11.5px] font-bold tabular-nums">{money(toCents(r.price))}</span>
        </button>
      {/each}
    </div>
    {#if quickCursor}
      <div class="text-center pt-3"><button type="button" class="btn btn-sm" disabled={quickLoading} onclick={() => loadQuick(false)}>{quickLoading ? t('pos.loading') : t('pos.loadMore')}</button></div>
    {/if}
    <div class="flex justify-end mt-4"><button type="button" class="btn btn-sm" onclick={closeAssign}>{t('pos.slots.cancel')}</button></div>
  </Modal>
{/if}

{#if eraToast}
  <div role="status" aria-live="polite" class="fixed top-[4rem] left-1/2 -translate-x-1/2 z-[200] max-w-[92vw] px-4 py-2 rounded-md text-[13px] text-white bg-[var(--color-success-600)] shadow-[var(--shadow-lg)]">{eraToast}</div>
{/if}

{#if toast}
  <div role="status" class="fixed bottom-[5rem] left-1/2 -translate-x-1/2 z-[200] px-4 py-2 rounded-md text-[13px] text-white bg-[var(--color-danger-600)] shadow-[var(--shadow-lg)]">{toast}</div>
{/if}

{#if holdAsk}
  <Modal title={t('pos.pending')} onclose={() => (holdAsk = false)}>
    <form onsubmit={(e) => { e.preventDefault(); holdCart(); }} class="space-y-3">
      <label class="block text-[12.5px] font-semibold">
        {t('pos.pendingLabel')}
        <input class="mt-1 w-full h-10 rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-2" maxlength={MAX_LABEL} bind:value={holdLabel} placeholder={t('pos.pendingLabelPh')} use:focusOnMount />
      </label>
      <p class="text-[12px] text-[var(--text-tertiary)]">{t('pos.pendingLabelHint')}</p>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-sm" onclick={() => (holdAsk = false)}>{t('pos.pendingCancel')}</button>
        <button type="submit" class="btn btn-primary btn-sm">{t('pos.pendingSave')}</button>
      </div>
    </form>
  </Modal>
{/if}

{#if ordersMode}
  <OrdersModal busy={orderBusy} mode={ordersMode} current={order ? { id: order.id, title: orderTitle(order) } : null} refresh={orderTick + floorTick} onopen={(o) => (ordersMode === 'merge' ? mergeOrder(o) : openOrder(o.id))} ontable={(x) => (ordersMode === 'move' ? moveOrder(x) : startAt(x))} onarrived={openOrder} onclose={closeOrders} />
{/if}

{#if statusOpen}
  <OrderStatusModal {board} onclose={() => (statusOpen = false)} />
{/if}

{#if soldOutOpen}
  <SoldOutModal {board} onclose={() => (soldOutOpen = false)} />
{/if}

{#if cancelLine}
  <CancelModal title={t('pos.orders.cancelTitle', { order: cancelLine.name })} hint={t('pos.orders.cancelItemHint')} confirm={t('pos.orders.cancelItem')} qty={cancelLine.qty} save={cancelItem} onclose={() => (cancelId = null)} />
{/if}

{#if orderAsk}
  <Modal title={t(waiter ? 'pos.waiter.send' : 'pos.orders.save')} onclose={() => (orderAsk = false)}>
    <form onsubmit={(e) => { e.preventDefault(); void createOrder(); }} class="space-y-3">
      <div class="grid grid-cols-2 gap-2" role="radiogroup" aria-label={t('pos.orders.service')}>
        {#each ['dine_in', 'takeaway'] as const as s (s)}
          <label class="flex min-h-11 cursor-pointer items-center gap-2 rounded-md border px-3 text-[13px] font-semibold {orderService === s ? 'border-[var(--color-primary-500)] bg-[color-mix(in_oklab,var(--color-primary-500)_9%,transparent)]' : 'border-[var(--border-default)]'}">
            <input type="radio" name="order-service" value={s} bind:group={orderService} />{t(`pos.orders.${s}`)}
          </label>
        {/each}
      </div>
      {#if orderService === 'dine_in' && tableOptions.length > 1}
        <div>
          <label for="order-table" class="mb-1 block text-[12.5px] font-semibold">{t('pos.orders.table')}</label>
          <Select id="order-table" bind:value={orderTable} options={tableOptions} />
        </div>
      {/if}
      <label class="block text-[12.5px] font-semibold">
        {t('pos.orders.label')}
        <input class="mt-1 w-full h-10 rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-2" maxlength={MAX_LABEL} bind:value={orderLabel} placeholder={t('pos.orders.labelPh')} use:focusOnMount />
      </label>
      {#if !waiter}<p class="text-[12px] text-[var(--text-tertiary)]">{t('pos.orders.saveHint')}</p>{/if}
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-sm" onclick={() => (orderAsk = false)}>{t('pos.pendingCancel')}</button>
        <button type="submit" class="btn btn-primary btn-sm" disabled={orderBusy}>{t(waiter ? 'pos.waiter.send' : 'pos.orders.save')}</button>
      </div>
    </form>
  </Modal>
{/if}

{#if todayOpen}
  <TodaySalesModal onclose={() => (todayOpen = false)} />
{/if}

{#if pendingOpen}
  <Modal title={t('pos.pendingTitle')} wide onclose={() => (pendingOpen = false)}>
    {#if pending.length === 0}
      <p class="py-8 text-center text-[13px] text-[var(--text-tertiary)]">{t('pos.pendingEmpty')}</p>
    {:else}
      <p class="mb-3 text-[12px] text-[var(--text-tertiary)]">{t('pos.pendingHint')}</p>
      {#if pending.some((p) => p.era)}
        <p class="mb-3 rounded border border-[var(--color-warning-500)]/40 px-3 py-2 text-[12px] text-[var(--color-warning-600)]"><i class="icon-clock me-1"></i>{t('pos.erapay.bgLimit')}</p>
      {/if}
      <ul class="divide-y divide-[var(--border-subtle)] rounded-lg border border-[var(--border-subtle)]">
        {#each pending as n (n.id)}
          <li class="flex items-center gap-3 p-3">
            <div class="min-w-0 grow leading-tight">
              <div class="text-[13.5px] font-bold">{n.label || t('pos.pendingNo', { no: n.no })}
                <span class="ms-1 font-normal text-[12px] text-[var(--text-tertiary)]">{formatDateTime(new Date(n.at), { timeStyle: 'short' })}</span>
              </div>
              <div class="text-[12px] text-[var(--text-secondary)] truncate">
                {#if n.label}{t('pos.pendingNo', { no: n.no })} · {/if}{t('pos.pendingLines', { count: n.lines.length })} · {n.member ? n.member.name : t('pos.customerGeneral')}
              </div>
              <div class="text-[11.5px] text-[var(--text-tertiary)] truncate">{n.lines.slice(0, 3).map((l) => l.name).join(', ')}{n.lines.length > 3 ? ', …' : ''}</div>
              {#if n.era}
                {@const e = n.era}
                <div class="text-[11.5px] font-semibold {e.status === 'succeeded' ? 'text-[var(--color-success-600)]' : eraFinal(e.status) ? 'text-[var(--color-danger-600)]' : 'text-[var(--color-warning-600)]'}">
                  <i class="icon-qr-code me-1"></i>{e.status === 'succeeded' ? t('pos.erapay.bgPaid') : eraFinal(e.status) ? t('pos.erapay.bgDead') : t('pos.erapay.bgWaiting', { amount: formatCurrency(Number(e.pay_amount ?? e.amount), 'IDR', { minimumFractionDigits: 2, maximumFractionDigits: 2 }) })}
                  {#if !eraFinal(e.status)}<span class="tabular-nums"> · {nowMs < eraDeadline(n) ? t('pos.erapay.bgLeft', { time: eraLeft(n) }) : t('pos.erapay.bgOver')}</span>{/if}
                </div>
              {/if}
            </div>
            <input
              class="w-32 sm:w-44 text-[12px] h-8 shrink-0 rounded border border-[var(--border-default)] bg-[var(--surface-base)] px-2"
              maxlength={MAX_LABEL}
              value={n.label}
              placeholder={t('pos.pendingLabelPh')}
              aria-label={t('pos.pendingLabel')}
              onchange={(e) => renamePending(n, e.currentTarget.value)}
              onkeydown={(e) => e.key === 'Enter' && e.currentTarget.blur()}
            />
            {#if n.total}<span class="shrink-0 font-bold tabular-nums text-[13px]">{formatCurrency(Number(n.total), { minimumFractionDigits: 2, maximumFractionDigits: 2 })}</span>{/if}
            {#if n.era && !eraFinal(n.era.status)}
              <button type="button" class="btn btn-outline btn-sm" disabled={eraChecking.includes(n.id)} onclick={() => void checkEra(n, true)}>
                <i class="icon-refresh-cw me-1"></i>{eraChecking.includes(n.id) ? t('pos.erapay.bgChecking') : t('pos.erapay.bgCheck')}
              </button>
            {/if}
            <button type="button" class="btn btn-primary btn-sm" onclick={() => openPending(n)}>{t('pos.pendingOpen')}</button>
            <button type="button" class="header-icon-btn" aria-label={t('pos.pendingDelete')} title={t('pos.pendingDelete')} onclick={() => deletePending(n)}><i class="icon-trash-2 text-[15px]"></i></button>
          </li>
        {/each}
      </ul>
    {/if}
  </Modal>
{/if}

{#if choosing}
  <MenuOptionsModal name={choosing.line.name} groups={choosing.groups} onpick={pickOptions} onclose={() => (choosing = null)} />
{/if}

{#if picks}
  <Modal title={t('pos.pickTitle')} onclose={() => (picks = null)}>
    <p class="text-[13px] text-[var(--text-secondary)] mb-3">{t('pos.pickBody')}</p>
    <ul class="space-y-2">
      {#each picks as m (m.id + m.unit)}
        <li>
          <button type="button" class="w-full text-start rounded-md border border-[var(--border-default)] p-3 hover:border-[var(--color-primary-500)]" onclick={() => pickMatch(m)}>
            <span class="block text-[13px] font-bold uppercase">{m.name}</span>
            <span class="block text-[11.5px] text-[var(--text-tertiary)]">{m.sku}{m.origin ? ` · ${m.origin}` : ''} · {m.unit} · {money(toCents(m.price))}</span>
          </button>
        </li>
      {/each}
    </ul>
  </Modal>
{/if}

<style>
  @layer components {
    :global(.cl-root) { background: var(--surface-sunken); }
    :global(.cl-card) { background: var(--surface-base); border: 1px solid var(--border-subtle); border-radius: var(--radius-md); box-shadow: var(--shadow-sm); }
    :global(.cl-label) { display: inline-block; font-size: 13px; font-weight: 600; color: var(--text-secondary); white-space: nowrap; }
    :global(.cl-field) { display: block; height: 2.25rem; min-width: 0; padding: 0 0.6rem; border: 1px solid var(--border-default); border-radius: var(--radius-md); background: var(--surface-base); font-size: 14px; outline: none; }
    :global(.cl-field):focus { border-color: var(--color-primary-500); }
    :global(.cl-readonly) { background: var(--surface-sunken); color: var(--text-secondary); line-height: 2.1rem; }
    :global(.cl-btn) { display: inline-flex; align-items: center; justify-content: center; gap: 0.4rem; height: 2.25rem; padding: 0 0.7rem; border: 1px solid var(--border-default); border-radius: var(--radius-md); background: var(--surface-base); color: var(--text-primary); font-size: 13px; font-weight: 600; white-space: nowrap; transition: background-color 0.15s; }
    :global(.cl-btn):hover:not(:disabled) { background: var(--surface-sunken); }
    :global(.cl-btn):disabled { opacity: 0.5; cursor: not-allowed; }
    :global(.cl-btn-lg) { height: 2.75rem; padding: 0 1rem; font-size: 13.5px; }
    :global(.cl-btn-primary) { border-color: var(--color-primary-600); background: var(--color-primary-600); color: #fff; }
    :global(.cl-btn-primary):hover:not(:disabled) { background: var(--color-primary-700); }
    :global(.cl-btn-success) { border-color: var(--color-success-600); background: var(--color-success-600); color: #fff; }
    :global(.cl-btn-success):hover:not(:disabled) { background: var(--color-success-700); }
    :global(.cl-btn-danger) { border-color: var(--color-danger-600); background: var(--color-danger-600); color: #fff; }
    :global(.cl-btn-danger):hover:not(:disabled) { background: var(--color-danger-700); }
    :global(.cl-btn-warning) { border-color: var(--color-warning-500); background: var(--color-warning-500); color: #000; }
    :global(.cl-btn-warning):hover:not(:disabled) { background: var(--color-warning-600); }
    :global(.cl-stat) { display: flex; flex-direction: column; justify-content: space-between; min-width: 6.5rem; padding: 0.3rem 0.8rem; font-size: 12px; border: 1px solid var(--border-subtle); border-radius: var(--radius-md); background: var(--surface-sunken); }
    :global(.cl-stat) span { color: var(--text-secondary); }
    :global(.cl-stat) b { font-size: 15px; font-weight: 800; font-variant-numeric: tabular-nums; }
  }
  :global(.cl-note) { flex-basis: 100%; min-width: 100%; }
  :global(.cl-cartcard) { min-height: 220px; }
  @media (max-height: 850px) {
    :global(.cl-cartcard) { min-height: 150px; }
  }
  @media (max-height: 700px) {
    :global(.cl-note) { flex-basis: 16rem; min-width: 16rem; flex-grow: 1; }
  }
  @media (max-width: 1200px) {
    :global(.cl-btn-lg) { padding: 0 0.6rem; height: 2.5rem; }
    :global(.cl-btn-lg:not(.cl-icon) i) { display: none; }
  }
  .empty-scan { animation: empty-pulse 2.4s ease-in-out infinite; }
  .empty-scan-line { top: 10%; animation: empty-scan 1.8s ease-in-out infinite; box-shadow: 0 0 8px currentColor; }
  .empty-text { animation: empty-fade 2.4s ease-in-out infinite; }
  .empty-arrow { display: inline-block; animation: empty-nudge 1.2s ease-in-out infinite; }
  @keyframes empty-scan { 0%, 100% { top: 10%; } 50% { top: 85%; } }
  @keyframes empty-pulse { 0%, 100% { transform: scale(1); } 50% { transform: scale(1.06); } }
  @keyframes empty-fade { 0%, 100% { opacity: 0.75; } 50% { opacity: 1; } }
  @keyframes empty-nudge { 0%, 100% { transform: translateX(0); } 50% { transform: translateX(-8px); } }
  @media (prefers-reduced-motion: reduce) {
    .empty-scan, .empty-scan-line, .empty-text, .empty-arrow { animation: none; }
  }
</style>
