// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math/bits"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	powCookieName    = "ani_web_clearance"
	powChallengeTTL  = 5 * time.Minute
	powClearanceTTL  = 30 * time.Minute
	maxPoWNonceBytes = 128
)

type powChallenge struct {
	Challenge  string `json:"challenge"`
	Difficulty int    `json:"difficulty"`
	Expires    int64  `json:"expires"`
	Sig        string `json:"sig"`
}

func (s *Server) clientBindingHash(r *http.Request) string {
	ip := s.realClientIP(r)
	ua := strings.TrimSpace(r.UserAgent())
	sum := sha256.Sum256([]byte(ip + "|" + ua))
	return hex.EncodeToString(sum[:16])
}

func (s *Server) issuePowChallenge(r *http.Request) (powChallenge, error) {
	diff := s.effectivePowDifficulty()
	ch, err := randomHex(16)
	if err != nil {
		return powChallenge{}, err
	}
	exp := time.Now().Add(powChallengeTTL).Unix()
	binding := s.clientBindingHash(r)
	sig := s.signPowChallenge(ch, diff, exp, binding)
	return powChallenge{
		Challenge:  ch,
		Difficulty: diff,
		Expires:    exp,
		Sig:        sig,
	}, nil
}

func (s *Server) effectivePowDifficulty() int {
	diff := s.cfg.PoWDifficulty
	if diff < 8 {
		return 8
	}
	if diff > 24 {
		return 24
	}
	return diff
}

func (s *Server) signPowChallenge(challenge string, diff int, exp int64, binding string) string {
	mac := hmac.New(sha256.New, s.powSignKey)
	mac.Write([]byte("pow-ch"))
	mac.Write([]byte{0})
	mac.Write([]byte(challenge))
	mac.Write([]byte{0})
	mac.Write([]byte(strconv.Itoa(diff)))
	mac.Write([]byte{0})
	mac.Write([]byte(strconv.FormatInt(exp, 10)))
	mac.Write([]byte{0})
	mac.Write([]byte(binding))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) verifyPowSolution(r *http.Request, challenge, nonce string, difficulty int, expires int64, sig string) bool {
	if challenge == "" || nonce == "" || len(nonce) > maxPoWNonceBytes || sig == "" {
		return false
	}
	minDiff := s.effectivePowDifficulty()
	if expires < time.Now().Unix() || difficulty < minDiff || difficulty > 24 {
		return false
	}
	if s.spentPow != nil {
		if _, used := s.spentPow.Get(challenge); used {
			return false
		}
	}
	binding := s.clientBindingHash(r)
	expectedSig := s.signPowChallenge(challenge, difficulty, expires, binding)
	if subtle.ConstantTimeCompare([]byte(sig), []byte(expectedSig)) != 1 {
		return false
	}
	sum := sha256.Sum256([]byte(challenge + ":" + nonce))
	if leadingZeroBits(sum[:]) < difficulty {
		return false
	}
	if s.spentPow != nil {
		ttl := time.Until(time.Unix(expires, 0)) + time.Minute
		if ttl < time.Minute {
			ttl = time.Minute
		}
		s.spentPow.Set(challenge, struct{}{}, ttl)
	}
	return true
}

func leadingZeroBits(hash []byte) int {
	n := 0
	for _, b := range hash {
		if b == 0 {
			n += 8
			continue
		}
		n += bits.LeadingZeros8(b)
		break
	}
	return n
}

func (s *Server) sealClearance(binding string, exp int64) string {
	expStr := strconv.FormatInt(exp, 10)
	mac := hmac.New(sha256.New, s.powSignKey)
	mac.Write([]byte("pow-clr"))
	mac.Write([]byte{0})
	mac.Write([]byte(expStr))
	mac.Write([]byte{0})
	mac.Write([]byte(binding))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return expStr + "." + sig
}

func (s *Server) hasValidClearance(r *http.Request) bool {
	c, err := r.Cookie(powCookieName)
	if err != nil {
		return false
	}
	trimmed := strings.TrimSpace(c.Value)
	if trimmed == "" {
		return false
	}
	expStr, sigStr, ok := strings.Cut(trimmed, ".")
	if !ok || expStr == "" || sigStr == "" {
		return false
	}
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || exp < time.Now().Unix() {
		return false
	}
	expected := s.sealClearance(s.clientBindingHash(r), exp)
	return subtle.ConstantTimeCompare([]byte(trimmed), []byte(expected)) == 1
}

func (s *Server) handlePowChallenge(w http.ResponseWriter, r *http.Request) {
	ch, err := s.issuePowChallenge(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to issue challenge")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, ch)
}

func (s *Server) handlePowVerify(w http.ResponseWriter, r *http.Request) {
	if !s.requireSameOriginAndCSRF(w, r, "", false) {
		return
	}
	var body struct {
		Challenge  string `json:"challenge"`
		Nonce      string `json:"nonce"`
		Difficulty int    `json:"difficulty"`
		Expires    int64  `json:"expires"`
		Sig        string `json:"sig"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		if isMaxBytesErr(err) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if !s.verifyPowSolution(r, strings.TrimSpace(body.Challenge), strings.TrimSpace(body.Nonce), body.Difficulty, body.Expires, strings.TrimSpace(body.Sig)) {
		writeError(w, http.StatusForbidden, "invalid proof of work solution")
		return
	}
	exp := time.Now().Add(powClearanceTTL).Unix()
	val := s.sealClearance(s.clientBindingHash(r), exp)
	http.SetCookie(w, &http.Cookie{
		Name:     powCookieName,
		Value:    val,
		Path:     "/",
		MaxAge:   int(powClearanceTTL.Seconds()),
		HttpOnly: true,
		Secure:   s.isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"verified":    true,
		"ttl_seconds": int(powClearanceTTL.Seconds()),
	})
}

func isPowProtectedRoute(rawPath string) bool {
	p := path.Clean("/" + strings.TrimPrefix(rawPath, "/"))
	switch {
	case p == "/api/home",
		p == "/api/browse",
		p == "/api/airing",
		p == "/api/search",
		p == "/api/resolve",
		p == "/api/schedule",
		p == "/api/tags":
		return true
	case strings.HasPrefix(p, "/api/anime/"),
		strings.HasPrefix(p, "/api/streams/"),
		strings.HasPrefix(p, "/api/skip/"),
		strings.HasPrefix(p, "/api/anilist/media/"):
		return true
	default:
		return false
	}
}

func (s *Server) powGateMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.cfg.PoWEnabled || !isPowProtectedRoute(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
			writeError(w, http.StatusForbidden, "cross-site api request rejected")
			return
		}
		if !s.hasValidClearance(r) {
			ch, err := s.issuePowChallenge(r)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "failed to issue challenge")
				return
			}
			w.Header().Set("Cache-Control", "private, no-store")
			writeJSON(w, http.StatusPreconditionRequired, map[string]any{
				"error":        "client verification required",
				"message":      "client verification required",
				"pow_required": true,
				"challenge":    ch,
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}
