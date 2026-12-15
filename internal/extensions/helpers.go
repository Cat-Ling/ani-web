// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package extensions

import (
	"encoding/base64"
	"errors"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var (
	htmlTagRe      = regexp.MustCompile(`<[^>]+>`)
	packedHeaderRe = regexp.MustCompile(`eval\(function\([^)]*\)\{[\s\S]*?\}\(\s*'((?:\\'|[^'])*)'\s*,\s*(\d+)\s*,\s*(\d+)\s*,\s*'((?:\\'|[^'])*)'\.split\('\|'\)`)
	wordTokenRe    = regexp.MustCompile(`\b[0-9a-zA-Z]+\b`)
	unicodeEscRe   = regexp.MustCompile(`\\u([0-9a-fA-F]{4})`)
)

// EncodeShowRef encodes raw show IDs containing path-unsafe characters so they
// traverse single-segment ServeMux wildcards intact.
func EncodeShowRef(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.ContainsAny(s, "/:?&# \t\r\n") {
		return "b64~" + base64.RawURLEncoding.EncodeToString([]byte(s))
	}
	return s
}

// DecodeShowRef restores an encoded show reference produced by EncodeShowRef.
func DecodeShowRef(encoded string) string {
	s := strings.TrimSpace(encoded)
	if strings.HasPrefix(s, "b64~") {
		if dec, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, "b64~")); err == nil {
			return string(dec)
		}
	}
	return s
}

// ROT13 applies the symmetric Caesar-13 substitution cipher over ASCII letters.
func ROT13(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z':
			b.WriteByte('a' + (c-'a'+13)%26)
		case c >= 'A' && c <= 'Z':
			b.WriteByte('A' + (c-'A'+13)%26)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// DecodeBase64Flexible decodes standard or URL-safe base64 with optional padding.
func DecodeBase64Flexible(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	s = strings.NewReplacer("\n", "", "\r", "", " ", "").Replace(s)
	if s == "" {
		return "", nil
	}
	if mod := len(s) % 4; mod != 0 {
		s += strings.Repeat("=", 4-mod)
	}
	if out, err := base64.StdEncoding.DecodeString(s); err == nil {
		return string(out), nil
	}
	out, err := base64.URLEncoding.DecodeString(s)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// StripHTML removes HTML tags, decodes entities, and normalizes whitespace.
func StripHTML(s string) string {
	if s == "" {
		return ""
	}
	noTags := htmlTagRe.ReplaceAllString(s, " ")
	decoded := html.UnescapeString(noTags)
	return strings.Join(strings.Fields(decoded), " ")
}

// ResolveURL resolves ref relative to base, returning ref unchanged on failure.
func ResolveURL(base, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	if strings.HasPrefix(ref, "//") {
		return "https:" + ref
	}
	b, err := url.Parse(base)
	if err != nil {
		return ref
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return b.ResolveReference(u).String()
}

// ValidateAllowedHost validates that rawURL is an http(s) URL whose hostname
// matches one of the allowedHosts (exact match or subdomain).
func ValidateAllowedHost(rawURL string, allowedHosts ...string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("disallowed url scheme")
	}
	host := strings.TrimRight(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return errors.New("missing url host")
	}
	for _, allowed := range allowedHosts {
		a := strings.TrimRight(strings.ToLower(strings.TrimSpace(allowed)), ".")
		if a == "" {
			continue
		}
		if host == a || strings.HasSuffix(host, "."+a) {
			return nil
		}
	}
	return errors.New("disallowed upstream host")
}
// OriginFromURL returns scheme://host for a URL string.
func OriginFromURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// UnpackDeanEdwards reverses Dean Edwards p,a,c,k,e,d JavaScript obfuscation.
func UnpackDeanEdwards(script string) (string, bool) {
	m := packedHeaderRe.FindStringSubmatch(script)
	if len(m) != 5 {
		return "", false
	}
	payload := strings.ReplaceAll(m[1], `\'`, `'`)
	base, err1 := strconv.Atoi(m[2])
	count, err2 := strconv.Atoi(m[3])
	if err1 != nil || err2 != nil || base < 2 || base > 62 || count < 0 {
		return "", false
	}
	dict := strings.Split(strings.ReplaceAll(m[4], `\'`, `'`), "|")
	if count > len(dict) {
		count = len(dict)
	}
	if count > 65536 {
		return "", false
	}

	lookup := make(map[string]string, count)
	for c := count - 1; c >= 0; c-- {
		if dict[c] != "" {
			lookup[encodeRadix(c, base)] = dict[c]
		}
	}

	unpacked := wordTokenRe.ReplaceAllStringFunc(payload, func(tok string) string {
		if rep, ok := lookup[tok]; ok {
			return rep
		}
		return tok
	})
	unpacked = unicodeEscRe.ReplaceAllStringFunc(unpacked, func(seq string) string {
		code, err := strconv.ParseInt(seq[2:], 16, 32)
		if err != nil {
			return seq
		}
		return string(rune(code))
	})
	return unpacked, true
}

func encodeRadix(c, a int) string {
	prefix := ""
	if c >= a {
		prefix = encodeRadix(c/a, a)
	}
	rem := c % a
	if rem > 35 {
		return prefix + string(rune(rem+29))
	}
	return prefix + strconv.FormatInt(int64(rem), 36)
}
