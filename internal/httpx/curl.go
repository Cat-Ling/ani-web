// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package httpx

import (
	"os/exec"
	"strings"
)

var curlCandidates = []string{
	"curl_firefox135",
	"curl_chrome136",
	"curl_chrome116",
	"curl_ff117",
	"curl",
}

// DetectCurlBin returns configured if non-empty, otherwise the first available
// curl-impersonate or curl binary in PATH (matching ani-cli failover order).
func DetectCurlBin(configured string) string {
	if s := strings.TrimSpace(configured); s != "" {
		return s
	}
	for _, name := range curlCandidates {
		if path, err := exec.LookPath(name); err == nil && path != "" {
			return path
		}
	}
	return ""
}
