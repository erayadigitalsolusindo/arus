package menuoption

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Selected = salinan satu pilihan pada baris nota (disimpan di sale_lines.options). Harganya sudah termasuk di harga satuan.
type Selected struct {
	GroupID uuid.UUID `json:"group_id"`
	Group   string    `json:"group"`
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Price   string    `json:"price"`
}

// Kode galat field lines.N.options.
const (
	CodeUnknown  = "OPTION_UNAVAILABLE" // pilihan tidak ada, sedang habis, atau bukan milik menu ini
	CodeRequired = "OPTION_REQUIRED"    // pilihan wajib belum lengkap
	CodeTooMany  = "OPTION_TOO_MANY"
)

// Resolve mencocokkan pilihan yang dikirim klien dengan kelompok milik menu, memeriksa batas jumlahnya, dan menjumlahkan
// selisih harganya. lenient (nota offline yang barangnya sudah diserahkan) melewatkan batas jumlah, tetapi pilihan
// asing tetap ditolak.
func Resolve(groups []Group, ids []uuid.UUID, lenient bool) ([]Selected, decimal.Decimal, string) {
	left := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		left[id] = true
	}
	out, sum := []Selected{}, decimal.Zero
	for _, g := range groups {
		n := 0
		for _, c := range g.Choices {
			if !left[c.ID] {
				continue
			}
			delete(left, c.ID)
			n++
			out = append(out, Selected{GroupID: g.ID, Group: g.Name, ID: c.ID, Name: c.Name, Price: c.Price})
			sum = sum.Add(decimal.RequireFromString(c.Price)) // selalu hasil StringFixed dari kolom numeric
		}
		if lenient {
			continue
		}
		if n < g.Min {
			return nil, decimal.Zero, CodeRequired
		}
		if n > g.Max {
			return nil, decimal.Zero, CodeTooMany
		}
	}
	if len(left) > 0 {
		return nil, decimal.Zero, CodeUnknown
	}
	return out, sum, ""
}

// Sum = jumlah selisih harga salinan pilihan.
func Sum(sel []Selected) decimal.Decimal {
	sum := decimal.Zero
	for _, s := range sel {
		sum = sum.Add(decimal.RequireFromString(s.Price)) // salinan ditulis server (hasil Resolve)
	}
	return sum
}

// Signature = penanda isi pilihan tanpa memandang urutan; kosong = tanpa pilihan.
func Signature(ids []uuid.UUID) string {
	s := make([]string, 0, len(ids))
	for _, id := range ids {
		s = append(s, id.String())
	}
	slices.Sort(s)
	return strings.Join(s, ",")
}

// Parse membaca salinan pilihan dari kolom sale_lines.options.
func Parse(raw []byte) []Selected {
	out := []Selected{}
	_ = json.Unmarshal(raw, &out) // isi selalu ditulis server; kolom dijaga CHECK array
	return out
}

// IDs mengambil id pilihan.
func IDs(sel []Selected) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(sel))
	for _, s := range sel {
		out = append(out, s.ID)
	}
	return out
}
