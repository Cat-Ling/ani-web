// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package extensions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Cat-Ling/ani-web/internal/httpx"
)

const (
	defaultExtUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	maxExtRespBytes     = 8 << 20
)

// ErrCloudflareBlocked indicates an upstream challenge blocked direct HTTP access.
var ErrCloudflareBlocked = errors.New("extension upstream blocked by cloudflare challenge")

// Runtime provides pooled HTTP, retry, curl fallback, and logging primitives to extensions.
type Runtime struct {
	HTTPClient *http.Client
	Retry      httpx.RetryPolicy
	UserAgent  string
	CurlBin    string
	Logger     *slog.Logger
}

// NewRuntime constructs a Runtime with safe pooled HTTP defaults.
func NewRuntime(httpClient *http.Client, curlBin string, logger *slog.Logger) *Runtime {
	if httpClient == nil {
		httpClient = &http.Client{
			Transport:     httpx.NewSafeTransport(),
			Timeout:       20 * time.Second,
			CheckRedirect: httpx.SafeCheckRedirect,
		}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Runtime{
		HTTPClient: httpClient,
		Retry:      httpx.DefaultRetryPolicy(),
		UserAgent:  defaultExtUserAgent,
		CurlBin:    httpx.DetectCurlBin(curlBin),
		Logger:     logger,
	}
}

// FetchText performs a GET request using native Go HTTP first and falls back to
// curl-impersonate/curl only if blocked by Cloudflare or HTTP 403.
func (r *Runtime) FetchText(ctx context.Context, rawURL string, headers map[string]string) (string, error) {
	resp, err := httpx.DoWithRetry(ctx, r.HTTPClient, r.Retry, func(reqCtx context.Context) (*http.Request, error) {
		req, reqErr := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
		if reqErr != nil {
			return nil, fmt.Errorf("build get request: %w", reqErr)
		}
		r.applyHeaders(req, headers)
		return req, nil
	})
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxExtRespBytes+1))
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}
	if len(data) > maxExtRespBytes {
		return "", fmt.Errorf("read response: upstream exceeds %d bytes", maxExtRespBytes)
	}
	body := string(data)

	if isChallengePage(resp.StatusCode, body) || resp.StatusCode == http.StatusForbidden {
		if r.CurlBin != "" {
			if curlBody, curlErr := r.fetchViaCurl(ctx, rawURL, headers); curlErr == nil {
				return curlBody, nil
			}
		}
		return "", ErrCloudflareBlocked
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("upstream HTTP %d from %s", resp.StatusCode, rawURL)
	}
	return body, nil
}

// FetchJSON performs a GET request and unmarshals the JSON response into dst.
func (r *Runtime) FetchJSON(ctx context.Context, rawURL string, headers map[string]string, dst any) error {
	text, err := r.FetchText(ctx, rawURL, headers)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(text), dst); err != nil {
		return fmt.Errorf("decode json from %s: %w", rawURL, err)
	}
	return nil
}

// PostJSON sends a JSON POST request and decodes the JSON response into dst.
func (r *Runtime) PostJSON(ctx context.Context, rawURL string, payload any, headers map[string]string, dst any) error {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal post json: %w", err)
	}
	return r.postAndDecode(ctx, rawURL, "application/json", bodyBytes, headers, dst)
}

// PostFormJSON sends a URL-encoded form POST request and decodes JSON into dst.
func (r *Runtime) PostFormJSON(ctx context.Context, rawURL string, form url.Values, headers map[string]string, dst any) error {
	return r.postAndDecode(ctx, rawURL, "application/x-www-form-urlencoded", []byte(form.Encode()), headers, dst)
}

// PostFormText sends a URL-encoded form POST request and returns the raw response body.
func (r *Runtime) PostFormText(ctx context.Context, rawURL string, form url.Values, headers map[string]string) (string, error) {
	data, err := r.postRaw(ctx, rawURL, "application/x-www-form-urlencoded", []byte(form.Encode()), headers, "text/html,application/xhtml+xml,*/*;q=0.8")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (r *Runtime) postAndDecode(ctx context.Context, rawURL, contentType string, bodyBytes []byte, headers map[string]string, dst any) error {
	data, err := r.postRaw(ctx, rawURL, contentType, bodyBytes, headers, "application/json, text/plain, */*")
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("decode post json from %s: %w", rawURL, err)
	}
	return nil
}

func (r *Runtime) postRaw(ctx context.Context, rawURL, contentType string, bodyBytes []byte, headers map[string]string, defaultAccept string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("build post request: %w", err)
	}
	r.applyHeaders(req, headers)
	req.Header.Set("Content-Type", contentType)
	if req.Header.Get("Accept") == "" && defaultAccept != "" {
		req.Header.Set("Accept", defaultAccept)
	}

	resp, err := r.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxExtRespBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read post response: %w", err)
	}
	if len(data) > maxExtRespBytes {
		return nil, fmt.Errorf("read post response: upstream exceeds %d bytes", maxExtRespBytes)
	}
	if isChallengePage(resp.StatusCode, string(data)) {
		return nil, ErrCloudflareBlocked
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream HTTP %d from %s", resp.StatusCode, rawURL)
	}
	return data, nil
}

// HeadOK checks whether a HEAD request succeeds with a 2xx status code.
func (r *Runtime) HeadOK(ctx context.Context, rawURL string, headers map[string]string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
	if err != nil {
		return false
	}
	r.applyHeaders(req, headers)
	resp, err := r.HTTPClient.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func (r *Runtime) applyHeaders(req *http.Request, headers map[string]string) {
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", r.UserAgent)
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json,*/*;q=0.8")
	}
	if req.Header.Get("Accept-Language") == "" {
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	}
	for k, v := range headers {
		if strings.TrimSpace(k) != "" && v != "" {
			req.Header.Set(k, v)
		}
	}
}

func (r *Runtime) fetchViaCurl(ctx context.Context, rawURL string, headers map[string]string) (string, error) {
	if err := httpx.ValidatePublicURL(rawURL); err != nil {
		return "", err
	}
	args := []string{
		"-fsSL",
		"--proto", "=http,https",
		"--proto-redir", "=http,https",
		"--max-filesize", fmt.Sprintf("%d", maxExtRespBytes),
		"-A", r.UserAgent,
		"--max-time", "15",
	}
	for k, v := range headers {
		kClean := strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "").Replace(k))
		vClean := strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "").Replace(v))
		if kClean != "" && vClean != "" {
			args = append(args, "-H", kClean+": "+vClean)
		}
	}
	args = append(args, "--", rawURL)

	cmd := exec.CommandContext(ctx, r.CurlBin, args...)
	cmd.Env = sanitizedCurlEnv()

	stdout := &httpx.BoundedBuffer{Limit: maxExtRespBytes}
	stderr := &httpx.BoundedBuffer{Limit: 16 << 10}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.Buf.String())
		if msg != "" {
			return "", fmt.Errorf("curl fetch: %s", msg)
		}
		return "", fmt.Errorf("curl fetch: %w", err)
	}
	body := stdout.Buf.String()
	if isChallengePage(200, body) {
		return "", ErrCloudflareBlocked
	}
	return body, nil
}

func sanitizedCurlEnv() []string {
	env := []string{"LC_ALL=C"}
	for _, k := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy", "SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

func isChallengePage(status int, body string) bool {
	lower := strings.ToLower(body)
	if strings.Contains(lower, "<title>just a moment") || strings.Contains(lower, "cf-challenge") {
		return true
	}
	return status == http.StatusForbidden && strings.Contains(lower, "cloudflare")
}
