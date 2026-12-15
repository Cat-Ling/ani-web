// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookieName    = "ani_web_session"
	oauthStateCookieName = "ani_web_oauth_state"
	sessionMaxAgeSec     = 30 * 24 * 3600
	oauthStateMaxAgeSec  = 600
	proxySigTTL          = 6 * time.Hour
)

type sessionPayload struct {
	AccessToken string `json:"t"`
	CSRFToken   string `json:"c"`
	UserID      int    `json:"uid,omitempty"`
	IssuedAt    int64  `json:"iat"`
}

func loadOrCreateSecret(stateDir, explicit string, logger *slog.Logger) []byte {
	if s := strings.TrimSpace(explicit); s != "" {
		sum := sha256.Sum256([]byte(s))
		return sum[:]
	}
	if strings.TrimSpace(stateDir) != "" {
		keyPath := filepath.Join(stateDir, "session.key")
		raw, err := os.ReadFile(keyPath)
		if err == nil {
			trimmed := strings.TrimSpace(string(raw))
			if b, decErr := hex.DecodeString(trimmed); decErr == nil && len(b) == 32 {
				return b
			}
			if logger != nil {
				logger.Warn("corrupt persisted session key; regenerating", "path", keyPath)
			}
		} else if !errors.Is(err, os.ErrNotExist) && logger != nil {
			logger.Warn("could not read session key; regenerating", "path", keyPath, "err", err)
		}
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			panic("crypto/rand unavailable: " + err.Error())
		}
		if mkErr := os.MkdirAll(stateDir, 0o700); mkErr != nil {
			if logger != nil {
				logger.Warn("could not create state dir for session key; sessions will reset on restart", "dir", stateDir, "err", mkErr)
			}
		} else if writeErr := os.WriteFile(keyPath, []byte(hex.EncodeToString(buf)+"\n"), 0o600); writeErr != nil {
			if logger != nil {
				logger.Warn("could not persist session key; sessions will reset on restart", "path", keyPath, "err", writeErr)
			}
		}
		return buf
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	return buf
}

func deriveSubkey(master []byte, label string) []byte {
	mac := hmac.New(sha256.New, master)
	mac.Write([]byte(label))
	return mac.Sum(nil)
}

func tokenDigest(val string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(val)))
	return hex.EncodeToString(sum[:])
}

func (s *Server) revokeSessionCookie(cookieVal string) {
	trimmed := strings.TrimSpace(cookieVal)
	if trimmed == "" || s.revokedSessions == nil {
		return
	}
	s.revokedSessions.Set(tokenDigest(trimmed), struct{}{}, sessionMaxAgeSec*time.Second)
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *Server) sealSession(p sessionPayload) (string, error) {
	plain, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(s.sessionEncKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, plain, nil)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

func (s *Server) unsealSession(cookieVal string) (sessionPayload, bool) {
	var out sessionPayload
	trimmed := strings.TrimSpace(cookieVal)
	if trimmed == "" {
		return out, false
	}
	if s.revokedSessions != nil {
		if _, revoked := s.revokedSessions.Get(tokenDigest(trimmed)); revoked {
			return out, false
		}
	}
	raw, err := base64.RawURLEncoding.DecodeString(trimmed)
	if err != nil {
		return out, false
	}
	block, err := aes.NewCipher(s.sessionEncKey)
	if err != nil {
		return out, false
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return out, false
	}
	ns := gcm.NonceSize()
	if len(raw) <= ns {
		return out, false
	}
	plain, err := gcm.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return out, false
	}
	if err := json.Unmarshal(plain, &out); err != nil {
		return out, false
	}
	if out.AccessToken == "" || out.CSRFToken == "" || out.IssuedAt <= 0 {
		return sessionPayload{}, false
	}
	if time.Now().Unix()-out.IssuedAt > sessionMaxAgeSec {
		return sessionPayload{}, false
	}
	return out, true
}

func (s *Server) isHTTPS(r *http.Request) bool {
	return s.effectiveScheme(r) == "https"
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, val string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    val,
		Path:     "/",
		MaxAge:   sessionMaxAgeSec,
		HttpOnly: true,
		Secure:   s.isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearCookie(w http.ResponseWriter, r *http.Request, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) extractAuthSessionFull(r *http.Request) (token, csrfToken string, userID int, fromCookie bool) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		if p, ok := s.unsealSession(c.Value); ok {
			return p.AccessToken, p.CSRFToken, p.UserID, true
		}
	}
	if tok := bearerToken(r); tok != "" {
		return tok, "", 0, false
	}
	return "", "", 0, false
}

func (s *Server) extractAuthSession(r *http.Request) (token, csrfToken string, fromCookie bool) {
	tok, csrf, _, fc := s.extractAuthSessionFull(r)
	return tok, csrf, fc
}

func (s *Server) requireSameOriginAndCSRF(w http.ResponseWriter, r *http.Request, expectedCSRF string, fromCookie bool) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}
	fetchSite := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))
	if strings.EqualFold(fetchSite, "cross-site") || (fromCookie && strings.EqualFold(fetchSite, "same-site")) {
		writeError(w, http.StatusForbidden, "cross-site request rejected")
		return false
	}
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		u, err := url.Parse(origin)
		effHost := s.effectiveHost(r)
		effScheme := s.effectiveScheme(r)
		if err != nil || !strings.EqualFold(u.Scheme, effScheme) || (!strings.EqualFold(u.Host, r.Host) && !strings.EqualFold(u.Host, effHost)) {
			writeError(w, http.StatusForbidden, "origin mismatch")
			return false
		}
	}
	if fromCookie {
		got := strings.TrimSpace(r.Header.Get("X-CSRF-Token"))
		if got == "" || expectedCSRF == "" || subtle.ConstantTimeCompare([]byte(got), []byte(expectedCSRF)) != 1 {
			writeError(w, http.StatusForbidden, "invalid or missing csrf token")
			return false
		}
	}
	return true
}

func (s *Server) signProxyURL(endpoint, target, referer, origin string) string {
	exp := strconv.FormatInt(time.Now().Add(proxySigTTL).Unix(), 10)
	sig := s.computeProxySig(endpoint, target, referer, origin, exp)
	v := url.Values{}
	v.Set("url", target)
	if referer != "" {
		v.Set("referer", referer)
	}
	if origin != "" {
		v.Set("origin", origin)
	}
	v.Set("exp", exp)
	v.Set("sig", sig)
	return endpoint + "?" + v.Encode()
}

func (s *Server) computeProxySig(endpoint, target, referer, origin, exp string) string {
	mac := hmac.New(sha256.New, s.proxySignKey)
	mac.Write([]byte(endpoint))
	mac.Write([]byte{0})
	mac.Write([]byte(target))
	mac.Write([]byte{0})
	mac.Write([]byte(referer))
	mac.Write([]byte{0})
	mac.Write([]byte(origin))
	mac.Write([]byte{0})
	mac.Write([]byte(exp))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) verifyProxySignature(r *http.Request, endpoint string) bool {
	q := r.URL.Query()
	target := strings.TrimSpace(q.Get("url"))
	referer := strings.TrimSpace(q.Get("referer"))
	origin := strings.TrimSpace(q.Get("origin"))
	expStr := strings.TrimSpace(q.Get("exp"))
	sigStr := strings.TrimSpace(q.Get("sig"))
	if expStr == "" || sigStr == "" {
		return false
	}
	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || expUnix < time.Now().Unix() {
		return false
	}
	expected := s.computeProxySig(endpoint, target, referer, origin, expStr)
	gotBytes, err1 := base64.RawURLEncoding.DecodeString(sigStr)
	expBytes, err2 := base64.RawURLEncoding.DecodeString(expected)
	if err1 != nil || err2 != nil {
		return false
	}
	return hmac.Equal(gotBytes, expBytes)
}

// ipRateLimiter implements a lightweight per-IP token bucket limiter.
type ipRateLimiter struct {
	mu          sync.Mutex
	rate        float64
	burst       float64
	buckets     map[string]*tokenBucket
	lastCleanup time.Time
}

type tokenBucket struct {
	tokens   float64
	lastSeen time.Time
}

func newIPRateLimiter(ratePerSec, burst float64) *ipRateLimiter {
	return &ipRateLimiter{
		rate:        ratePerSec,
		burst:       burst,
		buckets:     make(map[string]*tokenBucket),
		lastCleanup: time.Now(),
	}
}

const maxRateLimiterBuckets = 50000

func normalizeRateLimitKey(ip string) string {
	trimmed := strings.Trim(strings.TrimSpace(ip), "[]")
	addr, err := netip.ParseAddr(trimmed)
	if err != nil {
		if trimmed == "" {
			return "unknown"
		}
		return trimmed
	}
	addr = addr.Unmap()
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}

func (l *ipRateLimiter) allow(ip string) bool {
	key := normalizeRateLimitKey(ip)
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastCleanup) > 2*time.Minute || len(l.buckets) >= maxRateLimiterBuckets {
		for k, b := range l.buckets {
			if now.Sub(b.lastSeen) > 5*time.Minute {
				delete(l.buckets, k)
			}
		}
		l.lastCleanup = now
	}

	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= maxRateLimiterBuckets {
			var oldestKey string
			var oldestSeen time.Time
			for k, item := range l.buckets {
				if oldestKey == "" || item.lastSeen.Before(oldestSeen) {
					oldestKey = k
					oldestSeen = item.lastSeen
				}
			}
			if oldestKey != "" {
				delete(l.buckets, oldestKey)
			}
		}
		l.buckets[key] = &tokenBucket{tokens: l.burst - 1, lastSeen: now}
		return true
	}
	elapsed := now.Sub(b.lastSeen).Seconds()
	b.lastSeen = now
	b.tokens += elapsed * l.rate
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens -= 1
	return true
}

func isMaxBytesErr(err error) bool {
	var mbe *http.MaxBytesError
	return errors.As(err, &mbe)
}

var errUnauthorized = errors.New("unauthorized")
