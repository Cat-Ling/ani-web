// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package miruro

import (
	"cmp"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// StreamVariant represents a single quality variant inside an HLS master playlist.
type StreamVariant struct {
	Quality string
	URL     string
}

// ParseSearchPage extracts anime entries from a Miruro /search HTML response.
func ParseSearchPage(html string) []SearchResult {
	start := strings.Index(html, "items:[")
	if start < 0 {
		return []SearchResult{}
	}
	section := html[start+len("items:["):]
	if end := strings.Index(section, "],entityItems:"); end >= 0 {
		section = section[:end]
	} else if end := strings.Index(section, "],"); end >= 0 {
		section = section[:end]
	}

	results := []SearchResult{}
	chunks := strings.Split(section, `},{id:"`)
	for i, chunk := range chunks {
		if i == 0 {
			chunk = strings.TrimPrefix(chunk, `{id:"`)
		}
		miruroID, rest, ok := strings.Cut(chunk, `"`)
		if !ok || miruroID == "" {
			continue
		}

		extBlock := extractBraceBlock(rest, "external_ids:{")
		titleBlock := extractBraceBlock(rest, "title:{")

		anilistID := extractQuotedListFirst(extBlock, "anilist:[")
		malID := extractQuotedListFirst(extBlock, "mal:[")
		english := extractQuotedField(titleBlock, "english:")
		romaji := extractQuotedField(titleBlock, "romaji:")
		format := extractQuotedField(rest, "format:")

		title := english
		if title == "" {
			title = romaji
		}
		if title == "" {
			continue
		}

		results = append(results, SearchResult{
			MiruroID:     miruroID,
			AniListID:    anilistID,
			MALID:        malID,
			Title:        unescapeJSString(title),
			EnglishTitle: unescapeJSString(english),
			RomajiTitle:  unescapeJSString(romaji),
			Format:       unescapeJSString(format),
		})
	}

	return results
}

// ParseEpisodesPage extracts unique, numerically sorted episode numbers from
// a Miruro /watch HTML response.
func ParseEpisodesPage(html string) []string {
	seen := map[string]struct{}{}
	eps := []string{}

	scanPrefix := func(prefix string) {
		pos := 0
		for {
			idx := strings.Index(html[pos:], prefix)
			if idx < 0 {
				return
			}
			abs := pos + idx
			if abs > 0 {
				prev := html[abs-1]
				if prev != ',' && prev != '{' && prev != ';' && prev != '.' {
					pos = abs + len(prefix)
					continue
				}
			}
			start := abs + len(prefix)
			end := start
			seenDot := false
			for end < len(html) {
				ch := html[end]
				if ch >= '0' && ch <= '9' {
					end++
					continue
				}
				if ch == '.' && !seenDot && end > start && end+1 < len(html) && html[end+1] >= '0' && html[end+1] <= '9' {
					seenDot = true
					end++
					continue
				}
				break
			}
			if end > start {
				num := html[start:end]
				if _, ok := seen[num]; !ok {
					seen[num] = struct{}{}
					eps = append(eps, num)
				}
			}
			pos = end
		}
	}

	scanPrefix("number:")
	scanPrefix("number=")

	slices.SortFunc(eps, func(a, b string) int {
		fa, errA := strconv.ParseFloat(a, 64)
		fb, errB := strconv.ParseFloat(b, 64)
		if errA == nil && errB == nil {
			return cmp.Compare(fa, fb)
		}
		return cmp.Compare(a, b)
	})

	return eps
}

// ParseTracksPage extracts stream candidates and all subtitle tracks from a
// Miruro /watch HTML page. For sub mode, it collects both ssub and sub tracks
// (preferring ssub first) so users can switch between soft-sub and hard-sub
// servers when one provider fails.
func ParseTracksPage(html, mode string) []Stream {
	tracksIdx := strings.Index(html, "tracks:[")
	if tracksIdx < 0 {
		return []Stream{}
	}
	hoisted := html[:tracksIdx]
	tracksRaw := html[tracksIdx+len("tracks:["):]
	if cfgIdx := strings.Index(tracksRaw, "],config:"); cfgIdx >= 0 {
		tracksRaw = tracksRaw[:cfgIdx]
	}

	wanted := []string{"ssub", "sub"}
	if strings.EqualFold(mode, "dub") {
		wanted = []string{"dub"}
	}

	allStreams := []Stream{}
	seenURL := map[string]struct{}{}

	for _, kind := range wanted {
		marker := `{track:"` + kind + `"`
		idx := strings.Index(tracksRaw, marker)
		if idx < 0 {
			continue
		}
		trackChunk := tracksRaw[idx:]
		if nextIdx := strings.Index(trackChunk[len(marker):], `{track:"`); nextIdx >= 0 {
			trackChunk = trackChunk[:len(marker)+nextIdx]
		}

		for _, st := range parseTrackChunk(trackChunk, hoisted, kind) {
			if _, dup := seenURL[st.URL]; dup {
				continue
			}
			seenURL[st.URL] = struct{}{}
			allStreams = append(allStreams, st)
		}
	}

	return allStreams
}

// ParsePageSkipIntervals extracts intro/outro timestamps if embedded directly
// in the Miruro watch payload (e.g. intro:{start:90,end:180}, outro:{start:1320,end:1410}).
func ParsePageSkipIntervals(html string) []SkipInterval {
	out := []SkipInterval{}
	for _, spec := range []struct {
		key      string
		skipType string
		label    string
	}{
		{key: "intro:{", skipType: "op", label: "Skip Intro"},
		{key: "outro:{", skipType: "ed", label: "Skip Outro"},
	} {
		block := extractBraceBlock(html, spec.key)
		if block == "" {
			continue
		}
		startVal, okS := extractNumericField(block, "start:")
		endVal, okE := extractNumericField(block, "end:")
		if okS && okE && endVal > startVal {
			out = append(out, SkipInterval{
				Type:      spec.skipType,
				Label:     spec.label,
				StartTime: startVal,
				EndTime:   endVal,
			})
		}
	}
	return out
}

func parseTrackChunk(trackChunk, hoisted, trackKind string) []Stream {
	out := []Stream{}
	provParts := strings.Split(trackChunk, `{provider:"`)
	for _, prov := range provParts[1:] {
		provName, provRest, ok := strings.Cut(prov, `"`)
		if !ok {
			continue
		}

		subs := extractAllSubtitles(provRest, hoisted)
		defaultSubURL := pickDefaultEnglishSub(subs)

		srvParts := strings.Split(provRest, `{server:"`)
		for _, srv := range srvParts[1:] {
			srvName, srvRest, ok := strings.Cut(srv, `"`)
			if !ok || srvName == "" {
				continue
			}

			referer := extractQuotedField(srvRest, "Referer:")
			origin := extractQuotedField(srvRest, "Origin:")
			if origin == "" && referer != "" {
				origin = originFromURL(referer)
			}

			streamsBlock := extractBracketBlock(srvRest, "streams:[")
			if streamsBlock == "" {
				continue
			}

			streamParts := strings.Split(streamsBlock, `{url:"`)
			for _, st := range streamParts[1:] {
				rawURL, stRest, ok := strings.Cut(st, `"`)
				if !ok || rawURL == "" {
					continue
				}
				format := extractQuotedField(stRest, "format:")
				quality := extractQuotedField(stRest, "quality:")
				if quality == "" {
					quality = "Auto"
				}
				isHLS := strings.Contains(strings.ToLower(format), "hls") ||
					strings.Contains(strings.ToLower(rawURL), ".m3u8")

				out = append(out, Stream{
					Quality:     quality,
					Server:      srvName,
					Provider:    provName,
					Track:       trackKind,
					URL:         unescapeJSString(rawURL),
					Referer:     unescapeJSString(referer),
					Origin:      unescapeJSString(origin),
					HLS:         isHLS,
					SubtitleURL: defaultSubURL,
					Subtitles:   subs,
				})
			}
		}
	}
	return out
}

// ParseM3U8 parses an HLS master playlist, resolving relative stream and audio
// track URLs against baseURL.
func ParseM3U8(playlist, baseURL string) ([]StreamVariant, string) {
	if !strings.Contains(playlist, "#EXTM3U") {
		return nil, ""
	}

	lines := strings.Split(strings.ReplaceAll(playlist, "\r\n", "\n"), "\n")
	variants := []StreamVariant{}
	audioURL := ""
	defaultAudioFound := false

	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "#EXT-X-MEDIA:") && strings.Contains(line, "TYPE=AUDIO") {
			uri := extractAttrQuoted(line, "URI=")
			if uri != "" {
				resolved := resolveURL(baseURL, uri)
				if strings.Contains(line, "DEFAULT=YES") {
					audioURL = resolved
					defaultAudioFound = true
				} else if !defaultAudioFound && audioURL == "" {
					audioURL = resolved
				}
			}
			continue
		}

		if strings.HasPrefix(line, "#EXT-X-STREAM-INF:") {
			quality := parseResolutionQuality(line)
			for j := i + 1; j < len(lines); j++ {
				next := strings.TrimSpace(lines[j])
				if next == "" || strings.HasPrefix(next, "#") {
					continue
				}
				variants = append(variants, StreamVariant{
					Quality: quality,
					URL:     resolveURL(baseURL, next),
				})
				i = j
				break
			}
		}
	}

	if len(variants) == 0 {
		return []StreamVariant{{Quality: "default", URL: baseURL}}, audioURL
	}

	slices.SortStableFunc(variants, func(a, b StreamVariant) int {
		return cmp.Compare(qualityRank(b.Quality), qualityRank(a.Quality))
	})
	return variants, audioURL
}

// SelectQuality chooses the matching stream from a sorted slice of streams
// using ani-cli rules ("best", "worst", or substring match with subtitle preference).
func SelectQuality(streams []Stream, quality string) (Stream, bool) {
	if len(streams) == 0 {
		return Stream{}, false
	}

	q := strings.ToLower(strings.TrimSpace(quality))
	var selected Stream
	found := false

	switch q {
	case "", "best", "auto":
		selected = streams[0]
		found = true
	case "worst":
		for i := len(streams) - 1; i >= 0; i-- {
			if qualityRank(streams[i].Quality) > 0 {
				selected = streams[i]
				found = true
				break
			}
		}
	default:
		for _, s := range streams {
			if strings.Contains(strings.ToLower(s.Quality), q) ||
				slices.ContainsFunc(s.Qualities, func(v string) bool {
					return strings.Contains(strings.ToLower(v), q)
				}) {
				selected = s
				found = true
				break
			}
		}
	}

	if !found {
		selected = streams[0]
	}

	if selected.SubtitleURL == "" {
		for _, s := range streams {
			if s.Quality == selected.Quality && s.SubtitleURL != "" {
				selected = s
				break
			}
		}
	}

	return selected, true
}

// ParseSchedulePage extracts next sub and dub episode numbers and ISO datetimes
// from an animeschedule.net anime detail page.
func ParseSchedulePage(html string) (subEp, subDT, dubEp, dubDT string) {
	subEp = extractAfterMarker(html, `release-time-type-subs"`, `<span class="release-time-episode-number">Episode `, `<`)
	dubEp = extractAfterMarker(html, `release-time-type-dub"`, `<span class="release-time-episode-number">Episode `, `<`)
	subDT = extractAfterMarker(html, `class="countdown-time" datetime="`, ``, `"`)
	dubDT = extractAfterMarker(html, `class="countdown-time countdown-time-dub" datetime="`, ``, `"`)
	return subEp, subDT, dubEp, dubDT
}

func extractAllSubtitles(provBlock, hoisted string) []SubtitleTrack {
	tracks := []SubtitleTrack{}
	seen := map[string]struct{}{}

	addObj := func(obj string) {
		rawURL := extractQuotedField(obj, "file:")
		if rawURL == "" {
			rawURL = extractQuotedField(obj, "url:")
		}
		if rawURL == "" {
			return
		}
		cleanURL := unescapeJSString(rawURL)
		if _, dup := seen[cleanURL]; dup {
			return
		}
		lang := unescapeJSString(extractQuotedField(obj, "language:"))
		label := unescapeJSString(extractQuotedField(obj, "label:"))
		if label == "" {
			label = lang
		}
		if label == "" {
			label = "Subtitles"
		}
		if lang == "" {
			lang = "en"
		}
		// Skip thumbnail sprite VTT tracks.
		if strings.Contains(strings.ToLower(label), "thumbnail") || strings.Contains(strings.ToLower(lang), "thumb") {
			return
		}
		seen[cleanURL] = struct{}{}
		tracks = append(tracks, SubtitleTrack{
			Language: lang,
			Label:    label,
			URL:      cleanURL,
			Default:  strings.Contains(obj, "default:true"),
		})
	}

	// 1. Inline subtitles:[{...}] array.
	if inline := extractBracketBlock(provBlock, "subtitles:["); inline != "" {
		for _, part := range strings.Split(inline, "{") {
			if end := strings.IndexByte(part, '}'); end >= 0 {
				addObj(part[:end])
			}
		}
	}

	// 2. Hoisted JS variable reference: subtitles:a or subtitles:ab
	if len(tracks) == 0 {
		if idx := strings.Index(provBlock, "subtitles:"); idx >= 0 {
			after := provBlock[idx+len("subtitles:"):]
			end := 0
			for end < len(after) && ((after[end] >= 'a' && after[end] <= 'z') || (after[end] >= 'A' && after[end] <= 'Z') || after[end] == '_' || (end > 0 && after[end] >= '0' && after[end] <= '9')) {
				end++
			}
			if end > 0 && end < len(after) && (after[end] == ',' || after[end] == '}') {
				varName := after[:end]
				prefix := varName + "["
				pos := 0
				for {
					i := strings.Index(hoisted[pos:], prefix)
					if i < 0 {
						break
					}
					seg := hoisted[pos+i:]
					if semi := strings.IndexByte(seg, ';'); semi >= 0 {
						seg = seg[:semi]
					}
					if brace := strings.IndexByte(seg, '{'); brace >= 0 {
						addObj(seg[brace+1:])
					}
					pos += i + len(prefix)
				}
			}
		}
	}

	return tracks
}

func pickDefaultEnglishSub(subs []SubtitleTrack) string {
	best := ""
	for _, s := range subs {
		lowLang := strings.ToLower(s.Language)
		lowLabel := strings.ToLower(s.Label)
		isEng := lowLang == "en" || strings.HasPrefix(lowLang, "en-") || lowLang == "eng" ||
			strings.Contains(lowLang, "english") || strings.Contains(lowLabel, "english")
		if !isEng {
			continue
		}
		if s.Default {
			return s.URL
		}
		if best == "" {
			best = s.URL
		}
	}
	if best == "" && len(subs) > 0 {
		return subs[0].URL
	}
	return best
}

func extractNumericField(block, key string) (float64, bool) {
	idx := strings.Index(block, key)
	if idx < 0 {
		return 0, false
	}
	rest := strings.TrimSpace(block[idx+len(key):])
	end := 0
	for end < len(rest) && ((rest[end] >= '0' && rest[end] <= '9') || rest[end] == '.') {
		end++
	}
	if end == 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(rest[:end], 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func extractBraceBlock(s, marker string) string {
	idx := strings.Index(s, marker)
	if idx < 0 {
		return ""
	}
	rest := s[idx+len(marker):]
	depth := 1
	inQuote := false
	escaped := false
	for i := 0; i < len(rest); i++ {
		ch := rest[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && inQuote {
			escaped = true
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			continue
		}
		if ch == '{' {
			depth++
		} else if ch == '}' {
			depth--
			if depth == 0 {
				return rest[:i]
			}
		}
	}
	return rest
}

func extractBracketBlock(s, marker string) string {
	idx := strings.Index(s, marker)
	if idx < 0 {
		return ""
	}
	rest := s[idx+len(marker):]
	depth := 1
	inQuote := false
	escaped := false
	for i := 0; i < len(rest); i++ {
		ch := rest[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && inQuote {
			escaped = true
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			continue
		}
		if inQuote {
			continue
		}
		if ch == '[' {
			depth++
		} else if ch == ']' {
			depth--
			if depth == 0 {
				return rest[:i]
			}
		}
	}
	return rest
}

func extractQuotedListFirst(s, marker string) string {
	idx := strings.Index(s, marker)
	if idx < 0 {
		return ""
	}
	rest := s[idx+len(marker):]
	if !strings.HasPrefix(rest, `"`) {
		return ""
	}
	val, _, ok := cutJSQuoted(rest[1:])
	if !ok {
		return ""
	}
	return val
}

func extractQuotedField(s, key string) string {
	idx := strings.Index(s, key+`"`)
	if idx < 0 {
		return ""
	}
	rest := s[idx+len(key)+1:]
	val, _, ok := cutJSQuoted(rest)
	if !ok {
		return ""
	}
	return val
}

func cutJSQuoted(s string) (string, string, bool) {
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == '"' {
			return s[:i], s[i+1:], true
		}
	}
	return "", "", false
}

func unescapeJSString(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	r := strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\/`, `/`)
	return r.Replace(s)
}

func extractAttrQuoted(line, attr string) string {
	idx := strings.Index(line, attr+`"`)
	if idx < 0 {
		return ""
	}
	rest := line[idx+len(attr)+1:]
	val, _, ok := strings.Cut(rest, `"`)
	if !ok {
		return ""
	}
	return val
}

func parseResolutionQuality(streamInfLine string) string {
	idx := strings.Index(streamInfLine, "RESOLUTION=")
	if idx < 0 {
		return "default"
	}
	rest := streamInfLine[idx+len("RESOLUTION="):]
	if comma := strings.IndexByte(rest, ','); comma >= 0 {
		rest = rest[:comma]
	}
	_, height, ok := strings.Cut(rest, "x")
	if !ok {
		return "default"
	}
	height = strings.TrimSpace(height)
	if _, err := strconv.Atoi(height); err != nil {
		return "default"
	}
	return height + "p"
}

func resolveURL(baseURL, ref string) string {
	ref = strings.TrimSpace(ref)
	if strings.HasPrefix(ref, "//") {
		return "https:" + ref
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return ref
	}
	parsedRef, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return base.ResolveReference(parsedRef).String()
}

func originFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func qualityRank(q string) int {
	trimmed := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(q)), "p")
	n, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0
	}
	return n
}

func compareStreamsDesc(a, b Stream) int {
	// Prefer soft-sub (ssub) before hard-sub (sub) when available.
	if a.Track == "ssub" && b.Track != "ssub" {
		return -1
	}
	if a.Track != "ssub" && b.Track == "ssub" {
		return 1
	}
	if r := cmp.Compare(qualityRank(b.Quality), qualityRank(a.Quality)); r != 0 {
		return r
	}
	if a.SubtitleURL != "" && b.SubtitleURL == "" {
		return -1
	}
	if a.SubtitleURL == "" && b.SubtitleURL != "" {
		return 1
	}
	return 0
}

func extractAfterMarker(html, marker1, marker2, endDelim string) string {
	idx := strings.Index(html, marker1)
	if idx < 0 {
		return ""
	}
	rest := html[idx+len(marker1):]
	if marker2 != "" {
		idx2 := strings.Index(rest, marker2)
		if idx2 < 0 {
			return ""
		}
		rest = rest[idx2+len(marker2):]
	}
	val, _, ok := strings.Cut(rest, endDelim)
	if !ok {
		return ""
	}
	return strings.TrimSpace(val)
}
