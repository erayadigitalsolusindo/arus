-- +goose Up

-- Akun bawaan konsinyasi untuk tenant yang sudah punya bagan akun retail (tenant baru mendapat lewat retailTemplate).
-- Kode sama dengan mappingDefs di internal/accounting/mappings.go. Tidak menimpa akun yang sudah ada.
INSERT INTO accounts (tenant_id, parent_id, code, name, kind, class, normal_side)
SELECT p.tenant_id, p.id, '2160', 'Hutang Konsinyasi', 'ledger', 'liability', 'credit' FROM accounts p WHERE p.code = '2100' AND p.kind = 'group'
ON CONFLICT DO NOTHING;
INSERT INTO accounts (tenant_id, parent_id, code, name, kind, class, normal_side)
SELECT p.tenant_id, p.id, '4300', 'Pendapatan Komisi Titipan', 'ledger', 'revenue', 'credit' FROM accounts p WHERE p.code = '4000' AND p.kind = 'group'
ON CONFLICT DO NOTHING;

INSERT INTO account_mappings (tenant_id, key, account_id)
SELECT a.tenant_id, d.key, a.id
FROM (VALUES ('consignment_payable', '2160'), ('commission_income', '4300')) AS d (key, code)
JOIN accounts a ON a.code = d.code AND a.kind = 'ledger'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM account_mappings WHERE key IN ('consignment_payable', 'commission_income');
