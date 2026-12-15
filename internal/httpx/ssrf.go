// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package httpx

import (
	"bytes"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("255.255.255.255/32"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("fec0::/10"),
}

// IsBlockedIP reports whether ip belongs to loopback, private, link-local,
// multicast, unspecified, CGNAT, NAT64, benchmarking, or reserved ranges.
func IsBlockedIP(ip netip.Addr) bool {
	if !ip.IsValid() {
		return true
	}
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// ValidatePublicURL verifies that raw is a public http or https URL whose host
// does not name localhost, .local/.internal domains, or blocked IP literals.
func ValidatePublicURL(raw string) error {
	if raw == "" {
		return errors.New("missing url parameter")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("malformed url")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("unsupported url scheme")
	}
	host := strings.TrimRight(strings.ToLower(u.Hostname()), ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return errors.New("disallowed upstream host")
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if IsBlockedIP(ip) {
			return errors.New("disallowed upstream ip address")
		}
	}
	return nil
}

// NewSafeTransport returns a pooled http.Transport that disables environment
// proxies and validates every resolved socket IP at dial time to prevent SSRF
// and DNS rebinding.
func NewSafeTransport() *http.Transport {
	tr := NewTransport()
	tr.Proxy = nil
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil {
				return err
			}
			if IsBlockedIP(ip) {
				return errors.New("disallowed resolved upstream ip address")
			}
			return nil
		},
	}
	tr.DialContext = dialer.DialContext
	return tr
}

// SafeCheckRedirect limits redirect hops to 10, validates each redirect target
// as a public HTTP(S) URL, and strips sensitive/custom headers when crossing origins.
func SafeCheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	if err := ValidatePublicURL(req.URL.String()); err != nil {
		return err
	}
	if len(via) > 0 && !SameOrigin(via[len(via)-1].URL, req.URL) {
		for k := range req.Header {
			if !isRedirectSafeHeader(k) {
				req.Header.Del(k)
			}
		}
	}
	return nil
}

// SameOrigin reports whether two URLs share scheme and host (case-insensitive).
func SameOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

func isRedirectSafeHeader(name string) bool {
	switch http.CanonicalHeaderKey(name) {
	case "Accept", "Accept-Encoding", "Accept-Language", "User-Agent":
		return true
	default:
		return false
	}
}

// BoundedBuffer writes up to Limit bytes into Buf and signals ErrTooLarge once exceeded.
type BoundedBuffer struct {
	Buf   bytes.Buffer
	Limit int
}

var ErrResponseTooLarge = errors.New("response exceeded size limit")

func (b *BoundedBuffer) Write(p []byte) (int, error) {
	if b.Limit > 0 && b.Buf.Len()+len(p) > b.Limit {
		rem := b.Limit - b.Buf.Len()
		if rem > 0 {
			b.Buf.Write(p[:rem])
		}
		return 0, ErrResponseTooLarge
	}
	return b.Buf.Write(p)
}
