-- +goose Up
-- Webhook stok untuk modul SIMRS. ARUS mencatat setiap movement ke antrean, lalu pengirim di latar belakang
-- mengirim POST bertanda tangan HMAC ke URL yang didaftarkan tenant. Tidak ada polling dari SIMRS.
CREATE TABLE simrs_webhook (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id   uuid NOT NULL UNIQUE REFERENCES tenants(id) ON DELETE CASCADE,
  url         text NOT NULL CHECK (char_length(url) BETWEEN 10 AND 500),
  secret_enc  text NOT NULL,
  aktif       boolean NOT NULL DEFAULT true,
  dibuat_pada timestamptz NOT NULL DEFAULT now(),
  diubah_pada timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE simrs_webhook IS 'Satu tujuan webhook per tenant; secret disegel AES-256-GCM di aplikasi.';

CREATE TABLE simrs_webhook_kirim (
  id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  webhook_id   uuid NOT NULL REFERENCES simrs_webhook(id) ON DELETE CASCADE,
  peristiwa    text NOT NULL,
  isi          jsonb NOT NULL,
  status       text NOT NULL DEFAULT 'menunggu' CHECK (status IN ('menunggu','terkirim','gagal')),
  percobaan    integer NOT NULL DEFAULT 0,
  berikut_pada timestamptz NOT NULL DEFAULT now(),
  galat        text,
  dibuat_pada  timestamptz NOT NULL DEFAULT now(),
  terkirim_pada timestamptz
);
CREATE INDEX simrs_webhook_kirim_antre_idx ON simrs_webhook_kirim (berikut_pada, id) WHERE status = 'menunggu';
CREATE INDEX simrs_webhook_kirim_umur_idx ON simrs_webhook_kirim (dibuat_pada);
COMMENT ON TABLE simrs_webhook_kirim IS 'Antrean kiriman webhook; pengirim mengambil baris dengan FOR UPDATE SKIP LOCKED.';

-- Setiap movement stok membuat satu peristiwa bila tenant punya webhook aktif.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION simrs_webhook_stok() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path TO 'public', 'pg_temp' AS $$
DECLARE
  w   uuid;
  isi jsonb;
BEGIN
  SELECT id INTO w FROM simrs_webhook WHERE tenant_id = NEW.tenant_id AND aktif;
  IF w IS NULL THEN
    RETURN NEW;
  END IF;
  SELECT jsonb_build_object(
    'tenant_id', NEW.tenant_id, 'outlet_id', NEW.outlet_id, 'item_id', NEW.item_id,
    'sku', i.sku, 'nama', i.name, 'bucket', NEW.bucket,
    'qty_delta', NEW.qty_delta, 'balance_after', NEW.balance_after,
    'ref_type', NEW.ref_type, 'ref_id', NEW.ref_id, 'movement_id', NEW.id,
    'terjadi_pada', NEW.created_at)
  INTO isi
  FROM items i WHERE i.tenant_id = NEW.tenant_id AND i.id = NEW.item_id;
  INSERT INTO simrs_webhook_kirim (webhook_id, peristiwa, isi)
  VALUES (w, 'stok.berubah', coalesce(isi, '{}'::jsonb));
  RETURN NEW;
END $$;
-- +goose StatementEnd

CREATE TRIGGER simrs_webhook_stok_trg AFTER INSERT ON stock_movements
  FOR EACH ROW EXECUTE FUNCTION simrs_webhook_stok();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION simrs_webhook_ambil(p_tenant uuid) RETURNS jsonb
LANGUAGE sql SECURITY DEFINER SET search_path TO 'public', 'pg_temp' AS $$
  SELECT (to_jsonb(w) - 'secret_enc') || jsonb_build_object('punya_secret', true)
  FROM simrs_webhook w WHERE w.tenant_id = p_tenant;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION simrs_webhook_simpan(p_tenant uuid, p_url text, p_secret text) RETURNS uuid
LANGUAGE sql SECURITY DEFINER SET search_path TO 'public', 'pg_temp' AS $$
  INSERT INTO simrs_webhook (tenant_id, url, secret_enc)
  VALUES (p_tenant, p_url, p_secret)
  ON CONFLICT (tenant_id) DO UPDATE
    SET url = EXCLUDED.url, secret_enc = EXCLUDED.secret_enc, aktif = true, diubah_pada = now()
  RETURNING id;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION simrs_webhook_hapus(p_tenant uuid) RETURNS boolean
LANGUAGE sql SECURITY DEFINER SET search_path TO 'public', 'pg_temp' AS $$
  WITH d AS (DELETE FROM simrs_webhook WHERE tenant_id = p_tenant RETURNING 1)
  SELECT EXISTS (SELECT 1 FROM d);
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION simrs_webhook_klaim(p_batas integer) RETURNS TABLE(
  id bigint, tenant_id uuid, url text, secret_enc text, peristiwa text, isi jsonb, percobaan integer)
LANGUAGE sql SECURITY DEFINER SET search_path TO 'public', 'pg_temp' AS $$
  WITH ambil AS (
    SELECT k.id FROM simrs_webhook_kirim k
    JOIN simrs_webhook w ON w.id = k.webhook_id
    WHERE k.status = 'menunggu' AND k.berikut_pada <= now() AND w.aktif
    ORDER BY k.id
    LIMIT p_batas
    FOR UPDATE OF k SKIP LOCKED
  ), ubah AS (
    UPDATE simrs_webhook_kirim k
    SET percobaan = k.percobaan + 1, berikut_pada = now() + interval '60 seconds'
    FROM ambil a WHERE k.id = a.id
    RETURNING k.*
  )
  SELECT u.id, w.tenant_id, w.url, w.secret_enc, u.peristiwa, u.isi, u.percobaan
  FROM ubah u JOIN simrs_webhook w ON w.id = u.webhook_id
  ORDER BY u.id;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION simrs_webhook_tandai(p_id bigint, p_status text, p_galat text, p_berikut timestamptz)
RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path TO 'public', 'pg_temp' AS $$
  UPDATE simrs_webhook_kirim
  SET status = p_status,
      galat = p_galat,
      terkirim_pada = CASE WHEN p_status = 'terkirim' THEN now() ELSE terkirim_pada END,
      berikut_pada = coalesce(p_berikut, berikut_pada)
  WHERE id = p_id;
$$;
-- +goose StatementEnd

GRANT EXECUTE ON FUNCTION simrs_webhook_ambil(uuid), simrs_webhook_simpan(uuid, text, text),
  simrs_webhook_hapus(uuid), simrs_webhook_klaim(integer), simrs_webhook_tandai(bigint, text, text, timestamptz)
  TO aciraba_app;

-- +goose Down
-- Fungsi lebih dulu, tabel terakhir: rollback harus meninggalkan skema persis seperti sebelum migrasi.
DROP TRIGGER IF EXISTS simrs_webhook_stok_trg ON stock_movements;
DROP FUNCTION IF EXISTS simrs_webhook_stok();
DROP FUNCTION IF EXISTS simrs_webhook_klaim(integer);
DROP FUNCTION IF EXISTS simrs_webhook_tandai(bigint, text, text, timestamptz);
DROP FUNCTION IF EXISTS simrs_webhook_ambil(uuid);
DROP FUNCTION IF EXISTS simrs_webhook_simpan(uuid, text, text);
DROP FUNCTION IF EXISTS simrs_webhook_hapus(uuid);
DROP TABLE IF EXISTS simrs_webhook_kirim;
DROP TABLE IF EXISTS simrs_webhook;
