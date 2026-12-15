// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package server implements the HTTP API, SSRF-hardened HLS/subtitle media
// proxy, and embedded static asset server for ani-web.
package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"path"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Cat-Ling/ani-web/internal/anilist"
	"github.com/Cat-Ling/ani-web/internal/aniskip"
	"github.com/Cat-Ling/ani-web/internal/config"
	"github.com/Cat-Ling/ani-web/internal/extensions"
	_ "github.com/Cat-Ling/ani-web/internal/extensions/builtin"
	"github.com/Cat-Ling/ani-web/internal/history"
	"github.com/Cat-Ling/ani-web/internal/httpx"
	"github.com/Cat-Ling/ani-web/internal/miruro"
	"github.com/Cat-Ling/ani-web/internal/offlinedb"
	"github.com/Cat-Ling/ani-web/internal/providers"
)

type precompressedAsset struct {
	raw         []byte
	gz          []byte
	etag        string
	gzETag      string
	contentType string
}

type cachedHomeResponse struct {
	body []byte
	etag string
}

// Server wires together the HTTP API, media proxy, and embedded frontend.
type Server struct {
	cfg              config.Config
	logger           *slog.Logger
	miruro           *miruro.Client
	registry         *providers.Registry
	resolver         *providers.Resolver
	anilist          *anilist.Client
	offlineDB        atomic.Pointer[offlinedb.Store]
	aniskip          *aniskip.Client
	userSync         *history.UserSyncStore
	syncHub          *syncHub
	proxyClient      *http.Client
	apiClient        *http.Client
	proxyRetry       httpx.RetryPolicy
	subtitleCache    *httpx.Cache[[]byte]
	subFlight        httpx.Group[[]byte]
	hlsCache         *httpx.Cache[cachedHLSPlaylist]
	hlsFlight        httpx.Group[cachedHLSPlaylist]
	proxyHeaderCache *httpx.Cache[map[string]string]
	userIDCache      *httpx.Cache[int]
	homeCache        *httpx.Cache[cachedHomeResponse]
	homeFlight       httpx.Group[cachedHomeResponse]
	staticAssets     map[string]*precompressedAsset
	sessionSecret    []byte
	sessionEncKey    []byte
	proxySignKey     []byte
	powSignKey       []byte
	spentPow         *httpx.Cache[struct{}]
	revokedSessions  *httpx.Cache[struct{}]
	trustedProxies   []netip.Prefix
	cfTrustedProxies []netip.Prefix
	apiLimiter       *ipRateLimiter
	authLimiter      *ipRateLimiter
	proxyLimiter     *ipRateLimiter
	webFS            fs.FS
	mux              *http.ServeMux
}

// New constructs a configured Server ready to handle HTTP requests.
func New(
	cfg config.Config,
	logger *slog.Logger,
	miruroClient *miruro.Client,
	anilistClient *anilist.Client,
	aniskipClient *aniskip.Client,
	webFS fs.FS,
) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	if aniskipClient == nil {
		aniskipClient = aniskip.NewClient("", nil)
	}
	masterSecret := loadOrCreateSecret(cfg.StateDir, cfg.SessionSecret, logger)
	s := &Server{
		cfg:     cfg,
		logger:  logger,
		miruro:  miruroClient,
		anilist: anilistClient,
		aniskip: aniskipClient,
		userSync: history.NewUserSyncStore(func() string {
			if strings.TrimSpace(cfg.StateDir) != "" {
				return filepath.Join(cfg.StateDir, "users")
			}
			return ""
		}()),
		// Timeout is 0 so long MP4/HLS streams never cut off mid-playback;
		// ResponseHeaderTimeout (15s) inside httpx.NewTransport protects connects.
		proxyClient: newSafeProxyClient(),
		apiClient: &http.Client{
			Transport: httpx.NewTransport(),
			Timeout:   20 * time.Second,
		},
		proxyRetry:       httpx.DefaultRetryPolicy(),
		subtitleCache:    httpx.NewCache[[]byte](512),
		hlsCache:         httpx.NewCache[cachedHLSPlaylist](256),
		proxyHeaderCache: httpx.NewCache[map[string]string](1024),
		userIDCache:      httpx.NewCache[int](4096),
		homeCache:        httpx.NewCache[cachedHomeResponse](8),
		syncHub:          newSyncHub(),
		sessionSecret:    masterSecret,
		sessionEncKey:    deriveSubkey(masterSecret, "ani-web:session-enc"),
		proxySignKey:     deriveSubkey(masterSecret, "ani-web:proxy-sig"),
		powSignKey:       deriveSubkey(masterSecret, "ani-web:pow-sig"),
		spentPow:         httpx.NewCache[struct{}](16384),
		revokedSessions:  httpx.NewCache[struct{}](8192),
		trustedProxies:   buildTrustedProxyPrefixes(cfg.TrustedProxies, cfg.BehindCloudflare, logger),
		cfTrustedProxies: buildCloudflareProxyPrefixes(cfg.TrustedProxies, cfg.BehindCloudflare, logger),
		apiLimiter:       newIPRateLimiter(25, 60),
		authLimiter:      newIPRateLimiter(6, 15),
		proxyLimiter:     newIPRateLimiter(120, 240),
		webFS:            webFS,
		mux:              http.NewServeMux(),
	}

	reg := providers.NewRegistry(providers.NewMiruroAdapter(miruroClient))
	extEngine := extensions.NewDefaultEngine(extensions.NewRuntime(nil, cfg.CurlBin, logger))
	for _, p := range extEngine.Providers() {
		reg.Register(p)
	}
	if cfg.ProvidersFile != "" {
		if extProvs, err := providers.LoadExternalProviders(cfg.ProvidersFile, nil); err == nil {
			for _, p := range extProvs {
				reg.Register(p)
			}
		} else {
			logger.Warn("load external providers failed", "file", cfg.ProvidersFile, "err", err)
		}
	}
	if cfg.ProvidersDir != "" {
		discoverCtx, discoverCancel := context.WithTimeout(s.apiContext(), 10*time.Second)
		execProvs, errs := providers.DiscoverExecProviders(discoverCtx, cfg.ProvidersDir)
		discoverCancel()
		if len(execProvs) > 0 || len(errs) > 0 {
			for _, p := range execProvs {
				reg.Register(p)
			}
			for _, e := range errs {
				logger.Warn("discover provider plugin warning", "err", e)
			}
		}
	}
	s.registry = reg
	s.resolver = providers.NewResolver(s.registry, anilistClient)
	if cfg.FrontendDir == "" && webFS != nil {
		s.staticAssets = preloadStaticAssets(webFS)
	}
	s.registerRoutes()
	return s
}

func preloadStaticAssets(webFS fs.FS) map[string]*precompressedAsset {
	out := make(map[string]*precompressedAsset)
	_ = fs.WalkDir(webFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".go") {
			return nil
		}
		raw, readErr := fs.ReadFile(webFS, p)
		if readErr != nil {
			return nil
		}
		sum := sha256.Sum256(raw)
		hashHex := hex.EncodeToString(sum[:8])
		ct := staticContentType(path.Ext(p))
		var gzBytes []byte
		if shouldCompressContentType(ct) && len(raw) >= minGzipBytes {
			var buf bytes.Buffer
			gw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			if _, wErr := gw.Write(raw); wErr == nil && gw.Close() == nil && buf.Len() < len(raw) {
				gzBytes = buf.Bytes()
			}
		}
		out[p] = &precompressedAsset{
			raw:         raw,
			gz:          gzBytes,
			etag:        `"` + hashHex + `"`,
			gzETag:      `"` + hashHex + `-gz"`,
			contentType: ct,
		}
		return nil
	})
	return out
}

func staticContentType(ext string) string {
	switch ext {
	case ".html":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".webmanifest":
		return "application/manifest+json; charset=utf-8"
	case ".js":
		return "application/javascript; charset=utf-8"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".ico":
		return "image/x-icon"
	case ".json":
		return "application/json; charset=utf-8"
	default:
		return ""
	}
}

func (s *Server) apiContext() context.Context {
	return context.Background()
}

// SetRegistry replaces the provider registry and rebuilds the resolver (useful for tests).
func (s *Server) SetRegistry(reg *providers.Registry) {
	s.registry = reg
	res := providers.NewResolver(reg, s.anilist)
	if db := s.offlineDB.Load(); db != nil {
		res.SetOfflineDB(db)
	}
	s.resolver = res
}

// SetOfflineDB wires the offline anime database into the server, AniList client, and resolver.
func (s *Server) SetOfflineDB(db *offlinedb.Store) {
	if s == nil {
		return
	}
	s.offlineDB.Store(db)
	if s.anilist != nil {
		s.anilist.SetOfflineDB(db)
	}
	if s.resolver != nil {
		s.resolver.SetOfflineDB(db)
	}
}

// Close terminates active server streams cleanly during shutdown.
func (s *Server) Close() {
	if s == nil {
		return
	}
	if s.syncHub != nil {
		s.syncHub.Close()
	}
}

// Handler returns the root http.Handler wrapped with logging, recovery,
// rate limiting, and security response headers.
func (s *Server) Handler() http.Handler {
	return s.securityHeadersMiddleware(s.logMiddleware(s.rateLimitMiddleware(s.powGateMiddleware(gzipMiddleware(s.recoverMiddleware(s.mux))))))
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/providers", s.handleProviders)
	s.mux.HandleFunc("GET /api/home", s.handleHome)
	s.mux.HandleFunc("GET /api/browse", s.handleBrowse)
	s.mux.HandleFunc("GET /api/tags", s.handleTags)
	s.mux.HandleFunc("GET /api/airing", s.handleAiring)
	s.mux.HandleFunc("GET /api/search", s.handleSearch)
	s.mux.HandleFunc("GET /api/resolve", s.handleResolve)
	s.mux.HandleFunc("GET /api/anime/{miruroID}", s.handleAnimeDetail)
	s.mux.HandleFunc("GET /api/anilist/media/{id}", s.handleAniListMediaDetail)
	s.mux.HandleFunc("GET /api/streams/{miruroID}/{episode}", s.handleStreams)
	s.mux.HandleFunc("GET /api/skip/{malID}/{episode}", s.handleSkipTimes)
	s.mux.HandleFunc("POST /api/skip/{malID}/{episode}/invalidate", s.handleSkipInvalidate)
	s.mux.HandleFunc("GET /api/schedule", s.handleSchedule)

	s.mux.HandleFunc("GET /api/profile", s.handleProfile)
	s.mux.HandleFunc("POST /api/favorite", s.handleFavoriteToggle)

	s.mux.HandleFunc("GET /api/watchlist", s.handleWatchlistGet)
	s.mux.HandleFunc("POST /api/watchlist", s.handleWatchlistSave)
	s.mux.HandleFunc("PUT /api/watchlist", s.handleWatchlistSave)
	s.mux.HandleFunc("DELETE /api/watchlist/{id}", s.handleWatchlistRemove)

	s.mux.HandleFunc("GET /api/sync/events", s.handleSyncEvents)
	s.mux.HandleFunc("GET /api/sync/progress", s.handleSyncProgressList)
	s.mux.HandleFunc("POST /api/sync/progress", s.handleSyncProgressUpsert)
	s.mux.HandleFunc("DELETE /api/sync/progress/{id}", s.handleSyncProgressDelete)
	s.mux.HandleFunc("GET /api/sync/prefs", s.handleSyncPrefsGet)
	s.mux.HandleFunc("POST /api/sync/prefs", s.handleSyncPrefsSave)
	s.mux.HandleFunc("POST /api/sync/notify", s.handleSyncNotify)

	s.mux.HandleFunc("GET /api/proxy/hls", s.handleProxyHLS)
	s.mux.HandleFunc("GET /api/proxy/stream", s.handleProxyStream)
	s.mux.HandleFunc("GET /api/proxy/subtitle", s.handleProxySubtitle)

	s.mux.HandleFunc("GET /api/pow/challenge", s.handlePowChallenge)
	s.mux.HandleFunc("POST /api/pow/verify", s.handlePowVerify)

	s.mux.HandleFunc("GET /api/auth/status", s.handleAuthStatus)
	s.mux.HandleFunc("GET /api/auth/login", s.handleAuthLogin)
	s.mux.HandleFunc("POST /api/auth/logout", s.handleAuthLogout)
	s.mux.HandleFunc("POST /api/exchange-token", s.handleExchangeToken)
	s.mux.HandleFunc("POST /exchange-token", s.handleExchangeToken)
	s.mux.HandleFunc("GET /api/anilist/me", s.handleAniListMe)
	s.mux.HandleFunc("GET /api/anilist/lists", s.handleAniListLists)
	s.mux.HandleFunc("POST /api/anilist/progress", s.handleAniListProgress)
	s.mux.HandleFunc("GET /api/anilist/activities", s.handleAniListActivitiesList)
	s.mux.HandleFunc("DELETE /api/anilist/activities", s.handleAniListMediaActivitiesDelete)
	s.mux.HandleFunc("DELETE /api/anilist/activities/{id}", s.handleAniListActivityDelete)

	s.mux.HandleFunc("/", s.handleStatic)
}

func isSPARoute(reqPath string) bool {
	p := path.Clean("/" + strings.TrimPrefix(reqPath, "/"))
	switch p {
	case "/", "/browse", "/search", "/schedule", "/profile", "/list", "/favorites", "/callback":
		return true
	}
	return strings.HasPrefix(p, "/anime/") ||
		strings.HasPrefix(p, "/anilist/") ||
		strings.HasPrefix(p, "/watch/")
}

func hasSensitiveStaticPath(cleaned string) bool {
	if strings.HasSuffix(strings.ToLower(cleaned), ".go") {
		return true
	}
	for _, seg := range strings.Split(cleaned, "/") {
		if strings.HasPrefix(seg, ".") && seg != "." {
			return true
		}
	}
	return false
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	normPath := path.Clean("/" + strings.TrimPrefix(r.URL.Path, "/"))
	if normPath == "/api" || strings.HasPrefix(normPath, "/api/") ||
		normPath == "/cdn-cgi" || strings.HasPrefix(normPath, "/cdn-cgi/") ||
		normPath == "/meta" || strings.HasPrefix(normPath, "/meta/") ||
		normPath == "/_vercel" || strings.HasPrefix(normPath, "/_vercel/") {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.webFS == nil {
		http.NotFound(w, r)
		return
	}

	cleaned := strings.TrimPrefix(normPath, "/")
	if cleaned == "" || cleaned == "." || isSPARoute(normPath) {
		cleaned = "index.html"
	}
	if hasSensitiveStaticPath(cleaned) {
		http.NotFound(w, r)
		return
	}

	var (
		data     []byte
		gzData   []byte
		etag     string
		gzETag   string
		ct       string
	)
	if s.staticAssets != nil {
		asset, ok := s.staticAssets[cleaned]
		if !ok {
			if path.Ext(cleaned) != "" {
				http.NotFound(w, r)
				return
			}
			asset, ok = s.staticAssets["index.html"]
			if !ok {
				http.NotFound(w, r)
				return
			}
			cleaned = "index.html"
		}
		data = asset.raw
		gzData = asset.gz
		etag = asset.etag
		gzETag = asset.gzETag
		ct = asset.contentType
	} else {
		if st, err := fs.Stat(s.webFS, cleaned); err != nil || st.IsDir() {
			if path.Ext(cleaned) != "" {
				http.NotFound(w, r)
				return
			}
			cleaned = "index.html"
		}
		raw, err := fs.ReadFile(s.webFS, cleaned)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		data = raw
		sum := sha256.Sum256(raw)
		hashHex := hex.EncodeToString(sum[:8])
		etag = `"` + hashHex + `"`
		gzETag = `"` + hashHex + `-gz"`
		ct = staticContentType(path.Ext(cleaned))
	}

	ext := path.Ext(cleaned)
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Add("Vary", "Accept-Encoding")

	switch ext {
	case ".html":
		w.Header().Set("Cache-Control", "no-cache")
	case ".css", ".webmanifest":
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
	case ".js":
		if cleaned == "sw.js" {
			w.Header().Set("Service-Worker-Allowed", "/")
			w.Header().Set("Cache-Control", "no-cache")
		} else if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
	case ".txt", ".svg", ".png", ".webp", ".jpg", ".jpeg", ".ico":
		w.Header().Set("Cache-Control", "public, max-age=604800, stale-while-revalidate=86400")
	}

	serveGz := len(gzData) > 0 && acceptsGzip(r) && r.Method != http.MethodHead
	activeETag := etag
	if serveGz {
		activeETag = gzETag
	}
	w.Header().Set("ETag", activeETag)

	if inm := r.Header.Get("If-None-Match"); inm != "" && (etagMatches(inm, etag) || etagMatches(inm, gzETag)) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	if serveGz {
		w.Header().Set("Content-Encoding", "gzip")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(gzData)
		return
	}
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.WriteHeader(http.StatusOK)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' https://cdn.jsdelivr.net/npm/hls.js@1.5.17/dist/hls.min.js; worker-src 'self'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; img-src 'self' https: data:; media-src 'self' blob: https:; connect-src 'self' https:; frame-src https://www.youtube-nocookie.com; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'self'")
		if s.isHTTPS(r) {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		p := path.Clean("/" + strings.TrimPrefix(r.URL.Path, "/"))
		if strings.HasPrefix(p, "/api/auth/") || strings.HasPrefix(p, "/api/pow/") ||
			strings.HasPrefix(p, "/api/anilist/") || p == "/api/favorite" ||
			p == "/api/exchange-token" || p == "/exchange-token" ||
			p == "/api/health" || p == "/api/profile" || strings.HasPrefix(p, "/api/watchlist") ||
			strings.HasPrefix(p, "/api/sync/") {
			w.Header().Set("Cache-Control", "private, no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) rateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean("/" + strings.TrimPrefix(r.URL.Path, "/"))
		if strings.HasPrefix(p, "/api/") || p == "/exchange-token" {
			ip := s.realClientIP(r)
			lim := s.apiLimiter
			if strings.HasPrefix(p, "/api/proxy/") {
				lim = s.proxyLimiter
			} else if strings.HasPrefix(p, "/api/auth/") || p == "/api/exchange-token" || p == "/exchange-token" || r.Method != http.MethodGet {
				lim = s.authLimiter
			}
			if !lim.allow(ip) {
				w.Header().Set("Retry-After", "2")
				writeError(w, http.StatusTooManyRequests, "rate limit exceeded; slow down")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				s.logger.Error("http handler panic recovered", "path", r.URL.Path, "panic", rec, "stack", string(debug.Stack()))
				writeError(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func (s *Server) logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		p := path.Clean("/" + strings.TrimPrefix(r.URL.Path, "/"))
		if strings.HasPrefix(p, "/api/proxy/") {
			s.logger.Debug(
				"http request",
				"method", r.Method,
				"path", p,
				"status", rec.status,
				"duration_ms", time.Since(start).Milliseconds(),
			)
			return
		}
		s.logger.Info(
			"http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg, "message": msg})
}
