package main

// finish: nomor dokumen disesuaikan dengan tanggal baru (setelah cap waktu dimundurkan).
func (d *demo) finish(days int) error {
	d.logf("[4/4] Nomor dokumen …")
	return d.bd.renumber(d.ctx)
}
