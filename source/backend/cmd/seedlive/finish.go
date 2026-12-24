package main

// finish: nomor dokumen disesuaikan dengan tanggal baru (setelah cap waktu dimundurkan).
func (d *demo) finish(days int) error {
	d.logf("[4/4] Nomor dokumen …")
	if err := d.bd.renumber(d.ctx); err != nil {
		return err
	}
	// Ringkasan harian masih tercatat di tanggal nyata. Fungsi rekap menghitung ulang SEMUA tenant, jadi tidak dipanggil otomatis di sini.
	d.logf("  ! Laporan penjualan harian baru benar setelah pemilik skema menjalankan: SELECT sales_summary_rebuild();")
	return nil
}
