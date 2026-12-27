// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Cat-Ling/ani-web/internal/httpx"
)

const (
	proxyUserAgent   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	maxPlaylistBytes = 4 << 20 // 4 MiB
	maxSubtitleBytes = 4 << 20 // 4 MiB
	hlsCacheTTL      = 30 * time.Second
)

type cachedHLSPlaylist struct {
	body      []byte
	isM3U8    bool
	cacheable bool
	ct        string
}

type upstreamFetchErr struct {
	msg string
}

func (e *upstreamFetchErr) Error() string { return e.msg }

func (s *Server) handleProxyHLS(w http.ResponseWriter, r *http.Request) {
	target := strings.TrimSpace(r.URL.Query().Get("url"))
	referer := strings.TrimSpace(r.URL.Query().Get("referer"))
	origin := strings.TrimSpace(r.URL.Query().Get("origin"))

	if err := validateUpstreamURL(target); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.verifyProxySignature(r, "/api/proxy/hls") {
		writeError(w, http.StatusForbidden, "invalid proxy signature")
		return
	}

	setProxyCORS(w)
	setProxySandboxHeaders(w, false)
	cacheKey := target + "|" + referer + "|" + origin
	if cached, ok := s.hlsCache.Get(cacheKey); ok {
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl; charset=utf-8")
		w.Header().Set("Cache-Control", "private, max-age=20")
		w.Header().Set("X-Cache", "HIT")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(cached.body)
		return
	}

	item, err := s.hlsFlight.Do(r.Context(), cacheKey, func(callCtx context.Context) (cachedHLSPlaylist, error) {
		if cached, ok := s.hlsCache.Get(cacheKey); ok {
			return cached, nil
		}
		resp, err := s.fetchUpstreamWithHeaderFallback(callCtx, target, referer, origin, "")
		if err != nil {
			s.logger.Warn("proxy hls fetch failed", "url", target, "err", err)
			return cachedHLSPlaylist{}, &upstreamFetchErr{"upstream playlist fetch failed"}
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			s.logger.Warn("proxy hls upstream error status", "url", target, "status", resp.StatusCode)
			return cachedHLSPlaylist{}, &upstreamFetchErr{"upstream playlist returned an error"}
		}

		// Use final redirected URL as base so relative segment paths resolve accurately.
		effectiveBase := target
		if resp.Request != nil && resp.Request.URL != nil {
			effectiveBase = resp.Request.URL.String()
		}
		if hdrs, ok := s.proxyHeaderCache.Get(target); ok && len(hdrs) > 0 && effectiveBase != target && sameOriginStr(target, effectiveBase) {
			s.proxyHeaderCache.Set(effectiveBase, hdrs, 2*time.Hour)
		}

		body, err := io.ReadAll(io.LimitReader(resp.Body, maxPlaylistBytes+1))
		if err != nil {
			s.logger.Warn("proxy hls read failed", "url", target, "err", err)
			return cachedHLSPlaylist{}, &upstreamFetchErr{"failed reading upstream playlist"}
		}
		if len(body) > maxPlaylistBytes {
			return cachedHLSPlaylist{}, &upstreamFetchErr{"upstream playlist exceeded size limit"}
		}

		trimmed := bytes.TrimPrefix(body, []byte{0xEF, 0xBB, 0xBF})
		trimmed = bytes.TrimSpace(trimmed)
		if !bytes.HasPrefix(trimmed, []byte("#EXTM3U")) {
			return cachedHLSPlaylist{
				body:   body,
				isM3U8: false,
				ct:     sanitizeProxyContentType(resp.Header.Get("Content-Type")),
			}, nil
		}

		playlistStr := string(trimmed)
		rewritten := s.rewriteM3U8Signed(playlistStr, effectiveBase, referer, origin)
		cacheable := strings.Contains(playlistStr, "#EXT-X-ENDLIST") || strings.Contains(playlistStr, "#EXT-X-STREAM-INF")
		entry := cachedHLSPlaylist{
			body:      []byte(rewritten),
			isM3U8:    true,
			cacheable: cacheable,
			ct:        "application/vnd.apple.mpegurl; charset=utf-8",
		}
		if cacheable {
			s.hlsCache.Set(cacheKey, entry, hlsCacheTTL)
		}
		return entry, nil
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	if !item.isM3U8 {
		w.Header().Set("Content-Type", sanitizeProxyContentType(item.ct))
		w.Header().Set("Content-Disposition", "attachment")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(item.body)
		return
	}

	w.Header().Set("Content-Type", item.ct)
	if item.cacheable {
		w.Header().Set("Cache-Control", "private, max-age=20")
	} else {
		w.Header().Set("Cache-Control", "no-store")
	}
	w.Header().Set("X-Cache", "MISS")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(item.body)
}

func (s *Server) handleProxyStream(w http.ResponseWriter, r *http.Request) {
	target := strings.TrimSpace(r.URL.Query().Get("url"))
	referer := strings.TrimSpace(r.URL.Query().Get("referer"))
	origin := strings.TrimSpace(r.URL.Query().Get("origin"))

	if err := validateUpstreamURL(target); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.verifyProxySignature(r, "/api/proxy/stream") {
		writeError(w, http.StatusForbidden, "invalid proxy signature")
		return
	}

	resp, err := s.fetchUpstreamWithHeaderFallback(r.Context(), target, referer, origin, r.Header.Get("Range"))
	if err != nil {
		s.logger.Warn("proxy stream fetch failed", "url", target, "err", err)
		writeError(w, http.StatusBadGateway, "upstream stream fetch failed")
		return
	}
	defer func() { _ = resp.Body.Close() }()

	setProxyCORS(w)
	setProxySandboxHeaders(w, true)
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", sanitizeProxyContentType(ct))
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	for _, hdr := range []string{"Content-Length", "Content-Range", "Accept-Ranges"} {
		if v := resp.Header.Get(hdr); v != "" {
			w.Header().Set(hdr, v)
		}
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		upstreamCC := strings.ToLower(resp.Header.Get("Cache-Control"))
		if !strings.Contains(upstreamCC, "no-store") {
			w.Header().Set("Cache-Control", "private, max-age=300")
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (s *Server) handleProxySubtitle(w http.ResponseWriter, r *http.Request) {
	target := strings.TrimSpace(r.URL.Query().Get("url"))
	referer := strings.TrimSpace(r.URL.Query().Get("referer"))
	origin := strings.TrimSpace(r.URL.Query().Get("origin"))

	if err := validateUpstreamURL(target); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.verifyProxySignature(r, "/api/proxy/subtitle") {
		writeError(w, http.StatusForbidden, "invalid proxy signature")
		return
	}

	setProxyCORS(w)
	setProxySandboxHeaders(w, false)
	subCacheKey := target + "|" + referer + "|" + origin
	if cached, ok := s.subtitleCache.Get(subCacheKey); ok {
		w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		w.Header().Set("X-Cache", "HIT")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(cached)
		return
	}

	vtt, err := s.subFlight.Do(r.Context(), subCacheKey, func(callCtx context.Context) ([]byte, error) {
		if cached, ok := s.subtitleCache.Get(subCacheKey); ok {
			return cached, nil
		}
		resp, err := s.fetchUpstreamWithHeaderFallback(callCtx, target, referer, origin, "")
		if err != nil {
			s.logger.Warn("proxy subtitle fetch failed", "url", target, "err", err)
			return nil, &upstreamFetchErr{"upstream subtitle fetch failed"}
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			s.logger.Warn("proxy subtitle upstream error status", "url", target, "status", resp.StatusCode)
			return nil, &upstreamFetchErr{"upstream subtitle returned an error"}
		}

		data, err := io.ReadAll(io.LimitReader(resp.Body, maxSubtitleBytes+1))
		if err != nil {
			s.logger.Warn("proxy subtitle read failed", "url", target, "err", err)
			return nil, &upstreamFetchErr{"failed reading subtitle"}
		}
		if len(data) > maxSubtitleBytes {
			return nil, &upstreamFetchErr{"upstream subtitle exceeded size limit"}
		}

		normalized := NormalizeSubtitleToVTT(data)
		s.subtitleCache.Set(subCacheKey, normalized, time.Hour)
		return normalized, nil
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("X-Cache", "MISS")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(vtt)
}

// fetchUpstreamWithHeaderFallback tries the upstream URL with the requested
// Referer/Origin headers, and if the CDN rejects them with 401/403 (common on
// subtitle or edge CDNs that reject cross-origin Origin headers), retries
// without Origin and then without Referer/Origin.
func (s *Server) fetchUpstreamWithHeaderFallback(ctx context.Context, target, referer, origin, rangeHeader string) (*http.Response, error) {
	type headerAttempt struct {
		ref  string
		orig string
	}
	attempts := []headerAttempt{{ref: referer, orig: origin}}
	if origin != "" {
		attempts = append(attempts, headerAttempt{ref: referer, orig: ""})
	}
	if referer != "" {
		attempts = append(attempts, headerAttempt{ref: "", orig: ""})
	}

	for i, att := range attempts {
		resp, err := httpx.DoWithRetry(ctx, s.proxyClient, s.proxyRetry, func(reqCtx context.Context) (*http.Request, error) {
			req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
			if reqErr != nil {
				return nil, reqErr
			}
			applyUpstreamHeaders(req, att.ref, att.orig)
			s.applyCachedProxyHeaders(req, target)
			if rangeHeader != "" {
				req.Header.Set("Accept-Encoding", "identity")
				req.Header.Set("Range", rangeHeader)
			}
			return req, nil
		})
		if err != nil {
			return nil, err
		}
		if (resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusUnauthorized) || i == len(attempts)-1 {
			return resp, nil
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}
	return nil, errors.New("upstream rejected all header combinations")
}

// RewriteM3U8 rewrites all playlist, audio rendition, encryption key, init map,
// and segment URIs in an HLS manifest through the local proxy so Referer and
// Origin headers are preserved on every fetch without dropping demuxed audio.
func RewriteM3U8(playlist, baseURL, referer, origin string) string {
	return rewriteM3U8WithSigner(playlist, baseURL, referer, origin, buildProxyURL)
}

func (s *Server) rewriteM3U8Signed(playlist, baseURL, referer, origin string) string {
	parentHdrs, hasParentHdrs := s.proxyHeaderCache.Get(baseURL)
	return rewriteM3U8WithSigner(playlist, baseURL, referer, origin, func(endpoint, target, ref, orig string) string {
		if err := validateUpstreamURL(target); err != nil {
			return ""
		}
		if hasParentHdrs && len(parentHdrs) > 0 && sameOriginStr(baseURL, target) {
			s.proxyHeaderCache.Set(target, parentHdrs, 2*time.Hour)
		}
		return s.signProxyURL(endpoint, target, ref, orig)
	})
}

func rewriteM3U8WithSigner(playlist, baseURL, referer, origin string, signFn func(endpoint, target, ref, orig string) string) string {
	base, err := url.Parse(baseURL)
	if err != nil {
		return playlist
	}

	resolve := func(raw string) string {
		raw = strings.TrimSpace(raw)
		if strings.HasPrefix(raw, "//") {
			return "https:" + raw
		}
		ref, err := url.Parse(raw)
		if err != nil {
			return raw
		}
		return base.ResolveReference(ref).String()
	}

	lines := strings.Split(strings.ReplaceAll(playlist, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	nextLineIsVariant := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			out = append(out, "")
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			if strings.HasPrefix(trimmed, "#EXT-X-STREAM-INF:") {
				nextLineIsVariant = true
				out = append(out, trimmed)
				continue
			}
			// Audio/subtitle/video renditions and iframe playlists point to M3U8 playlists.
			isPlaylistTag := strings.HasPrefix(trimmed, "#EXT-X-MEDIA:") ||
				strings.HasPrefix(trimmed, "#EXT-X-I-FRAME-STREAM-INF:")
			out = append(out, rewriteTagURIWithSigner(trimmed, resolve, isPlaylistTag, referer, origin, signFn))
			continue
		}

		abs := resolve(trimmed)
		endpoint := "/api/proxy/stream"
		if nextLineIsVariant || strings.Contains(strings.ToLower(abs), ".m3u8") {
			endpoint = "/api/proxy/hls"
		}
		nextLineIsVariant = false
		out = append(out, signFn(endpoint, abs, referer, origin))
	}
	return strings.Join(out, "\n")
}

func rewriteTagURIWithSigner(line string, resolve func(string) string, isPlaylistTag bool, referer, origin string, signFn func(endpoint, target, ref, orig string) string) string {
	idx := strings.Index(line, `URI="`)
	if idx < 0 {
		return line
	}
	prefix := line[:idx+len(`URI="`)]
	rest := line[idx+len(`URI="`):]
	uri, suffix, ok := strings.Cut(rest, `"`)
	if !ok || uri == "" || strings.HasPrefix(strings.ToLower(uri), "data:") {
		return line
	}
	abs := resolve(uri)
	endpoint := "/api/proxy/stream"
	if isSubtitleURI(abs) {
		endpoint = "/api/proxy/subtitle"
	} else if isPlaylistTag || strings.Contains(strings.ToLower(abs), ".m3u8") {
		endpoint = "/api/proxy/hls"
	}
	return prefix + signFn(endpoint, abs, referer, origin) + `"` + suffix
}

func isSubtitleURI(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	p := strings.ToLower(u.Path)
	return strings.HasSuffix(p, ".vtt") ||
		strings.HasSuffix(p, ".srt") ||
		strings.HasSuffix(p, ".ass") ||
		strings.HasSuffix(p, ".ssa")
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func cleanSubtitleCueLine(line string) string {
	var b strings.Builder
	b.Grow(len(line))
	trimTrailingSpaces := func() {
		s := b.String()
		end := len(s)
		for end > 0 && (s[end-1] == ' ' || s[end-1] == '\t') {
			end--
		}
		if end != len(s) {
			b.Reset()
			b.WriteString(s[:end])
		}
	}
	n := len(line)
	for i := 0; i < n; {
		ch := line[i]
		// Strip ASS override blocks starting with {\ up to matching }.
		if ch == '{' && i+1 < n && line[i+1] == '\\' {
			if closeRel := strings.IndexByte(line[i+2:], '}'); closeRel >= 0 {
				i += closeRel + 3
				continue
			}
		}
		// Replace <br>, <br/>, <br /> (case-insensitive) with newline.
		if ch == '<' && i+3 < n && (line[i+1] == 'b' || line[i+1] == 'B') && (line[i+2] == 'r' || line[i+2] == 'R') {
			j := i + 3
			for j < n && (line[j] == ' ' || line[j] == '\t') {
				j++
			}
			if j < n && line[j] == '/' {
				j++
			}
			if j < n && line[j] == '>' {
				trimTrailingSpaces()
				b.WriteByte('\n')
				i = j + 1
				for i < n && (line[i] == ' ' || line[i] == '\t') {
					i++
				}
				continue
			}
		}
		// Replace double-escaped \\N, \\n, single-escaped \N, \n, and \h.
		if ch == '\\' && i+1 < n {
			next := line[i+1]
			if next == '\\' && i+2 < n {
				n2 := line[i+2]
				if n2 == 'n' || n2 == 'N' {
					trimTrailingSpaces()
					b.WriteByte('\n')
					i += 3
					for i < n && (line[i] == ' ' || line[i] == '\t') {
						i++
					}
					continue
				}
				if n2 == 'h' {
					b.WriteByte(' ')
					i += 3
					continue
				}
			}
			if next == 'n' || next == 'N' {
				trimTrailingSpaces()
				b.WriteByte('\n')
				i += 2
				for i < n && (line[i] == ' ' || line[i] == '\t') {
					i++
				}
				continue
			}
			if next == 'h' {
				b.WriteByte(' ')
				i += 2
				continue
			}
		}
		// Replace safe forward-slash donghua breaks /n and /N without breaking yes/no or URLs.
		if ch == '/' && i+1 < n && (line[i+1] == 'n' || line[i+1] == 'N') {
			var prevRune rune
			if i > 0 {
				prevRune, _ = utf8.DecodeLastRuneInString(line[:i])
			}
			var nextRune rune
			if i+2 < n {
				nextRune, _ = utf8.DecodeRuneInString(line[i+2:])
			}
			safeNext := nextRune == 0 ||
				nextRune == ' ' || nextRune == '\t' ||
				(nextRune >= 'A' && nextRune <= 'Z') ||
				nextRune >= 0x2E80 ||
				strings.ContainsRune("(\"'“‘—–-", nextRune)
			if safeNext && prevRune != '/' && prevRune != ':' {
				trimTrailingSpaces()
				b.WriteByte('\n')
				i += 2
				for i < n && (line[i] == ' ' || line[i] == '\t') {
					i++
				}
				continue
			}
		}
		b.WriteByte(ch)
		i++
	}
	return b.String()
}

// NormalizeSubtitleToVTT ensures subtitle payloads are valid WebVTT for HTML5
// <track> elements, converting SubRip (.srt) and SubStation Alpha (.ass/.ssa)
// cues on the fly and normalizing escaped line breaks.
func NormalizeSubtitleToVTT(raw []byte) []byte {
	trimmed := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	text := strings.ReplaceAll(string(trimmed), "\r\n", "\n")
	if isASSSubtitle(text) {
		return convertASSToVTT(text)
	}

	isVTT := strings.HasPrefix(strings.TrimSpace(text), "WEBVTT")
	if isVTT {
		text = strings.TrimSpace(text)
	}
	lines := strings.Split(text, "\n")
	var b strings.Builder
	b.Grow(len(text) + 16)
	if !isVTT {
		b.WriteString("WEBVTT\n\n")
	}

	inMetaBlock := false
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if isVTT && i == 0 {
			b.WriteString(line)
			b.WriteByte('\n')
			continue
		}
		if trim == "" {
			inMetaBlock = false
			b.WriteByte('\n')
			continue
		}
		if inMetaBlock {
			b.WriteString(line)
			b.WriteByte('\n')
			continue
		}
		if isVTT && (strings.HasPrefix(trim, "NOTE") || strings.HasPrefix(trim, "STYLE") || strings.HasPrefix(trim, "REGION")) {
			inMetaBlock = true
			b.WriteString(line)
			b.WriteByte('\n')
			continue
		}
		if strings.Contains(line, " --> ") {
			if !isVTT {
				// Replace SRT millisecond commas (00:01:02,345) with VTT dots.
				parts := strings.SplitN(line, " --> ", 2)
				left := strings.Replace(parts[0], ",", ".", 1)
				right := strings.Replace(parts[1], ",", ".", 1)
				b.WriteString(left)
				b.WriteString(" --> ")
				b.WriteString(right)
				b.WriteByte('\n')
				continue
			}
			b.WriteString(line)
			b.WriteByte('\n')
			continue
		}
		if !isVTT && isAllDigits(trim) {
			b.WriteString(line)
			b.WriteByte('\n')
			continue
		}
		b.WriteString(cleanSubtitleCueLine(line))
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

func isASSSubtitle(text string) bool {
	return strings.Contains(text, "[Script Info]") ||
		strings.Contains(text, "[Events]") ||
		strings.HasPrefix(strings.TrimSpace(text), "Dialogue:")
}

func convertASSToVTT(text string) []byte {
	lines := strings.Split(text, "\n")
	startIdx, endIdx, textIdx := 1, 2, 9
	fieldCount := 10
	inEvents := !strings.Contains(text, "[Events]")

	var b strings.Builder
	b.Grow(len(text))
	b.WriteString("WEBVTT\n\n")

	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inEvents = strings.EqualFold(line, "[Events]")
			continue
		}
		if !inEvents {
			continue
		}
		if strings.HasPrefix(line, "Format:") {
			fields := strings.Split(strings.TrimSpace(strings.TrimPrefix(line, "Format:")), ",")
			fieldCount = len(fields)
			for i, f := range fields {
				switch strings.ToLower(strings.TrimSpace(f)) {
				case "start":
					startIdx = i
				case "end":
					endIdx = i
				case "text":
					textIdx = i
				}
			}
			continue
		}
		if !strings.HasPrefix(line, "Dialogue:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "Dialogue:"))
		parts := strings.SplitN(payload, ",", fieldCount)
		if len(parts) <= startIdx || len(parts) <= endIdx || len(parts) <= textIdx {
			continue
		}
		startVTT, okStart := assTimeToVTT(parts[startIdx])
		endVTT, okEnd := assTimeToVTT(parts[endIdx])
		if !okStart || !okEnd {
			continue
		}
		cueText := cleanASSText(parts[textIdx])
		if cueText == "" {
			continue
		}
		b.WriteString(startVTT)
		b.WriteString(" --> ")
		b.WriteString(endVTT)
		b.WriteByte('\n')
		b.WriteString(cueText)
		b.WriteString("\n\n")
	}
	return []byte(b.String())
}

func assTimeToVTT(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	hms, frac, ok := strings.Cut(s, ".")
	if !ok {
		return "", false
	}
	parts := strings.Split(hms, ":")
	if len(parts) != 3 {
		return "", false
	}
	h := parts[0]
	if len(h) == 1 {
		h = "0" + h
	}
	if len(parts[1]) != 2 || len(parts[2]) != 2 {
		return "", false
	}
	// Pad centiseconds (2 digits) to milliseconds (3 digits).
	for len(frac) < 3 {
		frac += "0"
	}
	if len(frac) > 3 {
		frac = frac[:3]
	}
	return h + ":" + parts[1] + ":" + parts[2] + "." + frac, true
}

func cleanASSText(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	inBrace := false
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '{' {
			inBrace = true
			continue
		}
		if ch == '}' {
			inBrace = false
			continue
		}
		if inBrace {
			continue
		}
		b.WriteByte(ch)
	}
	out := b.String()
	out = strings.ReplaceAll(out, `\N`, "\n")
	out = strings.ReplaceAll(out, `\n`, "\n")
	out = strings.ReplaceAll(out, `\h`, " ")
	return strings.TrimSpace(out)
}

func setProxyCORS(w http.ResponseWriter) {
	w.Header().Set("Vary", "Origin")
	w.Header().Set("Access-Control-Expose-Headers", "Content-Length, Content-Range")
}

func setProxySandboxHeaders(w http.ResponseWriter, attachment bool) {
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if attachment {
		w.Header().Set("Content-Disposition", "attachment")
	}
}

func sanitizeProxyContentType(raw string) string {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(raw))
	if err != nil || mediaType == "" {
		return "application/octet-stream"
	}
	mt := strings.ToLower(mediaType)
	if strings.Contains(mt, "html") ||
		strings.Contains(mt, "svg") ||
		strings.Contains(mt, "xml") ||
		strings.Contains(mt, "javascript") ||
		strings.Contains(mt, "ecmascript") ||
		mt == "text/css" {
		return "application/octet-stream"
	}
	return raw
}

func sameOriginStr(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	if errA != nil || errB != nil {
		return false
	}
	return httpx.SameOrigin(ua, ub)
}

func isAllowedProxyHeader(name string) bool {
	switch http.CanonicalHeaderKey(name) {
	case "Referer", "Origin", "User-Agent", "Accept", "Accept-Language":
		return true
	default:
		return false
	}
}

func (s *Server) applyCachedProxyHeaders(req *http.Request, target string) {
	hdrs, ok := s.proxyHeaderCache.Get(target)
	if !ok || len(hdrs) == 0 {
		return
	}
	for k, v := range hdrs {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k == "" || v == "" || strings.ContainsAny(k+v, "\r\n") || !isAllowedProxyHeader(k) {
			continue
		}
		req.Header.Set(k, v)
	}
}

func applyUpstreamHeaders(req *http.Request, referer, origin string) {
	req.Header.Set("User-Agent", proxyUserAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
}

// validateUpstreamURL prevents SSRF by allowing only public http/https URLs
// and rejecting loopback, link-local, and private network literals.
func validateUpstreamURL(raw string) error {
	return httpx.ValidatePublicURL(raw)
}

// newSafeProxyClient preserves Go's native RFC 6555 Happy Eyeballs dual-stack
// dialing (IPv4/IPv6 failover) while enforcing SSRF IP checks at socket
// connect time via net.Dialer.Control so DNS rebinding is still blocked.
func newSafeProxyClient() *http.Client {
	return &http.Client{
		Transport:     httpx.NewSafeTransport(),
		Timeout:       0,
		CheckRedirect: httpx.SafeCheckRedirect,
	}
}

func isBlockedIP(ip netip.Addr) bool {
	return httpx.IsBlockedIP(ip)
}
