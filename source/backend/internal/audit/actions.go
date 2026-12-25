package audit

// Nama aksi dan entitas yang dicatat. Format: `<entitas>.<kata kerja>` huruf kecil (dijaga CHECK di DB).
// Modul baru menambah konstantanya di sini agar daftar kejadian audit tetap terpusat dan mudah dicari.
const (
	// Entitas
	EntityUser    = "user"
	EntityRole    = "role"
	EntityOutlet  = "outlet"
	EntitySession = "session"

	// Autentikasi
	ActionRegister       = "auth.register"
	ActionLogin          = "auth.login"
	ActionPasswordReset  = "auth.password_reset"
	ActionPasswordChange = "auth.password_change"
	ActionEmailVerified  = "auth.email_verified"
	ActionOutletSwitch   = "auth.outlet_switch"
	ActionTermsAccepted  = "auth.terms_accepted"
	ActionOnboardingDone = "onboarding.complete" // wizard penyiapan awal selesai/dilewati

	// Pengguna & role
	ActionUserCreate        = "user.create"
	ActionUserUpdate        = "user.update"
	ActionUserPasswordReset = "user.password_reset"
	ActionUserEmailVerify   = "user.email_verify"
	ActionUserSSOLink       = "user.sso_link" // akun lokal ditautkan ke akun SSO Eraya
	ActionRoleCreate        = "role.create"
	ActionRoleUpdate        = "role.update"
	ActionRoleDelete        = "role.delete"

	// Outlet
	ActionOutletCreate = "outlet.create"
	ActionOutletUpdate = "outlet.update"
)

// Tindakan Platform Admin yang terlihat oleh pemilik tenant (audit tenant). Pelaku tercatat "Platform: <nama>".
const (
	EntityTenant = "tenant"

	ActionPlatformImpersonate   = "platform.impersonate"
	ActionPlatformTenantStatus  = "platform.tenant_status"
	ActionPlatformEditWindow    = "platform.tenant_edit_window" // batas hari edit/batal nota (diatur operator platform)
	ActionPlatformTenantRename  = "platform.tenant_rename"      // nama/kode (slug) tenant diganti operator platform
	ActionPlatformTenantPlan    = "platform.tenant_plan"        // paket langganan tenant dipasang/diubah manual oleh operator platform
	ActionPlatformERAPay        = "platform.erapay_activate"    // tenant didaftarkan ke ERAPAY oleh operator platform
	ActionPlatformERAPayKey     = "platform.erapay_key"         // API key ERAPAY tenant dipasang oleh operator platform
	ActionPlatformERAPayPartner = "platform.erapay_partner"     // PARTNER PAYMENT (checkout hosted) tenant dinyalakan/dimatikan operator platform
	ActionPlatformERAPayWebhook = "platform.erapay_webhook"     // rahasia webhook EraPay→ARUS tenant dipasang/dihapus operator platform
	ActionPlatformOutletGeo     = "platform.outlet_location"    // koordinat outlet diisi/diubah operator platform
	ActionPlatformUserEmail     = "platform.user_email"         // email login pengguna tenant diganti operator platform
)

// Master pendukung katalog (Fase 3.1). Aksi `<entitas>.active` = arsip/aktifkan kembali.
const (
	EntityUnit        = "unit"
	EntityCategory    = "category"
	EntityBrand       = "brand"
	EntityPrincipal   = "principal"
	EntitySupplier    = "supplier"
	EntitySalesperson = "salesperson"
	EntityItemOwner   = "item_owner"
	EntityOptionGroup = "option_group"

	ActionUnitCreate = "unit.create"
	ActionUnitUpdate = "unit.update"
	ActionUnitActive = "unit.active"

	ActionCategoryCreate = "category.create"
	ActionCategoryUpdate = "category.update"
	ActionCategoryActive = "category.active"

	ActionBrandCreate = "brand.create"
	ActionBrandUpdate = "brand.update"
	ActionBrandActive = "brand.active"

	ActionPrincipalCreate = "principal.create"
	ActionPrincipalUpdate = "principal.update"
	ActionPrincipalActive = "principal.active"

	ActionSupplierCreate = "supplier.create"
	ActionSupplierUpdate = "supplier.update"
	ActionSupplierActive = "supplier.active"

	ActionSalespersonCreate = "salesperson.create"
	ActionSalespersonUpdate = "salesperson.update"
	ActionSalespersonActive = "salesperson.active"
	ActionItemOwnerCreate   = "item_owner.create"
	ActionItemOwnerUpdate   = "item_owner.update"
	ActionItemOwnerActive   = "item_owner.active"
	ActionItemOwnerPayout   = "item_owner.payout"

	ActionOptionGroupCreate = "option_group.create"
	ActionOptionGroupUpdate = "option_group.update"
	ActionOptionGroupActive = "option_group.active"
)

// Jurnal harian ke IAS (aplikasi akuntansi terpisah).
const (
	EntityIAS = "ias"

	ActionIASConnect    = "ias.connect"
	ActionIASDisconnect = "ias.disconnect"
	ActionIASMap        = "ias.map"
	ActionIASSync       = "ias.sync"
)

// Daftar item (Fase 3.2). `item.price` mencatat perubahan harga jual (default/cabang) terpisah dari `item.update`.
const (
	EntityItem = "item"

	ActionItemCreate = "item.create"
	ActionItemUpdate = "item.update"
	ActionItemPrice  = "item.price"
	ActionItemActive = "item.active"
)

// Landing page publik toko (/s/{slug}).
const (
	EntityStorefront = "storefront"

	ActionStorefrontSave = "storefront.save"
)

// Gambar item (Fase 3.2, irisan C).
const (
	ActionItemImageAdd    = "item.image_add"
	ActionItemImageMain   = "item.image_main"
	ActionItemImageDelete = "item.image_delete"
)

// Stok (Fase 4.2). `stock.opening` = saldo awal satu barang/bucket diubah; `stock.opening_lock` = tanggal mulai operasional dikunci.
const (
	EntityStock = "stock"

	ActionStockOpening     = "stock.opening"
	ActionStockOpeningLock = "stock.opening_lock"
	ActionStockConvert     = "stock.convert"

	ActionStockTransferSend    = "stock.transfer_send"
	ActionStockTransferReceive = "stock.transfer_receive"
	ActionStockTransferCancel  = "stock.transfer_cancel"

	ActionStockCountCreate   = "stock.count_create"
	ActionStockCountItems    = "stock.count_items"
	ActionStockCountComplete = "stock.count_complete"
	ActionStockCountCancel   = "stock.count_cancel"
	ActionStockCountQuick    = "stock.count_quick"
)

// Penjualan (Fase 5.1).
const (
	EntitySale = "sale"

	ActionSaleCreate     = "sale.create"
	ActionSaleEdit       = "sale.edit"       // revisi nota (nota baru yang menggantikan)
	ActionSaleSuperseded = "sale.superseded" // pada nota lama: sudah digantikan revisi
	ActionSaleVoid       = "sale.void"
	ActionSaleReprint    = "sale.reprint" // cetak ulang struk (detail: doc_no, copy)

	// Force-save & rekonsiliasi EraPay QRIS: pemakaian PIN penyetuju untuk menyimpan nota yang belum terverifikasi lunas,
	// lalu hasil pengecekan penjadwal rekonsiliasi ke EraPay.
	ActionSaleEraPayForce  = "sale.erapay_force"  // nota disimpan dengan penanda "perlu dicek EraPay" (approval PIN)
	ActionSaleEraPayPaid   = "sale.erapay_paid"   // rekonsiliasi: pembayaran ternyata lunas → penanda dihapus
	ActionSaleEraPayUnpaid = "sale.erapay_unpaid" // rekonsiliasi: pembayaran tidak lunas → nota dibatalkan (stok kembali)
	ActionSaleEraPayManual = "sale.erapay_manual" // penyetuju mengonfirmasi lunas secara manual (PIN) → penanda dihapus
)

const (
	EntitySaleReturn       = "sale_return"
	ActionSaleReturnCreate = "sale_return.create"
	ActionSaleReturnVoid   = "sale_return.void"
)

// Pesanan terbuka Mode Restoran; pembayarannya tercatat sebagai sale.create.
const (
	EntityFnbOrder       = "fnb_order"
	ActionFnbOrderCreate = "fnb_order.create"
	ActionFnbOrderCancel = "fnb_order.cancel"
	ActionFnbItemCancel  = "fnb_order.item_cancel"
	ActionFnbOrderMove   = "fnb_order.move"
	ActionFnbOrderMerge  = "fnb_order.merge"
	ActionFnbBillPay     = "fnb_order.bill_pay" // satu tagihan split bill dibayar

	EntityReservation        = "reservation"
	ActionReservationCreate  = "reservation.create"
	ActionReservationUpdate  = "reservation.update"
	ActionReservationArrive  = "reservation.arrive"
	ActionReservationCancel  = "reservation.cancel"
	ActionReservationNoShow  = "reservation.no_show"
	ActionReservationDeposit = "reservation.deposit" // terima DP
	ActionReservationSettle  = "reservation.settle"  // sisa DP dikembalikan atau hangus di luar pembatalan reservasi

	EntityFnbTable       = "fnb_table"
	ActionFnbTableCreate = "fnb_table.create"
	ActionFnbTableUpdate = "fnb_table.update"

	EntityFnbMenu          = "fnb_menu"
	ActionFnbMenuSoldOut   = "fnb_menu.sold_out"
	ActionFnbMenuAvailable = "fnb_menu.available"

	EntityFnbStation       = "fnb_station"
	ActionFnbStationCreate = "fnb_station.create"
	ActionFnbStationUpdate = "fnb_station.update"
	ActionFnbStationRoute  = "fnb_station.route" // kategori diarahkan ke stasiun
)

// Piutang member (penjualan kredit).
const (
	ActionReceivablePay         = "receivable.pay"
	ActionReceivableSettle      = "receivable.settle"       // pelunasan kolektif per member
	ActionReceivableOpening     = "receivable.opening"      // saldo awal piutang (onboarding)
	ActionReceivableOpeningVoid = "receivable.opening_void" // batal saldo awal piutang
)

// Shift kasir (buka/tutup laci).
const (
	EntityShift      = "shift"
	ActionShiftOpen  = "shift.open"
	ActionShiftClose = "shift.close"
)

// Hutang pemasok (pembelian kredit).
const (
	EntityPayable       = "payable"
	ActionPayablePay    = "payable.pay"
	ActionPayableSettle = "payable.settle" // pelunasan kolektif per pemasok
)

// Saldo titipan: deposit member (top-up / tarik) dan kredit pemasok (pencairan).
const (
	EntityMemberDeposit         = "member_deposit"
	EntitySupplierCredit        = "supplier_credit"
	ActionDepositCash           = "member_deposit.cash"
	ActionSupplierCreditCashOut = "supplier_credit.cash_out"
)

// Persetujuan (PIN) — ubah harga di kasir.
const (
	ActionSalePriceOverride = "sale.price_override"
	ActionSaleLineDiscount  = "sale.line_discount"
	ActionUserPinSet        = "user.pin_set"

	// Profil pribadi (halaman /profile).
	ActionUserProfile        = "user.profile"
	ActionUserProfileImage   = "user.profile_image"
	ActionUserPasswordChange = "user.password_change"
	ActionUserMFAEnable      = "user.mfa_enable"
	ActionUserMFADisable     = "user.mfa_disable"
	ActionUserMFARecovery    = "user.mfa_recovery"
	ActionUserMFAReset       = "user.mfa_reset"
)

// Member & level member (Fase 3.3). `member.points_adjust` = penyesuaian poin manual.
const (
	EntityReceivable  = "receivable"
	EntityMember      = "member"
	EntityMemberLevel = "member_level"

	ActionMemberCreate       = "member.create"
	ActionMemberUpdate       = "member.update"
	ActionMemberActive       = "member.active"
	ActionMemberCover        = "member.cover"
	ActionMemberPointsAdjust = "member.points_adjust"

	ActionMemberLevelCreate = "member_level.create"
	ActionMemberLevelUpdate = "member_level.update"
	ActionMemberLevelActive = "member_level.active"
)

// Kupon belanja global. `voucher.active` = arsip/aktifkan kembali.
const (
	EntityVoucher = "voucher"

	ActionVoucherCreate = "voucher.create"
	ActionVoucherUpdate = "voucher.update"
	ActionVoucherActive = "voucher.active"
	ActionVoucherPublic = "voucher.public"
)

// Metode pembayaran. `payment_method.active` = arsip/aktifkan kembali.
const (
	EntityPaymentMethod = "payment_method"

	ActionPaymentMethodCreate = "payment_method.create"
	ActionPaymentMethodUpdate = "payment_method.update"
	ActionPaymentMethodActive = "payment_method.active"
)

// Pembelian (Fase 6.2).
const (
	EntityPurchase = "purchase"

	ActionPurchaseCreate     = "purchase.create"
	ActionPurchaseEdit       = "purchase.edit"
	ActionPurchaseSuperseded = "purchase.superseded"
	ActionPurchaseVoid       = "purchase.void"
)

// Retur pembelian (Fase 6.6).
const (
	EntityPurchaseReturn = "purchase_return"

	ActionPurchaseReturnCreate = "purchase_return.create"
	ActionPurchaseReturnVoid   = "purchase_return.void"
)

// Asisten AI (HalloArus): hanya pengaturan (API key/model) dan pemakaian; asisten sendiri tidak menulis data bisnis.
const (
	EntityAI = "ai"

	ActionAISettings     = "ai.settings"      // simpan/ganti API key atau model, hapus key
	ActionAIChat         = "ai.chat"          // satu pertanyaan ke asisten (pertanyaan dipotong, tool yang dipanggil, token)
	ActionAIHistoryClear = "ai.history_clear" // pengguna menghapus semua riwayat percakapannya (jumlah percakapan)
	ActionAIAction       = "ai.action"        // usulan aksi tulis asisten yang DISETUJUI pengguna (jenis, id usulan, penyetuju PIN bila ada)
)

const ActionAIMCPCall = "ai.mcp_call" // satu panggilan tool lewat connector MCP (nama tool + klien; tanpa isi hasil)

// Danger zone (Owner): pembersihan transaksi. Details: scope + jumlah baris terhapus per tabel.
const (
	EntityDangerZone = "danger_zone"

	ActionDangerClear = "danger_zone.clear"
)
