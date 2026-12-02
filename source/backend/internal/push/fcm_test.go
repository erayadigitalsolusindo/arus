package push

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/shopspring/decimal"
)

func testServiceAccountJSON(t *testing.T, tokenURI string) []byte {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	b, _ := json.Marshal(map[string]string{"client_email": "svc@proj.iam.gserviceaccount.com", "private_key": string(pemKey), "token_uri": tokenURI})
	return b
}

// TestFCMSend: access token ditukar sekali lalu dipakai ulang; pesan memuat notifikasi + data; token mati dilaporkan ErrTokenGone.
func TestFCMSend(t *testing.T) {
	var tokenCalls atomic.Int32
	status := http.StatusOK
	var lastBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			tokenCalls.Add(1)
			if r.FormValue("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || strings.Count(r.FormValue("assertion"), ".") != 2 {
				http.Error(w, "{}", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at-1", "expires_in": 3600})
		case "/send":
			if r.Header.Get("Authorization") != "Bearer at-1" {
				http.Error(w, "{}", http.StatusUnauthorized)
				return
			}
			_ = json.NewDecoder(r.Body).Decode(&lastBody)
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":{"message":"The registration token is not a valid FCM registration token"}}`))
		}
	}))
	defer srv.Close()

	f, err := newFCM("proj", testServiceAccountJSON(t, srv.URL+"/token"))
	if err != nil {
		t.Fatal(err)
	}
	f.sendURL = srv.URL + "/send"
	ctx := context.Background()
	m := Message{Title: "Lunas", Body: "Rp 10.037", Data: map[string]string{"type": "era_paid"}}

	if err := f.Send(ctx, "tok-1", m); err != nil {
		t.Fatalf("kirim: %v", err)
	}
	if err := f.Send(ctx, "tok-1", m); err != nil || tokenCalls.Load() != 1 {
		t.Fatalf("access token harus dipakai ulang: %v, %d kali", err, tokenCalls.Load())
	}
	msg := lastBody["message"].(map[string]any)
	if msg["token"] != "tok-1" || msg["notification"].(map[string]any)["title"] != "Lunas" || msg["data"].(map[string]any)["type"] != "era_paid" {
		t.Fatalf("isi pesan: %+v", msg)
	}

	status = http.StatusNotFound
	if err := f.Send(ctx, "tok-mati", m); !errors.Is(err, ErrTokenGone) {
		t.Fatalf("404 harus ErrTokenGone: %v", err)
	}
	status = http.StatusBadRequest
	if err := f.Send(ctx, "tok-rusak", m); !errors.Is(err, ErrTokenGone) {
		t.Fatalf("token rusak harus ErrTokenGone: %v", err)
	}
	status = http.StatusInternalServerError
	if err := f.Send(ctx, "tok-1", m); err == nil || errors.Is(err, ErrTokenGone) {
		t.Fatalf("galat server bukan ErrTokenGone: %v", err)
	}
}

func TestNewFCMDisabledAndInvalid(t *testing.T) {
	if f, err := NewFCM("", ""); f != nil || err != nil {
		t.Fatalf("kosong = mati: %v %v", f, err)
	}
	if _, err := newFCM("proj", []byte(`{"client_email":"x","private_key":"bukan pem"}`)); err == nil {
		t.Fatal("kunci rusak harus ditolak")
	}
}

func TestRupiah(t *testing.T) {
	for in, want := range map[string]string{"10037": "10.037", "999": "999", "1000": "1.000", "1234567.00": "1.234.567", "0": "0"} {
		if got := rupiah(decimal.RequireFromString(in)); got != want {
			t.Errorf("rupiah(%s) = %q, ingin %q", in, got, want)
		}
	}
}
