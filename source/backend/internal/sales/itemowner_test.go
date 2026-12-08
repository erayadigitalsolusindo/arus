package sales

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestSplitOwnerShare(t *testing.T) {
	d := decimal.RequireFromString
	if c, s := splitOwnerShare(false, d("100000"), d("20")); !c.IsZero() || !s.IsZero() {
		t.Errorf("barang toko: komisi=%s bagian=%s, want 0/0", c, s)
	}
	c, s := splitOwnerShare(true, d("33333.33"), d("12.5"))
	if !c.Add(s).Equal(d("33333.33")) || !c.Equal(d("4166.67")) {
		t.Errorf("titipan: komisi=%s bagian=%s, want komisi 4166.67 dan jumlah = total", c, s)
	}
}

// Nota campuran: barang toko + barang titipan. Snapshot pemilik/komisi tercatat per baris dan komisi + bagian pemilik = total baris.
func TestSaleSnapshotsOwnerShare(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a := e.actor(e.tenant)
	own := e.item(t, "goods", "50000", "30000", 20, false)
	consigned := e.item(t, "goods", "100000", "0", 20, false)
	owner := uuid.New()
	e.exec(t, `INSERT INTO item_owners (id, tenant_id, name, commission_pct) VALUES ($1, $2, 'B', 20)`, owner, e.tenant)
	e.exec(t, `UPDATE items SET owner_id = $1 WHERE id = $2`, owner, consigned)

	s, _, err := e.svc.Create(ctx, a, key(), Request{Lines: []LineIn{line(own, "1"), line(consigned, "2")}, Payments: []PaymentIn{pay("cash", "250000")}})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := e.admin.Query(ctx, `SELECT item_id, owner_id, commission, owner_share, line_total FROM sale_lines WHERE sale_id = $1`, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var item uuid.UUID
		var oid *uuid.UUID
		var comm, share, total decimal.Decimal
		if err := rows.Scan(&item, &oid, &comm, &share, &total); err != nil {
			t.Fatal(err)
		}
		seen++
		switch item {
		case own:
			if oid != nil || !comm.IsZero() || !share.IsZero() {
				t.Errorf("barang toko: owner=%v komisi=%s bagian=%s, want kosong", oid, comm, share)
			}
		case consigned:
			if oid == nil || *oid != owner || !comm.Equal(decimal.NewFromInt(40000)) || !share.Equal(decimal.NewFromInt(160000)) {
				t.Errorf("titipan: owner=%v komisi=%s bagian=%s, want B/40000/160000", oid, comm, share)
			}
		}
	}
	if seen != 2 {
		t.Fatalf("baris = %d, want 2", seen)
	}
}
