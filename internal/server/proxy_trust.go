// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// cloudflareCIDRs lists Cloudflare's published edge IP ranges for validating
// CF-Connecting-IP when Config.BehindCloudflare is enabled.
var cloudflareCIDRs = []string{
	"173.245.48.0/20",
	"103.21.244.0/22",
	"103.22.200.0/22",
	"103.31.4.0/22",
	"141.101.64.0/18",
	"108.162.192.0/18",
	"190.93.240.0/20",
	"188.114.96.0/20",
	"197.234.240.0/22",
	"198.41.128.0/17",
	"162.158.0.0/15",
	"104.16.0.0/13",
	"104.24.0.0/14",
	"172.64.0.0/13",
	"131.0.72.0/22",
	"2400:cb00::/32",
	"2606:4700::/32",
	"2803:f800::/32",
	"2405:b500::/32",
	"2405:8100::/32",
	"2a06:98c0::/29",
	"2c0f:f248::/32",
}

func buildTrustedProxyPrefixes(entries []string, behindCF bool, logger *slog.Logger) []netip.Prefix {
	raw := make([]string, 0, len(entries)+len(cloudflareCIDRs)+2)
	raw = append(raw, entries...)
	if len(entries) == 0 || behindCF {
		raw = append(raw, "127.0.0.1/32", "::1/128")
	}
	if behindCF {
		raw = append(raw, cloudflareCIDRs...)
	}
	return parseProxyPrefixes(raw, logger)
}

func buildCloudflareProxyPrefixes(entries []string, behindCF bool, logger *slog.Logger) []netip.Prefix {
	if !behindCF {
		return nil
	}
	raw := make([]string, 0, len(entries)+len(cloudflareCIDRs))
	raw = append(raw, entries...)
	raw = append(raw, cloudflareCIDRs...)
	return parseProxyPrefixes(raw, logger)
}

func parseProxyPrefixes(raw []string, logger *slog.Logger) []netip.Prefix {
	seen := make(map[netip.Prefix]struct{}, len(raw))
	out := make([]netip.Prefix, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		var pfx netip.Prefix
		if strings.Contains(item, "/") {
			parsed, err := netip.ParsePrefix(item)
			if err != nil {
				if logger != nil {
					logger.Warn("ignoring invalid trusted proxy CIDR", "entry", item, "err", err)
				}
				continue
			}
			pfx = parsed.Masked()
		} else {
			addr, err := netip.ParseAddr(item)
			if err != nil {
				if logger != nil {
					logger.Warn("ignoring invalid trusted proxy IP", "entry", item, "err", err)
				}
				continue
			}
			addr = addr.Unmap()
			pfx = netip.PrefixFrom(addr, addr.BitLen())
		}
		if _, dup := seen[pfx]; !dup {
			seen[pfx] = struct{}{}
			out = append(out, pfx)
		}
	}
	return out
}

func parseRemoteAddr(r *http.Request) (netip.Addr, string) {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, host
	}
	return addr.Unmap(), addr.Unmap().String()
}

func addrInPrefixes(addr netip.Addr, pfxs []netip.Prefix) bool {
	if !addr.IsValid() {
		return false
	}
	a := addr.Unmap()
	for _, p := range pfxs {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func (s *Server) isTrustedProxy(r *http.Request) bool {
	addr, _ := parseRemoteAddr(r)
	return addrInPrefixes(addr, s.trustedProxies)
}

// realClientIP resolves the true client IP, honoring forwarded headers only
// when the immediate TCP peer is a configured trusted proxy or Cloudflare edge.
func (s *Server) realClientIP(r *http.Request) string {
	peerAddr, peer := parseRemoteAddr(r)
	if !s.isTrustedProxy(r) {
		if peer == "" {
			return "unknown"
		}
		return peer
	}

	if s.cfg.BehindCloudflare && addrInPrefixes(peerAddr, s.cfTrustedProxies) {
		for _, hdr := range []string{"CF-Connecting-IP", "True-Client-IP"} {
			if raw := strings.TrimSpace(r.Header.Get(hdr)); raw != "" {
				if addr, err := netip.ParseAddr(strings.Trim(raw, "[]")); err == nil {
					return addr.Unmap().String()
				}
			}
		}
	}

	var xffEarliest string
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			cand := strings.Trim(strings.TrimSpace(parts[i]), "[]")
			addr, err := netip.ParseAddr(cand)
			if err != nil {
				continue
			}
			addr = addr.Unmap()
			if !addrInPrefixes(addr, s.trustedProxies) {
				return addr.String()
			}
		}
		for _, part := range parts {
			cand := strings.Trim(strings.TrimSpace(part), "[]")
			if addr, err := netip.ParseAddr(cand); err == nil {
				xffEarliest = addr.Unmap().String()
				break
			}
		}
	}

	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if addr, err := netip.ParseAddr(strings.Trim(xri, "[]")); err == nil {
			return addr.Unmap().String()
		}
	}
	if xffEarliest != "" {
		return xffEarliest
	}

	if peer == "" {
		return "unknown"
	}
	return peer
}

func (s *Server) effectiveScheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	if s.isTrustedProxy(r) {
		if cfv := strings.TrimSpace(r.Header.Get("CF-Visitor")); cfv != "" {
			var parsed struct {
				Scheme string `json:"scheme"`
			}
			if json.Unmarshal([]byte(cfv), &parsed) == nil && strings.EqualFold(parsed.Scheme, "https") {
				return "https"
			}
		}
		if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
			return "https"
		}
	}
	return "http"
}

func (s *Server) effectiveHost(r *http.Request) string {
	if s.isTrustedProxy(r) {
		if xfh := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); xfh != "" {
			parts := strings.Split(xfh, ",")
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.TrimSpace(parts[i])
				if cand != "" && !strings.ContainsAny(cand, "\r\n/\\@ ") {
					return cand
				}
			}
		}
	}
	return r.Host
}
