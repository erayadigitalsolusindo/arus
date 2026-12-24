package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRealIPIgnoresSpoofedHeaders(t *testing.T) {
	cases := []struct {
		name    string
		headers map[string]string
		want    string
	}{
		{"true-client-ip dipalsukan", map[string]string{"True-Client-IP": "6.6.6.6"}, "192.0.2.1"},
		{"true-client-ip tidak mengalahkan x-real-ip", map[string]string{"True-Client-IP": "6.6.6.6", "X-Real-IP": "203.0.113.7"}, "203.0.113.7"},
		{"x-real-ip", map[string]string{"X-Real-IP": "203.0.113.7"}, "203.0.113.7"},
		{"xff tunggal bila tak ada x-real-ip", map[string]string{"X-Forwarded-For": "203.0.113.9"}, "203.0.113.9"},
		{"xff kiri dipalsukan klien, kanan ditulis proxy", map[string]string{"X-Forwarded-For": "6.6.6.6, 203.0.113.9"}, "203.0.113.9"},
		{"xff kanan bukan IP tidak jatuh ke entri kiri", map[string]string{"X-Forwarded-For": "6.6.6.6, bukan-ip"}, "192.0.2.1"},
		{"nilai bukan IP diabaikan", map[string]string{"X-Real-IP": "bukan-ip"}, "192.0.2.1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got string
			h := RealIP(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = ClientIP(r) }))
			req := httptest.NewRequest("GET", "/", nil)
			req.RemoteAddr = "192.0.2.1:1234"
			for k, v := range c.headers {
				req.Header.Set(k, v)
			}
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got != c.want {
				t.Fatalf("ClientIP = %q, want %q", got, c.want)
			}
		})
	}
}
