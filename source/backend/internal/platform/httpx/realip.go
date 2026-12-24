package httpx

import (
	"net"
	"net/http"
	"strings"
)

// RealIP mengganti RemoteAddr dengan IP klien dari header reverse proxy. Hanya dipasang bila TRUST_PROXY=true.
// Berbeda dari chi middleware.RealIP, `True-Client-IP` TIDAK dipercaya: nginx/Caddy tidak menimpanya, sehingga klien
// bisa memalsukannya per request dan melewati rate limit per-IP. X-Real-IP (wajib ditimpa proxy) didahulukan, lalu
// X-Forwarded-For PALING KANAN: hanya entri itu yang ditulis proxy terdekat, entri di kirinya bisa dikirim klien sendiri.
func RealIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ip := forwardedIP(r); ip != "" {
			r.RemoteAddr = ip
		}
		next.ServeHTTP(w, r)
	})
}

func forwardedIP(r *http.Request) string {
	ip := r.Header.Get("X-Real-IP")
	if ip == "" {
		xff := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
		ip = xff[strings.LastIndex(xff, ",")+1:]
	}
	ip = strings.TrimSpace(ip)
	if net.ParseIP(ip) == nil {
		return ""
	}
	return ip
}
