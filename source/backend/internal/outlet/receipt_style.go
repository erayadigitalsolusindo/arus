package outlet

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	"aciraba/internal/platform/db"
)

// Desain struk per outlet. Font tetap bawaan printer; yang diatur hanya urutan/blok, ukuran, garis, gaya baris
// barang, rata teks, dan logo. Klien (web/mobile) menata struk dari data ini, server hanya menyimpan + memvalidasi.
type ReceiptStyle struct {
	// Blocks = urutan blok yang dicetak (blok yang tidak ada = disembunyikan).
	Blocks    []string `json:"blocks"`
	TitleSize int      `json:"title_size"` // 1 | 2 (nama toko)
	TotalSize int      `json:"total_size"` // 1 | 2 (baris TOTAL)
	Rule      string   `json:"rule"`       // dash | equal | dot | none
	ItemStyle string   `json:"item_style"` // two | one
	Align     string   `json:"align"`      // center | left (blok toko)
	LogoPct   int      `json:"logo_pct"`   // 20..100 persen lebar kertas
}

// ReceiptDesign = gaya + logo, bentuk baca/tulis endpoint.
type ReceiptDesign struct {
	Style ReceiptStyle `json:"style"`
	// Logo = "LEBARxTINGGI:base64(bit, 1 = hitam, baris dibulatkan ke 8 titik)"; kosong = tanpa logo.
	Logo string `json:"logo"`
	// Template = template struk bertag (ditafsirkan klien); kosong = pakai desain blok di Style.
	Template string `json:"template"`
}

var styleBlocks = map[string]bool{"logo": true, "store": true, "info": true, "items": true, "totals": true, "payments": true, "footer": true}

var logoRe = regexp.MustCompile(`^(\d{1,3})x(\d{1,3}):([A-Za-z0-9+/]+={0,2})$`)

const (
	maxLogoWidth  = 576 // titik kertas 80 mm
	maxLogoHeight = 300
	maxTemplate   = 4000
)

func oneOf(v string, ok ...string) bool {
	for _, o := range ok {
		if v == o {
			return true
		}
	}
	return false
}

// validateStyle memeriksa gaya; nilai kosong/nol diisi bawaan agar JSON tersimpan selalu lengkap.
func validateStyle(s ReceiptStyle) (ReceiptStyle, FieldErrors) {
	f := FieldErrors{}
	if s.Blocks == nil {
		s.Blocks = []string{"logo", "store", "info", "items", "totals", "payments", "footer"}
	}
	seen := map[string]bool{}
	for _, b := range s.Blocks {
		if !styleBlocks[b] || seen[b] {
			f["blocks"] = "INVALID"
			break
		}
		seen[b] = true
	}
	if s.TitleSize == 0 {
		s.TitleSize = 2
	}
	if s.TotalSize == 0 {
		s.TotalSize = 2
	}
	if s.Rule == "" {
		s.Rule = "dash"
	}
	if s.ItemStyle == "" {
		s.ItemStyle = "two"
	}
	if s.Align == "" {
		s.Align = "center"
	}
	if s.LogoPct == 0 {
		s.LogoPct = 60
	}
	if s.TitleSize < 1 || s.TitleSize > 2 {
		f["title_size"] = "INVALID"
	}
	if s.TotalSize < 1 || s.TotalSize > 2 {
		f["total_size"] = "INVALID"
	}
	if !oneOf(s.Rule, "dash", "equal", "dot", "none") {
		f["rule"] = "INVALID"
	}
	if !oneOf(s.ItemStyle, "two", "one") {
		f["item_style"] = "INVALID"
	}
	if !oneOf(s.Align, "center", "left") {
		f["align"] = "INVALID"
	}
	if s.LogoPct < 20 || s.LogoPct > 100 {
		f["logo_pct"] = "INVALID"
	}
	if len(f) > 0 {
		return s, f
	}
	return s, nil
}

// validateLogo: kosong boleh; selain itu lebar kelipatan 8 (≤576), tinggi ≤300, dan jumlah byte sesuai ukuran.
func validateLogo(logo string) FieldErrors {
	if logo == "" {
		return nil
	}
	m := logoRe.FindStringSubmatch(logo)
	if m == nil {
		return FieldErrors{"logo": "INVALID"}
	}
	w, _ := strconv.Atoi(m[1])
	h, _ := strconv.Atoi(m[2])
	raw, err := base64.StdEncoding.DecodeString(m[3])
	if err != nil || w < 8 || w > maxLogoWidth || w%8 != 0 || h < 1 || h > maxLogoHeight || len(raw) != w/8*h {
		return FieldErrors{"logo": "INVALID"}
	}
	return nil
}

func validateTemplate(tpl string) FieldErrors {
	if utf8.RuneCountInString(tpl) > maxTemplate {
		return FieldErrors{"template": "TOO_LONG"}
	}
	if strings.ContainsRune(tpl, 0) {
		return FieldErrors{"template": "INVALID"}
	}
	return nil
}

func (s *Service) ReceiptDesign(ctx context.Context, a authz.Actor, id uuid.UUID) (ReceiptDesign, error) {
	var raw []byte
	var d ReceiptDesign
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		if !a.Perms.All && !a.Outlets[id] {
			return ErrNotAccessible
		}
		return tx.QueryRow(ctx, `SELECT receipt_style, receipt_logo, receipt_template FROM outlets WHERE tenant_id = $1 AND id = $2`, a.TenantID, id).Scan(&raw, &d.Logo, &d.Template)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	_ = json.Unmarshal(raw, &d.Style) // {} → nilai nol; diisi bawaan di bawah
	d.Style, _ = validateStyle(d.Style)
	return d, nil
}

func (s *Service) SetReceiptDesign(ctx context.Context, a authz.Actor, id uuid.UUID, d ReceiptDesign) (ReceiptDesign, error) {
	style, f := validateStyle(d.Style)
	if lf := validateLogo(d.Logo); lf != nil {
		if f == nil {
			f = FieldErrors{}
		}
		f["logo"] = lf["logo"]
	}
	if tf := validateTemplate(d.Template); tf != nil {
		if f == nil {
			f = FieldErrors{}
		}
		f["template"] = tf["template"]
	}
	if f != nil {
		return d, f
	}
	raw, _ := json.Marshal(style)
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		if !a.Perms.All && !a.Outlets[id] {
			return ErrNotAccessible
		}
		tag, err := tx.Exec(ctx, `UPDATE outlets SET receipt_style = $3, receipt_logo = $4, receipt_template = $5 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, raw, d.Logo, d.Template)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrNotFound
		}
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{
			Action: audit.ActionOutletUpdate, Entity: audit.EntityOutlet, EntityID: id.String(),
			Details: map[string]any{"receipt_style": style, "logo": d.Logo != "", "template": d.Template != ""},
		})
	})
	return ReceiptDesign{Style: style, Logo: d.Logo, Template: d.Template}, err
}
