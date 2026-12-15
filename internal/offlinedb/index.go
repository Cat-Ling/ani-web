// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package offlinedb

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type snapshot struct {
	records       []Record
	byAniList     map[int]uint32
	byMAL         map[int]uint32
	exactTitle    map[string][]uint32
	tokenPostings map[string][]uint32
	bySeason      map[string][]uint32
	byTag         map[string][]uint32
	topSFW        []uint32
	topAll        []uint32
	tagsSFW       []TagInfo
	tagsAll       []TagInfo
	meta          Meta
}

func buildSnapshot(records []Record, meta Meta) *snapshot {
	n := len(records)
	snap := &snapshot{
		records:       records,
		byAniList:     make(map[int]uint32, n),
		byMAL:         make(map[int]uint32, n),
		exactTitle:    make(map[string][]uint32, n),
		tokenPostings: make(map[string][]uint32, n*3),
		bySeason:      make(map[string][]uint32, 256),
		byTag:         make(map[string][]uint32, 512),
		topSFW:        make([]uint32, 0, n),
		topAll:        make([]uint32, 0, n),
		meta:          meta,
	}

	tagAllCount := make(map[string]int, 512)
	tagSFWCount := make(map[string]int, 512)
	tagDisplay := make(map[string]string, 512)
	tagAdult := make(map[string]bool, 64)

	for idx, rec := range records {
		uIdx := uint32(idx)
		if rec.AniListID > 0 {
			if _, exists := snap.byAniList[rec.AniListID]; !exists {
				snap.byAniList[rec.AniListID] = uIdx
			}
		}
		if rec.MALID > 0 {
			if _, exists := snap.byMAL[rec.MALID]; !exists {
				snap.byMAL[rec.MALID] = uIdx
			}
		}

		if rec.AniListID > 0 {
			snap.topAll = append(snap.topAll, uIdx)
			if !rec.IsAdult {
				snap.topSFW = append(snap.topSFW, uIdx)
			}
		}

		if rec.Season != "" && rec.SeasonYear > 0 && rec.AniListID > 0 {
			sk := rec.Season + ":" + strconv.Itoa(rec.SeasonYear)
			snap.bySeason[sk] = append(snap.bySeason[sk], uIdx)
		}

		// Index exact titles and deduplicated search tokens across title + synonyms.
		seenTok := make(map[string]struct{}, 16)
		seenExact := make(map[string]struct{}, 8)
		indexText := func(raw string) {
			norm := NormalizeTitle(raw)
			if norm != "" {
				if _, dup := seenExact[norm]; !dup {
					seenExact[norm] = struct{}{}
					snap.exactTitle[norm] = append(snap.exactTitle[norm], uIdx)
				}
			}
			for _, tok := range Tokenize(raw) {
				if _, dup := seenTok[tok]; dup {
					continue
				}
				seenTok[tok] = struct{}{}
				snap.tokenPostings[tok] = append(snap.tokenPostings[tok], uIdx)
			}
		}
		indexText(rec.Title)
		for _, syn := range rec.Synonyms {
			indexText(syn)
		}

		for _, t := range rec.Tags {
			lt := strings.ToLower(strings.TrimSpace(t))
			if lt == "" {
				continue
			}
			if _, ok := tagDisplay[lt]; !ok {
				tagDisplay[lt] = t
			}
			tagAllCount[lt]++
			if !rec.IsAdult {
				tagSFWCount[lt]++
			}
			if lt == "hentai" || lt == "adult audience only" || lt == "erotica" || rec.IsAdult {
				if lt == "hentai" || lt == "adult audience only" || lt == "erotica" {
					tagAdult[lt] = true
				}
			}
			if rec.AniListID > 0 {
				snap.byTag[lt] = append(snap.byTag[lt], uIdx)
			}
		}
	}

	cmpScoreDesc := func(a, b uint32) int {
		ra, rb := snap.records[a], snap.records[b]
		if rb.AverageScore != ra.AverageScore {
			return rb.AverageScore - ra.AverageScore
		}
		if rb.SeasonYear != ra.SeasonYear {
			return rb.SeasonYear - ra.SeasonYear
		}
		return ra.AniListID - rb.AniListID
	}

	slices.SortFunc(snap.topAll, cmpScoreDesc)
	slices.SortFunc(snap.topSFW, cmpScoreDesc)
	for k, list := range snap.bySeason {
		slices.SortFunc(list, cmpScoreDesc)
		snap.bySeason[k] = list
	}
	for k, list := range snap.byTag {
		slices.SortFunc(list, cmpScoreDesc)
		snap.byTag[k] = list
	}

	buildTagList := func(counts map[string]int) []TagInfo {
		out := make([]TagInfo, 0, len(counts))
		for k, cnt := range counts {
			out = append(out, TagInfo{
				Name:    tagDisplay[k],
				Count:   cnt,
				IsAdult: tagAdult[k],
			})
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].Count != out[j].Count {
				return out[i].Count > out[j].Count
			}
			return out[i].Name < out[j].Name
		})
		return out
	}
	snap.tagsAll = buildTagList(tagAllCount)
	snap.tagsSFW = buildTagList(tagSFWCount)

	return snap
}

// ByAniListID performs an O(1) lock-free lookup by AniList media ID.
func (s *Store) ByAniListID(id int) (Record, bool) {
	if s == nil || id <= 0 {
		return Record{}, false
	}
	snap := s.snap.Load()
	if snap == nil {
		return Record{}, false
	}
	idx, ok := snap.byAniList[id]
	if !ok {
		return Record{}, false
	}
	return cloneRecord(snap.records[idx]), true
}

// ByMALID performs an O(1) lock-free lookup by MyAnimeList ID.
func (s *Store) ByMALID(id int) (Record, bool) {
	if s == nil || id <= 0 {
		return Record{}, false
	}
	snap := s.snap.Load()
	if snap == nil {
		return Record{}, false
	}
	idx, ok := snap.byMAL[id]
	if !ok {
		return Record{}, false
	}
	return cloneRecord(snap.records[idx]), true
}

// ByAniListIDs looks up a batch of AniList IDs in O(len(ids)) time.
func (s *Store) ByAniListIDs(ids []int) map[int]Record {
	out := make(map[int]Record, len(ids))
	if s == nil || len(ids) == 0 {
		return out
	}
	snap := s.snap.Load()
	if snap == nil {
		return out
	}
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if idx, ok := snap.byAniList[id]; ok {
			out[id] = cloneRecord(snap.records[idx])
		}
	}
	return out
}

// ByTitle returns candidate records matching title (exact match first, then token match).
func (s *Store) ByTitle(title string, allowNSFW bool, limit int) []Record {
	if s == nil || strings.TrimSpace(title) == "" {
		return nil
	}
	if limit <= 0 {
		limit = 10
	}
	res := s.Search(SearchFilter{
		Query:     title,
		Page:      1,
		PerPage:   limit,
		AllowNSFW: allowNSFW,
	})
	return res.Records
}

// RelatedByAniListID resolves known related anime records for id.
func (s *Store) RelatedByAniListID(id int, allowNSFW bool, limit int) []Record {
	if s == nil || id <= 0 {
		return nil
	}
	snap := s.snap.Load()
	if snap == nil {
		return nil
	}
	idx, ok := snap.byAniList[id]
	if !ok {
		return nil
	}
	if limit <= 0 {
		limit = 10
	}
	rels := snap.records[idx].RelatedAniListIDs
	out := make([]Record, 0, min(len(rels), limit))
	for _, rid := range rels {
		rIdx, found := snap.byAniList[rid]
		if !found {
			continue
		}
		rec := snap.records[rIdx]
		if !allowNSFW && rec.IsAdult {
			continue
		}
		out = append(out, cloneRecord(rec))
		if len(out) >= limit {
			break
		}
	}
	return out
}

// Seasonal returns top-scored shows for the active release season.
func (s *Store) Seasonal(now time.Time, limit int, allowNSFW bool) []Record {
	season, year := currentSeason(now)
	res := s.Search(SearchFilter{
		Season:    season,
		Year:      year,
		Sort:      []string{"SCORE_DESC"},
		Page:      1,
		PerPage:   limit,
		AllowNSFW: allowNSFW,
	})
	return res.Records
}

// Upcoming returns upcoming anime for the next release season.
func (s *Store) Upcoming(now time.Time, limit int, allowNSFW bool) []Record {
	season, year := nextSeason(now)
	res := s.Search(SearchFilter{
		Season:    season,
		Year:      year,
		Sort:      []string{"SCORE_DESC"},
		Page:      1,
		PerPage:   limit,
		AllowNSFW: allowNSFW,
	})
	return res.Records
}

// TopRated returns highest-scored shows in the offline database.
func (s *Store) TopRated(limit int, allowNSFW bool) []Record {
	res := s.Search(SearchFilter{
		Sort:      []string{"SCORE_DESC"},
		Page:      1,
		PerPage:   limit,
		AllowNSFW: allowNSFW,
	})
	return res.Records
}

// Trending synthesizes a fallback trending shelf from recent ongoing/top releases.
func (s *Store) Trending(now time.Time, limit int, allowNSFW bool) []Record {
	if limit <= 0 {
		limit = 18
	}
	season, year := currentSeason(now)
	cur := s.Search(SearchFilter{
		Season:    season,
		Year:      year,
		Status:    "RELEASING",
		Sort:      []string{"SCORE_DESC"},
		Page:      1,
		PerPage:   limit,
		AllowNSFW: allowNSFW,
	}).Records
	if len(cur) >= limit {
		return cur[:limit]
	}
	extra := s.Search(SearchFilter{
		Year:      year,
		Sort:      []string{"SCORE_DESC"},
		Page:      1,
		PerPage:   limit * 2,
		AllowNSFW: allowNSFW,
	}).Records
	seen := make(map[int]struct{}, len(cur)+limit)
	out := make([]Record, 0, limit)
	for _, r := range cur {
		seen[r.AniListID] = struct{}{}
		out = append(out, r)
	}
	for _, r := range extra {
		if len(out) >= limit {
			break
		}
		if _, dup := seen[r.AniListID]; dup {
			continue
		}
		seen[r.AniListID] = struct{}{}
		out = append(out, r)
	}
	if len(out) < limit {
		fallback := s.Seasonal(now, limit, allowNSFW)
		for _, r := range fallback {
			if len(out) >= limit {
				break
			}
			if _, dup := seen[r.AniListID]; dup {
				continue
			}
			seen[r.AniListID] = struct{}{}
			out = append(out, r)
		}
	}
	if len(out) < limit {
		for _, r := range s.TopRated(limit, allowNSFW) {
			if len(out) >= limit {
				break
			}
			if _, dup := seen[r.AniListID]; dup {
				continue
			}
			seen[r.AniListID] = struct{}{}
			out = append(out, r)
		}
	}
	return out
}

// Tags returns indexed catalog tags filtered by allowNSFW.
func (s *Store) Tags(allowNSFW bool) []TagInfo {
	if s == nil {
		return nil
	}
	snap := s.snap.Load()
	if snap == nil {
		return nil
	}
	src := snap.tagsSFW
	if allowNSFW {
		src = snap.tagsAll
	}
	return slices.Clone(src)
}

// Search executes a filtered, scored, and paginated lookup over the in-memory index.
func (s *Store) Search(f SearchFilter) SearchResult {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 100 {
		f.PerPage = 24
	}
	if s == nil {
		return SearchResult{CurrentPage: f.Page}
	}
	snap := s.snap.Load()
	if snap == nil || len(snap.records) == 0 {
		return SearchResult{CurrentPage: f.Page}
	}

	season := mapSeason(f.Season)
	format := mapFormat(f.Format)
	status := normalizeFilterStatus(f.Status)
	requiredTags := make([]string, 0, len(f.Genres)+len(f.Tags))
	for _, g := range f.Genres {
		if t := strings.ToLower(strings.TrimSpace(g)); t != "" {
			requiredTags = append(requiredTags, t)
		}
	}
	for _, t := range f.Tags {
		if lt := strings.ToLower(strings.TrimSpace(t)); lt != "" {
			requiredTags = append(requiredTags, lt)
		}
	}

	matchesMeta := func(rec Record) bool {
		if rec.AniListID <= 0 {
			return false
		}
		if f.AdultOnly {
			if !f.AllowNSFW || !rec.IsAdult {
				return false
			}
		} else if !f.AllowNSFW && rec.IsAdult {
			return false
		}
		if season != "" && rec.Season != season {
			return false
		}
		if f.Year > 0 && rec.SeasonYear != f.Year {
			return false
		}
		if format != "" && rec.Format != format {
			return false
		}
		if status != "" && rec.Status != status {
			return false
		}
		for _, wantTag := range requiredTags {
			found := false
			for _, recTag := range rec.Tags {
				if strings.EqualFold(recTag, wantTag) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}

	var ranked []uint32
	queryNorm := NormalizeTitle(f.Query)
	if queryNorm != "" {
		ranked = searchScoredCandidates(snap, queryNorm, matchesMeta, f.Sort)
	} else {
		var base []uint32
		if season != "" && f.Year > 0 {
			base = snap.bySeason[season+":"+strconv.Itoa(f.Year)]
		} else if len(requiredTags) > 0 {
			// Pick smallest tag posting list to scan.
			best := snap.byTag[requiredTags[0]]
			for _, t := range requiredTags[1:] {
				if cand := snap.byTag[t]; len(cand) < len(best) {
					best = cand
				}
			}
			base = best
		} else if f.AllowNSFW {
			base = snap.topAll
		} else {
			base = snap.topSFW
		}

		ranked = make([]uint32, 0, min(len(base), 512))
		for _, idx := range base {
			if matchesMeta(snap.records[idx]) {
				ranked = append(ranked, idx)
			}
		}
		sortIndicesBySpec(snap.records, ranked, f.Sort)
	}

	total := len(ranked)
	start := (f.Page - 1) * f.PerPage
	if start >= total {
		return SearchResult{
			CurrentPage: f.Page,
			HasNextPage: false,
			Total:       total,
			Records:     []Record{},
		}
	}
	end := min(total, start+f.PerPage)
	out := make([]Record, 0, end-start)
	for _, idx := range ranked[start:end] {
		out = append(out, cloneRecord(snap.records[idx]))
	}
	return SearchResult{
		CurrentPage: f.Page,
		HasNextPage: end < total,
		Total:       total,
		Records:     out,
	}
}

func searchScoredCandidates(snap *snapshot, queryNorm string, filter func(Record) bool, sortSpec []string) []uint32 {
	qTokens := Tokenize(queryNorm)
	if len(qTokens) == 0 {
		return nil
	}

	type hit struct {
		idx   uint32
		score int
	}

	tokHitCount := make(map[uint32]int, 256)
	for _, tok := range qTokens {
		for _, idx := range snap.tokenPostings[tok] {
			tokHitCount[idx]++
		}
	}

	// Minimum token threshold: exact all tokens when <=2, otherwise >=60%.
	minHits := len(qTokens)
	if len(qTokens) >= 3 {
		minHits = max(2, (len(qTokens)*6+9)/10)
	}

	exactSet := make(map[uint32]struct{}, len(snap.exactTitle[queryNorm]))
	for _, idx := range snap.exactTitle[queryNorm] {
		exactSet[idx] = struct{}{}
	}

	hits := make([]hit, 0, len(tokHitCount))
	for idx, cnt := range tokHitCount {
		_, isExact := exactSet[idx]
		if !isExact && cnt < minHits {
			continue
		}
		rec := snap.records[idx]
		if !filter(rec) {
			continue
		}
		sc := (cnt * 1000) / len(qTokens)
		if isExact {
			sc += 10000
		} else {
			mainNorm := NormalizeTitle(rec.Title)
			if strings.HasPrefix(mainNorm, queryNorm) {
				sc += 4000
			} else if strings.Contains(mainNorm, queryNorm) {
				sc += 2000
			}
		}
		sc += rec.AverageScore * 2
		hits = append(hits, hit{idx: idx, score: sc})
	}

	primarySort := "SEARCH_MATCH"
	if len(sortSpec) > 0 && sortSpec[0] != "" {
		primarySort = strings.ToUpper(sortSpec[0])
	}
	sort.Slice(hits, func(i, j int) bool {
		if primarySort != "SEARCH_MATCH" {
			ra, rb := snap.records[hits[i].idx], snap.records[hits[j].idx]
			if cmp := compareByPrimarySort(ra, rb, primarySort); cmp != 0 {
				return cmp < 0
			}
		}
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return snap.records[hits[i].idx].Title < snap.records[hits[j].idx].Title
	})

	out := make([]uint32, len(hits))
	for i, h := range hits {
		out[i] = h.idx
	}
	return out
}

func sortIndicesBySpec(records []Record, list []uint32, sortSpec []string) {
	if len(sortSpec) == 0 {
		return
	}
	primary := strings.ToUpper(strings.TrimSpace(sortSpec[0]))
	if primary == "" || primary == "SCORE_DESC" || primary == "POPULARITY_DESC" {
		return // already pre-sorted by score desc
	}
	slices.SortFunc(list, func(a, b uint32) int {
		return compareByPrimarySort(records[a], records[b], primary)
	})
}

func compareByPrimarySort(a, b Record, primary string) int {
	switch primary {
	case "TITLE_ROMAJI", "TITLE_ENGLISH":
		if a.Title != b.Title {
			return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
		}
	case "START_DATE_DESC", "TRENDING_DESC":
		if a.SeasonYear != b.SeasonYear {
			return b.SeasonYear - a.SeasonYear
		}
		if a.AverageScore != b.AverageScore {
			return b.AverageScore - a.AverageScore
		}
	default:
		if a.AverageScore != b.AverageScore {
			return b.AverageScore - a.AverageScore
		}
		if a.SeasonYear != b.SeasonYear {
			return b.SeasonYear - a.SeasonYear
		}
	}
	return a.AniListID - b.AniListID
}

func normalizeFilterStatus(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	switch s {
	case "FINISHED", "RELEASING", "NOT_YET_RELEASED":
		return s
	case "ONGOING":
		return "RELEASING"
	case "UPCOMING":
		return "NOT_YET_RELEASED"
	default:
		return ""
	}
}

func cloneRecord(r Record) Record {
	r.Synonyms = slices.Clone(r.Synonyms)
	r.Studios = slices.Clone(r.Studios)
	r.Tags = slices.Clone(r.Tags)
	r.RelatedAniListIDs = slices.Clone(r.RelatedAniListIDs)
	return r
}

func currentSeason(now time.Time) (string, int) {
	y, m, _ := now.UTC().Date()
	switch m {
	case time.January, time.February, time.March:
		return "WINTER", y
	case time.April, time.May, time.June:
		return "SPRING", y
	case time.July, time.August, time.September:
		return "SUMMER", y
	default:
		return "FALL", y
	}
}

func nextSeason(now time.Time) (string, int) {
	cur, y := currentSeason(now)
	switch cur {
	case "WINTER":
		return "SPRING", y
	case "SPRING":
		return "SUMMER", y
	case "SUMMER":
		return "FALL", y
	default:
		return "WINTER", y + 1
	}
}
