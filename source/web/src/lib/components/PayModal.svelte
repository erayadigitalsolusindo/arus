<script lang="ts">
  import { onMount, tick, untrack } from 'svelte';
  import { ApiError } from '#lib/api/client.ts';
  import { t, formatCurrency, formatDate } from '#lib/i18n/index.ts';
  import { errorMessage, fieldMessage } from '#lib/i18n/errors.ts';
  import Modal from '#lib/components/Modal.svelte';
  import Select from '#lib/components/Select.svelte';
  import MoneyInput from '#lib/components/MoneyInput.svelte';
  import { newIdempotencyKey, sales, type Quote, type Sale, type SaleInput } from '#lib/sales/api.ts';
  import { orders } from '#lib/orders/api.ts';
  import SplitReceiptModal from '#lib/components/SplitReceiptModal.svelte';
  import { activeFnbService } from '#lib/outlets/store.svelte.ts';
  import { approvals, type Approver } from '#lib/approval/api.ts';
  import { paymentMethodsLookup, type PaymentMethod } from '#lib/catalog/api.ts';
  import { afterDeposit, centsToNumber, toCents } from '#lib/pos/money.ts';
  import { feeCents, feeLabel as feeChip, feeRate } from '#lib/pos/fee.ts';
  import { focusOnMount } from '#lib/focus.ts';
  import { loadReceiptSettings, printErrorMessage, printReceipt } from '#lib/pos/receipt.ts';
  import ReceiptSettings from '#lib/components/ReceiptSettings.svelte';
  import { erapay, eraFinal, type EraPayCharge } from '#lib/pos/erapay.ts';
  import { payChime, speakPaid, loadVoiceKinds } from '#lib/pos/chime.ts';

  let {
    total: gross,
    deposit = 0n,
    build,
    lineName,
    onclose,
    ondone,
    edit,
    order,
    split,
    member = null,
    credit = null,
    onwait,
    resume,
    onsaved
  }: {
    /** Nota sudah tersimpan di server (layar sukses tampil). */
    onsaved?: () => void;
    /** QRISGate: tunggu bayar di latar belakang — kasir parkir keranjang beserta tagihan ini lalu melayani antrean berikutnya. */
    onwait?: (charge: EraPayCharge) => void;
    /** Tagihan QRISGate dari nota pending yang dibuka lagi: dipakai ulang (tanpa membuat QR baru); bila sudah lunas nota langsung tersimpan. */
    resume?: EraPayCharge;
    /** Total pratinjau (sen). Total resmi dihitung server; bila beda, server yang benar dan pembayaran divalidasi ulang. */
    total: bigint;
    /** DP reservasi (sen): dipasang server sebagai pembayaran, jadi kasir hanya menagih sisanya. */
    deposit?: bigint;
    /** Isi nota tanpa pembayaran. */
    build: () => Omit<SaleInput, 'payments'>;
    /** Nama baris keranjang ke-n (untuk pesan galat per baris). */
    lineName: (index: number) => string;
    onclose: () => void;
    /** Dipanggil saat pengguna menutup layar sukses ("Transaksi baru"). */
    ondone: () => void;
    /** Mode edit nota: simpan sebagai revisi nota `id` (alasan sudah diisi di layar kasir; penyetuju ikut di build()). */
    edit?: { id: string; reason: string };
    /** Membayar pesanan terbuka dengan id ini (itemnya diambil server dari pesanan). */
    order?: string;
    /** Membayar satu tagihan split bill dari `order`: penanda isinya dan bagian tiap nama (sen). */
    split?: { rev: string; payers: { name: string; total: bigint }[] };
    /** Member yang dipilih di kasir (kredit hanya untuk member) dan syarat kreditnya dari quote. */
    member?: { id: string; name: string; deposit?: string } | null;
    credit?: Quote['credit'] | null;
  } = $props();

  /** Yang masih harus dibayar tamu. */
  const total = $derived(afterDeposit(gross, deposit));
  const depositLeft = $derived(deposit > gross ? deposit - gross : 0n);

  // Jenis transaksi mengikuti layar legacy: F1 Tunai, F2 Kredit, F3 Non-tunai, F4 Split.
  type Mode = 'cash' | 'credit' | 'noncash' | 'split';
  type Field = { amount: string; ref: string; payer: string };
  /** Satu baris pembayaran. Kuncinya id metode, kecuali di split bill: beberapa orang bisa membayar dengan metode yang sama. */
  type Row = PaymentMethod & { row: string };
  const ALL_MODES: { id: Mode; key: string; label: string; enabled: boolean }[] = [
    { id: 'cash', key: 'F1', label: 'pos.mode.cash', enabled: true },
    { id: 'credit', key: 'F2', label: 'pos.mode.credit', enabled: true },
    { id: 'noncash', key: 'F3', label: 'pos.mode.noncash', enabled: true },
    { id: 'split', key: 'F4', label: 'pos.mode.split', enabled: true }
  ];
  const MODES = $derived(split ? ALL_MODES.filter((m) => m.id !== 'credit') : ALL_MODES);
  /** Bagian tiap nama setelah DP: memotong nama paling depan dulu, seperti DP memotong tagihan pertama. */
  const payers = $derived.by(() => {
    let left = deposit;
    return (split?.payers ?? []).map((p) => {
      const cut = p.total < left ? p.total : left;
      left -= cut;
      return { ...p, total: p.total - cut };
    });
  });
  const several = $derived(payers.length > 1);
  /** Metode yang tampil untuk tiap jenis transaksi (dari master Metode Pembayaran). Hanya yang tampil yang ikut dikirim. */
  const showFor = (list: PaymentMethod[], mode: Mode, pickedId = '', splitIds: { row: string; id: string }[] = []): Row[] => {
    const one = (m: PaymentMethod): Row => ({ ...m, row: m.id });
    switch (mode) {
      case 'cash':
        return list.filter((m) => m.kind === 'cash').map(one);
      case 'noncash':
        return list.filter((m) => m.id === pickedId).map(one); // satu metode dipilih kasir (QRIS, DANA, Debit BCA, ...)
      case 'split':
      case 'credit': // kredit: baris pembayaran di muka (DP) yang ditambahkan kasir; boleh kosong
        return splitIds.flatMap(({ row, id }) => list.filter((m) => m.id === id).map((m) => ({ ...m, row }))); // baris yang ditambahkan kasir, berurutan
      default:
        return [];
    }
  };
  const hasRef = (m: PaymentMethod) => m.kind !== 'cash' && m.kind !== 'deposit';

  /** sen → string desimal untuk input/API ("12500" atau "12500.50"), tanpa float. */
  const dec = (c: bigint) => (c % 100n === 0n ? String(c / 100n) : `${c / 100n}.${String(c % 100n).padStart(2, '0')}`);
  const money = (c: bigint) => formatCurrency(centsToNumber(c), 'IDR', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  /** Isian kosong untuk tiap metode; tunai langsung berisi uang pas bila diminta. */
  const blank = (list: PaymentMethod[], exactCash = false): Record<string, Field> =>
    Object.fromEntries(list.map((m) => [m.id, { amount: exactCash && m.kind === 'cash' ? dec(untrack(() => total)) : '', ref: '', payer: '' }]));

  let methods = $state<PaymentMethod[]>([]);
  let methodsReady = $state(false);
  let mode = $state<Mode>('cash');
  let fields = $state<Record<string, Field>>({}); // default: uang pas (diisi setelah metode termuat)
  let submitting = $state(false);
  let error = $state('');
  let done = $state<Sale | null>(null);
  /** Bagian nota yang lunas dari DP: uangnya diterima dulu, bukan sekarang. */
  const doneDeposit = $derived((done?.payments ?? []).reduce((n, p) => (p.method === 'reservation' ? n + toCents(p.amount) : n), 0n));
  let body = $state<HTMLElement>();
  // Satu kunci selama jendela ini terbuka: klik ganda / ulang setelah jaringan putus mengembalikan nota yang sama.
  const key = newIdempotencyKey();

  let pickedId = $state('');
  const nonCashMethods = $derived(methods.filter((m) => m.kind !== 'cash'));
  const KIND_ORDER = ['cash', 'debit', 'credit_card', 'ewallet', 'transfer', 'deposit'];
  const kindName = (k: string) => t(`sales.method.${k}` as 'sales.method.cash');
  /** Jenis yang punya metode aktif, urut tetap (Tunai dulu). */
  const kindsOf = (list: PaymentMethod[]) => KIND_ORDER.filter((k) => list.some((m) => m.kind === k));
  const nonCashKinds = $derived(kindsOf(nonCashMethods));
  const pickedKind = $derived(methods.find((m) => m.id === pickedId)?.kind ?? '');
  /** Jenis -> metode pertama yang bebas (dipakai saat kasir mengganti jenis). */
  const firstOfKind = (k: string) => methods.find((m) => m.kind === k);
  /** Baris MDR di bawah isian: tarif, nominal biaya, dan siapa yang menanggung. Kosong bila metode tanpa biaya atau jumlah belum diisi. */
  const feeLine = (m: Row) => {
    const amt = amountOf(m);
    const rate = feeRate(m, amt, money);
    if (amt <= 0n || !rate) return '';
    return t('pos.feeLine', { rate, fee: money(feeCents(m, amt)), who: t(m.fee_bearer === 'customer' ? 'catalog.paymentMethods.bearerCustomer' : 'catalog.paymentMethods.bearerStore') });
  };
  let splitIds = $state.raw<{ row: string; id: string }[]>([]);
  let rowSeq = 0;
  const shown = $derived(showFor(methods, mode, pickedId, splitIds));
  /** Metode ini masih boleh dipakai baris lain. QRIS EraPay selalu satu: tagihannya satu per nota. */
  const free = (id: string) => (several && id !== eraId) || !splitIds.some((x) => x.id === id);
  const splitFree = $derived(methods.filter((m) => free(m.id)));
  const multi = $derived(mode === 'split' || mode === 'credit'); // beberapa baris metode
  const isCredit = $derived(mode === 'credit');
  /** Split: tambah satu baris metode; jumlah awalnya = sisa yang belum terbayar. */
  async function addSplit(id?: string) {
    const m = id ? methods.find((x) => x.id === id) : splitFree[0];
    if (!m || !free(m.id)) return;
    const rest = total - paid;
    const row = several ? `${m.id}:${rowSeq++}` : m.id;
    splitIds = [...splitIds, { row, id: m.id }];
    fields[row] = { amount: rest > 0n && mode !== 'credit' ? dec(rest) : '', ref: '', payer: '' };
    await tick();
    const el = body?.querySelector<HTMLInputElement>(`input[data-row="${row}"]`);
    el?.focus();
    el?.select();
  }
  /** Ganti jenis pada baris split: pindah ke metode bebas pertama dari jenis itu. */
  function changeKind(row: string, kind: string) {
    const next = methods.find((m) => m.kind === kind && free(m.id));
    if (next) swapSplit(row, next.id);
  }
  function removeSplit(row: string) {
    splitIds = splitIds.filter((x) => x.row !== row);
    fields[row] = { amount: '', ref: '', payer: '' };
  }
  /** Ganti metode pada baris split (jumlah dan referensi ikut pindah). */
  function swapSplit(old: string, id: string) {
    if (splitIds.some((x) => x.row === old && x.id === id) || !free(id)) return;
    const row = several ? `${id}:${rowSeq++}` : id;
    fields[row] = { ...fields[old] };
    fields[old] = { amount: '', ref: '', payer: '' };
    splitIds = splitIds.map((x) => (x.row === old ? { row, id } : x));
  }
  /** Yang dibayar atas nama ini dibanding bagiannya: positif = kembalian orang itu. */
  const payerDiff = (name: string) => entered.filter((m) => fields[m.row].payer === name).reduce((s, m) => s + amountOf(m), 0n) - (payers.find((p) => p.name === name)?.total ?? 0n);
  /** Label chip: tarif biasa (+ MDR flat transaksi kecil); kosong bila tanpa biaya. */
  const feeLabel = (m: PaymentMethod) => feeChip(m, money);
  /** Pilih metode non-tunai: isian lain dikosongkan, jumlah langsung pas dengan total. */
  async function pick(id: string) {
    pickedId = id;
    fields = blank(methods);
    if (fields[id]) fields[id].amount = dec(total);
    await tick();
    focusFirst();
  }
  const amountOf = (m: Row) => toCents(fields[m.row]?.amount ?? '');
  const entered = $derived(shown.filter((m) => amountOf(m) > 0n));
  const paid = $derived(entered.reduce((s, m) => s + amountOf(m), 0n));
  const cashPaid = $derived(entered.filter((m) => m.kind === 'cash').reduce((s, m) => s + amountOf(m), 0n));
  const nonCashOver = $derived(paid - cashPaid > total);
  const diff = $derived(paid - total); // negatif = masih kurang
  const customerFees = $derived(entered.filter((m) => m.fee_bearer === 'customer').map((m) => ({ m, amount: amountOf(m), fee: feeCents(m, amountOf(m)) })));
  const surcharge = $derived(customerFees.reduce((s, x) => s + x.fee, 0n));
  // Kredit: sisa yang belum dibayar menjadi piutang member. Pratinjau sen BigInt; server yang menentukan dan memeriksa limit.
  const receivable = $derived(isCredit && paid < total ? total - paid : 0n);
  const limitC = $derived(toCents(credit?.limit ?? '0'));
  const outstandingC = $derived(toCents(credit?.outstanding ?? '0'));
  let serverOver = $state(false); // server menolak karena limit walau pratinjau belum tahu
  const overLimit = $derived(isCredit && receivable > 0n && ((limitC > 0n && outstandingC + receivable > limitC) || serverOver));
  const baseApproval = $derived(isCredit ? build().approval : undefined); // sudah ada penyetuju (ubah harga / edit nota)
  let creditApprovers = $state<Approver[] | null>(null);
  let creditApproverId = $state('');
  let creditPin = $state('');
  $effect(() => {
    if (overLimit && !baseApproval && creditApprovers === null) {
      creditApprovers = [];
      void approvals
        .approvers('credit_limit')
        .then((l) => {
          creditApprovers = l;
          if (l.length === 1) creditApproverId = l[0].id;
        })
        .catch((e) => (error = errorMessage(e)));
    }
  });
  const approvalOk = $derived(!overLimit || !!baseApproval || (creditApproverId !== '' && /^\d{6}$/.test(creditPin)));
  /** Saldo deposit member (dari quote); pemakaian deposit tidak boleh melebihinya (server tetap memeriksa saat simpan). */
  const depositC = $derived(toCents(member?.deposit ?? '0'));
  const depositUsed = $derived(entered.filter((m) => m.kind === 'deposit').reduce((s, m) => s + amountOf(m), 0n));
  const depositOver = $derived(depositUsed > depositC);
  // QRIS EraPay: metode ini baru boleh disimpan setelah charge-nya lunas dan nominalnya masih sama (server memeriksa ulang).
  let eraId = $state(''); // id metode EraPay QRIS ('' = tidak aktif)
  let eraCharge = $state<EraPayCharge | null>(null);
  let eraQr = $state(''); // gambar QR (data URL)
  let eraBusy = $state(false);
  let eraError = $state('');
  let eraAttempt = 0;
  let eraTimer: ReturnType<typeof setInterval> | undefined;
  const eraM = $derived(eraId ? entered.find((m) => m.id === eraId) : undefined);
  const eraStale = $derived(!!eraCharge && !!eraM && toCents(eraCharge.amount) !== amountOf(eraM));
  const eraPending = $derived(!!eraM && !(eraCharge?.status === 'succeeded' && !eraStale));
  // Force-save: penyedia EraPay tidak dapat dihubungi (webhook bermasalah) — kasir tetap bisa menyimpan nota yang
  // charge-nya masih menunggu, dengan persetujuan PIN penyetuju berizin `qris_force`. Nota ditandai "perlu dicek".
  const eraCanForce = $derived(!!eraCharge && !eraStale && (eraCharge.status === 'pending' || eraCharge.status === 'unknown'));
  let eraForce = $state(false);
  let eraForceApprovers = $state<Approver[] | null>(null);
  let eraForceApproverId = $state('');
  let eraForcePin = $state('');
  async function eraEnableForce() {
    eraForce = true;
    eraForceApproverId = '';
    eraForcePin = '';
    if (eraForceApprovers === null) {
      eraForceApprovers = [];
      try {
        const l = await approvals.approvers('qris_force');
        eraForceApprovers = l;
        if (l.length === 1) eraForceApproverId = l[0].id;
      } catch (e) {
        eraError = errorMessage(e);
        eraForceApprovers = [];
      }
    }
  }

  async function eraStart() {
    if (!eraM || eraBusy) return;
    eraBusy = true;
    eraError = '';
    clearInterval(eraTimer);
    try {
      eraAttempt += 1;
      const c = await erapay.create(dec(amountOf(eraM)), `${key}-q${eraAttempt}`);
      eraCharge = { ...c, started: Date.now() };
      fields[eraM.row].ref = c.id;
      eraQr = c.qr_value ? await (await import('qrcode')).toDataURL(c.qr_value, { margin: 1, width: 280 }) : '';
      eraPoll();
    } catch (e) {
      eraError = errorMessage(e);
    } finally {
      eraBusy = false;
    }
  }
  async function eraCheck() {
    if (!eraCharge || submitting) return;
    try {
      const c = await erapay.get(eraCharge.id);
      eraCharge = { ...eraCharge, ...c };
      if (eraFinal(c.status)) {
        clearInterval(eraTimer);
        if (c.status === 'succeeded' && canSubmit) void submit(); // lunas -> nota tersimpan otomatis
      }
    } catch {
      /* jaringan putus: coba lagi pada putaran berikutnya */
    }
  }
  function eraPoll() {
    clearInterval(eraTimer);
    eraTimer = setInterval(eraCheck, 3000);
  }
  $effect(() => () => clearInterval(eraTimer));
  function eraWait() {
    if (!eraCharge || !onwait) return;
    clearInterval(eraTimer);
    onwait($state.snapshot(eraCharge));
  }
  // Nota pending dibuka lagi: pasang tagihannya setelah metode & konfigurasi EraPay termuat, lalu cek langsung (bisa sudah lunas).
  let resumed = false;
  $effect(() => {
    if (!resume || resumed || !methodsReady || !eraId) return;
    resumed = true;
    const r = resume;
    void untrack(async () => {
      await setMode('noncash');
      await pick(eraId);
      eraCharge = r;
      fields[eraId].ref = r.id;
      eraQr = r.qr_value && !eraFinal(r.status) ? await (await import('qrcode')).toDataURL(r.qr_value, { margin: 1, width: 280 }) : '';
      await eraCheck();
      if (eraCharge && !eraFinal(eraCharge.status)) eraPoll();
    });
  });

  const canSubmit = $derived(
    methodsReady && !submitting && !nonCashOver && !depositOver && (!eraPending || (eraCanForce && eraForce && eraForceApproverId !== '' && /^[0-9]{6}$/.test(eraForcePin))) &&
      (isCredit ? !!member && receivable > 0n && approvalOk : (entered.length > 0 || (deposit > 0n && total === 0n)) && paid >= total)
  );

  function focusFirst() {
    const el = body?.querySelector<HTMLInputElement>('input[data-pay]');
    el?.focus();
    el?.select();
  }

  async function setMode(next: Mode) {
    if (!MODES.find((m) => m.id === next)?.enabled || next === mode) return;
    mode = next;
    fields = blank(methods, next === 'cash');
    error = '';
    splitIds = [];
    serverOver = false;
    if (next === 'split' && several) {
      // Satu baris per nama berisi bagiannya; kasir tinggal mengganti metode atau jumlahnya.
      const m = methods.find((x) => x.kind === 'cash') ?? methods.find((x) => x.id !== eraId);
      const own = payers.filter((p) => p.total > 0n);
      splitIds = m ? own.map(() => ({ row: `${m.id}:${rowSeq++}`, id: m.id })) : [];
      splitIds.forEach(({ row }, i) => (fields[row] = { amount: dec(own[i].total), ref: '', payer: own[i].name }));
      await tick();
      return focusFirst();
    }
    if (next === 'split') {
      await addSplit(methods.find((m) => m.kind === 'cash')?.id);
      return;
    }
    if (next === 'credit') return; // tanpa DP dulu; kasir menambah pembayaran di muka bila ada
    if (next === 'noncash') {
      await pick(methods.some((m) => m.id === pickedId && m.kind !== 'cash') ? pickedId : (nonCashMethods[0]?.id ?? ''));
      return;
    }
    await tick();
    focusFirst();
  }

  onMount(() => {
    void erapay
      .config()
      .then((c) => (eraId = c.enabled ? (c.method_id ?? '') : ''))
      .catch(() => (eraId = '')); // tanpa izin/server mati: metode tampil biasa, server tetap menolak nota tanpa charge lunas
    void paymentMethodsLookup
      .all('sale')
      .then(async (list) => {
        // Deposit member hanya bisa dipakai bila nota punya member.
        methods = list.filter((m) => m.kind !== 'deposit' || !!member);
        pickedId = list.find((m) => m.kind !== 'cash')?.id ?? '';
        fields = blank(list, true);
        methodsReady = true;
        await tick();
        focusFirst();
      })
      .catch((e) => {
        error = errorMessage(e);
      });
  });

  /** Enter di kolom isian = pindah ke kolom berikutnya, terakhir ke tombol Simpan (UX kasir legacy). */
  function onBodyKeydown(e: KeyboardEvent) {
    if (e.key !== 'Enter' || !(e.target instanceof HTMLInputElement) || e.target.type === 'radio') return;
    const list = [...(body?.querySelectorAll<HTMLElement>('[data-pay]') ?? [])].filter((el) => !(el as HTMLInputElement).disabled);
    const next = list[list.indexOf(e.target) + 1];
    if (!next) return;
    e.preventDefault();
    next.focus();
    if (next instanceof HTMLInputElement) next.select();
  }

  function onWindowKeydown(e: KeyboardEvent) {
    if (done) return;
    const hit = MODES.find((m) => m.key === e.key);
    if (hit) {
      e.preventDefault(); // F1 = bantuan peramban
      void setMode(hit.id);
    } else if (e.key === 'End' && canSubmit) {
      e.preventDefault();
      void submit();
    }
  }

  function describe(err: unknown): string {
    if (err instanceof ApiError && err.code === 'STOCK_INSUFFICIENT') return err.message; // memuat nama barang
    if (err instanceof ApiError && err.code === 'CREDIT_LIMIT_EXCEEDED') serverOver = true; // minta persetujuan penyetuju
    if (err instanceof ApiError && err.code === 'VALIDATION') {
      return Object.entries(err.fields)
        .map(([f, c]) => {
          const m = /^lines\.(\d+)\./.exec(f);
          const text = fieldMessage(c) ?? '';
          return m ? `${t('pos.lineError', { n: Number(m[1]) + 1, name: lineName(Number(m[1])) })}: ${text}` : text;
        })
        .join(' ');
    }
    return errorMessage(err);
  }

  async function submit() {
    if (!canSubmit) return;
    submitting = true;
    error = '';
    try {
      const base = build();
      const forceEra = eraCanForce && eraForce && eraForceApproverId !== ''; // pendekatan aman: kirim flag hanya bila benar-benar force
      const payload = {
          ...base,
          ...(isCredit ? { credit: true } : {}),
          ...(overLimit && !baseApproval ? { approval: { user_id: creditApproverId, pin: creditPin } } : {}),
          ...(forceEra ? { force_erapay: true, approval: { user_id: eraForceApproverId, pin: eraForcePin } } : {}),
          payments: entered.map((m) => {
            const f = fields[m.row];
            const ref = f.ref.trim().slice(0, 100);
            const payer = payers.length === 1 ? payers[0].name : f.payer;
            return { method_id: m.id, amount: dec(toCents(f.amount)), ...(ref ? { ref_no: ref } : {}), ...(payer ? { payer } : {}) };
          })
        };
      done = edit ? await sales.edit(edit.id, { ...payload, reason: edit.reason }, key) : order && split ? await orders.splitPay(order, { ...payload, rev: split.rev }, key) : order ? await orders.pay(order, payload, key) : await sales.create(payload, key);
    } catch (e) {
      error = describe(e);
    } finally {
      submitting = false;
    }
    if (done) {
      onsaved?.();
      const kinds = loadVoiceKinds();
      const spoken = entered.filter((m) => kinds.includes(m.kind)).reduce((s, m) => s + amountOf(m), 0n);
      if (spoken <= 0n || !speakPaid(centsToNumber(spoken))) payChime(); // tanpa suara ucapan: nada saja
    }
    if (done && receipt.auto) void print();
  }

  // Struk: cetak pertama setelah nota tersimpan; cetakan berikutnya dari layar ini = cetak ulang (tercatat di audit).
  let receipt = $state(loadReceiptSettings());
  let printed = $state(false);
  let printing = $state(false);
  let printError = $state('');
  let perName = $state(false);

  async function print() {
    if (!done || printing) return;
    printing = true;
    printError = '';
    try {
      await printReceipt(done.id, { reprint: printed });
      printed = true;
    } catch (e) {
      printError = printErrorMessage(e);
    } finally {
      printing = false;
    }
  }


</script>

<svelte:window onkeydown={onWindowKeydown} />

{#if perName && done}
<SplitReceiptModal id={done.id} onclose={() => (perName = false)} />
{:else}
<Modal title={done ? t('pos.paidTitle') : edit ? t('pos.edit.payTitle') : t('pos.payTitle')} onclose={done ? ondone : onclose} wide={!done}>
  {#if done}
    <div class="text-center space-y-3 py-2">
      <span class="grid place-items-center size-14 mx-auto rounded-full bg-[color-mix(in_oklab,var(--color-success-500)_18%,transparent)] text-[var(--color-success-600)]"><i class="icon-check text-[28px]"></i></span>
      <div class="text-[12px] text-[var(--text-tertiary)]">{edit ? t('pos.edit.newDoc') : t('pos.paidDoc')}</div>
      <div class="font-mono text-[20px] font-bold">{done.doc_no}</div>
      {#if done.queue_no}<div class="text-[26px] font-extrabold">{t('pos.orders.no', { no: done.queue_no })}</div>{/if}
      <dl class="text-[13px] space-y-1 text-start max-w-xs mx-auto">
        <div class="flex justify-between"><dt>{t('pos.payTotal')}</dt><dd class="font-semibold tabular-nums">{money(toCents(done.total))}</dd></div>
        {#if doneDeposit > 0n}<div class="flex justify-between"><dt>{t('pos.reserve.moves.USE')}</dt><dd class="tabular-nums">{money(doneDeposit)}</dd></div>{/if}
        <div class="flex justify-between"><dt>{t('pos.payPaid')}</dt><dd class="tabular-nums">{money(toCents(done.paid) - doneDeposit)}</dd></div>
        {#if Number(done.surcharge) > 0}
          <div class="flex justify-between"><dt>{t('pos.surcharge')}</dt><dd class="tabular-nums">+{money(toCents(done.surcharge))}</dd></div>
          <div class="flex justify-between font-semibold"><dt>{t('pos.charged')}</dt><dd class="tabular-nums">{money(toCents(done.total) + toCents(done.surcharge))}</dd></div>
        {/if}
        {#if Number(done.receivable) > 0}
          <div class="flex justify-between text-[16px] font-extrabold text-[var(--color-danger-600)]"><dt>{t('pos.credit.receivable')}</dt><dd class="tabular-nums">{money(toCents(done.receivable))}</dd></div>
          {#if done.credit?.due_date}
            <div class="flex justify-between text-[12.5px] text-[var(--text-secondary)]"><dt>{t('pos.credit.dueOn')}</dt><dd>{formatDate(done.credit.due_date)}</dd></div>
          {/if}
        {:else}
          <div class="flex justify-between text-[16px] font-extrabold text-[var(--color-success-600)]"><dt>{t('pos.paidChange')}</dt><dd class="tabular-nums">{money(toCents(done.change))}</dd></div>
        {/if}
        {#if done.deposit_refund}
          <div class="flex justify-between gap-3 text-[16px] font-extrabold text-[var(--color-warning-600)]"><dt>{t('pos.reserve.moves.REFUND')}</dt><dd class="tabular-nums">{money(toCents(done.deposit_refund))}</dd></div>
        {/if}
      </dl>
      {#if done.member}
        <p class="text-[12.5px] text-[var(--text-secondary)]">
          <i class="icon-user-round me-1"></i>{done.member.name}
          {#if done.points_earned > 0}<span class="ms-1.5 font-semibold text-[var(--color-success-600)]">{t('members.pos.earned', { points: done.points_earned })}</span>{/if}
          {#if done.points_redeemed > 0}<span class="ms-1.5 font-semibold text-[var(--color-warning-600)]">{t('members.pos.redeemed', { points: done.points_redeemed })}</span>{/if}
        </p>
      {/if}
      {#if printError}<p role="alert" class="text-[12px] text-[var(--color-danger-600)]">{printError}</p>{/if}
      <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
      <div
        class="flex gap-2"
        role="group"
        onkeydown={(e) => {
          if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return;
          const btns = [...e.currentTarget.querySelectorAll<HTMLButtonElement>('button:not(:disabled)')];
          const i = btns.indexOf(document.activeElement as HTMLButtonElement);
          const next = btns[i + (e.key === 'ArrowRight' ? 1 : -1)];
          if (next) (e.preventDefault(), next.focus());
        }}
      >
        <!-- Fokus awal di "Transaksi baru" (Enter = lanjut); cetak ada di kanannya (→ lalu Enter). -->
        <button type="button" class="btn btn-primary flex-1" onclick={ondone} use:focusOnMount>{split ? t('pos.split.next') : t('pos.newSale')}</button>
        <button type="button" class="btn btn-outline flex-1 disabled:opacity-60" onclick={print} disabled={printing}>
          <i class="icon-printer text-[14px]"></i>{printing ? t('pos.receipt.printing') : printed ? t('pos.receipt.reprint') : t('pos.receipt.print')}
        </button>
      </div>
      {#if activeFnbService() && !(Number(done.receivable) > 0) && payers.length !== 1}
        <button type="button" class="btn min-h-11 w-full" onclick={() => (perName = true)}><i class="icon-users text-[14px]"></i>{t('pos.split.receipts')}</button>
      {/if}
      {#if done.erapay_pending}
        <div class="rounded border border-[var(--color-warning-500)]/40 bg-[color-mix(in_oklab,var(--color-warning-500)_10%,transparent)] px-3 py-2 text-start text-[12.5px]">
          <p class="font-bold text-[var(--color-warning-600)]"><i class="icon-shield-alert me-1"></i>{t('pos.erapay.pendingTitle')}</p>
          <p class="text-[var(--text-secondary)]">{t('pos.erapay.pendingNotice')}</p>
        </div>
      {/if}
      <details class="text-start text-[12px] text-[var(--text-secondary)]">
        <summary class="cursor-pointer select-none">{t('pos.receipt.settings')}</summary>
        <div class="mt-2"><ReceiptSettings onchange={(v) => (receipt = v)} /></div>
      </details>
    </div>
  {:else}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div bind:this={body} class="space-y-3" onkeydown={onBodyKeydown}>
      <div class="flex items-baseline justify-between gap-3">
        <span class="text-[22px] sm:text-[28px] font-bold text-[var(--color-danger-600)]">{t('pos.payTotalLabel')}</span>
        <span class="font-mono text-[30px] sm:text-[40px] font-extrabold tabular-nums text-[var(--color-danger-600)]">{money(total)}</span>
      </div>
      {#if deposit > 0n}
        <dl class="space-y-0.5 rounded-lg bg-[var(--surface-sunken)] px-3 py-2 text-[13.5px]">
          <div class="flex justify-between"><dt>{t('pos.payTotal')}</dt><dd class="tabular-nums">{money(gross)}</dd></div>
          <div class="flex justify-between font-semibold text-[var(--color-success-600)]"><dt>{t('pos.reserve.moves.USE')}</dt><dd class="tabular-nums">-{money(deposit - depositLeft)}</dd></div>
          {#if depositLeft > 0n}<div class="flex justify-between gap-3 font-semibold"><dt>{t(split ? 'pos.reserve.leftSplit' : 'pos.reserve.leftRefund')}</dt><dd class="tabular-nums">{money(depositLeft)}</dd></div>{/if}
        </dl>
      {/if}

      <div class="grid sm:grid-cols-[170px_minmax(0,1fr)] items-center gap-2">
        <div class="text-[16px] font-semibold">{t('pos.modeLabel')}</div>
        <div class="flex flex-nowrap gap-1 overflow-x-auto scroll-thin" role="radiogroup" aria-label={t('pos.modeLabel')}>
          {#each MODES as m (m.id)}
            <label
              class="cursor-pointer select-none whitespace-nowrap rounded border px-2 py-1.5 text-[12px] font-semibold has-[:checked]:border-[var(--color-primary-500)] has-[:checked]:bg-[color-mix(in_oklab,var(--color-primary-500)_14%,transparent)] has-[:disabled]:opacity-50 has-[:disabled]:cursor-not-allowed border-[var(--border-default)]"
              title={m.enabled ? '' : t('pos.modeSoon')}
            >
              <input type="radio" name="paymode" class="sr-only" value={m.id} checked={mode === m.id} disabled={!m.enabled} onchange={() => setMode(m.id)} />
              {m.key} · {t(m.label as 'pos.mode.cash')}{#if !m.enabled}<span class="ms-1 text-[10.5px] font-normal">({t('pos.soon')})</span>{/if}
            </label>
          {/each}
        </div>
      </div>

      {#if !methodsReady && !error}
        <p class="text-[12.5px] text-[var(--text-tertiary)]">{t('pos.methodsLoading')}</p>
      {/if}
      {#if mode === 'noncash' && methodsReady}
        {#if nonCashMethods.length === 0}
          <p class="text-[12.5px] text-[var(--color-danger-600)]">{t('pos.noNonCash')}</p>
        {:else}
          <div class="grid sm:grid-cols-[170px_minmax(0,1fr)] gap-2 items-start">
            <div class="text-[16px] font-semibold pt-1">{t('pos.pickKind')}:</div>
            <div class="flex flex-wrap gap-1.5" role="radiogroup" aria-label={t('pos.pickKind')}>
              {#each nonCashKinds as k (k)}
                <label class="cursor-pointer select-none rounded border border-[var(--border-default)] px-3 py-1.5 text-[13px] font-semibold has-[:checked]:border-[var(--color-primary-500)] has-[:checked]:bg-[color-mix(in_oklab,var(--color-primary-500)_14%,transparent)]">
                  <input type="radio" name="paykind" class="sr-only" value={k} checked={pickedKind === k} onchange={() => { const n = firstOfKind(k); if (n) void pick(n.id); }} />
                  {kindName(k)}
                </label>
              {/each}
            </div>
            <div class="text-[16px] font-semibold pt-1">{t('pos.pickMethod')}:</div>
            <div class="flex flex-wrap gap-1.5" role="radiogroup" aria-label={t('pos.pickMethod')}>
              {#each nonCashMethods.filter((x) => x.kind === pickedKind) as m (m.id)}
                <label class="cursor-pointer select-none rounded border border-[var(--border-default)] px-3 py-1.5 text-[13px] font-semibold has-[:checked]:border-[var(--color-primary-500)] has-[:checked]:bg-[color-mix(in_oklab,var(--color-primary-500)_14%,transparent)]">
                  <input type="radio" name="paymethod" class="sr-only" value={m.id} checked={pickedId === m.id} onchange={() => pick(m.id)} />
                  {m.name}
                  {#if feeLabel(m)}<span class="ms-1 text-[11px] font-normal text-[var(--text-tertiary)]">{feeLabel(m)}{m.fee_bearer === 'customer' ? ' ↗' : ''}</span>{/if}
                </label>
              {/each}
            </div>
          </div>
        {/if}
      {/if}
      {#each shown as m (m.row)}
      <div class={multi ? 'rounded border border-[var(--border-subtle)] p-2.5 space-y-2' : ''}>
        {#if multi}
          <div class="grid sm:grid-cols-[170px_minmax(0,1fr)] gap-2 items-center">
            <div class="text-[16px] font-semibold">{t('pos.pickKind')}:</div>
            <div class="flex items-center gap-1">
              <div class="min-w-0 grow">
                <Select
                  ariaLabel={t('pos.pickKind')}
                  value={m.kind}
                  onchange={(k) => changeKind(m.row, k)}
                  options={KIND_ORDER.filter((k) => k === m.kind || methods.some((x) => x.kind === k && free(x.id))).map((k) => ({ value: k, label: kindName(k) }))}
                />
              </div>
              {#if splitIds.length > 1 || isCredit}
                <button type="button" class="header-icon-btn shrink-0" aria-label={t('pos.splitRemove')} title={t('pos.splitRemove')} onclick={() => removeSplit(m.row)}><i class="icon-x text-[15px]"></i></button>
              {/if}
            </div>
          </div>
          <div class="grid sm:grid-cols-[170px_minmax(0,1fr)] gap-2 items-center">
            <div class="text-[16px] font-semibold">{t('pos.pickMethod')}:</div>
            <Select
              ariaLabel={t('pos.pickMethod')}
              value={m.id}
              onchange={(v) => swapSplit(m.row, v)}
              options={methods.filter((x) => x.kind === m.kind && (x.id === m.id || free(x.id))).map((x) => ({ value: x.id, label: x.name }))}
            />
          </div>
        {/if}
        {#if several}
          {@const who = fields[m.row].payer}
          {@const share = payers.find((p) => p.name === who)}
          {@const over = payerDiff(who)}
          <div class="grid sm:grid-cols-[170px_minmax(0,1fr)] gap-2 items-center {multi ? '' : 'mb-2'}">
            <div class="text-[16px] font-semibold">{t('pos.split.payer')}:</div>
            <div>
              <Select ariaLabel={t('pos.split.payer')} bind:value={fields[m.row].payer} options={[{ value: '', label: t('pos.split.anyPayer') }, ...payers.map((p) => ({ value: p.name, label: p.name }))]} />
              {#if multi && share}
                <p class="mt-1 text-[12px] text-[var(--text-secondary)]">{t('pos.split.share', { name: who, amount: money(share.total) })}{#if over !== 0n}{' · '}<b class={over < 0n ? 'text-[var(--color-danger-600)]' : 'text-[var(--color-success-600)]'}>{t(over < 0n ? 'pos.split.shareShort' : 'pos.split.shareChange', { amount: money(over < 0n ? -over : over) })}</b>{/if}</p>
              {/if}
            </div>
          </div>
        {/if}
        <div class="grid sm:grid-cols-[170px_minmax(0,1fr)] gap-2 items-start">
          <div class="text-[16px] font-semibold pt-1 break-words">{isCredit ? t('pos.credit.dpAmount') : mode === 'split' ? t('pos.splitAmount') : m.name}:</div>
          <div class="space-y-1.5">
            <MoneyInput
              data-pay
              data-row={m.row}
              bind:value={fields[m.row].amount}
              placeholder="0"
              aria-label={m.name}
              class="w-full h-11 px-3 text-end text-[22px] tabular-nums rounded border border-[var(--border-default)] bg-[var(--surface-base)] outline-none focus:border-[var(--color-primary-500)]"
            />
            {#if feeLine(m)}<p class="text-[12px] text-[var(--color-warning-600)]">{feeLine(m)}</p>{/if}
            {#if m.kind === 'deposit'}
              <p class="text-[12px] {depositOver ? 'text-[var(--color-danger-600)] font-semibold' : 'text-[var(--text-tertiary)]'}">{t('pos.depositBalance', { amount: money(depositC) })}{#if depositOver} · {t('pos.depositOver')}{/if}</p>
            {/if}
            {#if m.id === eraId}
              <div class="rounded border border-[var(--border-default)] p-3 text-center space-y-2" aria-live="polite">
                {#if !eraCharge || eraStale || eraCharge.status === 'failed' || eraCharge.status === 'expired' || eraCharge.status === 'cancelled'}
                  {#if eraCharge && !eraStale && eraCharge.status !== 'pending'}
                    <p class="text-[13px] font-semibold text-[var(--color-danger-600)]">{t(`pos.erapay.${eraCharge.status}` as 'pos.erapay.failed')}</p>
                  {/if}
                  <button type="button" class="btn btn-primary" onclick={eraStart} disabled={eraBusy || amountOf(m) <= 0n}>
                    <i class="icon-qr-code me-1.5"></i>{eraBusy ? t('pos.erapay.creating') : eraCharge ? t('pos.erapay.regenerate') : t('pos.erapay.generate')}
                  </button>
                {:else if eraCharge.status === 'succeeded'}
                  <p class="text-[14px] font-bold text-[var(--color-success-600)]"><i class="icon-check me-1"></i>{t('pos.erapay.paid')}</p>
                {:else}
                  {#if eraQr}<img src={eraQr} alt={t('pos.erapay.qrAlt')} class="mx-auto size-[260px] rounded bg-white p-1" />{/if}
                  <p class="text-[13px] font-semibold">{t('pos.erapay.scan', { amount: money(eraCharge.pay_amount ? toCents(eraCharge.pay_amount) : amountOf(m)) })}</p>
                  {#if eraCharge.pay_amount}
                    <div class="mx-auto w-full max-w-[280px] rounded-lg border border-[var(--border-subtle)] px-3 py-2 text-start text-[12.5px]">
                      <div class="flex justify-between"><span>{t('pos.erapay.breakTotal')}</span><span>{money(amountOf(m))}</span></div>
                      <div class="flex justify-between"><span>{t('pos.erapay.breakCode')}</span><span>+ {money(toCents(eraCharge.pay_amount) - amountOf(m))}</span></div>
                      <div class="mt-1 flex justify-between border-t border-[var(--border-subtle)] pt-1 font-bold"><span>{t('pos.erapay.breakPay')}</span><span>{money(toCents(eraCharge.pay_amount))}</span></div>
                    </div>
                    <p class="text-[11.5px] text-[var(--text-tertiary)]">{t('pos.erapay.codeNote', { base: money(amountOf(m)) })}</p>
                  {/if}
                  <p class="text-[12px] text-[var(--text-tertiary)]">{t('pos.erapay.waiting')}</p>
                  {#if onwait && eraCharge.pay_amount && !edit}
                    <button type="button" class="btn btn-primary" onclick={eraWait}><i class="icon-clock me-1"></i>{t('pos.erapay.waitBg')}</button>
                    <p class="text-[11.5px] text-[var(--text-tertiary)]">{t('pos.erapay.waitBgHint')}</p>
                  {/if}
                  {#if eraCanForce && !eraForce}
                    <button type="button" class="btn btn-outline" onclick={() => void eraEnableForce()}>
                      <i class="icon-shield-alert me-1"></i>{t('pos.erapay.forceShow')}
                    </button>
                  {:else if eraForce}
                    <div class="text-start space-y-1.5 rounded border border-[var(--color-warning-500)]/40 bg-[color-mix(in_oklab,var(--color-warning-500)_10%,transparent)] p-2">
                      <p class="text-[12.5px] font-semibold text-[var(--color-warning-600)]">{t('pos.erapay.forceHint')}</p>
                      <label class="block">
                        <span class="text-[12px] font-semibold">{t('pos.override.approver')}</span>
                        <div class="mt-0.5"><Select bind:value={eraForceApproverId} ariaLabel={t('pos.override.approver')} options={[{ value: '', label: t('pos.override.pickApprover'), disabled: true }, ...(eraForceApprovers ?? []).map((a) => ({ value: a.id, label: a.name }))]} /></div>
                        {#if eraForceApprovers && eraForceApprovers.length === 0 && !eraError}<p class="text-[11.5px] text-[var(--color-danger-600)]">{t('pos.erapay.forceNoApprovers')}</p>{/if}
                      </label>
                      <label class="block">
                        <span class="text-[12px] font-semibold">{t('pos.override.pin')}</span>
                        <input type="password" inputmode="numeric" pattern="[0-9]*" maxlength="6" bind:value={eraForcePin} autocomplete="new-password" class="mt-0.5 w-full h-9 px-2 rounded border border-[var(--border-default)] bg-[var(--surface-base)] text-center tracking-[0.4em] outline-none focus:border-[var(--color-primary-500)]" />
                      </label>
                      <button type="button" class="btn btn-sm" onclick={() => ((eraForce = false), (eraForcePin = ''), (eraError = ''))}>{t('pos.payCancel')}</button>
                    </div>
                  {/if}
                {/if}
                {#if eraError}<p role="alert" class="text-[12px] text-[var(--color-danger-600)]">{eraError}</p>{/if}
              </div>
            {:else if hasRef(m)}
              <input data-pay bind:value={fields[m.row].ref} maxlength="100" autocomplete="off" placeholder={t(('pos.payRefFor.' + (m.kind === 'cash' ? 'transfer' : m.kind)) as 'pos.payRefFor.transfer')} aria-label={t('pos.payRef')} class="w-full h-9 px-2 text-[13px] rounded border border-[var(--border-default)] bg-[var(--surface-base)] outline-none focus:border-[var(--color-primary-500)]" />
            {/if}
          </div>
        </div>
      </div>
      {/each}

      {#if multi && splitFree.length > 0}
        <div class="grid sm:grid-cols-[170px_minmax(0,1fr)] gap-2">
          <span></span>
          <button type="button" class="btn btn-sm justify-self-start" onclick={() => addSplit()}><i class="icon-plus me-1"></i>{isCredit ? t('pos.credit.dpAdd') : several ? t('pos.split.addPayment') : t('pos.splitAdd')}</button>
        </div>
      {/if}

      {#if isCredit}
        <div class="rounded border border-[var(--border-default)] p-2.5 space-y-1.5 text-[13px]">
          {#if !member}
            <p role="alert" class="text-[var(--color-danger-600)] font-semibold"><i class="icon-user-round me-1"></i>{t('pos.credit.noMember')}</p>
          {:else}
            <div class="flex justify-between gap-3"><span>{t('pos.credit.member')}</span><span class="font-semibold text-end">{member.name}</span></div>
            <div class="flex justify-between gap-3">
              <span>{t('pos.credit.due')}</span>
              <span class="font-semibold text-end">{credit && credit.due_days > 0 ? t('pos.credit.dueDays', { days: credit.due_days }) : t('pos.credit.noDue')}</span>
            </div>
            {#if credit}
              <div class="flex justify-between gap-3">
                <span>{t('pos.credit.limit')}</span>
                <span class="font-semibold text-end">{limitC > 0n ? money(limitC) : t('pos.credit.noLimit')}</span>
              </div>
              <div class="flex justify-between gap-3"><span>{t('pos.credit.outstanding')}</span><span class="tabular-nums text-end">{money(outstandingC)}</span></div>
              <div class="flex justify-between gap-3"><span>{t('pos.credit.after')}</span><span class="tabular-nums font-semibold text-end">{money(outstandingC + receivable)}</span></div>
            {/if}
          {/if}
          {#if member && receivable <= 0n && paid > 0n}
            <p class="text-[12px] text-[var(--color-warning-600)]">{fieldMessage('CREDIT_NOT_NEEDED')}</p>
          {/if}
        </div>
        {#if overLimit}
          <div class="rounded border border-[var(--color-warning-500)]/50 bg-[color-mix(in_oklab,var(--color-warning-500)_10%,transparent)] p-2.5 space-y-2 text-[13px]">
            <p class="font-semibold text-[var(--color-warning-600)]"><i class="icon-shield-alert me-1"></i>{t('pos.credit.overLimit')}</p>
            {#if baseApproval}
              <p class="text-[12px] text-[var(--text-secondary)]">{t('pos.credit.sameApprover')}</p>
            {:else}
              <label class="block">
                <span class="font-semibold">{t('pos.override.approver')}</span>
                <div class="mt-1"><Select bind:value={creditApproverId} options={[{ value: '', label: t('pos.override.pickApprover'), disabled: true }, ...(creditApprovers ?? []).map((a) => ({ value: a.id, label: a.name }))]} /></div>
                {#if creditApprovers && creditApprovers.length === 0}<span class="text-[12px] text-[var(--color-danger-600)]">{t('pos.credit.noApprovers')}</span>{/if}
              </label>
              <label class="block">
                <span class="font-semibold">{t('pos.override.pin')}</span>
                <input type="password" inputmode="numeric" pattern="[0-9]*" maxlength="6" bind:value={creditPin} autocomplete="new-password" class="mt-1 w-full h-10 px-3 rounded border border-[var(--border-default)] bg-[var(--surface-base)] tracking-[0.4em]" />
              </label>
            {/if}
          </div>
        {/if}
      {/if}

      {#if surcharge > 0n}
        <div class="rounded border border-[var(--color-warning-500)]/40 bg-[color-mix(in_oklab,var(--color-warning-500)_10%,transparent)] p-2.5 space-y-1 text-[13px]">
          {#each customerFees as x (x.m.row)}
            <div class="flex justify-between gap-3"><span>{x.m.name}: {t('pos.feeCustomerHint', { amount: money(x.amount + x.fee), fee: money(x.fee) })}</span></div>
          {/each}
          <div class="flex justify-between gap-3 font-semibold"><span>{t('pos.surcharge')}</span><span class="tabular-nums">+{money(surcharge)}</span></div>
          <div class="flex justify-between gap-3 text-[15px] font-bold text-[var(--color-danger-600)]"><span>{t('pos.charged')}</span><span class="tabular-nums">{money(total + surcharge)}</span></div>
        </div>
      {/if}

      <div class="grid sm:grid-cols-[170px_minmax(0,1fr)] gap-2 items-center">
        <div class="text-[16px] font-semibold text-[var(--color-primary-600)]">{t('pos.payTotalPaid')}</div>
        <input readonly tabindex="-1" value={money(paid)} aria-label={t('pos.payTotalPaid')} class="w-full h-11 px-3 text-end text-[22px] tabular-nums rounded border border-[var(--border-default)] bg-[color-mix(in_oklab,var(--color-danger-500)_16%,transparent)]" />
      </div>
      {#if isCredit}
        <div class="grid sm:grid-cols-[170px_minmax(0,1fr)] gap-2 items-center">
          <div class="text-[16px] font-semibold text-[var(--color-danger-600)]">{t('pos.credit.receivable')}:</div>
          <input readonly tabindex="-1" value={money(receivable)} aria-label={t('pos.credit.receivable')} class="w-full h-11 px-3 text-end text-[22px] font-bold tabular-nums rounded border border-[var(--border-default)] bg-[color-mix(in_oklab,var(--color-danger-500)_16%,transparent)]" />
        </div>
      {:else}
        <div class="grid sm:grid-cols-[170px_minmax(0,1fr)] gap-2 items-center">
          <div class="text-[16px] font-semibold text-[var(--color-primary-600)]">{diff < 0n ? t('pos.payShort') : t('pos.payChange')}</div>
          <input readonly tabindex="-1" value={money(diff)} aria-label={t('pos.payChange')} class="w-full h-11 px-3 text-end text-[22px] tabular-nums rounded border border-[var(--border-default)] bg-[color-mix(in_oklab,var(--color-success-500)_22%,transparent)]" />
        </div>
      {/if}

      {#if nonCashOver}<p class="text-[12px] text-[var(--color-danger-600)]">{fieldMessage('NON_CASH_OVER')}</p>{/if}
      {#if error}<p role="alert" class="text-[12.5px] text-[var(--color-danger-600)]">{error}</p>{/if}

      <div class="flex gap-2 justify-end pt-1">
        <button type="button" class="btn" onclick={onclose} disabled={submitting}>{t('pos.payCancel')}</button>
        <button data-pay type="button" class="btn btn-primary btn-lg" onclick={submit} disabled={!canSubmit}>
          <i class="icon-printer me-1.5"></i>{submitting ? t('pos.paying') : t('pos.paySave')}
        </button>
      </div>
    </div>
  {/if}
</Modal>
{/if}
