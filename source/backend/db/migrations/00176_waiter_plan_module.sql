-- +goose Up

-- Modul izin baru `waiter` (mode pelayan, FR-RES-05). Paket bersifat allowlist, jadi tanpa ini modulnya terkunci di setiap paket
-- yang punya daftar menu. Pelayan hanya memuat sebagian kemampuan kasir, maka paket yang memuat kasir ikut memuatnya.
UPDATE plans SET modules = array_append(modules, 'waiter')
WHERE 'sales_orders' = ANY (modules) AND NOT 'waiter' = ANY (modules);

-- +goose Down
UPDATE plans SET modules = array_remove(modules, 'waiter') WHERE 'waiter' = ANY (modules);
