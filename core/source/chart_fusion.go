package source

import (
	"cmp"
	"context"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/heartleo/zlib/core/model"
)

const (
	fusionRankK            = 12.0
	fusionConsensusStep    = 0.25
	fusionQualityTieWeight = 0.0004
)

var (
	authorOriginRe  = regexp.MustCompile(`^[\s]*([\[【(（][^\]】)）]{1,8}[\]】)）]\s*)+`)
	authorRoleRe    = regexp.MustCompile(`\s*(编著|原著|主编|编译|翻译|整理|绘著|著|编|译|绘)$`)
	titleEditionRe  = regexp.MustCompile(`[\s]*([（(][^（）()]{1,20}(版|册|集|精装|平装|珍藏|典藏|纪念|插图|彩绘|修订|增订|全本|完结|畅销|译本)[^（）()]{0,8}[）)]|\[[^\]]{1,20}\])\s*$`)
	bookBracketRe   = regexp.MustCompile(`^[《〈](.+)[》〉]$`)
)

// CleanChartTitle strips edition suffixes and outer Chinese book brackets before
// normalization so cross-chart titles (e.g. "三体（全三册）" vs "三体") match.
func CleanChartTitle(raw string) string {
	s := strings.TrimSpace(raw)
	if m := bookBracketRe.FindStringSubmatch(s); len(m) == 2 {
		s = strings.TrimSpace(m[1])
	}
	for range 3 {
		next := strings.TrimSpace(titleEditionRe.ReplaceAllString(s, ""))
		if next == s || next == "" {
			break
		}
		s = next
	}
	return normalizeBookText(s)
}

// CleanChartAuthor strips nationality prefixes ("[中]", "（美）") and role
// suffixes ("著", "编著") so author names match across WeRead, Douban, and
// international catalogs.
func CleanChartAuthor(authors []string) string {
	for _, raw := range authors {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		s = strings.TrimSpace(authorOriginRe.ReplaceAllString(s, ""))
		s = strings.TrimSpace(authorRoleRe.ReplaceAllString(s, ""))
		if norm := normalizeBookText(s); norm != "" {
			return norm
		}
	}
	return ""
}

// ChartMatchKeys returns all match keys for b (ISBN-13 if present, plus cleaned
// title|author key, and canonical key). Sharing either ISBN or cleaned
// title|author links books across charts where only one chart supplies an ISBN.
func ChartMatchKeys(b model.SourceBook) (primaryKey string, altKeys []string) {
	isbn := normalizeISBN(b.ISBN)
	title := CleanChartTitle(b.Title)
	author := CleanChartAuthor(b.Authors)

	var taKey string
	if title != "" && author != "" {
		taKey = title + "|" + author
	}

	if isbn != "" {
		primaryKey = isbn
		if taKey != "" {
			altKeys = append(altKeys, taKey)
		}
		return primaryKey, altKeys
	}
	if taKey != "" {
		return taKey, nil
	}
	if title != "" {
		return "title:" + title, nil
	}
	return b.SourceID + "|" + b.BookURL, nil
}

// WeightedChartLane carries one source's ranked book list alongside its fusion weight.
type WeightedChartLane struct {
	SourceID   string
	SourceName string
	Weight     float64
	Books      []model.SourceBook
}

// FuseSwimlanes converts aggregated swimlanes and a weight map into a weighted
// fused ranking.
func FuseSwimlanes(swimlanes []SourceSwimlane, weights map[string]float64) []model.MergedBook {
	lanes := make([]WeightedChartLane, 0, len(swimlanes))
	for _, lane := range swimlanes {
		if len(lane.Books) == 0 {
			continue
		}
		w := 1.0
		if weights != nil {
			if custom, ok := weights[lane.SourceID]; ok {
				w = model.ClampChartWeight(custom)
			}
		}
		lanes = append(lanes, WeightedChartLane{
			SourceID:   lane.SourceID,
			SourceName: lane.SourceName,
			Weight:     w,
			Books:      lane.Books,
		})
	}
	return FuseCharts(lanes)
}

func mergeMissingFields(dst *model.SourceBook, src model.SourceBook) {
	if strings.TrimSpace(dst.CoverURL) == "" && strings.TrimSpace(src.CoverURL) != "" {
		dst.CoverURL = src.CoverURL
	}
	if strings.TrimSpace(dst.Description) == "" && strings.TrimSpace(src.Description) != "" {
		dst.Description = src.Description
	}
	if normalizeISBN(dst.ISBN) == "" && normalizeISBN(src.ISBN) != "" {
		dst.ISBN = src.ISBN
	}
	if strings.TrimSpace(dst.Channel) == "" && strings.TrimSpace(src.Channel) != "" {
		dst.Channel = src.Channel
	}
	if strings.TrimSpace(dst.LatestChapter) == "" && strings.TrimSpace(src.LatestChapter) != "" {
		dst.LatestChapter = src.LatestChapter
	} else if !strings.Contains(dst.LatestChapter, "★") && strings.Contains(src.LatestChapter, "★") {
		dst.LatestChapter = src.LatestChapter
	}
	if strings.TrimSpace(dst.WordCount) == "" && strings.TrimSpace(src.WordCount) != "" {
		dst.WordCount = src.WordCount
	}
	if len(dst.Authors) == 0 && len(src.Authors) > 0 {
		dst.Authors = slices.Clone(src.Authors)
	}
	if len(src.Tags) > 0 {
		seen := make(map[string]bool, len(dst.Tags))
		for _, t := range dst.Tags {
			seen[t] = true
		}
		for _, t := range src.Tags {
			if t != "" && !seen[t] && len(dst.Tags) < 6 {
				seen[t] = true
				dst.Tags = append(dst.Tags, t)
			}
		}
	}
}

// FuseCharts merges multiple ranked lists into a single unified leaderboard
// using Weighted Reciprocal Rank Fusion (RRF) with cross-chart consensus boost:
//
//	RankScore(B)   = sum_{s in S(B)} weight_s / (12 + rank_{s,B})
//	Consensus(B)   = 1 + 0.25 * (|S(B)| - 1)
//	FusionScore(B) = RankScore(B) * Consensus(B) + qualityTieBreak(B)
//
// Identical books across charts are linked via ISBN-13 or cleaned title+author,
// enriched field-by-field on Primary, and attributed with per-chart ranks.
func FuseCharts(lanes []WeightedChartLane) []model.MergedBook {
	type acc struct {
		merged       model.MergedBook
		rankScore    float64
		firstOrder   int
		seenEditions map[string]int
		seenSources  map[string]int // sourceID -> index in ChartSources
	}

	var entries []*acc
	keyToIdx := make(map[string]int)

	for _, lane := range lanes {
		w := model.ClampChartWeight(lane.Weight)
		for pos, rawBook := range lane.Books {
			b := rawBook
			if b.SourceID == "" {
				b.SourceID = lane.SourceID
			}
			if b.SourceName == "" {
				b.SourceName = lane.SourceName
			}
			rank := pos + 1

			primaryKey, altKeys := ChartMatchKeys(b)
			allKeys := make([]string, 0, 1+len(altKeys))
			allKeys = append(allKeys, primaryKey)
			allKeys = append(allKeys, altKeys...)

			idx := -1
			for _, k := range allKeys {
				if existing, ok := keyToIdx[k]; ok {
					idx = existing
					break
				}
			}

			editionKey := b.SourceID + "\x00" + b.BookURL
			if idx == -1 {
				idx = len(entries)
				e := &acc{
					merged: model.MergedBook{
						Key:     primaryKey,
						Primary: b,
						Sources: []model.SourceBook{b},
					},
					firstOrder:   idx,
					seenEditions: map[string]int{editionKey: 0},
					seenSources:  make(map[string]int),
				}
				entries = append(entries, e)
			} else {
				e := entries[idx]
				// Upgrade canonical key to ISBN if a sibling supplies one.
				if normalizeISBN(e.merged.Key) == "" && normalizeISBN(primaryKey) != "" {
					e.merged.Key = primaryKey
				}
				if posEd, dup := e.seenEditions[editionKey]; dup {
					if bookRichnessScore(b) > bookRichnessScore(e.merged.Sources[posEd]) {
						e.merged.Sources[posEd] = b
					}
				} else {
					e.seenEditions[editionKey] = len(e.merged.Sources)
					e.merged.Sources = append(e.merged.Sources, b)
				}
				if bookRichnessScore(b) > bookRichnessScore(e.merged.Primary) {
					prev := e.merged.Primary
					e.merged.Primary = b
					mergeMissingFields(&e.merged.Primary, prev)
				} else {
					mergeMissingFields(&e.merged.Primary, b)
				}
			}

			e := entries[idx]
			for _, k := range allKeys {
				keyToIdx[k] = idx
			}

			// Attribute at most once per chart source (keeping best rank).
			if csIdx, exists := e.seenSources[b.SourceID]; exists {
				if rank < e.merged.ChartSources[csIdx].Rank {
					oldRank := e.merged.ChartSources[csIdx].Rank
					e.rankScore -= w / (fusionRankK + float64(oldRank))
					e.rankScore += w / (fusionRankK + float64(rank))
					e.merged.ChartSources[csIdx].Rank = rank
				}
			} else {
				e.seenSources[b.SourceID] = len(e.merged.ChartSources)
				name := strings.TrimSpace(b.SourceName)
				if name == "" {
					name = b.SourceID
				}
				e.merged.ChartSources = append(e.merged.ChartSources, model.ChartRankSource{
					SourceID:   b.SourceID,
					SourceName: name,
					Rank:       rank,
					Weight:     w,
				})
				e.rankScore += w / (fusionRankK + float64(rank))
			}
		}
	}

	for _, e := range entries {
		slices.SortFunc(e.merged.ChartSources, func(a, b model.ChartRankSource) int {
			if c := cmp.Compare(b.Weight, a.Weight); c != 0 {
				return c
			}
			if c := cmp.Compare(a.Rank, b.Rank); c != 0 {
				return c
			}
			return cmp.Compare(a.SourceID, b.SourceID)
		})
		consensus := 1.0 + fusionConsensusStep*float64(max(0, len(e.merged.ChartSources)-1))
		qualityBonus := float64(bookRichnessScore(e.merged.Primary)) * fusionQualityTieWeight
		e.merged.FusionScore = math.Round((e.rankScore*consensus+qualityBonus)*10000) / 10000
	}

	slices.SortStableFunc(entries, func(a, b *acc) int {
		if c := cmp.Compare(b.merged.FusionScore, a.merged.FusionScore); c != 0 {
			return c
		}
		if c := cmp.Compare(len(b.merged.ChartSources), len(a.merged.ChartSources)); c != 0 {
			return c
		}
		if c := cmp.Compare(bookRichnessScore(b.merged.Primary), bookRichnessScore(a.merged.Primary)); c != 0 {
			return c
		}
		return cmp.Compare(a.firstOrder, b.firstOrder)
	})

	out := make([]model.MergedBook, len(entries))
	for i, e := range entries {
		out[i] = e.merged
	}
	return out
}

// ChartFused concurrently fetches the requested chart/category across all
// selected enabled sources and fuses them using weighted RRF + consensus boost.
func (m *Manager) ChartFused(
	ctx context.Context,
	sourceIDs []string,
	weights map[string]float64,
	chartID, category string,
	page int,
	perSourceTimeout time.Duration,
) AggregateResult {
	page = max(1, page)
	providers := m.selectProviders(sourceIDs)
	swimlanes, _, errs := m.runAggregated(ctx, providers, perSourceTimeout, func(pctx context.Context, p Provider) ([]model.SourceBook, error) {
		if cp, ok := p.(ChartProvider); ok {
			return cp.Chart(pctx, chartID, category, page)
		}
		if category != "" {
			return DiscoverCategory(pctx, p, category, page)
		}
		return p.Discover(pctx, chartID, page)
	})
	return AggregateResult{
		Category:  category,
		Page:      page,
		Merged:    FuseSwimlanes(swimlanes, weights),
		Swimlanes: swimlanes,
		Errors:    errs,
	}
}

// MatchesTargetBook reports whether candidate book b matches the target title,
// author, or ISBN during catalog-to-route resolution.
func MatchesTargetBook(b model.SourceBook, targetTitle, targetAuthor, targetISBN string) bool {
	if wantISBN := normalizeISBN(targetISBN); wantISBN != "" {
		if gotISBN := normalizeISBN(b.ISBN); gotISBN != "" && gotISBN == wantISBN {
			return true
		}
	}
	wantTitle := CleanChartTitle(targetTitle)
	gotTitle := CleanChartTitle(b.Title)
	if wantTitle == "" || gotTitle == "" {
		return false
	}
	titleExact := gotTitle == wantTitle
	titleClose := titleExact || (len([]rune(wantTitle)) >= 2 && (strings.Contains(gotTitle, wantTitle) || strings.Contains(wantTitle, gotTitle)))
	if !titleClose {
		return false
	}
	wantAuthor := CleanChartAuthor([]string{targetAuthor})
	gotAuthor := CleanChartAuthor(b.Authors)
	if wantAuthor == "" || gotAuthor == "" {
		return titleExact
	}
	if gotAuthor == wantAuthor || strings.Contains(gotAuthor, wantAuthor) || strings.Contains(wantAuthor, gotAuthor) {
		return true
	}
	// If title matches exactly and is sufficiently distinctive (4+ runes), accept
	// translated/romanized author differences (e.g. "尤瓦尔赫拉利" vs "Yuval Noah Harari").
	return titleExact && len([]rune(wantTitle)) >= 4
}
