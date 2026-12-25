package menuoption

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aciraba/internal/authz"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/testdb"
)

func TestValidate(t *testing.T) {
	ok := Input{Name: "Topping", Max: 2, Choices: []ChoiceInput{{Name: "Keju", Price: "5000", Active: true}}}
	if _, f := validate(ok); len(f) > 0 {
		t.Fatalf("sah tetapi ditolak: %v", f)
	}
	for name, c := range map[string]struct {
		field, code string
		edit        func(*Input)
	}{
		"tanpa pilihan":       {"choices", "REQUIRED", func(i *Input) { i.Choices = nil }},
		"min > max":           {"min_select", "INVALID", func(i *Input) { i.Min = 3 }},
		"aktif kurang":        {"min_select", codeMinActive, func(i *Input) { i.Min = 2 }},
		"harga negatif":       {"choices.0.price", "INVALID", func(i *Input) { i.Choices = []ChoiceInput{{Name: "A", Price: "-1"}} }},
		"harga 3 desimal":     {"choices.0.price", "INVALID", func(i *Input) { i.Choices = []ChoiceInput{{Name: "A", Price: "1.005"}} }},
		"nama pilihan kembar": {"choices.1.name", codeDuplicate, func(i *Input) { i.Choices = []ChoiceInput{{Name: "A"}, {Name: "a"}} }},
	} {
		in := ok
		c.edit(&in)
		if _, f := validate(in); f[c.field] != c.code {
			t.Errorf("%s: %v, ingin %s=%s", name, f, c.field, c.code)
		}
	}
}

func TestSaveAndTenantIsolation(t *testing.T) {
	e := testdb.Open(t)
	a, b := e.NewTenant(t), e.NewTenant(t)
	ctx, svc := context.Background(), NewService(e.App)
	actA := authz.Actor{TenantID: a.ID, OutletID: a.Outlet, UserID: e.NewUser(t, a, "x", `{}`, a.Outlet)}
	actB := authz.Actor{TenantID: b.ID, OutletID: b.Outlet, UserID: e.NewUser(t, b, "x", `{}`, b.Outlet)}
	unit, item := uuid.New(), uuid.New()
	e.Exec(t, `INSERT INTO units (id, tenant_id, name) VALUES ($1, $2, 'Porsi')`, unit, a.ID)
	e.Exec(t, `INSERT INTO items (id, tenant_id, sku, name, unit_id, kind, sell_price) VALUES ($1, $2, 'M1', 'Ayam', $3, 'service', 25000)`, item, a.ID, unit)

	in := Input{Name: "Topping", Max: 2, ItemIDs: &[]uuid.UUID{item}, Choices: []ChoiceInput{{Name: "Keju", Price: "5000", Active: true}, {Name: "Telur", Price: "4000", Active: true}}}
	id, err := svc.Save(ctx, actA, nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Save(ctx, actA, nil, Input{Name: "topping", Max: 1, Choices: in.Choices}); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("nama kembar: %v", err)
	}
	list, err := svc.List(ctx, actA)
	if err != nil || len(list) != 1 || list[0].ItemCount != 1 || len(list[0].Choices) != 2 {
		t.Fatalf("daftar: %v %+v", err, list)
	}
	// Ubah: Keju tetap (id sama) tetapi habis, Telur dihapus, Sosis baru; menu tidak disentuh.
	keju := list[0].Choices[0].ID
	if _, err := svc.Save(ctx, actA, &id, Input{Name: "Topping", Max: 2, Choices: []ChoiceInput{{ID: &keju, Name: "Keju", Price: "6000"}, {Name: "Sosis", Price: "3000", Active: true}}}); err != nil {
		t.Fatal(err)
	}
	m, err := svc.Menu(ctx, actA)
	if err != nil || len(m.Items[item]) != 1 || len(m.Groups) != 1 || len(m.Groups[0].Choices) != 1 || m.Groups[0].Choices[0].Name != "Sosis" {
		t.Fatalf("menu kasir hanya memuat pilihan aktif: %v %+v", err, m)
	}

	// Tenant B tidak melihat, mengubah, atau menempelkan apa pun milik A.
	if list, err := svc.List(ctx, actB); err != nil || len(list) != 0 {
		t.Fatalf("B melihat milik A: %v %+v", err, list)
	}
	if _, err := svc.Save(ctx, actB, &id, in); !errors.Is(err, ErrNotFound) {
		t.Fatalf("B mengubah milik A: %v", err)
	}
	var f FieldErrors
	if _, err := svc.Save(ctx, actB, nil, in); !errors.As(err, &f) || f["item_ids"] == "" {
		t.Fatalf("B memakai menu A: %v", err)
	}
	for _, tbl := range []string{"option_groups", "option_choices", "item_option_groups"} {
		err := db.WithTenant(ctx, e.App, b.ID, func(tx pgx.Tx) error {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+tbl).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("RLS %s: B melihat %d baris A", tbl, n)
			}
			tag, err := tx.Exec(ctx, `DELETE FROM `+tbl+` WHERE tenant_id = $1`, a.ID)
			if tag.RowsAffected() != 0 {
				t.Errorf("RLS %s: B menghapus baris A", tbl)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	err = db.WithTenant(ctx, e.App, b.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO option_groups (tenant_id, name) VALUES ($1, 'curang')`, a.ID)
		return err
	})
	if err == nil {
		t.Fatal("INSERT ke tenant lain seharusnya ditolak")
	}
}
