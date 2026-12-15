// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"net/http"
	"strconv"
	"strings"
)

const (
	ageStatusUnknown = "unknown"
	ageStatusAdult   = "adult"
	ageStatusMinor   = "minor"
)

// AgeSignal represents an attested age bracket or numeric age signal sent by a
// compliant device, browser hint, or upstream proxy/edge worker.
type AgeSignal struct {
	Status string `json:"status"`
	Source string `json:"source,omitempty"`
}

var ageSignalHeaders = []string{
	"Sec-CH-Age-Bracket",
	"Sec-Age-Bracket",
	"CF-Age-Range",
	"X-Age-Bracket",
	"X-Age-Range",
	"Age-Range",
	"X-User-Age",
	"X-Verified-Age",
	"X-Age-Verified",
}

func detectAgeSignal(r *http.Request) AgeSignal {
	if r == nil {
		return AgeSignal{Status: ageStatusUnknown}
	}
	var adult AgeSignal
	for _, hdr := range ageSignalHeaders {
		raw := strings.TrimSpace(r.Header.Get(hdr))
		if raw == "" {
			continue
		}
		switch parseAgeSignalValue(hdr, raw) {
		case ageStatusMinor:
			// Fail closed: any minor signal overrides adult signals across headers.
			return AgeSignal{Status: ageStatusMinor, Source: hdr}
		case ageStatusAdult:
			if adult.Status == "" {
				adult = AgeSignal{Status: ageStatusAdult, Source: hdr}
			}
		}
	}
	if adult.Status != "" {
		return adult
	}
	return AgeSignal{Status: ageStatusUnknown}
}

func parseAgeSignalValue(header, raw string) string {
	val := strings.Trim(strings.ToLower(strings.TrimSpace(raw)), `"'`)
	if val == "" {
		return ageStatusUnknown
	}

	switch val {
	case "18+", "21+", "adult", "over18", "over-18", "verified_adult", "18plus":
		return ageStatusAdult
	case "minor", "child", "teen", "under18", "under-18", "<18", "underage":
		return ageStatusMinor
	}

	if strings.EqualFold(header, "X-Age-Verified") {
		switch val {
		case "true", "1", "yes", "adult":
			return ageStatusAdult
		case "false", "0", "no", "minor":
			return ageStatusMinor
		}
	}

	// Range forms such as "13-17", "16-17", "18-24", "18..99", "25+".
	val = strings.TrimSuffix(val, "+")
	sep := "-"
	if strings.Contains(val, "..") {
		sep = ".."
	}
	if loStr, hiStr, ok := strings.Cut(val, sep); ok {
		lo, errLo := strconv.Atoi(strings.TrimSpace(loStr))
		hi, errHi := strconv.Atoi(strings.TrimSpace(hiStr))
		if errLo == nil && errHi == nil && lo >= 0 && hi >= lo {
			if lo < 18 || hi < 18 {
				return ageStatusMinor
			}
			return ageStatusAdult
		}
		return ageStatusUnknown
	}

	if n, err := strconv.Atoi(val); err == nil && n > 0 && n <= 130 {
		if n >= 18 {
			return ageStatusAdult
		}
		return ageStatusMinor
	}

	return ageStatusUnknown
}
