package ias

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	gen "aciraba/internal/gen"
)

// Sumber jurnal harian (satu jurnal per outlet per hari per sumber). Hanya membaca tabel transaksi; tidak ada hook di modul lain.
// Nota/dokumen berstatus void atau superseded tidak dihitung, sehingga pembatalan setelah posting muncul sebagai jurnal selisih.
const (
	SourceSalesDaily           = "sales_daily"
	SourceSalesReturnsDaily    = "sales_returns_daily"
	SourceReservationsDaily    = "reservation_deposits_daily"
	SourcePurchasesDaily       = "purchases_daily"
	SourcePurchaseReturnsDaily = "purchase_returns_daily"
	SourceReceivablesDaily     = "receivable_payments_daily"
	SourcePayablesDaily        = "payable_payments_daily"
	SourceWalletDaily          = "wallet_daily"
	SourceStockCountsDaily     = "stock_counts_daily"
	SourceStockTransfersDaily  = "stock_transfers_daily"
	SourceShiftVarianceDaily   = "cash_shift_variance_daily"
	SourceOwnerPayoutsDaily    = "owner_payouts_daily"
)

var dailySources = []dailySource{
	{SourceSalesDaily, "Penjualan", "nota", computeSales},
	{SourceSalesReturnsDaily, "Retur penjualan", "nota", computeSalesReturns},
	{SourceReservationsDaily, "DP reservasi", "transaksi", computeReservations},
	{SourcePurchasesDaily, "Pembelian", "nota", computePurchases},
	{SourcePurchaseReturnsDaily, "Retur pembelian", "nota", computePurchaseReturns},
	{SourceReceivablesDaily, "Pelunasan piutang", "transaksi", computeReceivablePayments},
	{SourcePayablesDaily, "Pembayaran hutang", "transaksi", computePayablePayments},
	{SourceWalletDaily, "Deposit member & kredit pemasok", "transaksi", computeWallet},
	{SourceStockCountsDaily, "Selisih opname stok", "transaksi", computeStockCounts},
	{SourceStockTransfersDaily, "Mutasi stok", "mutasi", computeStockTransfers},
	{SourceShiftVarianceDaily, "Selisih kas tutup shift", "transaksi", computeShiftVariance},
	{SourceOwnerPayoutsDaily, "Setoran ke pemilik barang titipan", "transaksi", computeOwnerPayouts},
}

// Penjualan (urutan hitung nota PRD §7.4; total = subtotal − diskon + layanan + pajak + biaya lain):
//
//	D kas/bank/QRIS per metode = dibayar + biaya tambahan pelanggan − MDR (tunai dikurangi kembalian)
//	D beban admin metode       = MDR (ditanggung toko maupun pelanggan)
//	D piutang usaha            = sisa nota kredit
//	D HPP / K persediaan       = Σ harga pokok baris
//	K penjualan = Σ(subtotal − diskon); K PPN keluaran = pajak toko + negara; K pendapatan lain = biaya lain + biaya tambahan
//	K pendapatan layanan = biaya layanan (ikut pendapatan lain selama akunnya belum dipetakan)
func computeSales(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID, w dayWindow, b *jb) (int64, error) {
	p := gen.IasSalesTotalsParams{TenantID: tenant, OutletID: outlet, CreatedAt: w.t0, CreatedAt_2: w.t1}
	tot, err := q.IasSalesTotals(ctx, p)
	if err != nil || tot.N == 0 {
		return 0, err
	}
	pays, err := q.IasSalesPayments(ctx, gen.IasSalesPaymentsParams(p))
	if err != nil {
		return 0, err
	}
	recv, err := q.IasSalesReceivable(ctx, gen.IasSalesReceivableParams(p))
	if err != nil {
		return 0, err
	}
	cogs, err := q.IasSalesCogs(ctx, gen.IasSalesCogsParams(p))
	if err != nil {
		return 0, err
	}
	cons, err := q.IasSalesConsigned(ctx, gen.IasSalesConsignedParams(p))
	if err != nil {
		return 0, err
	}
	fee, surcharge, paid := decimal.Zero, decimal.Zero, decimal.Zero
	for _, x := range pays {
		fee, surcharge, paid = fee.Add(x.Fee), surcharge.Add(x.Surcharge), paid.Add(x.Amount)
		net := x.Amount.Add(x.Surcharge).Sub(x.Fee) // uang yang benar-benar masuk setelah dipotong MDR
		if x.Kind == "cash" {
			net = net.Sub(tot.ChangeGiven) // kembalian keluar dari laci tunai
		}
		if x.Kind == "reservation" {
			b.post(b.dpAccount(x.MethodID), net, "DP reservasi dipakai") // uangnya sudah dicatat saat DP diterima
			continue
		}
		b.drMethod(x.MethodID, x.Name, net, "Penerimaan "+x.Name)
	}
	b.drRole(MapFeeExpense, fee, "Biaya metode pembayaran (MDR)")
	b.drRole(MapReceivable, recv, "Piutang penjualan kredit")
	b.drRole(MapCOGS, cogs, "Harga pokok penjualan")
	// Barang titipan tidak diakui sebagai penjualan toko: bagian pemilik jadi hutang konsinyasi, komisi jadi pendapatan komisi.
	b.crRole(MapSalesRevenue, tot.Revenue.Sub(cons.Commission).Sub(cons.Share), "Penjualan")
	b.crRole(MapConsignmentPayable, cons.Share, "Hutang konsinyasi (bagian pemilik barang)")
	b.crRole(MapCommissionIncome, cons.Commission, "Pendapatan komisi barang titipan")
	b.crRole(b.serviceRole(), tot.Service, "Biaya layanan")
	b.crRole(MapTaxOut, tot.Tax, "PPN / pajak penjualan")
	// Pembayaran dicatat bulat rupiah, total nota bersen: selisih (maks Rp1 per nota) masuk pendapatan lain.
	// Selisih lebih besar dibiarkan agar jurnal gagal seimbang dan data yang salah tetap terlihat.
	rounding := paid.Sub(tot.ChangeGiven).Add(recv).Sub(tot.Revenue.Add(tot.Service).Add(tot.Tax).Add(tot.OtherCost))
	if rounding.Abs().GreaterThan(decimal.NewFromInt(tot.N)) {
		rounding = decimal.Zero
	}
	b.crRole(MapOtherIncome, tot.OtherCost.Add(surcharge).Add(rounding), "Biaya lain, biaya tambahan metode bayar & pembulatan")
	b.crRole(MapInventory, cogs, "Pengurangan persediaan")
	return tot.N, nil
}

// Retur penjualan (biaya tambahan metode dan biaya lain tidak dikembalikan, keputusan 2026-10-10):
//
//	D penjualan = Σ(subtotal − diskon); D pendapatan layanan; D PPN keluaran; K piutang (potong piutang); K metode refund (kas/bank/deposit)
//	D persediaan / K HPP = harga pokok baris yang dikembalikan
func computeSalesReturns(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID, w dayWindow, b *jb) (int64, error) {
	p := gen.IasSalesReturnTotalsParams{TenantID: tenant, OutletID: outlet, ReturnDate: w.date}
	tot, err := q.IasSalesReturnTotals(ctx, p)
	if err != nil || tot.N == 0 {
		return 0, err
	}
	refunds, err := q.IasSalesReturnRefunds(ctx, gen.IasSalesReturnRefundsParams(p))
	if err != nil {
		return 0, err
	}
	cost, err := q.IasSalesReturnCost(ctx, gen.IasSalesReturnCostParams(p))
	if err != nil {
		return 0, err
	}
	cons, err := q.IasSalesReturnConsigned(ctx, gen.IasSalesReturnConsignedParams(p))
	if err != nil {
		return 0, err
	}
	b.drRole(MapSalesRevenue, tot.Revenue.Sub(cons.Commission).Sub(cons.Share), "Retur penjualan")
	b.drRole(MapConsignmentPayable, cons.Share, "Pengurangan hutang konsinyasi oleh retur")
	b.drRole(MapCommissionIncome, cons.Commission, "Pembalikan komisi barang titipan")
	b.drRole(b.serviceRole(), tot.Service, "Biaya layanan retur penjualan")
	b.drRole(MapTaxOut, tot.Tax, "PPN retur penjualan")
	b.crRole(MapReceivable, tot.ReceivableCut, "Pemotongan piutang oleh retur")
	for _, r := range refunds {
		b.crMethod(r.MethodID, r.Name, r.Amount, "Pengembalian dana "+r.Name)
	}
	b.drRole(MapInventory, cost, "Persediaan kembali")
	b.crRole(MapCOGS, cost, "Pembalikan HPP")
	return tot.N, nil
}

// DP reservasi sebelum menjadi pembayaran nota: diterima (D kas/bank, K uang muka), dikembalikan (kebalikannya), hangus (D uang muka,
// K pendapatan lain; bukan penjualan). Pajak atas DP hangus belum ditentukan, jadi tidak ada barisnya.
func computeReservations(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID, w dayWindow, b *jb) (int64, error) {
	rows, err := q.IasReservationMoves(ctx, gen.IasReservationMovesParams{TenantID: tenant, OutletID: outlet, CreatedAt: w.t0, CreatedAt_2: w.t1})
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	dp, err := q.IasReservationMethod(ctx, tenant)
	if err != nil {
		return 0, err
	}
	var n int64
	for _, r := range rows {
		n += r.N
		switch r.Kind {
		case "FORFEIT":
			b.crRole(MapOtherIncome, r.Amount.Neg(), "DP reservasi hangus")
		case "REFUND":
			b.drMethod(r.MethodID.Bytes, r.Name, r.Amount, "DP reservasi dikembalikan via "+r.Name)
		default:
			b.drMethod(r.MethodID.Bytes, r.Name, r.Amount, "DP reservasi diterima via "+r.Name)
		}
		b.post(b.dpAccount(dp), r.Amount.Neg(), "Uang muka DP reservasi")
	}
	return n, nil
}

// Pembelian (biaya lain ikut menambah nilai persediaan; tunai dibayar dari metode tunai):
//
//	D persediaan = subtotal + biaya lain; D PPN masukan; K hutang usaha (nota kredit); K kas (nota tunai)
func computePurchases(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID, w dayWindow, b *jb) (int64, error) {
	tot, err := q.IasPurchaseTotals(ctx, gen.IasPurchaseTotalsParams{TenantID: tenant, OutletID: outlet, PurchaseDate: w.date})
	if err != nil || tot.N == 0 {
		return 0, err
	}
	b.drRole(MapInventory, tot.Inventory, "Pembelian barang dagang")
	b.drRole(MapTaxIn, tot.Tax, "PPN masukan")
	b.crRole(MapPayable, tot.CreditTotal, "Hutang pembelian kredit")
	if !tot.CashTotal.IsZero() {
		cash, err := q.IasCashMethod(ctx, tenant)
		if errors.Is(err, pgx.ErrNoRows) {
			b.missing.Methods = append(b.missing.Methods, "cash")
		} else if err != nil {
			return 0, err
		} else {
			b.crMethod(cash.ID, cash.Name, tot.CashTotal, "Pembayaran pembelian tunai")
		}
	}
	return tot.N, nil
}

// Retur pembelian:
//
//	D hutang usaha (potong hutang); D metode refund (kas/bank/kredit pemasok)
//	K persediaan = harga pokok baris; K PPN masukan; selisih nilai retur vs harga pokok ke selisih stok
func computePurchaseReturns(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID, w dayWindow, b *jb) (int64, error) {
	p := gen.IasPurchaseReturnTotalsParams{TenantID: tenant, OutletID: outlet, ReturnDate: w.date}
	tot, err := q.IasPurchaseReturnTotals(ctx, p)
	if err != nil || tot.N == 0 {
		return 0, err
	}
	refunds, err := q.IasPurchaseReturnRefunds(ctx, gen.IasPurchaseReturnRefundsParams(p))
	if err != nil {
		return 0, err
	}
	cost, err := q.IasPurchaseReturnCost(ctx, gen.IasPurchaseReturnCostParams(p))
	if err != nil {
		return 0, err
	}
	b.drRole(MapPayable, tot.PayableCut, "Pemotongan hutang oleh retur")
	for _, r := range refunds {
		b.drMethod(r.MethodID, r.Name, r.Amount, "Pengembalian dana "+r.Name)
	}
	b.crRole(MapInventory, cost, "Persediaan keluar (retur)")
	b.crRole(MapTaxIn, tot.Tax, "PPN masukan retur")
	b.crRole(MapStockVariance, tot.Subtotal.Sub(cost), "Selisih nilai retur terhadap harga pokok")
	return tot.N, nil
}

// Pelunasan piutang (MDR dan biaya tambahan seperti penjualan):
//
//	D kas/bank per metode = dibayar + biaya tambahan pelanggan − MDR; D beban admin metode; K piutang usaha; K pendapatan lain
func computeReceivablePayments(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID, w dayWindow, b *jb) (int64, error) {
	rows, err := q.IasReceivablePayments(ctx, gen.IasReceivablePaymentsParams{TenantID: tenant, OutletID: outlet, CreatedAt: w.t0, CreatedAt_2: w.t1})
	if err != nil {
		return 0, err
	}
	var n int64
	amount, fee, surcharge := decimal.Zero, decimal.Zero, decimal.Zero
	for _, r := range rows {
		n += r.N
		amount, fee, surcharge = amount.Add(r.Amount), fee.Add(r.Fee), surcharge.Add(r.Surcharge)
		b.drMethod(r.MethodID, r.Name, r.Amount.Add(r.Surcharge).Sub(r.Fee), "Pelunasan piutang via "+r.Name)
	}
	b.drRole(MapFeeExpense, fee, "Biaya metode pembayaran (MDR)")
	b.crRole(MapReceivable, amount, "Pelunasan piutang usaha")
	b.crRole(MapOtherIncome, surcharge, "Biaya tambahan metode bayar")
	return n, nil
}

// Pembayaran hutang: D hutang usaha; K kas/bank/kredit pemasok per metode.
func computePayablePayments(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID, w dayWindow, b *jb) (int64, error) {
	rows, err := q.IasPayablePayments(ctx, gen.IasPayablePaymentsParams{TenantID: tenant, OutletID: outlet, CreatedAt: w.t0, CreatedAt_2: w.t1})
	if err != nil {
		return 0, err
	}
	var n int64
	total := decimal.Zero
	for _, r := range rows {
		n += r.N
		total = total.Add(r.Amount)
		b.crMethod(r.MethodID, r.Name, r.Amount, "Pembayaran hutang via "+r.Name)
	}
	b.drRole(MapPayable, total, "Pelunasan hutang usaha")
	return n, nil
}

// Deposit member (top-up: D kas/bank, K deposit member; tarik: kebalikannya) dan pencairan kredit pemasok
// (D kas/bank, K uang muka pemasok). Pemakaian saldo untuk bayar nota/hutang sudah tercatat di sumber masing-masing.
func computeWallet(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID, w dayWindow, b *jb) (int64, error) {
	p := gen.IasDepositMovesParams{TenantID: tenant, OutletID: outlet, CreatedAt: w.t0, CreatedAt_2: w.t1}
	deposits, err := q.IasDepositMoves(ctx, p)
	if err != nil {
		return 0, err
	}
	cashOuts, err := q.IasSupplierCashOuts(ctx, gen.IasSupplierCashOutsParams(p))
	if err != nil {
		return 0, err
	}
	var n int64
	for _, d := range deposits { // amount bertanda: top-up (+) debit kas, tarik (−) kredit kas
		n += d.N
		memo := "Top-up deposit member via " + d.Name
		if d.Kind == "WITHDRAW" {
			memo = "Tarik deposit member via " + d.Name
		}
		b.drMethod(d.MethodID, d.Name, d.Amount, memo)
		b.crRole(MapMemberDeposit, d.Amount, "Deposit member")
	}
	for _, c := range cashOuts {
		n += c.N
		b.drMethod(c.MethodID, c.Name, c.Amount, "Pencairan kredit pemasok via "+c.Name)
		b.crRole(MapSupplierAdvance, c.Amount, "Kredit pemasok")
	}
	return n, nil
}

// Setoran ke pemilik barang titipan: D hutang konsinyasi / K metode pembayaran (kas/bank).
func computeOwnerPayouts(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID, w dayWindow, b *jb) (int64, error) {
	rows, err := q.IasOwnerPayouts(ctx, gen.IasOwnerPayoutsParams{TenantID: tenant, OutletID: outlet, CreatedAt: w.t0, CreatedAt_2: w.t1})
	if err != nil {
		return 0, err
	}
	var n int64
	for _, r := range rows {
		n += r.N
		b.drRole(MapConsignmentPayable, r.Amount, "Setoran ke pemilik barang titipan")
		b.crMethod(r.MethodID, r.Name, r.Amount, "Setoran ke pemilik via "+r.Name)
	}
	return n, nil
}

// Opname stok selesai (selisih × HPP rata-rata saat selesai): kelebihan D persediaan / K selisih stok; kekurangan sebaliknya.
func computeStockCounts(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID, w dayWindow, b *jb) (int64, error) {
	tot, err := q.IasStockCountTotals(ctx, gen.IasStockCountTotalsParams{TenantID: tenant, OutletID: outlet, CompletedAt: w.t0, CompletedAt_2: w.t1})
	if err != nil || tot.N == 0 {
		return 0, err
	}
	b.drRole(MapInventory, tot.Value, "Penyesuaian persediaan hasil opname")
	b.crRole(MapStockVariance, tot.Value, "Selisih opname stok")
	return tot.N, nil
}

// Mutasi stok antar outlet pada hari diterima, senilai HPP pengirim (antar bucket di outlet yang sama tidak dijurnal):
//
//	pengirim: D selisih stok / K persediaan = barang yang kurang saat diterima
//	beda perusahaan: pengirim D piutang antarperusahaan / K persediaan; penerima D persediaan / K hutang antarperusahaan
//
// Di perusahaan yang sama, perpindahannya sendiri tidak mengubah total persediaan sehingga tidak dijurnal.
func computeStockTransfers(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID, w dayWindow, b *jb) (n int64, err error) {
	p := gen.IasTransfersOutParams{Day: w.date, TenantID: tenant, OutletID: outlet, T0: w.t0, T1: w.t1}
	out, err := q.IasTransfersOut(ctx, p)
	if err != nil {
		return 0, err
	}
	in, err := q.IasTransfersIn(ctx, gen.IasTransfersInParams(p))
	if err != nil {
		return 0, err
	}
	for _, r := range out {
		b.drRole(MapStockVariance, r.Short, "Barang kurang saat mutasi diterima")
		b.crRole(MapInventory, r.Short, "Barang kurang saat mutasi diterima")
		if r.CompanyID == b.company {
			n += r.NShort
			continue
		}
		n += r.N
		b.drRole(MapInterReceivable, r.Value, "Mutasi ke "+r.CompanyName)
		b.crRole(MapInventory, r.Value, "Mutasi ke "+r.CompanyName)
	}
	for _, r := range in {
		if r.CompanyID != b.company {
			n += r.N
			b.drRole(MapInventory, r.Value, "Mutasi dari "+r.CompanyName)
			b.crRole(MapInterPayable, r.Value, "Mutasi dari "+r.CompanyName)
		}
	}
	return n, nil
}

// Selisih kas saat tutup shift, per metode (nilai fisik − seharusnya):
// lebih D metode / K selisih kas lebih; kurang D selisih kas kurang / K metode.
func computeShiftVariance(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID, w dayWindow, b *jb) (int64, error) {
	rows, err := q.IasShiftVariances(ctx, gen.IasShiftVariancesParams{TenantID: tenant, OutletID: outlet, ClosedAt: w.t0, ClosedAt_2: w.t1})
	if err != nil {
		return 0, err
	}
	var n int64
	over, short := decimal.Zero, decimal.Zero
	for _, r := range rows {
		n += r.N
		over, short = over.Add(r.OverAmount), short.Add(r.ShortAmount)
		b.drMethod(r.MethodID, r.Name, r.OverAmount, "Kas lebih "+r.Name)
		b.crMethod(r.MethodID, r.Name, r.ShortAmount, "Kas kurang "+r.Name)
	}
	b.crRole(MapCashOver, over, "Selisih kas lebih")
	b.drRole(MapCashShort, short, "Selisih kas kurang")
	return n, nil
}
