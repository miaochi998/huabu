package characterstudio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

const (
	// CatalogSchema 是 manifest 的固定 schema 标识。
	CatalogSchema = "huabu.character-studio-catalog/1"

	SlotPerson = "person"
	SlotOutfit = "outfit"
	SlotPose   = "pose"
	SlotDetail = "detail"
	SlotScene  = "scene"
)

// SlotOrder 是参考图固定顺序：人物 → 服饰 → 姿态 → 人物造型补充 → 环境与物件。
var SlotOrder = []string{SlotPerson, SlotOutfit, SlotPose, SlotDetail, SlotScene}

// SlotLimits 是各槽位参考上限（合计最多 15 张）。
var SlotLimits = map[string]int{SlotPerson: 3, SlotOutfit: 2, SlotPose: 6, SlotDetail: 2, SlotScene: 2}

// SlotLabel 是槽位中英文展示名。
type SlotLabel struct {
	Zh string `json:"zh"`
	En string `json:"en"`
}

// SlotLabels 对应前端 catalog.ts SLOT_LABELS。
var SlotLabels = map[string]SlotLabel{
	SlotPerson: {Zh: "人物", En: "Person"},
	SlotOutfit: {Zh: "服饰", En: "Outfit"},
	SlotPose:   {Zh: "姿态", En: "Pose"},
	SlotDetail: {Zh: "人物造型补充", En: "Persona detail"},
	SlotScene:  {Zh: "环境与物件", En: "Environment & props"},
}

// SlotLibraries 对应前端 catalog.ts SLOT_LIBRARIES。
var SlotLibraries = map[string][]string{
	SlotPose:   {"poses", "depths"},
	SlotOutfit: {"costumes", "anime", "dynasties", "ghil:hanfu"},
	SlotPerson: {"portraits", "ghil:portrait-photo", "ghil:personal"},
	SlotDetail: {"hair", "expressions", "ghil:hair"},
	SlotScene:  {"scenes", "lights", "props", "furniture", "ghil:marriage"},
}

var ghilLibraryLabels = map[string]string{
	"hanfu":          "GHIL 汉服",
	"hair":           "GHIL 发型",
	"marriage":       "GHIL 结婚登记",
	"portrait-photo": "GHIL 形象照",
	"personal":       "GHIL 人像·我的",
}

var ghilSubLabels = map[string]string{
	"solo":       "单人",
	"three-view": "三视图",
	"gege":       "格格",
	"duo":        "双人",
	"all":        "全部",
	"mannequin":  "假人发型",
	"women":      "女士/女性",
	"men":        "男士/男性",
}

var classFallbackLabels = map[string]string{
	"pose":        "姿态",
	"outfit":      "服饰",
	"persona":     "人物造型",
	"environment": "环境与物件",
}

var librarySlot = func() map[string]string {
	out := map[string]string{}
	for _, slot := range SlotOrder {
		for _, lib := range SlotLibraries[slot] {
			out[lib] = slot
		}
	}
	return out
}()

// SlotForLibrary 返回库（含 ghil:<cat> 伪库）对应的槽位；未知库返回空串。
func SlotForLibrary(lib string) string { return librarySlot[lib] }

// IsValidSlot 判断槽位枚举。
func IsValidSlot(slot string) bool {
	_, ok := SlotLimits[slot]
	return ok
}

// IsValidLibrary 判断库枚举（17 个，含 GHIL 伪库）。
func IsValidLibrary(lib string) bool { return librarySlot[lib] != "" }

// DefaultVariant 返回库固定的 variant 值：poses→line、depths→depth、GHIL→ghil、其余→single。
func DefaultVariant(lib string) string {
	switch {
	case lib == "poses":
		return "line"
	case lib == "depths":
		return "depth"
	case strings.HasPrefix(lib, "ghil:"):
		return "ghil"
	default:
		return "single"
	}
}

func ghilCategoryOf(lib string) string {
	if strings.HasPrefix(lib, "ghil:") {
		return strings.TrimPrefix(lib, "ghil:")
	}
	return ""
}

// ManifestLibrary / ManifestClass / Manifest 对应目录 manifest.json 的公开结构。
type ManifestLibrary struct {
	Label      string            `json:"label,omitempty"`
	Class      string            `json:"class,omitempty"`
	File       string            `json:"file"`
	Total      int               `json:"total,omitempty"`
	Adult      int               `json:"adult,omitempty"`
	ByCategory map[string]int    `json:"byCategory,omitempty"`
	CatClass   map[string]string `json:"catClass,omitempty"`
	ImagesBase string            `json:"imagesBase,omitempty"`
	SourceFile string            `json:"sourceFile,omitempty"`
}

type ManifestClass struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Libraries []string `json:"libraries"`
	Count     int      `json:"count,omitempty"`
}

type Manifest struct {
	Schema         string                     `json:"schema,omitempty"`
	Version        string                     `json:"version"`
	GeneratedAt    string                     `json:"generatedAt,omitempty"`
	AssetsBase     string                     `json:"assetsBase"`
	GhilAssetsBase string                     `json:"ghilAssetsBase"`
	Classes        []ManifestClass            `json:"classes"`
	Libraries      map[string]ManifestLibrary `json:"libraries"`
	TotalEntries   int                        `json:"totalEntries,omitempty"`
	TotalAdult     int                        `json:"totalAdult,omitempty"`
	Note           string                     `json:"note,omitempty"`
}

func validCatalogFile(name string) bool {
	return catalogFilePattern.MatchString(name)
}

// NormalizeManifest 校验并补齐 manifest，口径对齐前端 normalizeManifest，同时强制版本与文件名合法。
func NormalizeManifest(input Manifest) (Manifest, error) {
	if strings.TrimSpace(input.Schema) != "" && strings.TrimSpace(input.Schema) != CatalogSchema {
		return Manifest{}, errors.New("资源目录 manifest schema 不支持")
	}
	version := strings.TrimSpace(input.Version)
	if version == "" {
		return Manifest{}, errors.New("资源目录 manifest 缺少版本号")
	}
	libraries := map[string]ManifestLibrary{}
	for key, value := range input.Libraries {
		file := strings.TrimSpace(value.File)
		if file == "" {
			continue
		}
		if !validCatalogFile(file) {
			return Manifest{}, errors.New("资源目录 manifest 的库文件字段不合法")
		}
		value.File = file
		libraries[key] = value
	}
	if len(libraries) == 0 {
		return Manifest{}, errors.New("资源目录格式不正确（没有可用资源库）")
	}
	assetsBase := strings.TrimSpace(input.AssetsBase)
	if assetsBase == "" {
		assetsBase = "/yizi/assets/"
	}
	ghilAssetsBase := strings.TrimSpace(input.GhilAssetsBase)
	if ghilAssetsBase == "" {
		ghilAssetsBase = "/yizi/assets/ghil/"
	}
	classes := make([]ManifestClass, 0, len(input.Classes))
	for _, class := range input.Classes {
		if strings.TrimSpace(class.ID) == "" {
			continue
		}
		classes = append(classes, class)
	}
	input.Schema = CatalogSchema
	input.Version = version
	input.AssetsBase = assetsBase
	input.GhilAssetsBase = ghilAssetsBase
	input.Libraries = libraries
	input.Classes = classes
	return input, nil
}

// rawText 容忍任意 JSON 值：只有字符串才被保留，等价于前端 textOf 忽略非字符串。
type rawText string

func (r *rawText) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var value string
		if err := json.Unmarshal(data, &value); err == nil {
			*r = rawText(value)
			return nil
		}
	}
	*r = ""
	return nil
}

type rawAngle struct {
	Zh    rawText `json:"zh"`
	Label rawText `json:"label"`
	Ja    rawText `json:"ja"`
	En    rawText `json:"en"`
	T     rawText `json:"t"`
	M     rawText `json:"m"`
	I     rawText `json:"i"`
	O     rawText `json:"o"`
}

type rawItem struct {
	ID       rawText    `json:"id"`
	Gid      rawText    `json:"gid"`
	No       rawText    `json:"no"`
	Ti       rawText    `json:"ti"`
	Zh       rawText    `json:"zh"`
	En       rawText    `json:"en"`
	Ja       rawText    `json:"ja"`
	Cat      rawText    `json:"cat"`
	CatEn    rawText    `json:"catEn"`
	Line     rawText    `json:"line"`
	LineEn   rawText    `json:"lineEn"`
	Sec      rawText    `json:"sec"`
	Len      rawText    `json:"len"`
	St       rawText    `json:"st"`
	Emo      rawText    `json:"emo"`
	EmoEn    rawText    `json:"emoEn"`
	Int      rawText    `json:"int"`
	IntEn    rawText    `json:"intEn"`
	Era      rawText    `json:"era"`
	EraEn    rawText    `json:"eraEn"`
	Gender   rawText    `json:"gender"`
	Light    rawText    `json:"light"`
	Setting  rawText    `json:"setting"`
	Dims     rawText    `json:"dims"`
	Length   rawText    `json:"length"`
	LengthID rawText    `json:"lengthId"`
	Kw       rawText    `json:"kw"`
	Subtitle rawText    `json:"subtitle"`
	Title    rawText    `json:"title"`
	Sub      rawText    `json:"sub"`
	NameJa   rawText    `json:"nameJa"`
	SourceID rawText    `json:"sourceId"`
	File     rawText    `json:"file"`
	Thumb    rawText    `json:"thumb"`
	Full     rawText    `json:"full"`
	T        rawText    `json:"t"`
	M        rawText    `json:"m"`
	I        rawText    `json:"i"`
	O        rawText    `json:"o"`
	Original rawText    `json:"original"`
	A        any        `json:"a"`
	Tags     []any      `json:"tags"`
	Angles   []rawAngle `json:"angles"`
}

func textOf(values ...rawText) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(string(value)); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// textList 对齐前端 textList：数组只看字符串项，单值接受字符串与有限数字。
func textList(values ...any) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		switch typed := value.(type) {
		case rawText:
			if trimmed := strings.TrimSpace(string(typed)); trimmed != "" {
				result = append(result, trimmed)
			}
		case string:
			if trimmed := strings.TrimSpace(typed); trimmed != "" {
				result = append(result, trimmed)
			}
		case float64:
			if !math.IsNaN(typed) && !math.IsInf(typed, 0) {
				result = append(result, strconv.FormatFloat(typed, 'f', -1, 64))
			}
		case int:
			result = append(result, strconv.Itoa(typed))
		case []any:
			for _, entry := range typed {
				if text, ok := entry.(string); ok {
					if trimmed := strings.TrimSpace(text); trimmed != "" {
						result = append(result, trimmed)
					}
				}
			}
		case []string:
			for _, entry := range typed {
				if trimmed := strings.TrimSpace(entry); trimmed != "" {
					result = append(result, trimmed)
				}
			}
		}
	}
	return result
}

func truthy(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case bool:
		return typed
	case float64:
		return typed != 0
	case string:
		return typed != ""
	default:
		return true
	}
}

var absoluteURLPattern = regexp.MustCompile(`(?i)^(?:[a-z][a-z\d+.-]*:|//)`)

// JoinAssetURL 与前端 joinAssetUrl 一致：相对路径拼到 base，绝对 URL 原样返回。
func JoinAssetURL(base, relative string) string {
	rel := strings.TrimSpace(relative)
	if rel == "" {
		return ""
	}
	if absoluteURLPattern.MatchString(rel) {
		return rel
	}
	normalizedBase := base
	if !strings.HasSuffix(normalizedBase, "/") {
		normalizedBase += "/"
	}
	return normalizedBase + strings.TrimLeft(rel, "/")
}

// Angle 是归一化后的角度（含可供 recipe 落地的同源资源地址）。
type Angle struct {
	Index       int    `json:"index"`
	Label       string `json:"label"`
	LabelEn     string `json:"labelEn,omitempty"`
	ThumbURL    string `json:"thumbUrl"`
	DetailURL   string `json:"detailUrl"`
	OriginalURL string `json:"originalUrl,omitempty"`
}

// Asset 是归一化后的目录条目；只保留检索/组装需要的字段，不保留整份原始 JSON。
type Asset struct {
	Key         string
	Lib         string
	SourceLib   string
	Slot        string
	Kind        string
	Variant     string
	ID          string
	No          string
	Name        string
	NameEn      string
	Subtitle    string
	Category    string
	Facet       string
	Tags        []string
	SearchText  string
	Adult       bool
	Angles      []Angle
	ThumbURL    string
	DetailURL   string
	OriginalURL string
}

type naming struct {
	Name     string
	NameEn   string
	Subtitle string
	Category string
	No       string
}

func joinNonEmpty(parts []string, separator string) string {
	filtered := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			filtered = append(filtered, trimmed)
		}
	}
	return strings.Join(filtered, separator)
}

func nameFor(libID string, raw rawItem) naming {
	if strings.HasPrefix(libID, "ghil:") {
		title := textOf(raw.Title, raw.Subtitle, raw.ID)
		subtitle := textOf(raw.Subtitle, raw.Length)
		gid := textOf(raw.Gid, raw.ID)
		result := naming{Name: title}
		if subtitle != "" {
			result.Subtitle = subtitle
		}
		if gid != "" {
			result.No = gid
		}
		if sub := textOf(raw.Sub); sub != "" {
			result.Category = sub
		}
		return result
	}
	name := textOf(raw.Ti, raw.Zh, raw.En, raw.ID)
	nameEn := textOf(raw.En)
	switch libID {
	case "poses", "depths":
		no := textOf(raw.No, raw.ID)
		subtitle := joinNonEmpty([]string{textOf(raw.No), textOf(raw.Line), textOf(raw.Cat)}, " · ")
		result := naming{Name: name, NameEn: nameEn, Subtitle: subtitle, No: no}
		if cat := textOf(raw.Cat); cat != "" {
			result.Category = cat
		}
		return result
	case "costumes", "anime":
		result := naming{Name: name, NameEn: nameEn, No: textOf(raw.ID)}
		if cat := textOf(raw.Cat); cat != "" {
			result.Subtitle, result.Category = cat, cat
		}
		return result
	case "dynasties":
		result := naming{Name: name, NameEn: nameEn, No: textOf(raw.No, raw.ID)}
		if line := textOf(raw.Line, raw.Era); line != "" {
			result.Subtitle, result.Category = line, line
		}
		return result
	case "portraits":
		no := textOf(raw.No, raw.ID)
		subtitle := joinNonEmpty([]string{textOf(raw.Sec), textOf(raw.Len)}, " · ")
		result := naming{Name: name, NameEn: nameEn, Subtitle: subtitle, No: no}
		if sec := textOf(raw.Sec); sec != "" {
			result.Category = sec
		}
		return result
	case "expressions":
		no := textOf(raw.No, raw.ID)
		zh := textOf(raw.Zh)
		extra := ""
		if zh != "" && zh != name {
			extra = zh
		}
		subtitle := joinNonEmpty([]string{textOf(raw.Emo, raw.Cat), extra}, " · ")
		result := naming{Name: name, NameEn: nameEn, Subtitle: subtitle, No: no}
		if category := textOf(raw.Emo, raw.Cat); category != "" {
			result.Category = category
		}
		return result
	case "hair":
		no := textOf(raw.No, raw.ID)
		subtitle := joinNonEmpty([]string{textOf(raw.Cat), textOf(raw.Len)}, " · ")
		result := naming{Name: name, NameEn: nameEn, Subtitle: subtitle, No: no}
		if cat := textOf(raw.Cat); cat != "" {
			result.Category = cat
		}
		return result
	default:
		no := textOf(raw.No, raw.ID)
		subtitle := joinNonEmpty([]string{textOf(raw.Line), textOf(raw.Cat)}, " · ")
		result := naming{Name: name, NameEn: nameEn, Subtitle: subtitle, No: no}
		if category := textOf(raw.Cat, raw.Line); category != "" {
			result.Category = category
		}
		return result
	}
}

func facetFor(libID string, raw rawItem) string {
	if strings.HasPrefix(libID, "ghil:") {
		sub := textOf(raw.Sub)
		if label, ok := ghilSubLabels[sub]; ok {
			return label
		}
		if sub != "" {
			return sub
		}
		return "全部"
	}
	switch libID {
	case "dynasties":
		return firstNonEmpty(textOf(raw.Line, raw.Cat), "历代服饰")
	case "portraits":
		return firstNonEmpty(textOf(raw.Sec, raw.Len), "人像")
	default:
		return firstNonEmpty(textOf(raw.Cat, raw.Line), "全部")
	}
}

func firstNonEmpty(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func buildAngles(raw rawItem, assetsBase string) []Angle {
	angles := make([]Angle, 0, len(raw.Angles))
	for _, entry := range raw.Angles {
		thumbRel := textOf(entry.T, entry.M, entry.I, entry.O)
		detailRel := textOf(entry.I, entry.M, entry.O, entry.T)
		if thumbRel == "" && detailRel == "" {
			continue
		}
		label := firstNonEmpty(textOf(entry.Zh, entry.Label, entry.Ja, entry.En), "默认")
		angle := Angle{
			Index:     len(angles),
			Label:     label,
			LabelEn:   textOf(entry.En),
			ThumbURL:  JoinAssetURL(assetsBase, firstNonEmpty(thumbRel, detailRel)),
			DetailURL: JoinAssetURL(assetsBase, firstNonEmpty(detailRel, thumbRel)),
		}
		if original := textOf(entry.O); original != "" {
			angle.OriginalURL = JoinAssetURL(assetsBase, original)
		}
		angles = append(angles, angle)
	}
	return angles
}

func buildSearchText(asset *Asset, rawID string) string {
	parts := make([]string, 0, 8+len(asset.Tags))
	for _, value := range []string{asset.Name, asset.NameEn, asset.Subtitle, asset.Category, asset.Facet, asset.No, asset.ID, rawID} {
		if value != "" {
			parts = append(parts, value)
		}
	}
	parts = append(parts, asset.Tags...)
	return strings.ToLower(strings.Join(parts, " "))
}

func buildAsset(libID, slot string, raw rawItem, manifest Manifest) (Asset, bool) {
	id := textOf(raw.ID, raw.Gid)
	if id == "" {
		return Asset{}, false
	}
	ghilCategory := ghilCategoryOf(libID)
	if ghilCategory != "" && textOf(raw.Cat) != ghilCategory {
		return Asset{}, false
	}
	if ghilCategory != "" {
		ghilBase := manifest.GhilAssetsBase
		if ghilBase == "" {
			ghilBase = manifest.AssetsBase
		}
		thumbRel := textOf(raw.Thumb, raw.Full)
		detailRel := textOf(raw.Full, raw.Thumb)
		assetName := nameFor(libID, raw)
		asset := Asset{
			Key: libID + ":" + id, Lib: libID, SourceLib: "ghil", Slot: slot, Kind: "ghil", Variant: "ghil", ID: id,
			Name: assetName.Name, NameEn: assetName.NameEn, Subtitle: assetName.Subtitle, Category: assetName.Category, No: assetName.No,
			Facet: facetFor(libID, raw), Adult: truthy(raw.A), Angles: []Angle{},
			ThumbURL:  JoinAssetURL(ghilBase, thumbRel),
			DetailURL: JoinAssetURL(ghilBase, firstNonEmpty(detailRel, thumbRel)),
		}
		asset.Tags = textList(raw.Tags, raw.Length, raw.LengthID, raw.Subtitle, raw.NameJa, raw.SourceID, raw.File)
		asset.SearchText = buildSearchText(&asset, textOf(raw.ID))
		return asset, true
	}
	assetsBase := manifest.AssetsBase
	kind := "single"
	if libID == "poses" {
		kind = "pose-line"
	} else if libID == "depths" {
		kind = "pose-depth"
	} else if len(raw.Angles) > 0 {
		kind = "angles"
	}
	angles := buildAngles(raw, assetsBase)
	singleThumbRel := textOf(raw.T, raw.M, raw.I, raw.O)
	singleDetailRel := textOf(raw.I, raw.M, raw.O, raw.T)
	thumbURL := ""
	detailURL := ""
	if len(angles) > 0 {
		thumbURL = angles[0].ThumbURL
		detailURL = angles[0].DetailURL
	} else {
		thumbURL = JoinAssetURL(assetsBase, firstNonEmpty(singleThumbRel, singleDetailRel))
		detailURL = JoinAssetURL(assetsBase, firstNonEmpty(singleDetailRel, singleThumbRel))
	}
	assetName := nameFor(libID, raw)
	asset := Asset{
		Key: libID + ":" + id, Lib: libID, SourceLib: libID, Slot: slot, Kind: kind, Variant: DefaultVariant(libID), ID: id,
		No: assetName.No, Name: assetName.Name, NameEn: assetName.NameEn, Subtitle: assetName.Subtitle, Category: assetName.Category,
		Facet: facetFor(libID, raw), Adult: truthy(raw.A), Angles: angles, ThumbURL: thumbURL, DetailURL: detailURL,
	}
	if originalRel := textOf(raw.O, raw.Original); originalRel != "" {
		asset.OriginalURL = JoinAssetURL(assetsBase, originalRel)
	}
	asset.Tags = textList(
		raw.ID, raw.No, raw.Zh, raw.En, raw.Ja, raw.Ti, raw.Kw, raw.Cat, raw.CatEn, raw.Line, raw.LineEn, raw.Sec, raw.Len,
		raw.St, raw.Emo, raw.EmoEn, raw.Int, raw.IntEn, raw.Era, raw.EraEn, raw.Gender, raw.Light, raw.Setting, raw.Dims, raw.Length,
	)
	asset.SearchText = buildSearchText(&asset, textOf(raw.ID))
	return asset, true
}

func decodeRawItems(data []byte) ([]rawItem, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("资源库内容为空")
	}
	var rawList []json.RawMessage
	switch trimmed[0] {
	case '[':
		if err := json.Unmarshal(trimmed, &rawList); err != nil {
			return nil, errors.New("资源库 JSON 格式不正确")
		}
	case '{':
		var wrapper struct {
			Items json.RawMessage `json:"items"`
			Data  json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(trimmed, &wrapper); err != nil {
			return nil, errors.New("资源库 JSON 格式不正确")
		}
		list := wrapper.Items
		if len(bytes.TrimSpace(list)) == 0 {
			list = wrapper.Data
		}
		if len(bytes.TrimSpace(list)) > 0 {
			if err := json.Unmarshal(list, &rawList); err != nil {
				return nil, errors.New("资源库 JSON 格式不正确")
			}
		}
	default:
		return nil, errors.New("资源库 JSON 格式不正确")
	}
	items := make([]rawItem, 0, len(rawList))
	for _, entry := range rawList {
		entry = bytes.TrimSpace(entry)
		if len(entry) == 0 || entry[0] != '{' {
			continue
		}
		var item rawItem
		if err := json.Unmarshal(entry, &item); err != nil {
			return nil, errors.New("资源库条目格式不正确")
		}
		items = append(items, item)
	}
	return items, nil
}

// Library 是 overview 使用的归一化库信息。
type Library struct {
	ID        string `json:"id"`
	SourceLib string `json:"sourceLib"`
	Label     string `json:"label"`
	Slot      string `json:"slot"`
	Total     int    `json:"total"`
	Adult     int    `json:"adult"`
}

// Snapshot 是某个目录版本的不可变只读快照。
type Snapshot struct {
	Manifest  Manifest
	Version   string
	Libraries []Library
	Assets    map[string][]Asset
	byID      map[string]map[string]*Asset
	Total     int
	Adult     int
}

// Asset 按 lib+id 查资产；不存在返回 nil。
func (s *Snapshot) Asset(lib, id string) *Asset {
	if s == nil {
		return nil
	}
	if bucket, ok := s.byID[lib]; ok {
		return bucket[id]
	}
	return nil
}

// LibraryByID 返回归一化库信息。
func (s *Snapshot) LibraryByID(lib string) *Library {
	if s == nil {
		return nil
	}
	for i := range s.Libraries {
		if s.Libraries[i].ID == lib {
			return &s.Libraries[i]
		}
	}
	return nil
}

func orderedStudioLibraries(manifest Manifest) []string {
	ordered := make([]string, 0, len(librarySlot))
	seen := map[string]bool{}
	add := func(lib string) {
		if IsValidLibrary(lib) && !seen[lib] {
			seen[lib] = true
			ordered = append(ordered, lib)
		}
	}
	for _, class := range manifest.Classes {
		for _, lib := range class.Libraries {
			add(lib)
		}
	}
	for _, slot := range SlotOrder {
		for _, lib := range SlotLibraries[slot] {
			add(lib)
		}
	}
	return ordered
}

func libraryAvailable(manifest Manifest, lib string) bool {
	if category := ghilCategoryOf(lib); category != "" {
		ghil, ok := manifest.Libraries["ghil"]
		if !ok {
			return false
		}
		if _, ok := ghil.ByCategory[category]; !ok {
			return false
		}
		return true
	}
	_, ok := manifest.Libraries[lib]
	return ok
}

func librarySourceKey(lib string) string {
	if strings.HasPrefix(lib, "ghil:") {
		return "ghil"
	}
	return lib
}

func libraryLabel(manifest Manifest, lib string) string {
	if category := ghilCategoryOf(lib); category != "" {
		if label, ok := ghilLibraryLabels[category]; ok {
			return label
		}
		return "GHIL " + category
	}
	if entry, ok := manifest.Libraries[lib]; ok && strings.TrimSpace(entry.Label) != "" {
		return strings.TrimSpace(entry.Label)
	}
	return lib
}

func (c *Catalog) loadSnapshot(ctx context.Context, manifest Manifest) (*Snapshot, error) {
	ordered := make([]string, 0, len(librarySlot))
	for _, lib := range orderedStudioLibraries(manifest) {
		if libraryAvailable(manifest, lib) {
			ordered = append(ordered, lib)
		}
	}
	loadedItems := map[string][]rawItem{}
	for _, lib := range ordered {
		sourceKey := librarySourceKey(lib)
		if _, ok := loadedItems[sourceKey]; ok {
			continue
		}
		entry := manifest.Libraries[sourceKey]
		data, err := c.source.Fetch(ctx, "current/"+entry.File, maxLibraryBytes)
		if err != nil {
			return nil, fmt.Errorf("加载人物角色资源库 %s 失败：%w", sourceKey, err)
		}
		items, err := decodeRawItems(data)
		if err != nil {
			return nil, fmt.Errorf("加载人物角色资源库 %s 失败：%w", sourceKey, err)
		}
		loadedItems[sourceKey] = items
	}
	snapshot := &Snapshot{
		Manifest: manifest, Version: manifest.Version,
		Assets: make(map[string][]Asset, len(ordered)),
		byID:   make(map[string]map[string]*Asset, len(ordered)),
	}
	for _, lib := range ordered {
		sourceKey := librarySourceKey(lib)
		items := loadedItems[sourceKey]
		slot := SlotForLibrary(lib)
		assets := make([]Asset, 0, len(items))
		for _, raw := range items {
			asset, ok := buildAsset(lib, slot, raw, manifest)
			if !ok {
				continue
			}
			assets = append(assets, asset)
		}
		bucket := make(map[string]*Asset, len(assets))
		for i := range assets {
			bucket[assets[i].ID] = &assets[i]
		}
		adultCount := 0
		for i := range assets {
			if assets[i].Adult {
				adultCount++
			}
		}
		snapshot.Assets[lib] = assets
		snapshot.byID[lib] = bucket
		snapshot.Libraries = append(snapshot.Libraries, Library{
			ID: lib, SourceLib: sourceKey, Label: libraryLabel(manifest, lib), Slot: slot,
			Total: len(assets), Adult: adultCount,
		})
		snapshot.Total += len(assets)
		snapshot.Adult += adultCount
	}
	return snapshot, nil
}

// Catalog 是并发安全、按 manifest 版本缓存的目录加载器。
type Catalog struct {
	source    Source
	refreshMu sync.Mutex
	snapshot  atomic.Pointer[Snapshot]
}

// NewCatalog 创建空缓存目录加载器；首次 Refresh 前 CachedSnapshot 返回 nil。
func NewCatalog(source Source) *Catalog {
	return &Catalog{source: source}
}

// CachedSnapshot 只读内存缓存，不发起任何文件或网络 I/O；供事务内预填使用。
func (c *Catalog) CachedSnapshot() *Snapshot {
	if c == nil {
		return nil
	}
	return c.snapshot.Load()
}

// Refresh 读取当前 manifest；版本未变复用已解析快照，版本变化或首次加载时原子替换。
// 失败不会污染旧缓存，下次调用可重试。
func (c *Catalog) Refresh(ctx context.Context) (*Snapshot, error) {
	if c == nil || c.source == nil {
		return nil, errors.New("人物角色资源目录未配置")
	}
	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()
	manifestData, err := c.source.Fetch(ctx, "current/manifest.json", maxManifestBytes)
	if err != nil {
		return nil, fmt.Errorf("加载人物角色资源目录失败：%w", err)
	}
	var raw Manifest
	if err := json.Unmarshal(manifestData, &raw); err != nil {
		return nil, errors.New("人物角色资源目录 manifest 不是有效 JSON")
	}
	manifest, err := NormalizeManifest(raw)
	if err != nil {
		return nil, err
	}
	if cached := c.snapshot.Load(); cached != nil && cached.Version == manifest.Version {
		return cached, nil
	}
	snapshot, err := c.loadSnapshot(ctx, manifest)
	if err != nil {
		return nil, err
	}
	c.snapshot.Store(snapshot)
	return snapshot, nil
}
