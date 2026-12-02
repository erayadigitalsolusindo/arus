package auth

import (
	"net/http/httptest"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		sign int
	}{
		{"1.0.3", "1.0.2", 1}, {"1.0.2", "1.0.3", -1}, {"1.0", "1.0.0", 0}, {"1.10.0", "1.9.9", 1},
		{"1.0.3+7", "1.0.3+8", -1}, {"1.0.3+9", "1.0.3", 0}, {"2.0.0+1", "1.9.9+99", 1},
	} {
		got := CompareVersions(c.a, c.b)
		if (got > 0) != (c.sign > 0) || (got < 0) != (c.sign < 0) {
			t.Errorf("CompareVersions(%q,%q)=%d, want sign %d", c.a, c.b, got, c.sign)
		}
	}
}

func TestDeviceOf(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set(HeaderDeviceID, "0b8f2a6e-1111-4222-8333-444455556666")
	r.Header.Set(HeaderDeviceModel, "Samsung\x00 A15")
	r.Header.Set(HeaderAppVersion, "1.0.3+7")
	d := deviceOf(r)
	if d.ID == "" || d.Build != 7 || d.Version != "1.0.3+7" || d.Model != "Samsung A15" {
		t.Fatalf("deviceOf = %+v", d)
	}
	r.Header.Set(HeaderDeviceID, "short")
	if deviceOf(r).ID != "" {
		t.Fatal("ID pendek harus ditolak")
	}
}
