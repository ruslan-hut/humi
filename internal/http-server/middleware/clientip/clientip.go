// Package clientip resolves the client address, trusting forwarding headers
// only when the connection comes from a known proxy.
package clientip

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/go-chi/httprate"
)

type ctxKey int

const ipKey ctxKey = iota

// Resolver decides which address a request comes from.
type Resolver struct {
	trusted []netip.Prefix
}

// NewResolver trusts loopback plus the given proxies, each an IP or a CIDR.
func NewResolver(proxies []string) (*Resolver, error) {
	rs := &Resolver{}
	for _, p := range proxies {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !strings.Contains(p, "/") {
			addr, err := netip.ParseAddr(p)
			if err != nil {
				return nil, fmt.Errorf("trusted proxy %q: %w", p, err)
			}
			rs.trusted = append(rs.trusted, netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()))
			continue
		}
		prefix, err := netip.ParsePrefix(p)
		if err != nil {
			return nil, fmt.Errorf("trusted proxy %q: %w", p, err)
		}
		rs.trusted = append(rs.trusted, prefix.Masked())
	}
	return rs, nil
}

// Resolve returns the client IP. X-Real-IP, then the last X-Forwarded-For
// entry, are used only when the peer is a trusted proxy; otherwise the peer
// address itself.
func (rs *Resolver) Resolve(r *http.Request) string {
	peer := peerIP(r.RemoteAddr)
	if !rs.isTrusted(peer) {
		return peer
	}
	if ip, ok := parseIP(r.Header.Get("X-Real-IP")); ok {
		return ip
	}
	if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
		parts := strings.Split(xff[len(xff)-1], ",")
		if ip, ok := parseIP(parts[len(parts)-1]); ok {
			return ip
		}
	}
	return peer
}

// Middleware stores the resolved IP in the request context.
func (rs *Resolver) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), ipKey, rs.Resolve(r))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// From returns the IP stored by Middleware, or the peer address without it.
func From(r *http.Request) string {
	if ip, ok := r.Context().Value(ipKey).(string); ok {
		return ip
	}
	return peerIP(r.RemoteAddr)
}

// Key is an httprate key func over the resolved IP.
func Key(r *http.Request) (string, error) {
	return httprate.CanonicalizeIP(From(r)), nil
}

func (rs *Resolver) isTrusted(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	if addr.IsLoopback() {
		return true
	}
	for _, p := range rs.trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func peerIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}

func parseIP(s string) (string, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return "", false
	}
	return addr.Unmap().String(), true
}
