// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Cat-Ling/ani-web/internal/httpx"
	"github.com/Cat-Ling/ani-web/internal/miruro"
)

// ExternalProviderConfig defines a user-supplied HTTP JSON provider bridge
// loaded from providers.json (or ANI_WEB_PROVIDERS_FILE).
//
// Each external provider exposes three JSON endpoints under BaseURL:
//   - GET {base_url}/search?q={query}              -> { "results": [ { "id", "title", "english_title", "romaji_title", "anilist_id" } ] }
//   - GET {base_url}/episodes/{id}                 -> { "episodes": [ { "number", "title", "filler" } ] }
//   - GET {base_url}/streams/{id}/{ep}?mode={mode} -> { "streams": [ { "url", "quality", "server", "hls", "referer", "origin", "subtitles" } ] }
type ExternalProviderConfig struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	BaseURL string            `json:"base_url"`
	Adult   bool              `json:"adult"`
	Headers map[string]string `json:"headers,omitempty"`
}

// HTTPProvider connects ani-web to any user-configured external provider bridge.
type HTTPProvider struct {
	cfg    ExternalProviderConfig
	client *http.Client
}

// NewHTTPProvider creates an HTTPProvider from a validated config.
func NewHTTPProvider(cfg ExternalProviderConfig, client *http.Client) (*HTTPProvider, error) {
	cfg.ID = strings.ToLower(strings.TrimSpace(cfg.ID))
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if cfg.ID == "" || cfg.BaseURL == "" {
		return nil, fmt.Errorf("external provider requires id and base_url")
	}
	if parsed, err := url.Parse(cfg.BaseURL); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("external provider %q requires valid http/https base_url", cfg.ID)
	}
	if cfg.Name == "" {
		cfg.Name = cfg.ID
	}
	if client == nil {
		tr := httpx.NewTransport()
		var checkRedirect func(*http.Request, []*http.Request) error
		if httpx.ValidatePublicURL(cfg.BaseURL) == nil {
			tr = httpx.NewSafeTransport()
			checkRedirect = httpx.SafeCheckRedirect
		}
		client = &http.Client{
			Transport:     tr,
			Timeout:       15 * time.Second,
			CheckRedirect: checkRedirect,
		}
	}
	return &HTTPProvider{cfg: cfg, client: client}, nil
}

// LoadExternalProviders reads a JSON array (or {"providers": [...]}) of
// ExternalProviderConfig entries from disk.
func LoadExternalProviders(path string, client *http.Client) ([]Provider, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfgs []ExternalProviderConfig
	if err := json.Unmarshal(data, &cfgs); err != nil {
		var wrapper struct {
			Providers []ExternalProviderConfig `json:"providers"`
		}
		if err2 := json.Unmarshal(data, &wrapper); err2 != nil {
			return nil, fmt.Errorf("parse providers file: %w", err)
		}
		cfgs = wrapper.Providers
	}
	out := make([]Provider, 0, len(cfgs))
	for _, c := range cfgs {
		p, err := NewHTTPProvider(c, client)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (p *HTTPProvider) ID() string   { return p.cfg.ID }
func (p *HTTPProvider) Name() string { return p.cfg.Name }
func (p *HTTPProvider) Adult() bool  { return p.cfg.Adult }

func (p *HTTPProvider) Search(ctx context.Context, query string) ([]SearchResult, error) {
	u := fmt.Sprintf("%s/search?q=%s", p.cfg.BaseURL, url.QueryEscape(query))
	var resp struct {
		Results []SearchResult `json:"results"`
	}
	if err := p.getJSON(ctx, u, &resp); err != nil {
		return nil, err
	}
	for i := range resp.Results {
		rawID := resp.Results[i].ID
		if rawID == "" {
			rawID = resp.Results[i].MiruroID
		}
		resp.Results[i].ID = rawID
		resp.Results[i].ShowID = FormatShowID(p.cfg.ID, rawID)
		resp.Results[i].MiruroID = resp.Results[i].ShowID
		resp.Results[i].ProviderID = p.cfg.ID
		resp.Results[i].ProviderName = p.cfg.Name
		resp.Results[i].Adult = p.cfg.Adult
	}
	return resp.Results, nil
}

func (p *HTTPProvider) Episodes(ctx context.Context, showID string) ([]miruro.EpisodeInfo, error) {
	u := fmt.Sprintf("%s/episodes/%s", p.cfg.BaseURL, url.PathEscape(showID))
	var resp struct {
		Episodes []miruro.EpisodeInfo `json:"episodes"`
	}
	if err := p.getJSON(ctx, u, &resp); err != nil {
		return nil, err
	}
	return resp.Episodes, nil
}

func (p *HTTPProvider) Streams(ctx context.Context, showID, ep, mode string) ([]miruro.Stream, error) {
	u := fmt.Sprintf("%s/streams/%s/%s?mode=%s", p.cfg.BaseURL, url.PathEscape(showID), url.PathEscape(ep), url.QueryEscape(mode))
	var resp struct {
		Streams []miruro.Stream `json:"streams"`
	}
	if err := p.getJSON(ctx, u, &resp); err != nil {
		return nil, err
	}
	if len(resp.Streams) == 0 {
		return nil, miruro.ErrNoStreams
	}
	return resp.Streams, nil
}

func (p *HTTPProvider) getJSON(ctx context.Context, target string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range p.cfg.Headers {
		req.Header.Set(k, v)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("provider %s HTTP %d", p.cfg.ID, resp.StatusCode)
	}
	const maxProviderRespBytes = 4 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxProviderRespBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxProviderRespBytes {
		return fmt.Errorf("provider %s response exceeds %d bytes", p.cfg.ID, maxProviderRespBytes)
	}
	return json.Unmarshal(data, dst)
}
