package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestOffsetParamClamps(t *testing.T) {
	cases := map[string]int{
		"":                    0,
		"abc":                 0,
		"-5":                  0,
		"25":                  25,
		"999999999999":        MaxOffset,
		"1000000":             MaxOffset,
		"9223372036854775808": 0, // meluap int64: Atoi gagal
	}
	for in, want := range cases {
		if got := OffsetParam(url.Values{"offset": {in}}); got != want {
			t.Errorf("offset=%q: got %d, want %d", in, got, want)
		}
	}
}

func TestRejectNULQuery(t *testing.T) {
	h := RejectNULQuery(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for target, want := range map[string]int{
		"/x?q=halo":      http.StatusNoContent,
		"/x?q=%00":       http.StatusBadRequest,
		"/x?a=1&q=a%00b": http.StatusBadRequest,
		"/x?q=%2500":     http.StatusNoContent, // "%00" literal ter-escape, bukan NUL
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
		if rec.Code != want {
			t.Errorf("%s: status %d, want %d", target, rec.Code, want)
		}
	}
}
