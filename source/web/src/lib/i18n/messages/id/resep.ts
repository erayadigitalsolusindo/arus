export default {
  docTitle: 'Resep | ACIRABA',
  title: 'Kotak Masuk Resep',
  subtitle: 'Resep yang didorong dari SIMRS begitu dokter mengirimnya, menunggu diserahkan atau ditolak farmasi.',
  tabs: { menunggu: 'Menunggu', diserahkan: 'Diserahkan', ditolak: 'Ditolak' },
  class: { rawat_inap: 'Rawat Inap', igd: 'IGD', rawat_jalan: 'Rawat Jalan' },
  table: { patient: 'Pasien', doctor: 'Dokter', class: 'Kelas', depot: 'Depo', drugs: 'Obat', time: 'Masuk', actions: 'Aksi' },
  submit: 'Serahkan',
  reject: 'Tolak',
  confirmSubmit: 'Serahkan resep {patient}? Stok akan langsung dipotong dari depo {bucket}.',
  confirmReject: 'Tolak resep {patient}? Stok tidak akan dipotong.',
  rejectReasonLabel: 'Alasan penolakan (opsional)',
  submitDone: 'Resep {patient} berhasil diserahkan ({doc}).',
  rejectDone: 'Resep {patient} ditolak.',
  empty: 'Tidak ada resep di antrean ini.',
  loadFailed: 'Gagal memuat antrean resep:',
  live: 'Langsung',
  offline: 'Terputus'
};
