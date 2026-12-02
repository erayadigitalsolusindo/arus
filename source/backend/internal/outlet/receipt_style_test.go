package outlet

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestValidateStyle(t *testing.T) {
	s, f := validateStyle(ReceiptStyle{})
	if f != nil || len(s.Blocks) != 7 || s.TitleSize != 2 || s.Rule != "dash" || s.ItemStyle != "two" || s.Align != "center" || s.LogoPct != 60 {
		t.Fatalf("bawaan: %+v %v", s, f)
	}
	if s, f := validateStyle(ReceiptStyle{Blocks: []string{}}); f != nil || len(s.Blocks) != 0 {
		t.Errorf("semua blok disembunyikan harus diterima: %+v %v", s, f)
	}
	for name, in := range map[string]ReceiptStyle{
		"blok palsu":    {Blocks: []string{"items", "hack"}},
		"blok ganda":    {Blocks: []string{"items", "items"}},
		"ukuran judul":  {TitleSize: 3},
		"ukuran total":  {TotalSize: -1},
		"garis":         {Rule: "wave"},
		"gaya barang":   {ItemStyle: "three"},
		"rata":          {Align: "right"},
		"logo terlalu":  {LogoPct: 101},
		"logo terlalu2": {LogoPct: 10},
	} {
		if _, f := validateStyle(in); f == nil {
			t.Errorf("%s: seharusnya ditolak", name)
		}
	}
}

func TestValidateLogo(t *testing.T) {
	bits := func(w, h int) string {
		return strings.Join([]string{strconv.Itoa(w), "x", strconv.Itoa(h), ":", base64.StdEncoding.EncodeToString(make([]byte, w/8*h))}, "")
	}
	for _, ok := range []string{"", bits(8, 1), bits(384, 120), bits(576, 300)} {
		if f := validateLogo(ok); f != nil {
			t.Errorf("%.20q seharusnya valid: %v", ok, f)
		}
	}
	bad := []string{
		bits(7, 1), bits(584, 10), bits(384, 301), "384x10:AAAA", "abc",
		"8x1:" + base64.StdEncoding.EncodeToString([]byte{0, 0}), // jumlah byte tak cocok
	}
	for _, b := range bad {
		if f := validateLogo(b); f == nil {
			t.Errorf("%.20q seharusnya ditolak", b)
		}
	}
}

func TestReceiptDesignRoundTrip(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	d, err := e.svc.ReceiptDesign(ctx, e.owner, e.first)
	if err != nil || d.Logo != "" || len(d.Style.Blocks) != 7 || d.Style.Rule != "dash" {
		t.Fatalf("bawaan outlet baru: %+v %v", d, err)
	}
	logo := "16x2:" + base64.StdEncoding.EncodeToString([]byte{0xff, 0x00, 0x0f, 0xf0})
	in := ReceiptDesign{Style: ReceiptStyle{Blocks: []string{"items", "totals"}, TitleSize: 1, Rule: "equal", ItemStyle: "one", Align: "left", LogoPct: 40}, Logo: logo, Template: "{center}{store.name}\n{@items}"}
	if _, err := e.svc.SetReceiptDesign(ctx, e.owner, e.first, in); err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.ReceiptDesign(ctx, e.owner, e.first)
	if err != nil || got.Logo != logo || strings.Join(got.Style.Blocks, ",") != "items,totals" || got.Style.Rule != "equal" || got.Style.TotalSize != 2 || got.Template != in.Template {
		t.Fatalf("setelah simpan: %+v %v", got, err)
	}
	var fe FieldErrors
	if _, err := e.svc.SetReceiptDesign(ctx, e.owner, e.first, ReceiptDesign{Logo: "384x10:AAAA"}); !errors.As(err, &fe) || fe["logo"] == "" {
		t.Errorf("logo salah harus ditolak: %v", err)
	}
	if _, err := e.svc.SetReceiptDesign(ctx, e.owner, e.first, ReceiptDesign{Template: strings.Repeat("x", 4001)}); !errors.As(err, &fe) || fe["template"] != "TOO_LONG" {
		t.Errorf("template terlalu panjang harus ditolak: %v", err)
	}
	if _, err := e.svc.SetReceiptDesign(ctx, e.owner, uuid.New(), ReceiptDesign{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("outlet asing: err = %v, want ErrNotFound", err)
	}
}
