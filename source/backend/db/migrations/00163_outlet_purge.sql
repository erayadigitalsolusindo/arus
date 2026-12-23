-- +goose Up

-- Hapus outlet permanen oleh Platform Admin (Zona berbahaya). Semua baris milik outlet dihapus; saldo tingkat tenant
-- (deposit member, kredit pemasok, poin) dan stok outlet lain tidak berubah.

-- Rantai revisi nota saling menunjuk: RESTRICT menolak DELETE satu rantai sekaligus, NO ACTION (dicek di akhir pernyataan) tidak.
ALTER TABLE sales
    DROP CONSTRAINT sales_superseded_by_fk,
    DROP CONSTRAINT sales_root_fk,
    DROP CONSTRAINT sales_supersedes_fk,
    ADD CONSTRAINT sales_superseded_by_fk FOREIGN KEY (tenant_id, superseded_by) REFERENCES sales (tenant_id, id),
    ADD CONSTRAINT sales_root_fk          FOREIGN KEY (tenant_id, root_id)       REFERENCES sales (tenant_id, id),
    ADD CONSTRAINT sales_supersedes_fk    FOREIGN KEY (tenant_id, supersedes_id) REFERENCES sales (tenant_id, id);

-- Tanpa indeks ini pemeriksaan FK memindai seluruh tabel untuk SETIAP baris yang dihapus.
CREATE INDEX sales_superseded_by_idx     ON sales (tenant_id, superseded_by)     WHERE superseded_by IS NOT NULL;
CREATE INDEX sales_supersedes_idx        ON sales (tenant_id, supersedes_id)     WHERE supersedes_id IS NOT NULL;
CREATE INDEX sales_root_fk_idx           ON sales (tenant_id, root_id)           WHERE root_id IS NOT NULL;
CREATE INDEX purchases_superseded_by_idx ON purchases (tenant_id, superseded_by) WHERE superseded_by IS NOT NULL;
CREATE INDEX purchases_supersedes_idx    ON purchases (tenant_id, supersedes_id) WHERE supersedes_id IS NOT NULL;
CREATE INDEX purchases_root_fk_idx       ON purchases (tenant_id, root_id)       WHERE root_id IS NOT NULL;
CREATE INDEX stock_movements_lot_idx     ON stock_movements (simrs_lot_id)       WHERE simrs_lot_id IS NOT NULL;
CREATE INDEX simrs_issue_lines_lot_idx   ON simrs_issue_lines (lot_id)           WHERE lot_id IS NOT NULL;
CREATE INDEX simrs_resep_issue_idx       ON simrs_resep (tenant_id, issue_id)    WHERE issue_id IS NOT NULL;

-- Syarat SQL (alias t, $1 tenant, $2 outlet) baris tabel yang ikut terhapus: kolom *outlet_id miliknya, atau merujuk baris
-- induk yang ikut terhapus. NULL = tabel tidak terkait outlet. Dibaca dari katalog, jadi tabel baru ikut tanpa mengubah fungsi.
-- +goose StatementBegin
CREATE FUNCTION outlet_purge_cond(p_table oid) RETURNS text
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE
    v_cond text;
    v_up   text;
    k      record;
BEGIN
    -- Log audit adalah jejak, bukan data outlet.
    IF p_table IN ('audit_log'::regclass, 'platform_audit_log'::regclass, 'outlets'::regclass) OR NOT EXISTS
        (SELECT 1 FROM pg_attribute WHERE attrelid = p_table AND attname = 'tenant_id' AND NOT attisdropped) THEN
        RETURN NULL;
    END IF;
    SELECT string_agg(format('t.%I = $2', attname), ' OR ') INTO v_cond
      FROM pg_attribute WHERE attrelid = p_table AND attname ~ '(^|_)outlet_id$' AND NOT attisdropped;
    -- Ledger stok hanya mengikuti outletnya sendiri; kalau tidak, stok outlet lain bisa berubah.
    IF p_table = 'stock_movements'::regclass THEN
        RETURN v_cond;
    END IF;
    FOR k IN
        SELECT c.confrelid,
               (SELECT string_agg(format('t.%I', a.attname), ', ' ORDER BY x.n) FROM unnest(c.conkey) WITH ORDINALITY x(att, n)
                  JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = x.att) AS child_cols,
               (SELECT string_agg(format('t.%I', a.attname), ', ' ORDER BY x.n) FROM unnest(c.confkey) WITH ORDINALITY x(att, n)
                  JOIN pg_attribute a ON a.attrelid = c.confrelid AND a.attnum = x.att) AS parent_cols
          FROM pg_constraint c WHERE c.contype = 'f' AND c.conrelid = p_table AND c.confrelid <> p_table
    LOOP
        v_up := outlet_purge_cond(k.confrelid);
        IF v_up IS NOT NULL THEN
            v_cond := concat_ws(' OR ', v_cond, format('(%s) IN (SELECT %s FROM %s t WHERE t.tenant_id = $1 AND (%s))',
                k.child_cols, k.parent_cols, k.confrelid::regclass, v_up));
        END IF;
    END LOOP;
    RETURN v_cond;
END
$$;
-- +goose StatementEnd

-- NULL = outlet tidak ada. Penolakan lain = P0001 dengan pesan tetap (dipetakan di outlet_delete.go).
-- +goose StatementBegin
CREATE FUNCTION platform_outlet_purge(p_actor uuid, p_tenant uuid, p_outlet uuid, p_name text) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE
    v_outlet  outlets%ROWTYPE;
    v_heir    uuid;
    v_conds   jsonb;
    v_pending oid[];
    v_ready   oid[];
    v_oid     oid;
    v_n       bigint;
    v_counts  jsonb := '{}';
BEGIN
    PERFORM platform_assert_admin(p_actor);
    PERFORM pg_advisory_xact_lock(hashtextextended('outlet_purge:' || p_tenant, 0));
    -- FOR UPDATE menahan transaksi lain yang masih menulis dokumen ke outlet ini (kunci FK).
    SELECT * INTO v_outlet FROM outlets WHERE tenant_id = p_tenant AND id = p_outlet FOR UPDATE;
    IF NOT FOUND THEN
        RETURN NULL;
    END IF;
    IF v_outlet.active THEN
        RAISE EXCEPTION 'outlet_active' USING ERRCODE = 'P0001';
    END IF;
    IF btrim(v_outlet.name) IS DISTINCT FROM btrim(p_name) THEN
        RAISE EXCEPTION 'name_mismatch' USING ERRCODE = 'P0001';
    END IF;
    SELECT id INTO v_heir FROM outlets WHERE tenant_id = p_tenant AND id <> p_outlet ORDER BY active DESC, created_at, id LIMIT 1;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'last_outlet' USING ERRCODE = 'P0001';
    END IF;
    -- Barang di perjalanan sudah keluar dari stok pengirim: menghapus dokumennya akan menghilangkan barang itu.
    IF EXISTS (SELECT 1 FROM stock_transfers WHERE tenant_id = p_tenant AND status = 'sent' AND from_outlet_id <> to_outlet_id
                AND p_outlet IN (from_outlet_id, to_outlet_id)) THEN
        RAISE EXCEPTION 'transfer_in_transit' USING ERRCODE = 'P0001';
    END IF;

    -- 1. Saldo tingkat tenant dipertahankan: riwayatnya pindah ke outlet lain.
    UPDATE member_deposit_movements  SET outlet_id = v_heir WHERE tenant_id = p_tenant AND outlet_id = p_outlet;
    UPDATE supplier_credit_movements SET outlet_id = v_heir WHERE tenant_id = p_tenant AND outlet_id = p_outlet;

    -- 2. Pelunasan yang diterima di outlet ini untuk piutang/hutang outlet LAIN ikut ke outlet pemilik tagihan;
    --    kalau dihapus, tagihan yang sudah lunas akan muncul lagi.
    UPDATE receivable_payments p SET outlet_id = r.outlet_id FROM receivables r
     WHERE p.tenant_id = p_tenant AND p.outlet_id = p_outlet AND r.tenant_id = p.tenant_id AND r.id = p.receivable_id AND r.outlet_id <> p_outlet;
    UPDATE receivable_settlements s SET outlet_id = p.outlet_id FROM receivable_payments p
     WHERE s.tenant_id = p_tenant AND s.outlet_id = p_outlet AND p.tenant_id = s.tenant_id AND p.settlement_id = s.id AND p.outlet_id <> p_outlet;
    UPDATE payable_payments p SET outlet_id = b.outlet_id FROM payables b
     WHERE p.tenant_id = p_tenant AND p.outlet_id = p_outlet AND b.tenant_id = p.tenant_id AND b.id = p.payable_id AND b.outlet_id <> p_outlet;
    UPDATE payable_settlements s SET outlet_id = p.outlet_id FROM payable_payments p
     WHERE s.tenant_id = p_tenant AND s.outlet_id = p_outlet AND p.tenant_id = s.tenant_id AND p.settlement_id = s.id AND p.outlet_id <> p_outlet;

    -- 3. Hutang pemilik titipan = Σ bagian − paid_total. Bagian dari outlet ini hilang, jadi setoran yang menutupnya ikut dikurangi.
    UPDATE item_owners o SET paid_total = greatest(0, o.paid_total - x.net)
      FROM (SELECT owner_id, sum(share - return_share) AS net FROM sales_daily_owner_summary
             WHERE tenant_id = p_tenant AND outlet_id = p_outlet GROUP BY owner_id) x
     WHERE o.tenant_id = p_tenant AND o.id = x.owner_id;

    -- 4. Hapus anak dulu, urutan dari katalog FK (pola tenant_purge_core).
    SELECT jsonb_object_agg(oid::text, cond), array_agg(oid) INTO v_conds, v_pending
      FROM (SELECT c.oid, outlet_purge_cond(c.oid) AS cond FROM pg_class c
             WHERE c.relkind = 'r' AND c.relnamespace = 'public'::regnamespace) q
     WHERE cond IS NOT NULL;
    WHILE cardinality(v_pending) > 0 LOOP
        SELECT array_agg(t) INTO v_ready FROM unnest(v_pending) AS t
         WHERE NOT EXISTS (SELECT 1 FROM pg_constraint k
                            WHERE k.contype = 'f' AND k.confrelid = t AND k.conrelid <> t AND k.conrelid = ANY (v_pending));
        IF v_ready IS NULL THEN
            RAISE EXCEPTION 'siklus FK tak terselesaikan pada hapus outlet';
        END IF;
        FOREACH v_oid IN ARRAY v_ready LOOP
            EXECUTE format('DELETE FROM %s t WHERE t.tenant_id = $1 AND (%s)', v_oid::regclass, v_conds ->> v_oid::text) USING p_tenant, p_outlet;
            GET DIAGNOSTICS v_n = ROW_COUNT;
            IF v_n > 0 THEN
                v_counts := v_counts || jsonb_build_object(v_oid::regclass::text, v_n);
            END IF;
        END LOOP;
        v_pending := ARRAY(SELECT x FROM unnest(v_pending) AS x WHERE x <> ALL (v_ready));
    END LOOP;

    -- 5. Pelunasan gabungan di outlet lain yang seluruh tagihannya barusan terhapus.
    DELETE FROM receivable_settlements s WHERE s.tenant_id = p_tenant AND NOT EXISTS
        (SELECT 1 FROM receivable_payments p WHERE p.tenant_id = p_tenant AND p.settlement_id = s.id);
    DELETE FROM payable_settlements s WHERE s.tenant_id = p_tenant AND NOT EXISTS
        (SELECT 1 FROM payable_payments p WHERE p.tenant_id = p_tenant AND p.settlement_id = s.id);

    DELETE FROM outlets WHERE tenant_id = p_tenant AND id = p_outlet;
    RETURN jsonb_build_object('rows', v_counts);
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION outlet_purge_cond(oid), platform_outlet_purge(uuid, uuid, uuid, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION platform_outlet_purge(uuid, uuid, uuid, text) TO aciraba_app;

-- +goose Down
DROP FUNCTION platform_outlet_purge(uuid, uuid, uuid, text);
DROP FUNCTION outlet_purge_cond(oid);
DROP INDEX sales_superseded_by_idx, sales_supersedes_idx, sales_root_fk_idx, purchases_superseded_by_idx, purchases_supersedes_idx,
    purchases_root_fk_idx, stock_movements_lot_idx, simrs_issue_lines_lot_idx, simrs_resep_issue_idx;
ALTER TABLE sales
    DROP CONSTRAINT sales_superseded_by_fk,
    DROP CONSTRAINT sales_root_fk,
    DROP CONSTRAINT sales_supersedes_fk,
    ADD CONSTRAINT sales_superseded_by_fk FOREIGN KEY (tenant_id, superseded_by) REFERENCES sales (tenant_id, id) ON DELETE RESTRICT,
    ADD CONSTRAINT sales_root_fk          FOREIGN KEY (tenant_id, root_id)       REFERENCES sales (tenant_id, id) ON DELETE RESTRICT,
    ADD CONSTRAINT sales_supersedes_fk    FOREIGN KEY (tenant_id, supersedes_id) REFERENCES sales (tenant_id, id) ON DELETE RESTRICT;
