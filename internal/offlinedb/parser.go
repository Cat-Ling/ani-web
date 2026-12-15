// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package offlinedb

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/klauspost/compress/zstd"
)

type rawRecord struct {
	Sources      []string `json:"sources"`
	Title        string   `json:"title"`
	Type         string   `json:"type"`
	Episodes     int      `json:"episodes"`
	Status       string   `json:"status"`
	AnimeSeason  struct {
		Season string `json:"season"`
		Year   int    `json:"year"`
	} `json:"animeSeason"`
	Picture  string `json:"picture"`
	Thumb    string `json:"thumbnail"`
	Duration struct {
		Value float64 `json:"value"`
		Unit  string  `json:"unit"`
	} `json:"duration"`
	Score struct {
		AGM    float64 `json:"arithmeticGeometricMean"`
		Mean   float64 `json:"arithmeticMean"`
		Median float64 `json:"median"`
	} `json:"score"`
	Synonyms     []string `json:"synonyms"`
	Studios      []string `json:"studios"`
	Tags         []string `json:"tags"`
	RelatedAnime []string `json:"relatedAnime"`
}

var zstdMagic = []byte{0x28, 0xb5, 0x2f, 0xfd}

// ParseStream parses either raw JSON, JSONL (one anime object per line after a header
// metadata object), or zstd-compressed variants of either format.
func ParseStream(r io.Reader) ([]Record, string, error) {
	if r == nil {
		return nil, "", errors.New("offlinedb: nil reader")
	}

	br := bufio.NewReaderSize(r, 64*1024)
	head, peekErr := br.Peek(4)
	if peekErr != nil && !errors.Is(peekErr, io.EOF) && !errors.Is(peekErr, bufio.ErrBufferFull) {
		return nil, "", fmt.Errorf("offlinedb: peek stream: %w", peekErr)
	}

	var src io.Reader = br
	if len(head) == 4 && string(head) == string(zstdMagic) {
		zr, err := zstd.NewReader(br, zstd.WithDecoderMaxWindow(256<<20), zstd.WithDecoderMaxMemory(512<<20))
		if err != nil {
			return nil, "", fmt.Errorf("offlinedb: open zstd stream: %w", err)
		}
		defer zr.Close()
		src = zr
	}

	limited := io.LimitReader(src, maxDecodedBytes+1)
	dec := json.NewDecoder(limited)

	tok, err := dec.Token()
	if err != nil {
		return nil, "", fmt.Errorf("offlinedb: invalid json stream: %w", err)
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return nil, "", errors.New("offlinedb: expected root JSON object")
	}

	var (
		lastUpdate  string
		sawData     bool
		records     []Record
		relPending  [][]string
		urlToAni    = make(map[string]int, 4096)
	)

	appendRaw := func(raw rawRecord) {
		rec := normalizeRawRecord(raw)
		if rec.Title == "" && rec.AniListID == 0 && rec.MALID == 0 {
			return
		}
		if rec.AniListID > 0 {
			for _, u := range raw.Sources {
				if norm := normalizeSourceURL(u); norm != "" {
					urlToAni[norm] = rec.AniListID
				}
			}
		}
		records = append(records, rec)
		relPending = append(relPending, raw.RelatedAnime)
	}

	// Read keys of first JSON object (either monolithic {lastUpdate, data:[...]}
	// or JSONL header line {lastUpdate, ...} or single record).
	var firstObjRaw rawRecord
	hasRecordFields := false

	for dec.More() {
		ktok, kerr := dec.Token()
		if kerr != nil {
			return nil, "", fmt.Errorf("offlinedb: decode header key: %w", kerr)
		}
		key, _ := ktok.(string)
		switch key {
		case "lastUpdate":
			if err := dec.Decode(&lastUpdate); err != nil {
				return nil, "", fmt.Errorf("offlinedb: decode lastUpdate: %w", err)
			}
		case "data":
			sawData = true
			arrTok, aErr := dec.Token()
			if aErr != nil {
				return nil, "", fmt.Errorf("offlinedb: decode data array start: %w", aErr)
			}
			arrDelim, ok := arrTok.(json.Delim)
			if !ok || arrDelim != '[' {
				return nil, "", errors.New("offlinedb: expected data array")
			}
			for dec.More() {
				var raw rawRecord
				if err := dec.Decode(&raw); err != nil {
					return nil, "", fmt.Errorf("offlinedb: decode entry: %w", err)
				}
				appendRaw(raw)
			}
			if _, err := dec.Token(); err != nil { // consume ']'
				return nil, "", fmt.Errorf("offlinedb: decode data array end: %w", err)
			}
		case "sources":
			hasRecordFields = true
			if err := dec.Decode(&firstObjRaw.Sources); err != nil {
				return nil, "", err
			}
		case "title":
			hasRecordFields = true
			if err := dec.Decode(&firstObjRaw.Title); err != nil {
				return nil, "", err
			}
		case "type":
			if err := dec.Decode(&firstObjRaw.Type); err != nil {
				return nil, "", err
			}
		case "episodes":
			if err := dec.Decode(&firstObjRaw.Episodes); err != nil {
				return nil, "", err
			}
		case "status":
			if err := dec.Decode(&firstObjRaw.Status); err != nil {
				return nil, "", err
			}
		case "animeSeason":
			if err := dec.Decode(&firstObjRaw.AnimeSeason); err != nil {
				return nil, "", err
			}
		case "picture":
			if err := dec.Decode(&firstObjRaw.Picture); err != nil {
				return nil, "", err
			}
		case "thumbnail":
			if err := dec.Decode(&firstObjRaw.Thumb); err != nil {
				return nil, "", err
			}
		case "duration":
			if err := dec.Decode(&firstObjRaw.Duration); err != nil {
				return nil, "", err
			}
		case "score":
			if err := dec.Decode(&firstObjRaw.Score); err != nil {
				return nil, "", err
			}
		case "synonyms":
			if err := dec.Decode(&firstObjRaw.Synonyms); err != nil {
				return nil, "", err
			}
		case "studios":
			if err := dec.Decode(&firstObjRaw.Studios); err != nil {
				return nil, "", err
			}
		case "tags":
			if err := dec.Decode(&firstObjRaw.Tags); err != nil {
				return nil, "", err
			}
		case "relatedAnime":
			if err := dec.Decode(&firstObjRaw.RelatedAnime); err != nil {
				return nil, "", err
			}
		default:
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return nil, "", fmt.Errorf("offlinedb: skip key %q: %w", key, err)
			}
		}
	}
	if _, err := dec.Token(); err != nil { // consume closing '}' of root object
		return nil, "", fmt.Errorf("offlinedb: decode root end: %w", err)
	}
	if !sawData && hasRecordFields {
		appendRaw(firstObjRaw)
	}

	// For JSONL streams, read remaining lines/objects sequentially.
	if !sawData {
		for {
			var raw rawRecord
			if err := dec.Decode(&raw); err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				return nil, "", fmt.Errorf("offlinedb: decode jsonl record: %w", err)
			}
			appendRaw(raw)
		}
	}

	// Resolve relatedAnime URLs to AniList IDs in a single pass.
	for i := range records {
		rels := relPending[i]
		if len(rels) == 0 {
			continue
		}
		var out []int
		seen := make(map[int]struct{}, min(len(rels), 16))
		for _, ru := range rels {
			id := extractAniListID(ru)
			if id <= 0 {
				id = urlToAni[normalizeSourceURL(ru)]
			}
			if id <= 0 || id == records[i].AniListID {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
			if len(out) >= 24 {
				break
			}
		}
		records[i].RelatedAniListIDs = out
	}

	return records, strings.TrimSpace(lastUpdate), nil
}

func normalizeRawRecord(raw rawRecord) Record {
	rec := Record{
		Title:        strings.TrimSpace(raw.Title),
		Format:       mapFormat(raw.Type),
		Status:       mapStatus(raw.Status),
		Episodes:     max(0, raw.Episodes),
		Season:       mapSeason(raw.AnimeSeason.Season),
		SeasonYear:   raw.AnimeSeason.Year,
		PosterURL:    strings.TrimSpace(raw.Picture),
		ThumbURL:     strings.TrimSpace(raw.Thumb),
		Synonyms:     dedupeCleanStrings(raw.Synonyms, 16),
		Studios:      dedupeTitleStrings(raw.Studios, 8),
		Tags:         dedupeTitleStrings(raw.Tags, 24),
	}

	for _, u := range raw.Sources {
		alID, malID, adbID, kitsuID := parseSourceID(u)
		if rec.AniListID == 0 && alID > 0 {
			rec.AniListID = alID
		}
		if rec.MALID == 0 && malID > 0 {
			rec.MALID = malID
		}
		if rec.AniDBID == 0 && adbID > 0 {
			rec.AniDBID = adbID
		}
		if rec.KitsuID == 0 && kitsuID > 0 {
			rec.KitsuID = kitsuID
		}
	}

	// Duration
	durVal := raw.Duration.Value
	if durVal > 0 {
		switch strings.ToUpper(strings.TrimSpace(raw.Duration.Unit)) {
		case "SECONDS", "":
			rec.DurationMin = max(1, int(math.Round(durVal/60.0)))
		case "MINUTES":
			rec.DurationMin = max(1, int(math.Round(durVal)))
		case "HOURS":
			rec.DurationMin = max(1, int(math.Round(durVal*60.0)))
		}
	}

	// Score scaled 1..10 -> 0..100
	s := raw.Score.AGM
	if s <= 0 {
		s = raw.Score.Mean
	}
	if s <= 0 {
		s = raw.Score.Median
	}
	if s > 0 {
		scaled := int(math.Round(s * 10.0))
		if scaled > 100 {
			scaled = 100
		}
		rec.AverageScore = scaled
	}

	// Adult tag classification
	for _, t := range raw.Tags {
		lt := strings.ToLower(strings.TrimSpace(t))
		if lt == "hentai" || lt == "adult audience only" || lt == "erotica" {
			rec.IsAdult = true
			break
		}
	}

	return rec
}

func normalizeSourceURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	p := strings.Trim(u.Path, "/")
	if host == "" || p == "" {
		return ""
	}
	return host + "/" + p
}

func extractAniListID(raw string) int {
	alID, _, _, _ := parseSourceID(raw)
	return alID
}

func parseSourceID(raw string) (anilistID, malID, anidbID, kitsuID int) {
	norm := normalizeSourceURL(raw)
	if norm == "" {
		return 0, 0, 0, 0
	}
	host, rest, ok := strings.Cut(norm, "/")
	if !ok {
		return 0, 0, 0, 0
	}
	prefix, idPart, ok := strings.Cut(rest, "/")
	if !ok || prefix != "anime" {
		return 0, 0, 0, 0
	}
	idStr, _, _ := strings.Cut(idPart, "/")
	n, err := strconv.Atoi(idStr)
	if err != nil || n <= 0 {
		return 0, 0, 0, 0
	}
	switch host {
	case "anilist.co":
		return n, 0, 0, 0
	case "myanimelist.net":
		return 0, n, 0, 0
	case "anidb.net":
		return 0, 0, n, 0
	case "kitsu.app", "kitsu.io":
		return 0, 0, 0, n
	default:
		return 0, 0, 0, 0
	}
}

func mapFormat(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "TV", "MOVIE", "OVA", "ONA", "SPECIAL":
		return strings.ToUpper(strings.TrimSpace(raw))
	default:
		return ""
	}
}

func mapStatus(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "FINISHED":
		return "FINISHED"
	case "ONGOING":
		return "RELEASING"
	case "UPCOMING":
		return "NOT_YET_RELEASED"
	default:
		return ""
	}
}

func mapSeason(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "WINTER", "SPRING", "SUMMER", "FALL":
		return strings.ToUpper(strings.TrimSpace(raw))
	default:
		return ""
	}
}

func dedupeCleanStrings(items []string, limit int) []string {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, min(len(items), limit))
	out := make([]string, 0, min(len(items), limit))
	for _, s := range items {
		t := strings.TrimSpace(s)
		if t == "" {
			continue
		}
		k := strings.ToLower(t)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, t)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func dedupeTitleStrings(items []string, limit int) []string {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, min(len(items), limit))
	out := make([]string, 0, min(len(items), limit))
	for _, s := range items {
		t := strings.TrimSpace(s)
		if t == "" {
			continue
		}
		k := strings.ToLower(t)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, capitalizeWords(t))
		if len(out) >= limit {
			break
		}
	}
	return out
}

func capitalizeWords(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		runes := []rune(w)
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
			words[i] = string(runes)
		}
	}
	return strings.Join(words, " ")
}

// NormalizeTitle produces a normalized lowercase ASCII alphanumeric title string
// for exact/prefix matching.
func NormalizeTitle(s string) string {
	return strings.Join(Tokenize(s), " ")
}

// Tokenize extracts deduplicated lowercase alphanumeric tokens from s.
func Tokenize(s string) []string {
	if s == "" {
		return nil
	}
	var (
		tokens []string
		buf    strings.Builder
		seen   = make(map[string]struct{}, 8)
	)
	flush := func() {
		if buf.Len() == 0 {
			return
		}
		tok := buf.String()
		buf.Reset()
		if len(tok) == 1 && !('0' <= tok[0] && tok[0] <= '9') {
			return
		}
		if _, dup := seen[tok]; !dup {
			seen[tok] = struct{}{}
			tokens = append(tokens, tok)
		}
	}
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			buf.WriteRune(r)
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
			buf.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return tokens
}
