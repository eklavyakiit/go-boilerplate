package middleware

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.1.2.3:8443"
	r.Header.Set("X-Forwarded-For", "192.0.2.5, 198.51.100.5, 10.1.2.4")
	if got := clientIP(r, nil); got != "10.1.2.3" {
		t.Fatalf("trusted arbitrary forwarded header: %s", got)
	}
	trusted := []netip.Prefix{netip.MustParsePrefix("10.1.2.0/24")}
	if got := clientIP(r, trusted); got != "198.51.100.5" {
		t.Fatalf("forwarded chain: %s", got)
	}
}
