// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package providers

import (
	"strings"
	"unicode"
)

// MinMatchScore is the minimum normalized similarity required to accept a
// provider search result, preventing unrelated popularity-sorted false positives.
const MinMatchScore = 0.72

// NormalizeTitle folds a title to lowercase alphanumeric space-separated tokens.
func NormalizeTitle(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := true
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

// ScoreTitle returns a [0, 1] similarity score between target and candidate titles.
func ScoreTitle(target, candidate string) float64 {
	nt := NormalizeTitle(target)
	nc := NormalizeTitle(candidate)
	if sc := scoreNormalized(nt, nc); sc >= 0.85 {
		return sc
	} else {
		st := stripNoiseSuffixes(nt)
		sc2 := stripNoiseSuffixes(nc)
		if st != "" && sc2 != "" && (st != nt || sc2 != nc) {
			if stripped := scoreNormalized(st, sc2); stripped > sc {
				return stripped
			}
		}
		return sc
	}
}

func scoreNormalized(nt, nc string) float64 {
	if nt == "" || nc == "" {
		return 0
	}
	if nt == nc {
		return 1.0
	}

	// Whole-word substring match for sufficiently long titles with close length.
	minLen := len(nt)
	maxLen := len(nc)
	if minLen > maxLen {
		minLen, maxLen = maxLen, minLen
	}
	if minLen >= 12 && float64(minLen)/float64(maxLen) >= 0.55 {
		paddedT := " " + nt + " "
		paddedC := " " + nc + " "
		if strings.Contains(paddedT, paddedC) || strings.Contains(paddedC, paddedT) {
			return 0.88
		}
	}

	dice := diceBigrams(nt, nc)
	jacc := tokenJaccard(nt, nc)
	combined := 0.5*dice + 0.5*jacc
	if dice > combined {
		return dice
	}
	return combined
}

var noiseSuffixes = []string{
	" the animation",
	" uncensored",
	" censored",
	" ova",
	" raw",
	" hd",
}

func stripNoiseSuffixes(norm string) string {
	cur := strings.TrimSpace(norm)
	for {
		changed := false
		for _, suf := range noiseSuffixes {
			if strings.HasSuffix(cur, suf) {
				cur = strings.TrimSpace(strings.TrimSuffix(cur, suf))
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return cur
}

// BestTitleScore returns the highest ScoreTitle across all target and candidate variants.
func BestTitleScore(targets, candidates []string) float64 {
	best := 0.0
	for _, t := range targets {
		if strings.TrimSpace(t) == "" {
			continue
		}
		for _, c := range candidates {
			if strings.TrimSpace(c) == "" {
				continue
			}
			if sc := ScoreTitle(t, c); sc > best {
				best = sc
				if best >= 1.0 {
					return 1.0
				}
			}
		}
	}
	return best
}

func diceBigrams(a, b string) float64 {
	ra := []rune(a)
	rb := []rune(b)
	if len(ra) < 2 || len(rb) < 2 {
		if a == b {
			return 1.0
		}
		return 0
	}
	counts := make(map[string]int, len(ra)-1)
	for i := 0; i < len(ra)-1; i++ {
		bg := string(ra[i : i+2])
		counts[bg]++
	}
	inter := 0
	for i := 0; i < len(rb)-1; i++ {
		bg := string(rb[i : i+2])
		if counts[bg] > 0 {
			inter++
			counts[bg]--
		}
	}
	return (2.0 * float64(inter)) / float64((len(ra)-1)+(len(rb)-1))
}

func tokenJaccard(a, b string) float64 {
	ta := strings.Fields(a)
	tb := strings.Fields(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	setA := make(map[string]struct{}, len(ta))
	for _, tok := range ta {
		setA[tok] = struct{}{}
	}
	setB := make(map[string]struct{}, len(tb))
	inter := 0
	for _, tok := range tb {
		if _, dup := setB[tok]; dup {
			continue
		}
		setB[tok] = struct{}{}
		if _, ok := setA[tok]; ok {
			inter++
		}
	}
	union := len(setA) + len(setB) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}
