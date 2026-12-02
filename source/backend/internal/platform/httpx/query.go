package httpx

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// MaxOffset membatasi ?offset= pada daftar berhalaman: nilai di luar rentang int32 membuat query gagal (500), dan offset
// sebesar itu tidak punya arti bagi pengguna. Daftar besar memakai kursor keyset, bukan offset.
const MaxOffset = 1_000_000

// OffsetParam membaca ?offset=: tak sah atau negatif = 0, dan dibatasi MaxOffset.
func OffsetParam(qs url.Values) int {
	n, err := strconv.Atoi(qs.Get("offset"))
	if err != nil || n < 0 {
		return 0
	}
	return min(n, MaxOffset)
}

// RejectNULQuery menolak (400) query string yang memuat byte NUL: Postgres tidak menerimanya dalam teks, sehingga
// pencarian (?q=%00) berakhir 500 di tiap daftar. Satu penjaga di router menggantikan penyaringan di tiap handler.
func RejectNULQuery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.RawQuery; strings.Contains(q, "%00") || strings.IndexByte(q, 0) >= 0 {
			Error(w, http.StatusBadRequest, "BAD_REQUEST", "Parameter tidak valid.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
