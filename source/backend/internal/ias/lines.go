package ias

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Peran akuntansi yang dirujuk jurnal harian; tenant memetakannya ke kode akun IAS. Metode bayar memakai kunci methodKey.
const (
	MapSalesRevenue       = "sales_revenue"
	MapOtherIncome        = "other_income"   // biaya lain / biaya tambahan metode bayar yang ditanggung pelanggan / pembulatan
	MapServiceIncome      = "service_income" // biaya layanan restoran; belum dipetakan = ikut other_income
	MapReceivable         = "receivable"
	MapCOGS               = "cogs"
	MapInventory          = "inventory"
	MapTaxOut             = "tax_out"
	MapTaxIn              = "tax_in"
	MapPayable            = "payable"
	MapFeeExpense         = "fee_expense" // beban admin metode bayar (MDR)
	MapStockVariance      = "stock_variance"
	MapMemberDeposit      = "member_deposit"
	MapSupplierAdvance    = "supplier_advance"
	MapCashOver           = "cash_over"
	MapCashShort          = "cash_short"
	MapConsignmentPayable = "consignment_payable"
	MapCommissionIncome   = "commission_income"
	MapInterReceivable    = "intercompany_receivable" // mutasi ke outlet milik perusahaan IAS lain
	MapInterPayable       = "intercompany_payable"
)

// group = satu jenis transaksi yang dikirim ke IAS beserta pemetaan akunnya (satu akordeon di layar). Tanpa sources = hanya
// pemetaan yang dipakai bersama jenis lain.
type group struct {
	key     string
	sources []string
	roles   []string
}

// groups = jenis yang AKTIF: penjualan dan pembelian beserta returnya, opname, dan mutasi (keputusan pengguna 2026-12-16).
// Hitungan sumber lain sudah ada di sources.go: aktifkan dengan menambah grupnya di sini. Metode bayar ikut di sharedGroup (lihat Settings).
var groups = []group{
	{sharedGroup, nil, []string{MapInventory, MapStockVariance}},
	{"sales", []string{SourceSalesDaily, SourceSalesReturnsDaily, SourceReservationsDaily}, []string{MapSalesRevenue, MapOtherIncome, MapServiceIncome, MapReceivable, MapCOGS,
		MapTaxOut, MapFeeExpense, MapConsignmentPayable, MapCommissionIncome}},
	{"purchases", []string{SourcePurchasesDaily, SourcePurchaseReturnsDaily}, []string{MapPayable, MapTaxIn}},
	{"stock_counts", []string{SourceStockCountsDaily}, nil},
	{transferGroup, []string{SourceStockTransfersDaily}, []string{MapInterReceivable, MapInterPayable}},
}

const (
	sharedGroup   = "shared"
	transferGroup = "stock_transfers"
)

// sourcesOf: sumber satu grup; kunci kosong = semua grup aktif. nil = grup tidak dikenal.
func sourcesOf(key string) (out []dailySource) {
	for _, g := range groups {
		if key != "" && g.key != key {
			continue
		}
		for _, s := range dailySources {
			if slices.Contains(g.sources, s.key) {
				out = append(out, s)
			}
		}
	}
	return
}

const methodPrefix = "method:"

func methodKey(id uuid.UUID) string { return methodPrefix + id.String() }

// Line = satu baris jurnal dengan bentuk yang sama seperti API IAS.
type Line struct {
	AccountCode string          `json:"account_code"`
	Debit       decimal.Decimal `json:"debit"`
	Credit      decimal.Decimal `json:"credit"`
	Memo        string          `json:"memo"`
}

// MissingMappingError = peran/metode bayar yang belum punya akun IAS sehingga jurnal tidak bisa dibuat.
type MissingMappingError struct{ Keys, Methods []string }

func (e *MissingMappingError) Error() string {
	return "pemetaan akun IAS belum lengkap: " + strings.Join(append(slices.Clone(e.Keys), e.Methods...), ", ")
}

// jb mengumpulkan baris jurnal dan mencatat peran/metode bayar yang belum dipetakan.
type jb struct {
	acc     map[string]string // kunci pemetaan -> kode akun IAS
	company uuid.UUID         // perusahaan IAS outlet ini pada hari itu
	missing MissingMappingError
	lines   []Line
}

// post menambah satu baris: signed > 0 = debit, < 0 = kredit, 0 = dilewati.
func (b *jb) post(code string, signed decimal.Decimal, memo string) {
	switch {
	case signed.IsZero() || code == "":
	case signed.IsPositive():
		b.lines = append(b.lines, Line{AccountCode: code, Debit: signed, Memo: memo})
	default:
		b.lines = append(b.lines, Line{AccountCode: code, Credit: signed.Neg(), Memo: memo})
	}
}

func (b *jb) role(key string) string {
	code := b.acc[key]
	if code == "" && !slices.Contains(b.missing.Keys, key) {
		b.missing.Keys = append(b.missing.Keys, key)
	}
	return code
}

func (b *jb) method(id uuid.UUID, name string) string {
	code := b.acc[methodKey(id)]
	if code == "" && !slices.Contains(b.missing.Methods, name) {
		b.missing.Methods = append(b.missing.Methods, name)
	}
	return code
}

// drRole/crRole: akun dari pemetaan peran; jumlah negatif membalik sisi.
func (b *jb) drRole(key string, amount decimal.Decimal, memo string) {
	if !amount.IsZero() {
		b.post(b.role(key), amount, memo)
	}
}
func (b *jb) crRole(key string, amount decimal.Decimal, memo string) {
	b.drRole(key, amount.Neg(), memo)
}

// serviceRole = akun biaya layanan. Selama tenant belum memetakannya, nominalnya masuk pendapatan lain supaya jurnal tidak tertahan.
func (b *jb) serviceRole() string {
	if b.acc[MapServiceIncome] == "" {
		return MapOtherIncome
	}
	return MapServiceIncome
}

// dpAccount = akun uang muka DP reservasi (kewajiban), dari metode "DP Reservasi". Selama belum dipetakan dipakai akun piutang: DP
// menjadi saldo kredit pelanggan di sana, jadi jurnal tetap terkirim dan DP tidak pernah tampil sebagai pendapatan.
func (b *jb) dpAccount(method uuid.UUID) string {
	if code := b.acc[methodKey(method)]; code != "" {
		return code
	}
	return b.role(MapReceivable)
}

// drMethod/crMethod: akun dari metode bayar.
func (b *jb) drMethod(id uuid.UUID, name string, amount decimal.Decimal, memo string) {
	if !amount.IsZero() {
		b.post(b.method(id, name), amount, memo)
	}
}
func (b *jb) crMethod(id uuid.UUID, name string, amount decimal.Decimal, memo string) {
	b.drMethod(id, name, amount.Neg(), memo)
}

// finish memeriksa kelengkapan pemetaan lalu menyeimbangkan: selisih debit-kredit ditutup satu baris pendapatan lain yang
// diberi keterangan jelas (odd = true) supaya jurnal tetap terbentuk dan bisa ditinjau akuntan.
func (b *jb) finish() (lines []Line, odd bool, err error) {
	diff := decimal.Zero
	for _, l := range b.lines {
		diff = diff.Add(l.Debit).Sub(l.Credit)
	}
	b.crRole(MapOtherIncome, diff, "Selisih perlu ditinjau: Rp "+diff.Abs().String())
	if len(b.missing.Keys)+len(b.missing.Methods) > 0 {
		m := b.missing
		return nil, false, &m
	}
	return b.lines, !diff.IsZero(), nil
}

// delta = baris yang membawa `sent` (semua jurnal terposting) menjadi `target`, satu baris per akun.
func delta(target []Line, sent [][]Line, memo string) []Line {
	d := map[string]decimal.Decimal{}
	for _, l := range target {
		d[l.AccountCode] = d[l.AccountCode].Add(l.Debit).Sub(l.Credit)
	}
	for _, ls := range sent {
		for _, l := range ls {
			d[l.AccountCode] = d[l.AccountCode].Sub(l.Debit).Add(l.Credit)
		}
	}
	codes := make([]string, 0, len(d))
	for c := range d {
		codes = append(codes, c)
	}
	slices.Sort(codes)
	b := jb{}
	for _, c := range codes {
		b.post(c, d[c], memo)
	}
	return b.lines
}

// hashTarget mengenali apakah transaksi (atau pemetaan) hari itu berubah sejak terakhir dikirim.
func hashTarget(n int64, lines []Line) string {
	raw, _ := json.Marshal(struct {
		N int64
		L []Line
	}{n, lines})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
