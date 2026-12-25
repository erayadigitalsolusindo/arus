package sales

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"aciraba/internal/menuoption"
)

// Kasus R03 (source/tests/spec/restaurant_bill.yaml) untuk pilihan menu; biaya layanannya diuji di TestRestaurantBillSpec: tambahan berbayar + pilihan wajib gratis.
func TestMenuOptions(t *testing.T) {
	e := newEnv(t)
	ctx, a := context.Background(), e.actor(e.tenant)
	e.exec(t, `UPDATE outlets SET fnb_enabled = true WHERE id = $1`, e.outlet)
	geprek, teh := e.item(t, "goods", "25000", "10000", 50, false), e.item(t, "goods", "8000", "2000", 50, false)
	opt := menuoption.NewService(e.app)
	yes := func(name, price string) menuoption.ChoiceInput {
		return menuoption.ChoiceInput{Name: name, Price: price, Active: true}
	}
	mk := func(name string, minSel, maxSel int, cs ...menuoption.ChoiceInput) (uuid.UUID, []uuid.UUID) {
		id, err := opt.Save(ctx, a, nil, menuoption.Input{Name: name, Min: minSel, Max: maxSel, Choices: cs, ItemIDs: &[]uuid.UUID{geprek}})
		if err != nil {
			t.Fatal(err)
		}
		list, err := opt.List(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		var ids []uuid.UUID
		for _, g := range list {
			for _, c := range g.Choices {
				if g.ID == id {
					ids = append(ids, c.ID)
				}
			}
		}
		return id, ids
	}
	_, pedas := mk("Level Pedas", 1, 1, yes("Level 0", ""), yes("Level 3", "0"))
	topping, top := mk("Topping", 0, 2, yes("Extra Keju", "5000"), yes("Telur", "4000"), yes("Sosis", "3000"))

	req := func(opts ...uuid.UUID) Request {
		return Request{Lines: []LineIn{{ItemID: geprek, Qty: "2", Options: opts}, line(teh, "2")}, Payments: []PaymentIn{pay("cash", "100000")}}
	}
	for name, c := range map[string]struct {
		code string
		in   Request
	}{
		"wajib kosong":     {menuoption.CodeRequired, req(top[0])},
		"melebihi batas":   {menuoption.CodeTooMany, req(pedas[0], pedas[1])},
		"pilihan asing":    {menuoption.CodeUnknown, req(pedas[0], uuid.New())},
		"bukan milik menu": {menuoption.CodeUnknown, Request{Lines: []LineIn{{ItemID: teh, Qty: "1", Options: top[:1]}}}},
	} {
		_, _, err := e.svc.Create(ctx, a, key(), c.in)
		t.Log(name)
		fieldErr(t, err, "lines.0.options", c.code)
	}

	in := req(top[0], pedas[1])
	q, err := e.svc.Quote(ctx, a, in)
	if err != nil || q.Subtotal != "76000.00" || q.Lines[0].UnitPrice != "30000.00" {
		t.Fatalf("quote: %v %+v", err, q)
	}
	k := key()
	s, _, err := e.svc.Create(ctx, a, k, in)
	if err != nil || s.Subtotal != "76000.00" || len(s.Lines[0].Options) != 2 || len(s.Lines[1].Options) != 0 {
		t.Fatalf("nota: %v %+v", err, s)
	}
	// Urutan pilihan berbeda = permintaan yang sama; isi berbeda dengan kunci sama ditolak.
	if _, replayed, err := e.svc.Create(ctx, a, k, req(pedas[1], top[0])); err != nil || !replayed {
		t.Fatalf("kirim ulang: replayed=%v %v", replayed, err)
	}
	if _, _, err := e.svc.Create(ctx, a, k, req(pedas[1])); err != ErrKeyMismatch {
		t.Fatalf("kunci sama isi beda: %v", err)
	}

	// Keju naik harga dan kelompoknya diarsipkan: nota lama tetap, dan editnya mempertahankan pilihan beserta harganya.
	e.exec(t, `UPDATE option_choices SET price = 9000 WHERE id = $1`, top[0])
	if err := opt.SetActive(ctx, a, topping, false); err != nil {
		t.Fatal(err)
	}
	ed := EditRequest{Request: in, Reason: "tambah qty"}
	ed.Lines = []LineIn{{ItemID: geprek, Qty: "3", Options: []uuid.UUID{pedas[1], top[0]}}, line(teh, "2")}
	ed.Payments = []PaymentIn{pay("cash", "106000")}
	_, ed.Approval = e.editor(t)
	r, _, err := e.svc.Edit(ctx, a, s.ID, key(), ed)
	if err != nil || r.Lines[0].UnitPrice != "30000.00" || len(r.Lines[0].Options) != 2 || r.Total != "106000.00" {
		t.Fatalf("edit: %v %+v", err, r)
	}
	// Nota baru tidak bisa memakai kelompok yang diarsipkan.
	_, _, err = e.svc.Create(ctx, a, key(), in)
	fieldErr(t, err, "lines.0.options", menuoption.CodeUnknown)

	// Nota offline: barang sudah diserahkan, jadi pilihan wajib yang kosong tidak menggagalkan sinkronisasi.
	off := req()
	off.Offline = true
	if _, _, err := e.svc.Create(ctx, a, key(), off); err != nil {
		t.Fatalf("offline: %v", err)
	}

	// Mode Restoran mati = kasir ritel: menu dijual biasa dan pilihan ditolak.
	e.exec(t, `UPDATE outlets SET fnb_enabled = false WHERE id = $1`, e.outlet)
	if s, _, err := e.svc.Create(ctx, a, key(), req()); err != nil || s.Subtotal != "66000.00" {
		t.Fatalf("ritel: %v %+v", err, s)
	}
	_, _, err = e.svc.Create(ctx, a, key(), req(pedas[0]))
	fieldErr(t, err, "lines.0.options", menuoption.CodeUnknown)
}
