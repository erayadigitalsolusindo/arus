-- +goose Up
-- Rotasi secret dua tahap: secret baru disimpan sebagai calon, pengiriman tetap memakai secret lama sampai
-- penerima siap lalu memanggil aktifkan. Dengan begitu tidak ada kiriman yang gagal saat rotasi.
ALTER TABLE simrs_webhook
  ADD COLUMN secret_baru_enc text,
  ADD COLUMN rotasi_diminta_pada timestamptz;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION simrs_webhook_ubah_url(p_tenant uuid, p_url text) RETURNS boolean
LANGUAGE sql SECURITY DEFINER SET search_path TO 'public', 'pg_temp' AS $$
  WITH u AS (
    UPDATE simrs_webhook SET url = p_url, diubah_pada = now()
    WHERE tenant_id = p_tenant RETURNING 1
  )
  SELECT EXISTS (SELECT 1 FROM u);
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION simrs_webhook_rotasi(p_tenant uuid, p_secret text) RETURNS boolean
LANGUAGE sql SECURITY DEFINER SET search_path TO 'public', 'pg_temp' AS $$
  WITH u AS (
    UPDATE simrs_webhook
    SET secret_baru_enc = p_secret, rotasi_diminta_pada = now(), diubah_pada = now()
    WHERE tenant_id = p_tenant AND aktif RETURNING 1
  )
  SELECT EXISTS (SELECT 1 FROM u);
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION simrs_webhook_aktifkan(p_tenant uuid) RETURNS boolean
LANGUAGE sql SECURITY DEFINER SET search_path TO 'public', 'pg_temp' AS $$
  WITH u AS (
    UPDATE simrs_webhook
    SET secret_enc = secret_baru_enc, secret_baru_enc = NULL, rotasi_diminta_pada = NULL, diubah_pada = now()
    WHERE tenant_id = p_tenant AND secret_baru_enc IS NOT NULL RETURNING 1
  )
  SELECT EXISTS (SELECT 1 FROM u);
$$;
-- +goose StatementEnd

GRANT EXECUTE ON FUNCTION simrs_webhook_ubah_url(uuid, text), simrs_webhook_rotasi(uuid, text),
  simrs_webhook_aktifkan(uuid) TO aciraba_app;

-- +goose Down
DROP FUNCTION IF EXISTS simrs_webhook_aktifkan(uuid);
DROP FUNCTION IF EXISTS simrs_webhook_rotasi(uuid, text);
DROP FUNCTION IF EXISTS simrs_webhook_ubah_url(uuid, text);
ALTER TABLE simrs_webhook DROP COLUMN IF EXISTS rotasi_diminta_pada, DROP COLUMN IF EXISTS secret_baru_enc;
