-- +goose Up

-- Modul `kitchen` (layar dapur, 11.6) belum ada di daftar modul paket PRO, sehingga pengguna PRO ditolak saat mengubah status masakan.
UPDATE plans SET modules = array_append(modules, 'kitchen')
WHERE code = 'pro' AND modules IS NOT NULL AND NOT 'kitchen' = ANY (modules);

-- +goose Down
UPDATE plans SET modules = array_remove(modules, 'kitchen') WHERE code = 'pro';
