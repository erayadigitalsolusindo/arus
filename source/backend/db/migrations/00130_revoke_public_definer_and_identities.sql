-- +goose Up

-- Hasil uji keamanan (docs/SECURITY-TESTING.md): dua celah pertahanan berlapis pada hak akses database.
--
-- 1) Fungsi SECURITY DEFINER `ext_*` / `platform_ext_*` (gateway API eksternal, merek, kredensial) tidak pernah dicabut dari
--    PUBLIC, berbeda dari semua fungsi definer lain. Pada cluster Postgres bersama, role lain yang bisa terhubung ke DB
--    ini dapat memanggilnya (mis. ext_cred_lookup mengembalikan rahasia terenkripsi). Hanya aciraba_app yang memerlukannya.
-- 2) user_identities (tanpa RLS) dirancang tanpa hak bagi aciraba_app (akses lewat fungsi auth_identity_*), tetapi default
--    privileges pemilik skema memberinya hak tabel penuh dan migration 00091 hanya mencabut dari PUBLIC.

-- +goose StatementBegin
DO $$
DECLARE
    f record;
BEGIN
    FOR f IN
        SELECT p.oid::regprocedure AS sig
          FROM pg_proc p
         WHERE p.pronamespace = 'public'::regnamespace
           AND p.prosecdef
           AND (p.proname LIKE 'ext\_%' OR p.proname LIKE 'platform\_ext\_%')
    LOOP
        EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC', f.sig);
        EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO aciraba_app', f.sig);
    END LOOP;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON user_identities FROM aciraba_app;

-- +goose Down
-- Mengembalikan keadaan sebelumnya (hak lebih longgar); hanya untuk membatalkan migration ini.
GRANT SELECT, INSERT, UPDATE, DELETE ON user_identities TO aciraba_app;

-- +goose StatementBegin
DO $$
DECLARE
    f record;
BEGIN
    FOR f IN
        SELECT p.oid::regprocedure AS sig
          FROM pg_proc p
         WHERE p.pronamespace = 'public'::regnamespace
           AND p.prosecdef
           AND (p.proname LIKE 'ext\_%' OR p.proname LIKE 'platform\_ext\_%')
    LOOP
        EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO PUBLIC', f.sig);
    END LOOP;
END
$$;
-- +goose StatementEnd
