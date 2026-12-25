// Package authz: izin (permission), resolver izin efektif, dan middleware Authenticate/Require. Dipakai semua modul bisnis.
package authz

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// Aksi yang dikenal. Setiap modul hanya menerima subset-nya (lihat Modules).
const (
	ActView    = "view"
	ActCreate  = "create"
	ActUpdate  = "update"
	ActDelete  = "delete"
	ActApprove = "approve"
)

// ModuleWaiter = pelayan restoran. Modul sendiri, bukan aksi sales_orders, supaya tidak ada jalur nota atau pembayaran yang
// ikut terbuka. Kasir (sales_orders.create) sudah boleh semua yang boleh dilakukan pelayan.
const ModuleWaiter = "waiter"

// AsWaiter = pasangan izin pelayan untuk RequireAny.
var AsWaiter = [2]string{ModuleWaiter, ActView}

// Module = satu unit izin; ID-nya sama dengan id menu di sidebar (web/src/lib/nav.ts) agar UI bisa menyaring menu.
type Module struct {
	ID      string   `json:"id"`
	Actions []string `json:"actions"`
}

var (
	crud    = []string{ActView, ActCreate, ActUpdate, ActDelete}
	viewing = []string{ActView}
)

// Modules = registri izin yang sah, berurutan seperti di UI (matriks hak akses). Menambah modul baru = tambah
// baris di sini (+ kamus i18n `perm.module.<id>`); role lama otomatis tidak punya izinnya (default tertutup).
var Modules = []Module{
	{"items", crud},
	{"stock_card", viewing},
	{"coupons", crud},
	{"suppliers", crud},
	{"item_owners", crud},                         // pemilik barang titipan/konsinyasi
	{"consignment", []string{ActView, ActCreate}}, // laporan per pemilik + setoran ke pemilik
	{"members", []string{ActView, ActCreate, ActUpdate, ActDelete, ActApprove}}, // approve = penyesuaian poin manual
	{"salespeople", crud},
	{"units", crud},
	{"categories", crud},
	{"member_categories", crud},
	{"payment_methods", crud},
	{"brands", crud},
	{"principals", crud},
	{"sales_orders", []string{ActView, ActCreate, ActUpdate, ActDelete, ActApprove}},
	{ModuleWaiter, viewing},                           // mode pelayan: pesanan dan meja tanpa pembayaran (rute yang menerimanya memakai AsWaiter)
	{"kitchen", []string{ActView, ActUpdate}},         // layar dapur/bar (tanpa harga): lihat tiket; update = ubah statusnya
	{"price_override", []string{ActView, ActApprove}}, // Owner/Supervisor yang boleh menyetujui ubah harga di kasir lewat PIN
	{"outlet_switch", []string{ActView, ActApprove}},  // Owner/Supervisor yang boleh menyetujui pindah outlet di kasir lewat PIN
	{"sale_edit", []string{ActView, ActApprove}},      // Owner/Supervisor yang boleh menyetujui edit/batal nota lewat PIN
	{"ai_write", []string{ActView, ActApprove}},       // Penyetuju aksi tulis HalloArus (PIN + kode 2FA yang diketik penyetuju di kartu usulan)
	{"qris_force", []string{ActView, ActApprove}},     // Owner/Supervisor yang boleh menyetujui force-save nota QRIS EraPay yang belum terverifikasi lunas lewat PIN
	{"credit_limit", []string{ActView, ActApprove}},   // Owner/Supervisor yang boleh menyetujui penjualan kredit melewati limit piutang member lewat PIN
	{"shift_close", []string{ActView, ActApprove}},    // Owner/Supervisor yang boleh menyetujui tutup shift kasir yang memiliki selisih lewat PIN
	{"cash_shifts", []string{ActView, ActUpdate}},     // daftar/rincian shift semua kasir; update = menutup shift kasir lain
	{"pos_only", viewing},                             // "Hanya Kasir": SPA mengunci akun ke layar kasir (pengunci tampilan; data tetap dibatasi izin role)
	{"sales_returns", []string{ActView, ActCreate, ActApprove}},
	{"sales_list", viewing},
	{"sales_cost", viewing},         // melihat HPP & laba di daftar/detail penjualan (tanpa ini kolom modal tidak dikirim)
	{"sales_reports", viewing},      // melihat laporan penjualan
	{"sales_reports_cost", viewing}, // melihat HPP & laba di laporan penjualan
	{"stock_reports", viewing},      // melihat laporan persedian
	{"sell_price_history", viewing},
	{"member_receivables", []string{ActView, ActCreate}},
	{"receivable_opening", []string{ActView, ActCreate, ActDelete}}, // saldo awal piutang member: create = catat, delete = batalkan (belum dibayar)
	{"member_deposits", []string{ActView, ActCreate}},               // saldo deposit member: lihat; create = top-up & tarik tunai
	{"order_list", crud},
	{"purchase_invoices", []string{ActView, ActCreate, ActUpdate, ActDelete, ActApprove}},
	{"purchase_returns", []string{ActView, ActCreate, ActApprove}},
	{"purchase_list", viewing},
	{"purchase_reports", viewing}, // melihat laporan pembelian
	{"buy_price_history", viewing},
	{"supplier_payables", []string{ActView, ActCreate}},
	{"supplier_credits", []string{ActView, ActCreate}}, // kredit pemasok: lihat; create = pencairan kredit oleh pemasok
	{"stock_opening", []string{ActView, ActCreate, ActApprove}},
	{"stock_conversion", []string{ActView, ActCreate}},
	{"stock_opname", []string{ActView, ActCreate, ActApprove}},
	{"stock_transfer", []string{ActView, ActCreate, ActApprove}},
	{"users", crud},
	{"roles", crud},
	{"outlets", crud},
	{"ai_assistant", []string{ActView, ActCreate, ActUpdate}}, // HalloArus: view = memakai asisten AI (hanya-baca), create = boleh menyetujui usulan aksi tulis AI, update = kelola API key & model
	{"storefront", []string{ActView, ActUpdate}},              // Landing page publik toko (/s/{slug}): lihat/ubah isi halaman
	{"ias", []string{ActView, ActUpdate}},                     // jurnal harian ke IAS: lihat; update = koneksi, pemetaan akun, kirim
	{"audit_log", viewing},
	{"subscription", viewing}, // halaman Langganan: lihat paket & pemakaian; membeli/memperpanjang khusus Owner (dicek di layanan)
}

func moduleByID(id string) (Module, bool) { return moduleIn(Modules, id) }

func moduleIn(mods []Module, id string) (Module, bool) {
	i := slices.IndexFunc(mods, func(m Module) bool { return m.ID == id })
	if i < 0 {
		return Module{}, false
	}
	return mods[i], true
}

// Permissions = izin efektif sebuah role. Bentuk JSON (disimpan di roles.permissions dan dikirim ke klien):
//
//	{"*": true}                                  → semua izin (hanya role sistem Owner)
//	{"items": ["view","create"], "users": [...]} → izin per modul
type Permissions struct {
	All    bool
	Grants map[string][]string
	// Locked = modul yang tidak termasuk paket langganan tenant. Menimpa semua izin role, termasuk Owner (`*`).
	// Hanya diisi Resolver (izin efektif); izin role mentah (ParseStored/Normalize) tidak pernah memuatnya.
	Locked map[string]bool
}

var ErrInvalidPermissions = errors.New("izin tidak valid")

func (p Permissions) Has(module, action string) bool {
	if p.Locked[module] {
		return false
	}
	return p.All || slices.Contains(p.Grants[module], action)
}

// alwaysOpen = modul yang tidak pernah dikunci paket: tenant harus tetap bisa membuka halaman Langganan untuk upgrade.
var alwaysOpen = map[string]bool{"subscription": true}

// LockedFor menghitung modul yang terkunci bagi paket yang hanya mengizinkan `allowed` (nil = semua modul, tidak ada yang terkunci).
func LockedFor(allowed []string) map[string]bool {
	if allowed == nil {
		return nil
	}
	ok := make(map[string]bool, len(allowed))
	for _, id := range allowed {
		ok[id] = true
	}
	locked := map[string]bool{}
	for _, m := range Modules {
		if !ok[m.ID] && !alwaysOpen[m.ID] {
			locked[m.ID] = true
		}
	}
	return locked
}

// ValidModuleIDs menolak id modul yang tidak ada di registri (dipakai Platform Admin saat menyimpan paket).
func ValidModuleIDs(ids []string) bool {
	for _, id := range ids {
		if _, ok := moduleByID(id); !ok {
			return false
		}
	}
	return true
}

// Covers: apakah p boleh memberikan `target` kepada orang lain. Mencegah eskalasi hak: pemegang izin
// "ubah role" tidak bisa membuat role (atau menaikkan dirinya) melebihi izinnya sendiri.
func (p Permissions) Covers(target Permissions) bool {
	if p.All {
		return true
	}
	if target.All {
		return false
	}
	for m, acts := range target.Grants {
		for _, a := range acts {
			if !slices.Contains(p.Grants[m], a) {
				return false
			}
		}
	}
	return true
}

// MarshalJSON: modul terkunci paket tidak muncul sebagai izin. Yang dikirim di `_locked` hanya modul terkunci yang role-nya
// sebenarnya mengizinkan (view), agar UI menampilkannya bergembok + ajakan upgrade; modul yang memang bukan hak role tetap tersembunyi.
func (p Permissions) MarshalJSON() ([]byte, error) {
	out := map[string]any{}
	if p.All {
		out["*"] = true
	}
	for id, acts := range p.Grants {
		if !p.Locked[id] {
			out[id] = acts
		}
	}
	if len(p.Locked) > 0 {
		ids := make([]string, 0, len(p.Locked))
		for _, m := range Modules { // urutan registri: keluaran stabil
			if p.Locked[m.ID] && (p.All || slices.Contains(p.Grants[m.ID], ActView)) {
				ids = append(ids, m.ID)
			}
		}
		out["_locked"] = ids
	}
	return json.Marshal(out)
}

// ParseStored membaca roles.permissions dari DB. Longgar terhadap modul/aksi yang sudah tidak ada (dibuang),
// agar menghapus modul dari registri tidak merusak role lama. JSON rusak = tanpa izin (tertutup).
func ParseStored(raw []byte) Permissions { return ParseStoredIn(Modules, raw) }

// ParseStoredIn = ParseStored untuk registri modul lain (mis. role Platform Admin).
func ParseStoredIn(mods []Module, raw []byte) Permissions {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return Permissions{}
	}
	if v, ok := m["*"]; ok {
		var b bool
		if json.Unmarshal(v, &b) == nil && b {
			return Permissions{All: true}
		}
	}
	grants := map[string][]string{}
	for id, v := range m {
		mod, ok := moduleIn(mods, id)
		if !ok {
			continue
		}
		var acts []string
		if json.Unmarshal(v, &acts) != nil {
			continue
		}
		for _, a := range acts {
			if slices.Contains(mod.Actions, a) && !slices.Contains(grants[id], a) {
				grants[id] = append(grants[id], a)
			}
		}
	}
	return Permissions{Grants: grants}
}

// PosOnlyGrants = paket izin role "Hanya Kasir": layar kasir saja (buat nota + cari barang), tidak ada yang lain.
func PosOnlyGrants() map[string][]string {
	return map[string][]string{"pos_only": {ActView}, "sales_orders": {ActView, ActCreate}, "items": {ActView}}
}

// Normalize memvalidasi izin dari klien secara ketat: modul/aksi tak dikenal ditolak, duplikat dibuang, dan
// "view" ikut diberikan bila ada aksi lain (tidak ada izin ubah tanpa izin lihat). Wildcard "*" tidak boleh
// dibuat lewat API. Hasilnya berurutan sesuai registri.
func Normalize(in map[string][]string) (Permissions, error) {
	for id, acts := range in {
		// "Hanya Kasir" adalah paket tetap: izin lain apa pun dibuang agar akun tidak bisa melakukan selain kasir.
		if id == "pos_only" && len(acts) > 0 {
			if _, err := normalizeOne(Modules, in); err != nil {
				return Permissions{}, err
			}
			return Permissions{Grants: PosOnlyGrants()}, nil
		}
	}
	return normalizeOne(Modules, in)
}

// NormalizeIn = Normalize untuk registri modul lain (tanpa paket "Hanya Kasir").
func NormalizeIn(mods []Module, in map[string][]string) (Permissions, error) {
	return normalizeOne(mods, in)
}

func normalizeOne(mods []Module, in map[string][]string) (Permissions, error) {
	out := map[string][]string{}
	for id, acts := range in {
		mod, ok := moduleIn(mods, id)
		if !ok {
			return Permissions{}, fmt.Errorf("%w: modul %q tidak dikenal", ErrInvalidPermissions, id)
		}
		for _, a := range acts {
			if !slices.Contains(mod.Actions, a) {
				return Permissions{}, fmt.Errorf("%w: aksi %q tidak berlaku untuk modul %q", ErrInvalidPermissions, a, id)
			}
		}
		if len(acts) == 0 {
			continue
		}
		set := map[string]bool{ActView: true}
		for _, a := range acts {
			set[a] = true
		}
		for _, a := range mod.Actions { // urutan registri, bukan urutan masukan
			if set[a] {
				out[id] = append(out[id], a)
			}
		}
	}
	return Permissions{Grants: out}, nil
}
