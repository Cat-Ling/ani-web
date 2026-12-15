// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package config resolves runtime configuration from CLI overrides,
// environment variables, optional .env files, and XDG Base Directory paths.
package config

import (
	"bufio"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultListenAddr matches the default AniList OAuth callback origin.
	DefaultListenAddr = "localhost:8089"

	// DefaultMode is the default audio track preference.
	DefaultMode = "sub"

	// DefaultQuality is the default stream resolution preference.
	DefaultQuality = "best"

	// DefaultMiruroBase is the upstream Miruro API host.
	DefaultMiruroBase = "https://www.miruro.cx"

	// DefaultAniListURL is the public AniList GraphQL endpoint.
	DefaultAniListURL = "https://graphql.anilist.co"

	// DefaultScheduleBase is the upstream AnimeSchedule base URL.
	DefaultScheduleBase = "https://animeschedule.net"

	// DefaultOfflineDBURL is the weekly compact anime-offline-database zstd release.
	DefaultOfflineDBURL = "https://github.com/manami-project/anime-offline-database/releases/latest/download/anime-offline-database.jsonl.zst"
)

// Config holds resolved runtime settings for ani-web.
type Config struct {
	ListenAddr          string
	Mode                string
	Quality             string
	StateDir            string
	CacheDir            string
	ConfigDir           string
	MiruroBase          string
	AniListURL          string
	ScheduleBase        string
	CurlBin             string
	FrontendDir         string
	ProvidersFile       string
	ProvidersDir        string
	AniListClientID     string
	AniListClientSecret string
	AniListRedirectURI  string
	SessionSecret       string
	TrustedProxies      []string
	BehindCloudflare    bool
	PoWEnabled          bool
	PoWDifficulty           int
	AllowNSFW               bool
	PoWEnabledExplicit      bool
	RedirectURIExplicit     bool
	OpenBrowser             bool
	Quiet                   bool
	Verbose                 bool
	ColorMode               string
	OfflineDBEnabled        bool
	OfflineDBURL            string
	OfflineDBPath           string
	OfflineDBUpdateInterval time.Duration
}

// Load builds a Config from .env (if present), environment variables, and XDG paths.
// Existing process environment variables always take precedence over .env values.
func Load() Config {
	loadDotEnv(".env")

	home, homeErr := os.UserHomeDir()
	if homeErr != nil || strings.TrimSpace(home) == "" {
		home = os.TempDir()
	}
	stateHome := xdgDir("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	dataHome := xdgDir("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	cacheHome := xdgDir("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	configHome := xdgDir("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	mode := normalizeMode(os.Getenv("ANI_CLI_MODE"))
	quality := strings.TrimSpace(os.Getenv("ANI_CLI_QUALITY"))
	if quality == "" {
		quality = DefaultQuality
	}

	listen := strings.TrimSpace(os.Getenv("ANI_WEB_LISTEN"))
	if listen == "" {
		listen = DefaultListenAddr
	}

	miruroBase := strings.TrimRight(strings.TrimSpace(os.Getenv("ANI_WEB_MIRURO_BASE")), "/")
	if miruroBase == "" {
		miruroBase = DefaultMiruroBase
	}
	anilistURL := strings.TrimRight(strings.TrimSpace(os.Getenv("ANI_WEB_ANILIST_URL")), "/")
	if anilistURL == "" {
		anilistURL = DefaultAniListURL
	}
	scheduleBase := strings.TrimRight(strings.TrimSpace(os.Getenv("ANI_WEB_SCHEDULE_BASE")), "/")
	if scheduleBase == "" {
		scheduleBase = DefaultScheduleBase
	}

	clientID := firstNonEmpty(os.Getenv("ANILIST_CLIENT_ID"), os.Getenv("VITE_CLIENT_ID"))
	clientSecret := firstNonEmpty(os.Getenv("ANILIST_CLIENT_SECRET"), os.Getenv("VITE_CLIENT_SECRET"))
	redirectURI := firstNonEmpty(os.Getenv("ANILIST_REDIRECT_URI"), os.Getenv("VITE_REDIRECT_URI"))
	redirectExplicit := redirectURI != ""

	providersDir := envPath("ANI_WEB_PROVIDERS_DIR")
	if providersDir == "" {
		providersDir = filepath.Join(dataHome, "ani-web", "providers")
	}

	var powEnabled, powExplicit bool
	if rawPoW, ok := os.LookupEnv("ANI_WEB_POW"); ok && strings.TrimSpace(rawPoW) != "" {
		powEnabled = parseBoolEnv(rawPoW)
		powExplicit = true
	}
	powDiff := parseIntEnv("ANI_WEB_POW_DIFFICULTY", 16)
	if powDiff < 8 {
		powDiff = 8
	} else if powDiff > 24 {
		powDiff = 24
	}

	offlineEnabled := true
	if rawOffline, ok := os.LookupEnv("ANI_WEB_OFFLINEDB_ENABLED"); ok && strings.TrimSpace(rawOffline) != "" {
		offlineEnabled = parseBoolEnv(rawOffline)
	}
	offlineURL := strings.TrimSpace(os.Getenv("ANI_WEB_OFFLINEDB_URL"))
	if offlineURL == "" {
		offlineURL = DefaultOfflineDBURL
	}
	offlineInterval := 24 * time.Hour
	if rawInt := strings.TrimSpace(os.Getenv("ANI_WEB_OFFLINEDB_UPDATE_INTERVAL")); rawInt != "" {
		if d, err := time.ParseDuration(rawInt); err == nil && d >= time.Hour {
			offlineInterval = d
		} else if hrs, err := strconv.Atoi(rawInt); err == nil && hrs >= 1 {
			offlineInterval = time.Duration(hrs) * time.Hour
		}
	}

	cfg := Config{
		ListenAddr:          listen,
		Mode:                mode,
		Quality:             quality,
		StateDir:            filepath.Join(stateHome, "ani-web"),
		CacheDir:            filepath.Join(cacheHome, "ani-web"),
		ConfigDir:           filepath.Join(configHome, "ani-web"),
		MiruroBase:          miruroBase,
		AniListURL:          anilistURL,
		ScheduleBase:        scheduleBase,
		CurlBin:             strings.TrimSpace(os.Getenv("ANI_WEB_CURL_BIN")),
		FrontendDir:         envPath("ANI_WEB_FRONTEND_DIR"),
		ProvidersFile:       envPath("ANI_WEB_PROVIDERS_FILE"),
		ProvidersDir:        providersDir,
		AniListClientID:     clientID,
		AniListClientSecret: clientSecret,
		AniListRedirectURI:  redirectURI,
		SessionSecret:       strings.TrimSpace(os.Getenv("ANI_WEB_SESSION_SECRET")),
		TrustedProxies:      parseCSVEnv("ANI_WEB_TRUSTED_PROXIES"),
		BehindCloudflare:    parseBoolEnv(firstNonEmpty(os.Getenv("ANI_WEB_BEHIND_CLOUDFLARE"), os.Getenv("ANI_WEB_CLOUDFLARE"))),
		PoWEnabled:          powEnabled,
		PoWDifficulty:       powDiff,
		AllowNSFW:               parseBoolEnv(os.Getenv("ANI_WEB_NSFW")),
		PoWEnabledExplicit:      powExplicit,
		RedirectURIExplicit:     redirectExplicit,
		OpenBrowser:             false,
		ColorMode:               "auto",
		OfflineDBEnabled:        offlineEnabled,
		OfflineDBURL:            offlineURL,
		OfflineDBPath:           envPath("ANI_WEB_OFFLINEDB_PATH"),
		OfflineDBUpdateInterval: offlineInterval,
	}
	cfg.Finalize()
	return cfg
}

// Finalize recomputes derived defaults (PoWEnabled, AniListRedirectURI)
// after CLI overrides have been applied to ListenAddr.
func (c *Config) Finalize() {
	host := extractListenHost(c.ListenAddr)
	isPublic := isPublicListenHost(host)
	if !c.PoWEnabledExplicit {
		c.PoWEnabled = isPublic
	}
	if !c.RedirectURIExplicit {
		c.AniListRedirectURI = DefaultCallbackURL(c.ListenAddr)
	}
}

// DefaultCallbackURL returns an HTTP callback URL suitable for ListenAddr,
// normalizing wildcard bind hosts ("", "0.0.0.0", "::") to "localhost".
func DefaultCallbackURL(listenAddr string) string {
	return FormatListenURL(listenAddr) + "/callback"
}

// FormatListenURL returns a browser/OAuth-friendly base URL for listenAddr.
func FormatListenURL(listenAddr string) string {
	h, port, err := net.SplitHostPort(strings.TrimSpace(listenAddr))
	if err != nil {
		return "http://" + strings.TrimSpace(listenAddr)
	}
	cleanHost := strings.Trim(strings.ToLower(strings.TrimSpace(h)), "[]")
	if cleanHost == "" || cleanHost == "0.0.0.0" || cleanHost == "::" {
		cleanHost = "localhost"
	} else if strings.Contains(cleanHost, ":") {
		cleanHost = "[" + cleanHost + "]"
	}
	return "http://" + cleanHost + ":" + port
}

func extractListenHost(listenAddr string) string {
	trimmed := strings.TrimSpace(listenAddr)
	if h, _, err := net.SplitHostPort(trimmed); err == nil {
		return strings.Trim(strings.ToLower(strings.TrimSpace(h)), "[]")
	}
	return strings.Trim(strings.ToLower(trimmed), "[]")
}

func isPublicListenHost(host string) bool {
	if host == "" || host == "0.0.0.0" || host == "::" {
		return true
	}
	if host == "localhost" {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return !ip.IsLoopback()
	}
	return true
}

// UseColor resolves color enablement using CLI flags, NO_COLOR, TERM,
// FORCE_COLOR, and whether stderr is a terminal.
func (c Config) UseColor(isTTY bool) bool {
	switch c.ColorMode {
	case "never":
		return false
	case "always":
		return true
	}
	if v, ok := os.LookupEnv("NO_COLOR"); ok && v != "" {
		return false
	}
	term := os.Getenv("TERM")
	if term == "" || term == "dumb" {
		return false
	}
	if v := os.Getenv("FORCE_COLOR"); v != "" {
		return true
	}
	if v := os.Getenv("CLICOLOR_FORCE"); v != "" {
		return true
	}
	return isTTY
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
			v = v[1 : len(v)-1]
		}
		if k == "" || k == "ANI_WEB_CURL_BIN" || k == "ANI_WEB_PROVIDERS_DIR" || k == "ANI_WEB_PROVIDERS_FILE" {
			continue
		}
		if _, exists := os.LookupEnv(k); !exists {
			_ = os.Setenv(k, v)
		}
	}
	_ = scanner.Err()
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func xdgDir(envKey, fallback string) string {
	v := os.Getenv(envKey)
	if v != "" && filepath.IsAbs(v) {
		return filepath.Clean(v)
	}
	return filepath.Clean(fallback)
}

func envPath(envKey string) string {
	v := strings.TrimSpace(os.Getenv(envKey))
	if v == "" {
		return ""
	}
	return filepath.Clean(v)
}

func normalizeMode(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "dub":
		return "dub"
	default:
		return DefaultMode
	}
}

func parseBoolEnv(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func parseCSVEnv(envKey string) []string {
	raw := strings.TrimSpace(os.Getenv(envKey))
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func parseIntEnv(envKey string, def int) int {
	raw := strings.TrimSpace(os.Getenv(envKey))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}
