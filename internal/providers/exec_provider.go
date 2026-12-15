// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Cat-Ling/ani-web/internal/miruro"
)

const (
	maxPluginOutputBytes = 4 << 20 // 4 MiB
	defaultPluginTimeout = 15 * time.Second
)

// PluginManifest is returned when a drop-in executable plugin is invoked with "manifest".
type PluginManifest struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Adult    bool   `json:"adult"`
	Priority int    `json:"priority,omitempty"`
}

// ExecProvider wraps a drop-in executable plugin discovered in a providers directory
// (yt-dlp-style drop-in extensibility with zero daemon or port setup).
//
// Plugin CLI contract (JSON on stdout, exit 0 on success):
//   - <plugin> manifest                       -> {"id","name","adult","priority"}
//   - <plugin> search <query>                 -> {"results":[{"id","title","english_title","romaji_title","anilist_id"}]}
//   - <plugin> episodes <showID>              -> {"episodes":[{"number","title","filler"}]}
//   - <plugin> streams <showID> <ep> <mode>   -> {"streams":[{"url","quality","server","hls","referer","origin","subtitles"}]}
type ExecProvider struct {
	path     string
	manifest PluginManifest
	timeout  time.Duration
}

// NewExecProvider probes an executable file via "<path> manifest" and returns an ExecProvider.
func NewExecProvider(ctx context.Context, binPath string) (*ExecProvider, error) {
	info, err := os.Stat(binPath)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, errors.New("plugin path is a directory")
	}
	// Require executable bit and reject world-writable binaries.
	mode := info.Mode().Perm()
	if mode&0o111 == 0 {
		return nil, errors.New("plugin is not executable")
	}
	if mode&0o002 != 0 {
		return nil, errors.New("refusing world-writable plugin binary")
	}

	p := &ExecProvider{
		path:    binPath,
		timeout: defaultPluginTimeout,
	}
	var mf PluginManifest
	if err := p.runJSON(ctx, &mf, "manifest"); err != nil {
		return nil, fmt.Errorf("probe plugin %s: %w", filepath.Base(binPath), err)
	}
	mf.ID = strings.ToLower(strings.TrimSpace(mf.ID))
	mf.Name = strings.TrimSpace(mf.Name)
	if mf.ID == "" {
		return nil, fmt.Errorf("plugin %s manifest missing id", filepath.Base(binPath))
	}
	if mf.Name == "" {
		mf.Name = mf.ID
	}
	p.manifest = mf
	return p, nil
}

// DiscoverExecProviders scans dir for executable drop-in plugins, probes their
// manifests, and returns them sorted by Priority (ascending) then ID.
func DiscoverExecProviders(ctx context.Context, dir string) ([]Provider, []error) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, []error{err}
	}

	var found []*ExecProvider
	var errs []error
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		full := filepath.Join(dir, entry.Name())
		info, statErr := entry.Info()
		if statErr != nil || info.Mode().Perm()&0o111 == 0 {
			continue
		}
		ep, loadErr := NewExecProvider(ctx, full)
		if loadErr != nil {
			errs = append(errs, loadErr)
			continue
		}
		found = append(found, ep)
	}

	sort.Slice(found, func(i, j int) bool {
		pi, pj := found[i].manifest.Priority, found[j].manifest.Priority
		if pi == 0 {
			pi = 100
		}
		if pj == 0 {
			pj = 100
		}
		if pi != pj {
			return pi < pj
		}
		return found[i].manifest.ID < found[j].manifest.ID
	})

	out := make([]Provider, 0, len(found))
	for _, ep := range found {
		out = append(out, ep)
	}
	return out, errs
}

func (p *ExecProvider) ID() string   { return p.manifest.ID }
func (p *ExecProvider) Name() string { return p.manifest.Name }
func (p *ExecProvider) Adult() bool  { return p.manifest.Adult }

func (p *ExecProvider) Search(ctx context.Context, query string) ([]SearchResult, error) {
	var resp struct {
		Results []SearchResult `json:"results"`
	}
	if err := p.runJSON(ctx, &resp, "search", query); err != nil {
		return nil, err
	}
	for i := range resp.Results {
		rawID := resp.Results[i].ID
		if rawID == "" {
			rawID = resp.Results[i].MiruroID
		}
		resp.Results[i].ID = rawID
		resp.Results[i].ShowID = FormatShowID(p.manifest.ID, rawID)
		resp.Results[i].MiruroID = resp.Results[i].ShowID
		resp.Results[i].ProviderID = p.manifest.ID
		resp.Results[i].ProviderName = p.manifest.Name
		resp.Results[i].Adult = p.manifest.Adult
	}
	return resp.Results, nil
}

func (p *ExecProvider) Episodes(ctx context.Context, showID string) ([]miruro.EpisodeInfo, error) {
	var resp struct {
		Episodes []miruro.EpisodeInfo `json:"episodes"`
	}
	if err := p.runJSON(ctx, &resp, "episodes", showID); err != nil {
		return nil, err
	}
	return resp.Episodes, nil
}

func (p *ExecProvider) Streams(ctx context.Context, showID, ep, mode string) ([]miruro.Stream, error) {
	var resp struct {
		Streams []miruro.Stream `json:"streams"`
	}
	if err := p.runJSON(ctx, &resp, "streams", showID, ep, mode); err != nil {
		return nil, err
	}
	if len(resp.Streams) == 0 {
		return nil, miruro.ErrNoStreams
	}
	return resp.Streams, nil
}

func (p *ExecProvider) runJSON(ctx context.Context, dst any, args ...string) error {
	runCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, p.path, args...)
	// Strip sensitive AniList secrets and OAuth tokens from plugin environment.
	cmd.Env = sanitizedPluginEnv()

	var stderr bytes.Buffer
	cmd.Stderr = &limitedBuffer{buf: &stderr, max: 4096}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	data, readErr := io.ReadAll(io.LimitReader(stdout, maxPluginOutputBytes+1))
	waitErr := cmd.Wait()
	if readErr != nil {
		return readErr
	}
	if waitErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("plugin %s failed: %s", p.manifest.ID, msg)
		}
		return fmt.Errorf("plugin %s failed: %w", p.manifest.ID, waitErr)
	}
	if len(data) > maxPluginOutputBytes {
		return fmt.Errorf("plugin %s output exceeds %d bytes", p.manifest.ID, maxPluginOutputBytes)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("decode plugin %s output: %w", p.manifest.ID, err)
	}
	return nil
}

// sanitizedPluginEnv passes only standard OS/runtime variables to child plugins,
// stripping ANILIST_CLIENT_SECRET and other sensitive env vars.
func sanitizedPluginEnv() []string {
	allow := []string{"PATH", "HOME", "TMPDIR", "LANG", "LC_ALL", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy", "SSL_CERT_FILE", "SSL_CERT_DIR"}
	out := make([]string, 0, len(allow))
	for _, k := range allow {
		if v, ok := os.LookupEnv(k); ok {
			out = append(out, k+"="+v)
		}
	}
	return out
}

type limitedBuffer struct {
	buf *bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	rem := l.max - l.buf.Len()
	if rem > 0 {
		if len(p) > rem {
			_, _ = l.buf.Write(p[:rem])
		} else {
			_, _ = l.buf.Write(p)
		}
	}
	return len(p), nil
}
