package clientip

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/httprate"
)

func TestResolve(t *testing.T) {
	rs, err := NewResolver([]string{"10.1.0.0/16", "192.0.2.7"})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		remote string
		xrip   string
		xff    []string
		want   string
	}{
		{"direct, no headers", "203.0.113.5:4000", "", nil, "203.0.113.5"},
		{"spoofed xff from non-proxy ignored", "203.0.113.5:4000", "", []string{"1.2.3.4"}, "203.0.113.5"},
		{"spoofed x-real-ip from non-proxy ignored", "203.0.113.5:4000", "1.2.3.4", nil, "203.0.113.5"},
		{"loopback v4 takes x-real-ip", "127.0.0.1:5000", "198.51.100.9", nil, "198.51.100.9"},
		{"loopback v6 takes x-real-ip", "[::1]:5000", "198.51.100.9", nil, "198.51.100.9"},
		{"x-real-ip wins over client xff", "127.0.0.1:5000", "198.51.100.9", []string{"1.2.3.4"}, "198.51.100.9"},
		{"loopback takes last xff entry", "127.0.0.1:5000", "", []string{"1.2.3.4, 198.51.100.9"}, "198.51.100.9"},
		{"last xff header line wins", "127.0.0.1:5000", "", []string{"1.2.3.4", "5.6.7.8, 198.51.100.9"}, "198.51.100.9"},
		{"configured cidr is trusted", "10.1.4.4:80", "198.51.100.9", nil, "198.51.100.9"},
		{"configured ip is trusted", "192.0.2.7:80", "198.51.100.9", nil, "198.51.100.9"},
		{"outside configured cidr", "10.2.0.1:80", "198.51.100.9", nil, "10.2.0.1"},
		{"garbage header falls back to peer", "127.0.0.1:5000", "not-an-ip", []string{"also, bad"}, "127.0.0.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remote
			if tt.xrip != "" {
				r.Header.Set("X-Real-IP", tt.xrip)
			}
			for _, v := range tt.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			if got := rs.Resolve(r); got != tt.want {
				t.Errorf("Resolve() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewResolverRejectsBadProxy(t *testing.T) {
	for _, p := range []string{"nope", "10.0.0.0/99"} {
		if _, err := NewResolver([]string{p}); err == nil {
			t.Errorf("NewResolver(%q) accepted", p)
		}
	}
}

func TestRateLimitNotBypassedByXFF(t *testing.T) {
	const limit = 3

	tests := []struct {
		name   string
		remote string
		xrip   string
	}{
		{"direct client rotating xff", "203.0.113.5:4000", ""},
		{"behind nginx, client rotating xff", "127.0.0.1:5000", "198.51.100.9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rs, err := NewResolver(nil)
			if err != nil {
				t.Fatal(err)
			}
			ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
			h := rs.Middleware(httprate.LimitBy(limit, time.Minute, Key)(ok))

			for i := range limit + 2 {
				r := httptest.NewRequest(http.MethodPost, "/", nil)
				r.RemoteAddr = tt.remote
				if tt.xrip != "" {
					r.Header.Set("X-Real-IP", tt.xrip)
				}
				r.Header.Set("X-Forwarded-For", fmt.Sprintf("10.9.%d.%d", i, i))
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)

				want := http.StatusOK
				if i >= limit {
					want = http.StatusTooManyRequests
				}
				if w.Code != want {
					t.Fatalf("request %d: status %d, want %d", i, w.Code, want)
				}
			}
		})
	}
}
