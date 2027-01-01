package characterstudio

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	SearchDefaultLimit = 8
	SearchMaxLimit     = 20
	SearchMaxOffset    = 1000
	SearchMaxQuery     = 80
	SearchMaxFacet     = 40
	SearchMaxTokens    = 8
	SearchFacetTopN    = 20
)

// SearchRequest 是 character_studio_search 的领域入参。
type SearchRequest struct {
	Query        string
	Slot         string
	Library      string
	Facet        string
	IncludeAdult bool
	Limit        int
	Offset       int
}

// Facet 是 facet 取值与当前结果计数。
type Facet struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// SearchAngle 是检索结果里的角度摘要（不含图片 URL）。
type SearchAngle struct {
	Index int    `json:"index"`
	Label string `json:"label"`
	En    string `json:"en"`
}

// SearchItem 是给 Agent 的裁剪版条目：不含图片 URL 与长描述。
type SearchItem struct {
	Lib      string        `json:"lib"`
	ID       string        `json:"id"`
	Slot     string        `json:"slot"`
	Variant  string        `json:"variant"`
	Name     string        `json:"name"`
	NameEn   string        `json:"nameEn,omitempty"`
	Subtitle string        `json:"subtitle,omitempty"`
	Category string        `json:"category,omitempty"`
	Facet    string        `json:"facet"`
	Adult    bool          `json:"adult"`
	Angles   []SearchAngle `json:"angles"`
}

// OverviewClass 是四类概览计数。
type OverviewClass struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Count     int      `json:"count"`
	Adult     int      `json:"adult"`
	Libraries []string `json:"libraries"`
}

// Overview 是未提供筛选条件时返回的目录概览。
type Overview struct {
	CatalogVersion string          `json:"catalogVersion"`
	TotalEntries   int             `json:"totalEntries"`
	TotalAdult     int             `json:"totalAdult"`
	VisibleEntries int             `json:"visibleEntries"`
	AdultIncluded  bool            `json:"adultIncluded"`
	AdultNote      string          `json:"adultNote"`
	Classes        []OverviewClass `json:"classes"`
	Libraries      []Library       `json:"libraries"`
}

// SearchResult 是 character_studio_search 的返回结构。
type SearchResult struct {
	CatalogVersion string       `json:"catalogVersion"`
	IncludeAdult   bool         `json:"includeAdult"`
	Total          int          `json:"total"`
	Offset         int          `json:"offset"`
	Limit          int          `json:"limit"`
	HasMore        bool         `json:"hasMore"`
	Facets         []Facet      `json:"facets"`
	Items          []SearchItem `json:"items"`
	Guidance       string       `json:"guidance"`
	Overview       *Overview    `json:"overview,omitempty"`
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	if limit == 1 {
		return "…"
	}
	return string(runes[:limit-1]) + "…"
}

// TruncateRunes 供 app 层复用做响应裁剪。
func TruncateRunes(value string, limit int) string { return truncateRunes(value, limit) }

func validLibraryList() string {
	libs := make([]string, 0, len(librarySlot))
	for _, slot := range SlotOrder {
		libs = append(libs, SlotLibraries[slot]...)
	}
	return strings.Join(libs, "、")
}

// ValidateSearchRequest 校验检索入参并补齐默认值。
func ValidateSearchRequest(req *SearchRequest) error {
	if utf8.RuneCountInString(req.Query) > SearchMaxQuery {
		return fmt.Errorf("query 不能超过 %d 个字符", SearchMaxQuery)
	}
	if strings.TrimSpace(req.Slot) != "" && !IsValidSlot(req.Slot) {
		return errors.New("slot 取值无效，可选：person、outfit、pose、detail、scene")
	}
	if strings.TrimSpace(req.Library) != "" && !IsValidLibrary(req.Library) {
		return errors.New("library 取值无效，可选：" + validLibraryList())
	}
	if utf8.RuneCountInString(req.Facet) > SearchMaxFacet {
		return fmt.Errorf("facet 不能超过 %d 个字符", SearchMaxFacet)
	}
	if req.Limit == 0 {
		req.Limit = SearchDefaultLimit
	}
	if req.Limit < 1 || req.Limit > SearchMaxLimit {
		return fmt.Errorf("limit 必须在 1 到 %d 之间", SearchMaxLimit)
	}
	if req.Offset < 0 || req.Offset > SearchMaxOffset {
		return fmt.Errorf("offset 必须在 0 到 %d 之间", SearchMaxOffset)
	}
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(req.Query)))
	if len(tokens) > SearchMaxTokens {
		return fmt.Errorf("query 最多 %d 个关键词", SearchMaxTokens)
	}
	return nil
}

// Search 在给定快照上执行过滤、排序、分页与 facets 统计；保持目录稳定顺序。
func (s *Snapshot) Search(req SearchRequest) (*SearchResult, error) {
	if s == nil {
		return nil, errors.New("人物角色资源目录尚未加载")
	}
	if err := ValidateSearchRequest(&req); err != nil {
		return nil, err
	}
	req.Query = strings.TrimSpace(req.Query)
	req.Slot = strings.TrimSpace(req.Slot)
	req.Library = strings.TrimSpace(req.Library)
	req.Facet = strings.TrimSpace(req.Facet)
	unfiltered := req.Query == "" && req.Slot == "" && req.Library == "" && req.Facet == ""
	if unfiltered {
		return s.overviewResult(req), nil
	}
	tokens := strings.Fields(strings.ToLower(req.Query))
	base := make([]*Asset, 0)
	libraryOutsideSlot := false
	if req.Slot != "" && req.Library != "" && SlotForLibrary(req.Library) != req.Slot {
		libraryOutsideSlot = true
	}
	if !libraryOutsideSlot {
		for i := range s.Libraries {
			lib := s.Libraries[i].ID
			if req.Slot != "" && SlotForLibrary(lib) != req.Slot {
				continue
			}
			if req.Library != "" && lib != req.Library {
				continue
			}
			assets := s.Assets[lib]
			byID := s.byID[lib]
			for j := range assets {
				asset := byID[assets[j].ID]
				if asset == nil {
					asset = &assets[j]
				}
				if !req.IncludeAdult && asset.Adult {
					continue
				}
				if !assetMatchesTokens(asset, tokens) {
					continue
				}
				base = append(base, asset)
			}
		}
	}
	facets := topFacets(base, SearchFacetTopN)
	filtered := base
	if req.Facet != "" {
		filtered = make([]*Asset, 0, len(base))
		for _, asset := range base {
			if asset.Facet == req.Facet {
				filtered = append(filtered, asset)
			}
		}
	}
	total := len(filtered)
	start := req.Offset
	if start > total {
		start = total
	}
	end := start + req.Limit
	if end > total {
		end = total
	}
	items := make([]SearchItem, 0, end-start)
	for _, asset := range filtered[start:end] {
		angles := make([]SearchAngle, 0, len(asset.Angles))
		for _, angle := range asset.Angles {
			angles = append(angles, SearchAngle{Index: angle.Index, Label: angle.Label, En: angle.LabelEn})
		}
		items = append(items, SearchItem{
			Lib: asset.Lib, ID: asset.ID, Slot: asset.Slot, Variant: asset.Variant,
			Name: truncateRunes(asset.Name, 160), NameEn: truncateRunes(asset.NameEn, 160),
			Subtitle: truncateRunes(asset.Subtitle, 160), Category: truncateRunes(asset.Category, 160),
			Facet: truncateRunes(asset.Facet, 160), Adult: asset.Adult, Angles: angles,
		})
	}
	guidance := "用 lib+assetId（可带 angle/variant）交给 character_studio_draft；不要编造未返回的条目。"
	if libraryOutsideSlot {
		guidance = fmt.Sprintf("库 %s 不属于槽位 %s（该库属于 %s）；slot 与 library 同时给出时取交集，请改用该槽位允许的库或不传 library。", req.Library, req.Slot, SlotForLibrary(req.Library))
	} else if total == 0 {
		guidance = "未命中任何条目：请更换关键词或放宽 slot/library/facet 筛选；不要编造条目。18+ 条目默认隐藏（仅用户明确确认后才可 includeAdult=true）。"
	}
	return &SearchResult{
		CatalogVersion: s.Version, IncludeAdult: req.IncludeAdult,
		Total: total, Offset: req.Offset, Limit: req.Limit, HasMore: end < total,
		Facets: facets, Items: items, Guidance: guidance,
	}, nil
}

func assetMatchesTokens(asset *Asset, tokens []string) bool {
	if len(tokens) == 0 {
		return true
	}
	for _, token := range tokens {
		if !strings.Contains(asset.SearchText, token) {
			return false
		}
	}
	return true
}

func topFacets(assets []*Asset, limit int) []Facet {
	counts := map[string]int{}
	for _, asset := range assets {
		counts[asset.Facet]++
	}
	facets := make([]Facet, 0, len(counts))
	for value, count := range counts {
		facets = append(facets, Facet{Value: value, Count: count})
	}
	sort.Slice(facets, func(i, j int) bool {
		if facets[i].Count != facets[j].Count {
			return facets[i].Count > facets[j].Count
		}
		return facets[i].Value < facets[j].Value
	})
	if len(facets) > limit {
		facets = facets[:limit]
	}
	return facets
}

func (s *Snapshot) overviewResult(req SearchRequest) *SearchResult {
	byLib := make(map[string]Library, len(s.Libraries))
	for _, lib := range s.Libraries {
		byLib[lib.ID] = lib
	}
	classes := make([]OverviewClass, 0, len(s.Manifest.Classes)+len(SlotOrder))
	seen := map[string]bool{}
	appendClass := func(id, label string, libs []string) {
		class := OverviewClass{ID: id, Label: label, Libraries: []string{}}
		for _, lib := range libs {
			info, ok := byLib[lib]
			if !ok || seen[lib] {
				continue
			}
			seen[lib] = true
			class.Count += info.Total
			class.Adult += info.Adult
			class.Libraries = append(class.Libraries, lib)
		}
		if len(class.Libraries) > 0 {
			classes = append(classes, class)
		}
	}
	for _, class := range s.Manifest.Classes {
		label := strings.TrimSpace(class.Label)
		if label == "" {
			label = classFallbackLabels[class.ID]
		}
		if label == "" {
			label = class.ID
		}
		appendClass(class.ID, label, class.Libraries)
	}
	for _, slot := range SlotOrder {
		appendClass("slot:"+slot, SlotLabels[slot].Zh, SlotLibraries[slot])
	}
	visible := s.Total - s.Adult
	adultNote := fmt.Sprintf("目录含 18+ 条目 %d 条，默认隐藏；仅当用户在本轮明确确认已满 18 岁并要看 18+ 内容时才可传 includeAdult=true。", s.Adult)
	if req.IncludeAdult {
		visible = s.Total
		adultNote = fmt.Sprintf("已包含 18+ 条目 %d 条（adult=true）；交付时必须标注 18+，未获用户明确确认不得展示。", s.Adult)
	}
	libraries := append([]Library(nil), s.Libraries...)
	return &SearchResult{
		CatalogVersion: s.Version, IncludeAdult: req.IncludeAdult,
		Total: 0, Offset: req.Offset, Limit: req.Limit, HasMore: false,
		Facets: []Facet{}, Items: []SearchItem{},
		Guidance: "当前未指定筛选条件，仅返回目录概览；请用 query/slot/library/facet 缩小范围后再挑选条目，不要编造未返回的条目。",
		Overview: &Overview{
			CatalogVersion: s.Version, TotalEntries: s.Total, TotalAdult: s.Adult, VisibleEntries: visible,
			AdultIncluded: req.IncludeAdult, AdultNote: adultNote, Classes: classes, Libraries: libraries,
		},
	}
}
