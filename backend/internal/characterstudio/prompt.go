package characterstudio

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	RecipeSchema = "huabu.character-studio-recipe/1"

	// ExternalLibrary 是画布等外部带入参考的伪库：assetId 是当前用户已就绪的资源 ID。
	ExternalLibrary       = "external"
	ExternalReferenceName = "画布图片"

	DraftMaxCustomPromptRunes    = 4000
	DraftMaxNegativeRunes        = 500
	DraftMaxRatioRunes           = 16
	DraftMaxQualityRunes         = 24
	DraftMaxImageResolutionRunes = 24
	DraftMaxAssetIDRunes         = 160
	DraftMaxSlots                = 15
	DraftMaxCount                = 4

	PromptKindReferences  = "references"
	PromptKindDescription = "description"
	PromptKindStyle       = "style"
	PromptKindShot        = "shot"
	PromptKindNegative    = "negative"
)

// PromptReference 是提示词组装所需的最小参考信息（对应前端 CharacterPromptReference）。
type PromptReference struct {
	Slot         string
	Variant      string
	Lib          string
	AngleLabel   string
	AngleLabelEn string
	Name         string
	Angle        int
}

// PromptPart 是最终提示词的分块。
type PromptPart struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// ComposeResult 是 composeCharacterPrompt 的返回。
type ComposeResult struct {
	FinalPrompt    string
	Parts          []PromptPart
	Language       string
	ReferenceCount int
}

type roleCopy struct {
	Zh       string
	En       string
	EnPlural string
	KeepZh   string
	KeepEn   string
}

var roleCopyBySlot = map[string]roleCopy{
	SlotPerson: {
		Zh: "人物形象参考", En: "character appearance reference", EnPlural: "character appearance references",
		KeepZh: "人物参考的五官、发型与身份一致", KeepEn: "the facial features, hairstyle, and identity consistent with the character references",
	},
	SlotOutfit: {
		Zh: "服饰参考", En: "outfit reference", EnPlural: "outfit references",
		KeepZh: "服装参考的款式颜色一致", KeepEn: "the style and colors consistent with the outfit references",
	},
	SlotPose: {
		Zh: "姿势参考", En: "pose reference", EnPlural: "pose references",
		KeepZh: "姿势参考的动作与机位一致", KeepEn: "the pose and camera angle consistent with the pose references",
	},
	SlotDetail: {
		Zh: "发型/表情细节参考", En: "hair/expression detail reference", EnPlural: "hair/expression detail references",
		KeepZh: "发型与表情细节参考的造型特征一致", KeepEn: "the hairstyle and expression details consistent with the detail references",
	},
	SlotScene: {
		Zh: "环境与物件参考", En: "environment and prop reference", EnPlural: "environment and prop references",
		KeepZh: "场景、背景与陈设和环境参考一致", KeepEn: "the scene, background and props consistent with the environment references",
	},
}

var lightRoleCopy = roleCopy{
	Zh: "光影参考", En: "lighting reference", EnPlural: "lighting references",
	KeepZh: "光影参考的光线方向、明暗与色温氛围一致", KeepEn: "the lighting direction, contrast and color temperature consistent with the lighting references",
}

func slotOrderIndex(slot string) int {
	for index, value := range SlotOrder {
		if value == slot {
			return index
		}
	}
	return -1
}

func isLightReference(ref PromptReference) bool {
	return ref.Slot == SlotScene && ref.Lib == "lights"
}

func roleFor(slot string, run []PromptReference) roleCopy {
	if slot == SlotScene && len(run) > 0 {
		allLight := true
		for _, ref := range run {
			if !isLightReference(ref) {
				allLight = false
				break
			}
		}
		if allLight {
			return lightRoleCopy
		}
	}
	return roleCopyBySlot[slot]
}

// ResolveCharacterDescription 对齐前端 resolveCharacterDescription；返回描述文本与来源 user|default。
func ResolveCharacterDescription(customPrompt string, refs []PromptReference, language string) (string, string) {
	lang := NormalizeLanguage(language)
	custom := strings.TrimSpace(customPrompt)
	if custom != "" && !IsDefaultCharacterDescription(custom) {
		return custom, "user"
	}
	hasLight := false
	hasEnvironment := false
	for _, ref := range refs {
		if ref.Slot != SlotScene {
			continue
		}
		if isLightReference(ref) {
			hasLight = true
		} else {
			hasEnvironment = true
		}
	}
	return DefaultCharacterDescription(lang, hasEnvironment, hasLight), "default"
}

func poseLabel(ref PromptReference, language string) string {
	angleLabel := strings.TrimSpace(ref.AngleLabel)
	if language == LanguageEn {
		angleLabel = strings.TrimSpace(ref.AngleLabelEn)
		if angleLabel == "" {
			angleLabel = strings.TrimSpace(ref.AngleLabel)
		}
	}
	depth := ref.Variant == "depth"
	if language == LanguageEn {
		switch {
		case angleLabel != "" && depth:
			return angleLabel + ", depth map"
		case angleLabel != "":
			return angleLabel
		case depth:
			return "depth map"
		default:
			return ""
		}
	}
	switch {
	case angleLabel != "" && depth:
		return angleLabel + "，深度图"
	case angleLabel != "":
		return angleLabel
	case depth:
		return "深度图"
	default:
		return ""
	}
}

func keepSentenceEn(items []string) string {
	if len(items) == 0 {
		return ""
	}
	parts := make([]string, 0, len(items))
	for index, item := range items {
		if index == 0 {
			parts = append(parts, "Keep "+item)
		} else {
			parts = append(parts, "keep "+item)
		}
	}
	return strings.Join(parts, "; ") + "."
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

type referenceGroup struct {
	Slot  string
	Role  roleCopy
	Start int
	End   int
	Items []PromptReference
}

func referencePart(refs []PromptReference, language string) string {
	if len(refs) == 0 {
		return ""
	}
	type indexedRef struct {
		ref    PromptReference
		number int
		order  int
	}
	sorted := make([]PromptReference, len(refs))
	copy(sorted, refs)
	// 稳定排序：固定槽位顺序，同槽位保持传入顺序。未知槽位按原顺序排在最后。
	indices := make([]int, len(sorted))
	for i := range indices {
		indices[i] = i
	}
	sort.SliceStable(indices, func(i, j int) bool {
		left, right := slotOrderIndex(sorted[indices[i]].Slot), slotOrderIndex(sorted[indices[j]].Slot)
		if left < 0 {
			left = len(SlotOrder)
		}
		if right < 0 {
			right = len(SlotOrder)
		}
		return left < right
	})
	ordered := make([]indexedRef, len(sorted))
	for number, originalIndex := range indices {
		ordered[number] = indexedRef{ref: sorted[originalIndex], number: number + 1}
	}
	groups := make([]referenceGroup, 0)
	for _, slot := range SlotOrder {
		numbered := make([]indexedRef, 0)
		for _, item := range ordered {
			if item.ref.Slot == slot {
				numbered = append(numbered, item)
			}
		}
		if len(numbered) == 0 {
			continue
		}
		if slot == SlotScene {
			run := make([]indexedRef, 0)
			flush := func() {
				if len(run) == 0 {
					return
				}
				items := make([]PromptReference, len(run))
				for i, item := range run {
					items[i] = item.ref
				}
				groups = append(groups, referenceGroup{Slot: slot, Role: roleFor(slot, items), Start: run[0].number, End: run[len(run)-1].number, Items: items})
				run = run[:0]
			}
			for _, item := range numbered {
				if len(run) > 0 && isLightReference(run[0].ref) != isLightReference(item.ref) {
					flush()
				}
				run = append(run, item)
			}
			flush()
			continue
		}
		items := make([]PromptReference, len(numbered))
		for i, item := range numbered {
			items[i] = item.ref
		}
		groups = append(groups, referenceGroup{Slot: slot, Role: roleCopyBySlot[slot], Start: numbered[0].number, End: numbered[len(numbered)-1].number, Items: items})
	}
	clauses := make([]string, 0, len(groups))
	keeps := make([]string, 0, len(groups))
	for _, group := range groups {
		role := group.Role
		hasKeep := group.Slot == SlotPerson || group.Slot == SlotOutfit || group.Slot == SlotPose || group.Slot == SlotDetail || group.Slot == SlotScene
		multiple := group.Start != group.End
		suffix := ""
		if group.Slot == SlotPose {
			labels := make([]string, 0, len(group.Items))
			for _, ref := range group.Items {
				label := poseLabel(ref, language)
				if label != "" && !containsString(labels, label) {
					labels = append(labels, label)
				}
			}
			if len(labels) > 0 {
				if language == LanguageEn {
					suffix = " (" + strings.Join(labels, ", ") + ")"
				} else {
					suffix = "（" + strings.Join(labels, "、") + "）"
				}
			}
		}
		if group.Slot == SlotScene && language == LanguageZh {
			labels := make([]string, 0, len(group.Items))
			for _, ref := range group.Items {
				label := strings.TrimSpace(ref.Name)
				if label != "" && !containsString(labels, label) {
					labels = append(labels, label)
				}
			}
			if len(labels) > 0 {
				suffix = "（" + strings.Join(labels, "、") + "）"
			}
		}
		if language == LanguageEn {
			figure := fmt.Sprintf("Image %d", group.Start)
			verb := "is"
			roleText := "the " + role.En
			if multiple {
				figure = fmt.Sprintf("Images %d-%d", group.Start, group.End)
				verb = "are"
				roleText = role.EnPlural
			}
			clauses = append(clauses, figure+" "+verb+" "+roleText+suffix)
			if hasKeep && !containsString(keeps, role.KeepEn) {
				keeps = append(keeps, role.KeepEn)
			}
		} else {
			figure := fmt.Sprintf("图%d", group.Start)
			if multiple {
				figure = fmt.Sprintf("图%d-图%d", group.Start, group.End)
			}
			clauses = append(clauses, figure+"为"+role.Zh+suffix)
			if hasKeep && !containsString(keeps, role.KeepZh) {
				keeps = append(keeps, role.KeepZh)
			}
		}
	}
	if language == LanguageEn {
		text := "Reference guide: " + strings.Join(clauses, "; ") + "."
		if len(keeps) > 0 {
			text += " " + keepSentenceEn(keeps)
		}
		return text
	}
	text := "参考图说明：" + strings.Join(clauses, "；") + "。"
	if len(keeps) > 0 {
		text += "请保持" + strings.Join(keeps, "，") + "。"
	}
	return text
}

// ComposeCharacterPrompt 镜像前端 composeCharacterPrompt：references→description→style→shot→negative。
func ComposeCharacterPrompt(customPrompt string, refs []PromptReference, styleID, shotID, negative, language string) ComposeResult {
	lang := NormalizeLanguage(language)
	parts := make([]PromptPart, 0, 5)
	if referenceText := referencePart(refs, lang); referenceText != "" {
		parts = append(parts, PromptPart{Kind: PromptKindReferences, Text: referenceText})
	}
	description, _ := ResolveCharacterDescription(customPrompt, refs, lang)
	parts = append(parts, PromptPart{Kind: PromptKindDescription, Text: description})
	if style := FindStylePreset(strings.TrimSpace(styleID)); style != nil {
		if lang == LanguageEn {
			parts = append(parts, PromptPart{Kind: PromptKindStyle, Text: "Style: " + style.En + "."})
		} else {
			parts = append(parts, PromptPart{Kind: PromptKindStyle, Text: "风格：" + style.Zh + "。"})
		}
	}
	if shot := FindShotPreset(strings.TrimSpace(shotID)); shot != nil {
		shotText := shot.Zh
		if lang == LanguageEn {
			shotText = shot.En
		}
		if shotText != "" {
			if lang == LanguageEn {
				parts = append(parts, PromptPart{Kind: PromptKindShot, Text: "Camera: " + shotText + "."})
			} else {
				parts = append(parts, PromptPart{Kind: PromptKindShot, Text: "镜头：" + shotText + "。"})
			}
		}
	}
	if trimmedNegative := strings.TrimSpace(negative); trimmedNegative != "" {
		if lang == LanguageEn {
			parts = append(parts, PromptPart{Kind: PromptKindNegative, Text: "Avoid: " + trimmedNegative})
		} else {
			parts = append(parts, PromptPart{Kind: PromptKindNegative, Text: "避免：" + trimmedNegative})
		}
	}
	texts := make([]string, len(parts))
	for i, part := range parts {
		texts[i] = part.Text
	}
	return ComposeResult{FinalPrompt: strings.Join(texts, "\n"), Parts: parts, Language: lang, ReferenceCount: len(refs)}
}

// SlotPromptLabel 返回槽位展示名（当前 UI 中文；保留与前端 slotPromptLabel 对应的能力）。
func SlotPromptLabel(slot, language string) string {
	if NormalizeLanguage(language) == LanguageEn {
		return SlotLabels[slot].En
	}
	return SlotLabels[slot].Zh
}

// PoseAlternative 是姿态线稿↔深度配对信息（字段对齐前端 PoseAlternative）。
type PoseAlternative struct {
	Variant      string `json:"variant"`
	Lib          string `json:"lib"`
	Angle        int    `json:"angle"`
	AngleLabel   string `json:"angleLabel,omitempty"`
	AngleLabelEn string `json:"angleLabelEn,omitempty"`
	ThumbURL     string `json:"thumbUrl"`
	DetailURL    string `json:"detailUrl"`
}

// SelectedReference 是可直接被前端 parseRecipe/applyRecipeJson 载入的参考项。
type SelectedReference struct {
	UID          string           `json:"uid"`
	Slot         string           `json:"slot"`
	Lib          string           `json:"lib"`
	AssetID      string           `json:"assetId"`
	Variant      string           `json:"variant"`
	Angle        int              `json:"angle"`
	AngleLabel   string           `json:"angleLabel,omitempty"`
	AngleLabelEn string           `json:"angleLabelEn,omitempty"`
	Name         string           `json:"name"`
	NameEn       string           `json:"nameEn,omitempty"`
	Subtitle     string           `json:"subtitle,omitempty"`
	Category     string           `json:"category,omitempty"`
	ThumbURL     string           `json:"thumbUrl"`
	DetailURL    string           `json:"detailUrl"`
	ImageURL     string           `json:"imageUrl"`
	Adult        bool             `json:"adult"`
	Alternative  *PoseAlternative `json:"alternative,omitempty"`
}

func normalizeAngleKey(value string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(value))), " ")
}

func findPairedAngleIndex(counterpart *Asset, angle *Angle) int {
	if counterpart == nil || len(counterpart.Angles) == 0 || angle == nil {
		return 0
	}
	labelKey := normalizeAngleKey(angle.Label)
	if labelKey != "" {
		for index := range counterpart.Angles {
			if normalizeAngleKey(counterpart.Angles[index].Label) == labelKey {
				return index
			}
		}
	}
	enKey := normalizeAngleKey(angle.LabelEn)
	if enKey != "" {
		for index := range counterpart.Angles {
			if normalizeAngleKey(counterpart.Angles[index].LabelEn) == enKey {
				return index
			}
		}
	}
	return 0
}

// CreateSelectedReference 镜像前端 createSelectedReference，生成前端可直接消费的参考项。
func CreateSelectedReference(asset *Asset, angleIndex int, counterpart *Asset, existingUID string) SelectedReference {
	index := 0
	var angle *Angle
	if len(asset.Angles) > 0 {
		if angleIndex < 0 {
			angleIndex = 0
		}
		if angleIndex >= len(asset.Angles) {
			angleIndex = len(asset.Angles) - 1
		}
		index = angleIndex
		angle = &asset.Angles[index]
	}
	variant := DefaultVariant(asset.Lib)
	detailURL := asset.DetailURL
	thumbURL := asset.ThumbURL
	ref := SelectedReference{
		UID: existingUID, Slot: asset.Slot, Lib: asset.Lib, AssetID: asset.ID, Variant: variant, Angle: index,
		Name: asset.Name, NameEn: asset.NameEn, Subtitle: asset.Subtitle, Category: asset.Category, Adult: asset.Adult,
	}
	if ref.UID == "" {
		if asset.Slot == SlotPose {
			ref.UID = "pose:" + asset.ID
		} else {
			ref.UID = fmt.Sprintf("%s:%s:%s:%d", asset.Slot, asset.Lib, asset.ID, index)
		}
	}
	if angle != nil {
		if angle.DetailURL != "" {
			detailURL = angle.DetailURL
		}
		if angle.ThumbURL != "" {
			thumbURL = angle.ThumbURL
		}
		ref.AngleLabel = angle.Label
		ref.AngleLabelEn = angle.LabelEn
	}
	ref.ThumbURL = thumbURL
	ref.DetailURL = detailURL
	ref.ImageURL = detailURL
	if counterpart != nil && len(counterpart.Angles) > 0 {
		pairedIndex := 0
		if len(asset.Angles) > 0 {
			pairedIndex = findPairedAngleIndex(counterpart, angle)
		}
		if pairedIndex < 0 || pairedIndex >= len(counterpart.Angles) {
			pairedIndex = 0
		}
		pairedAngle := counterpart.Angles[pairedIndex]
		alternative := &PoseAlternative{
			Variant: "line", Lib: counterpart.Lib, Angle: pairedIndex,
			AngleLabel: pairedAngle.Label, AngleLabelEn: pairedAngle.LabelEn,
			ThumbURL: pairedAngle.ThumbURL, DetailURL: pairedAngle.DetailURL,
		}
		if DefaultVariant(counterpart.Lib) == "depth" {
			alternative.Variant = "depth"
		}
		if alternative.ThumbURL == "" {
			alternative.ThumbURL = counterpart.ThumbURL
		}
		if alternative.DetailURL == "" {
			alternative.DetailURL = counterpart.DetailURL
		}
		ref.Alternative = alternative
	}
	return ref
}

// SlotSelection 是 draft/prefill 的单个槽位入参。
type SlotSelection struct {
	Lib     string
	AssetID string
	Angle   *int
	Variant string
	// Slot / Name 仅用于从已保存 recipe 重建参考时保留外部参考的槽位与展示名；
	// 普通目录条目的槽位始终由 lib 推导，这里忽略。
	Slot string
	Name string
}

// DraftRequest 是 character_studio_draft / prefill 共用的领域入参。
type DraftRequest struct {
	Slots           []SlotSelection
	CustomPrompt    string
	StyleID         string
	ShotID          string
	Negative        string
	Language        string
	Ratio           string
	Quality         string
	ImageResolution string
	Count           int
	AdultConfirmed  bool
}

// Recipe 对齐前端 CharacterRecipeSnapshot；prefill 存库内容为该结构（含 savedAt）。
type Recipe struct {
	Schema          string              `json:"schema"`
	Slots           []SelectedReference `json:"slots"`
	StyleID         *string             `json:"styleId"`
	ShotID          *string             `json:"shotId"`
	Language        string              `json:"language"`
	CustomPrompt    string              `json:"customPrompt"`
	Negative        string              `json:"negative"`
	Ratio           string              `json:"ratio"`
	Quality         string              `json:"quality,omitempty"`
	ImageResolution string              `json:"imageResolution,omitempty"`
	Count           int                 `json:"count"`
	FinalPrompt     string              `json:"finalPrompt"`
	PromptEdited    bool                `json:"promptEdited"`
	SavedAt         string              `json:"savedAt,omitempty"`
}

// DraftCounts 是五个槽位的参考数量。
type DraftCounts struct {
	Person int `json:"person"`
	Outfit int `json:"outfit"`
	Pose   int `json:"pose"`
	Detail int `json:"detail"`
	Scene  int `json:"scene"`
}

// DraftSlot 是返回给 Agent 的参考摘要。
type DraftSlot struct {
	Order        int     `json:"order"`
	Slot         string  `json:"slot"`
	SlotLabel    string  `json:"slotLabel"`
	Lib          string  `json:"lib"`
	AssetID      string  `json:"assetId"`
	Variant      string  `json:"variant"`
	Angle        int     `json:"angle"`
	Name         string  `json:"name"`
	AngleLabel   *string `json:"angleLabel"`
	AngleLabelEn *string `json:"angleLabelEn,omitempty"`
	Adult        bool    `json:"adult"`
}

// DraftPreset 是命中的风格/镜头摘要；Text 为追加到提示词里的完整片段。
type DraftPreset struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Text string `json:"text"`
}

// DraftResult 是 character_studio_draft 的返回结构。
type DraftResult struct {
	CatalogVersion    string       `json:"catalogVersion"`
	Counts            DraftCounts  `json:"counts"`
	Slots             []DraftSlot  `json:"slots"`
	Description       string       `json:"description"`
	DescriptionSource string       `json:"descriptionSource"`
	Style             *DraftPreset `json:"style"`
	Shot              *DraftPreset `json:"shot"`
	Negative          string       `json:"negative"`
	Language          string       `json:"language"`
	Parts             []PromptPart `json:"parts"`
	FinalPrompt       string       `json:"finalPrompt"`
	PromptChars       int          `json:"promptChars"`
	Recipe            Recipe       `json:"recipe"`
	ModelNote         string       `json:"modelNote"`
}

// DraftModelNote 是 draft/prefill 返回的模型说明（不指定模型，不写死名称）。
const DraftModelNote = "draft 不指定模型：请在 /character-studio 页面确认当前账号已启用的图片模型；不要编造模型名。"

func pointerTo(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func validateDraftArgs(req *DraftRequest) error {
	if len(req.Slots) < 1 || len(req.Slots) > DraftMaxSlots {
		return fmt.Errorf("slots 需要 1 到 %d 个参考", DraftMaxSlots)
	}
	if utf8.RuneCountInString(req.CustomPrompt) > DraftMaxCustomPromptRunes {
		return fmt.Errorf("customPrompt 不能超过 %d 个字符", DraftMaxCustomPromptRunes)
	}
	if utf8.RuneCountInString(req.Negative) > DraftMaxNegativeRunes {
		return fmt.Errorf("negative 不能超过 %d 个字符", DraftMaxNegativeRunes)
	}
	if utf8.RuneCountInString(req.Ratio) > DraftMaxRatioRunes {
		return fmt.Errorf("ratio 不能超过 %d 个字符", DraftMaxRatioRunes)
	}
	if utf8.RuneCountInString(req.Quality) > DraftMaxQualityRunes {
		return fmt.Errorf("quality 不能超过 %d 个字符", DraftMaxQualityRunes)
	}
	if utf8.RuneCountInString(req.ImageResolution) > DraftMaxImageResolutionRunes {
		return fmt.Errorf("imageResolution 不能超过 %d 个字符", DraftMaxImageResolutionRunes)
	}
	req.StyleID = strings.TrimSpace(req.StyleID)
	if req.StyleID != "" && !ValidStyleID(req.StyleID) {
		return errors.New("styleId 取值无效，可选：keep、studio、street、ecom、film、anime、magazine、concept、sheet、manga、figurine、cyber")
	}
	req.ShotID = strings.TrimSpace(req.ShotID)
	if req.ShotID != "" && !ValidShotID(req.ShotID) {
		return errors.New("shotId 取值无效，可选：auto、closeup、half、cowboy、full、lens85、lens35、low、high")
	}
	if req.Language == "" {
		req.Language = LanguageZh
	}
	if req.Language != LanguageZh && req.Language != LanguageEn {
		return errors.New("language 只能是 zh 或 en")
	}
	if req.Count == 0 {
		req.Count = 1
	}
	if req.Count < 1 || req.Count > DraftMaxCount {
		return fmt.Errorf("count 必须在 1 到 %d 之间", DraftMaxCount)
	}
	return nil
}

// Draft 在快照上完成校验、参考项生成、提示词组装与 recipe 预览；不产生任何写入。
func Draft(snapshot *Snapshot, req DraftRequest) (*DraftResult, error) {
	if snapshot == nil {
		return nil, errors.New("人物角色资源目录尚未加载")
	}
	if err := validateDraftArgs(&req); err != nil {
		return nil, err
	}
	type resolved struct {
		asset           *Asset
		angleIndex      int
		angle           *Angle
		slot            string
		variant         string
		external        bool
		externalAssetID string
		externalName    string
	}
	items := make([]resolved, len(req.Slots))
	counts := DraftCounts{}
	seen := map[string]bool{}
	seenPose := map[string]bool{}
	adultCount := 0
	for index, selection := range req.Slots {
		lib := strings.TrimSpace(selection.Lib)
		if lib == ExternalLibrary {
			assetID := strings.TrimSpace(selection.AssetID)
			if !isValidExternalResourceID(assetID) {
				return nil, fmt.Errorf("slots[%d].assetId 不是有效的画布资源 ID", index)
			}
			if variant := strings.TrimSpace(selection.Variant); variant != "" && variant != "single" {
				return nil, fmt.Errorf("variant 与库不符：%s 需为 single（实际 %s）", ExternalLibrary, variant)
			}
			if selection.Angle != nil && *selection.Angle != 0 {
				return nil, fmt.Errorf("角度越界：external/%s 只有 1 个角度（下标 0）", assetID)
			}
			slot := strings.TrimSpace(selection.Slot)
			if slot == "" {
				slot = SlotPerson
			}
			if !IsValidSlot(slot) {
				return nil, fmt.Errorf("slots[%d].slot 无效：%s", index, slot)
			}
			if countsForSlot(&counts, slot) >= SlotLimits[slot] {
				return nil, fmt.Errorf("%s槽位最多 %d 张参考", SlotLabels[slot].Zh, SlotLimits[slot])
			}
			duplicateKey := slot + "\x00" + lib + "\x00" + assetID
			if seen[duplicateKey] {
				return nil, fmt.Errorf("重复参考：%s/%s 已选过（同一槽位同一资源只能选一次，可调整角度时请删除重复项）", lib, assetID)
			}
			seen[duplicateKey] = true
			addCountForSlot(&counts, slot)
			items[index] = resolved{external: true, externalAssetID: assetID, externalName: strings.TrimSpace(selection.Name), slot: slot, variant: "single"}
			continue
		}
		if !IsValidLibrary(lib) {
			return nil, fmt.Errorf("slots[%d].lib 无效：%s；请使用 character_studio_search 返回的 lib", index, lib)
		}
		assetID := strings.TrimSpace(selection.AssetID)
		if assetID == "" {
			return nil, fmt.Errorf("slots[%d].assetId 不能为空；请用 character_studio_search 查真实条目", index)
		}
		if utf8.RuneCountInString(assetID) > DraftMaxAssetIDRunes {
			return nil, fmt.Errorf("slots[%d].assetId 不能超过 %d 个字符", index, DraftMaxAssetIDRunes)
		}
		expectedVariant := DefaultVariant(lib)
		if variant := strings.TrimSpace(selection.Variant); variant != "" && variant != expectedVariant {
			return nil, fmt.Errorf("variant 与库不符：%s 需为 %s（实际 %s）", lib, expectedVariant, variant)
		}
		asset := snapshot.Asset(lib, assetID)
		if asset == nil {
			return nil, fmt.Errorf("资源不存在：%s/%s；请用 character_studio_search 查真实条目", lib, assetID)
		}
		angleIndex := 0
		if selection.Angle != nil {
			angleIndex = *selection.Angle
		}
		if angleIndex < 0 {
			return nil, fmt.Errorf("角度越界：%s/%s 的角度下标不能为负数（0 起）", lib, assetID)
		}
		if len(asset.Angles) == 0 {
			if angleIndex != 0 {
				return nil, fmt.Errorf("角度越界：%s/%s 只有 1 个角度（下标 0）", lib, assetID)
			}
		} else if angleIndex >= len(asset.Angles) {
			labels := make([]string, 0, len(asset.Angles))
			for i, angle := range asset.Angles {
				labels = append(labels, fmt.Sprintf("%d=%s", i, angle.Label))
			}
			return nil, fmt.Errorf("角度越界：%s/%s 共 %d 个角度（下标 0-%d），可用：%s", lib, assetID, len(asset.Angles), len(asset.Angles)-1, strings.Join(labels, "、"))
		}
		slot := SlotForLibrary(lib)
		if countsForSlot(&counts, slot) >= SlotLimits[slot] {
			return nil, fmt.Errorf("%s槽位最多 %d 张参考", SlotLabels[slot].Zh, SlotLimits[slot])
		}
		duplicateKey := slot + "\x00" + lib + "\x00" + assetID
		if seen[duplicateKey] {
			return nil, fmt.Errorf("重复参考：%s/%s 已选过（同一槽位同一资源只能选一次，可调整角度时请删除重复项）", lib, assetID)
		}
		if slot == SlotPose {
			if seenPose[assetID] {
				return nil, fmt.Errorf("姿态资源重复：%s 的线稿/深度图只能二选一，同一 assetId 只占 1 个名额", assetID)
			}
			seenPose[assetID] = true
		}
		seen[duplicateKey] = true
		addCountForSlot(&counts, slot)
		if asset.Adult {
			adultCount++
		}
		var angle *Angle
		if len(asset.Angles) > 0 {
			angle = &asset.Angles[angleIndex]
		}
		items[index] = resolved{asset: asset, angleIndex: angleIndex, angle: angle, slot: slot, variant: expectedVariant}
	}
	if adultCount > 0 && !req.AdultConfirmed {
		return nil, errors.New("所选组合含 18+ 资源，需用户明确年龄确认后重新调用并传 adultConfirmed=true")
	}
	type orderedResolved struct {
		item  resolved
		order int
	}
	ordered := make([]orderedResolved, 0, len(items))
	for index, item := range items {
		ordered = append(ordered, orderedResolved{item: item, order: index})
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		return slotOrderIndex(ordered[i].item.slot) < slotOrderIndex(ordered[j].item.slot)
	})
	references := make([]SelectedReference, 0, len(ordered))
	promptRefs := make([]PromptReference, 0, len(ordered))
	draftSlots := make([]DraftSlot, 0, len(ordered))
	for order, entry := range ordered {
		item := entry.item
		if item.external {
			detailURL := "/api/resources/" + item.externalAssetID + "/file"
			name := item.externalName
			if name == "" {
				name = ExternalReferenceName
			}
			reference := SelectedReference{
				UID: "external:" + item.externalAssetID, Slot: item.slot, Lib: ExternalLibrary, AssetID: item.externalAssetID,
				Variant: "single", Angle: 0, Name: name,
				ThumbURL: detailURL + "?variant=thumbnail", DetailURL: detailURL, ImageURL: detailURL, Adult: false,
			}
			references = append(references, reference)
			promptRefs = append(promptRefs, PromptReference{Slot: reference.Slot, Variant: reference.Variant, Lib: reference.Lib, Name: reference.Name, Angle: 0})
			draftSlots = append(draftSlots, DraftSlot{
				Order: order + 1, Slot: reference.Slot, SlotLabel: SlotLabels[reference.Slot].Zh,
				Lib: reference.Lib, AssetID: reference.AssetID, Variant: reference.Variant, Angle: 0, Name: reference.Name, Adult: false,
			})
			continue
		}
		var counterpart *Asset
		if item.slot == SlotPose {
			otherLib := "depths"
			if item.asset.Lib == "depths" {
				otherLib = "poses"
			}
			counterpart = snapshot.Asset(otherLib, item.asset.ID)
		}
		reference := CreateSelectedReference(item.asset, item.angleIndex, counterpart, "")
		references = append(references, reference)
		promptRefs = append(promptRefs, PromptReference{
			Slot: reference.Slot, Variant: reference.Variant, Lib: reference.Lib,
			AngleLabel: reference.AngleLabel, AngleLabelEn: reference.AngleLabelEn, Name: reference.Name, Angle: reference.Angle,
		})
		slotSummary := DraftSlot{
			Order: order + 1, Slot: reference.Slot, SlotLabel: SlotLabels[reference.Slot].Zh,
			Lib: reference.Lib, AssetID: reference.AssetID, Variant: reference.Variant, Angle: reference.Angle,
			Name: reference.Name, Adult: reference.Adult,
		}
		if reference.AngleLabel != "" {
			label := reference.AngleLabel
			slotSummary.AngleLabel = &label
		}
		if reference.AngleLabelEn != "" {
			labelEn := reference.AngleLabelEn
			slotSummary.AngleLabelEn = &labelEn
		}
		draftSlots = append(draftSlots, slotSummary)
	}
	language := req.Language
	composed := ComposeCharacterPrompt(req.CustomPrompt, promptRefs, req.StyleID, req.ShotID, req.Negative, language)
	description, descriptionSource := ResolveCharacterDescription(req.CustomPrompt, promptRefs, language)
	styleText := ""
	var styleInfo *DraftPreset
	if preset := FindStylePreset(req.StyleID); preset != nil {
		if language == LanguageEn {
			styleText = "Style: " + preset.En + "."
		} else {
			styleText = "风格：" + preset.Zh + "。"
		}
		styleInfo = &DraftPreset{ID: preset.ID, Name: preset.Name, Text: styleText}
	}
	shotText := ""
	var shotInfo *DraftPreset
	if preset := FindShotPreset(req.ShotID); preset != nil {
		text := preset.Zh
		if language == LanguageEn {
			text = preset.En
		}
		if text != "" {
			if language == LanguageEn {
				shotText = "Camera: " + text + "."
			} else {
				shotText = "镜头：" + text + "。"
			}
			shotInfo = &DraftPreset{ID: preset.ID, Name: preset.Name, Text: shotText}
		}
	}
	customPromptStored := ""
	trimmedCustom := strings.TrimSpace(req.CustomPrompt)
	if trimmedCustom != "" && !IsDefaultCharacterDescription(trimmedCustom) {
		customPromptStored = trimmedCustom
	}
	ratio := strings.TrimSpace(req.Ratio)
	if ratio == "" {
		ratio = "1:1"
	}
	recipe := Recipe{
		Schema: RecipeSchema, Slots: references,
		StyleID: pointerTo(req.StyleID), ShotID: pointerTo(req.ShotID),
		Language: language, CustomPrompt: customPromptStored, Negative: strings.TrimSpace(req.Negative),
		Ratio: ratio, Quality: strings.TrimSpace(req.Quality), ImageResolution: strings.TrimSpace(req.ImageResolution),
		Count: req.Count, FinalPrompt: composed.FinalPrompt, PromptEdited: false,
	}
	return &DraftResult{
		CatalogVersion:    snapshot.Version,
		Counts:            counts,
		Slots:             draftSlots,
		Description:       description,
		DescriptionSource: descriptionSource,
		Style:             styleInfo,
		Shot:              shotInfo,
		Negative:          strings.TrimSpace(req.Negative),
		Language:          language,
		Parts:             composed.Parts,
		FinalPrompt:       composed.FinalPrompt,
		PromptChars:       utf8.RuneCountInString(composed.FinalPrompt),
		Recipe:            recipe,
		ModelNote:         DraftModelNote,
	}, nil
}

func countsForSlot(counts *DraftCounts, slot string) int {
	switch slot {
	case SlotPerson:
		return counts.Person
	case SlotOutfit:
		return counts.Outfit
	case SlotPose:
		return counts.Pose
	case SlotDetail:
		return counts.Detail
	case SlotScene:
		return counts.Scene
	default:
		return 0
	}
}

func addCountForSlot(counts *DraftCounts, slot string) {
	switch slot {
	case SlotPerson:
		counts.Person++
	case SlotOutfit:
		counts.Outfit++
	case SlotPose:
		counts.Pose++
	case SlotDetail:
		counts.Detail++
	case SlotScene:
		counts.Scene++
	}
}

// RecipeJSON 序列化 recipe（用于 prefill 落库）；字段与前端 parseRecipe 兼容。
func (r Recipe) JSON() (string, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// isValidExternalResourceID 与前端 external-reference.ts 的字符集一致。
func isValidExternalResourceID(value string) bool {
	if len(value) == 0 || len(value) > 80 {
		return false
	}
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

// ParseRecipe 解析已保存方案的 recipeJson（容忍前端附加字段），并校验基本结构。
// 槽位/资源是否存在、18+ 门控与最终提示词由 Draft 在读取时重新校验与重算。
func ParseRecipe(raw string) (Recipe, error) {
	var recipe Recipe
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return Recipe{}, errors.New("方案内容为空")
	}
	if err := json.Unmarshal([]byte(trimmed), &recipe); err != nil {
		return Recipe{}, errors.New("方案格式不正确")
	}
	if recipe.Schema != "" && recipe.Schema != RecipeSchema {
		return Recipe{}, errors.New("方案格式版本不支持")
	}
	if len(recipe.Slots) < 1 || len(recipe.Slots) > DraftMaxSlots {
		return Recipe{}, fmt.Errorf("方案需要 1 到 %d 个参考", DraftMaxSlots)
	}
	for index, ref := range recipe.Slots {
		slot := strings.TrimSpace(ref.Slot)
		if !IsValidSlot(slot) {
			return Recipe{}, fmt.Errorf("方案第 %d 个参考的槽位无效", index+1)
		}
		lib := strings.TrimSpace(ref.Lib)
		assetID := strings.TrimSpace(ref.AssetID)
		if lib == "" || assetID == "" {
			return Recipe{}, fmt.Errorf("方案第 %d 个参考缺少库或资源 ID", index+1)
		}
		if lib == ExternalLibrary {
			if !isValidExternalResourceID(assetID) {
				return Recipe{}, fmt.Errorf("方案第 %d 个外部参考的资源 ID 无效", index+1)
			}
			continue
		}
		if !IsValidLibrary(lib) {
			return Recipe{}, fmt.Errorf("方案第 %d 个参考的库无效：%s", index+1, lib)
		}
		if utf8.RuneCountInString(assetID) > DraftMaxAssetIDRunes {
			return Recipe{}, fmt.Errorf("方案第 %d 个参考的资源 ID 过长", index+1)
		}
	}
	return recipe, nil
}
