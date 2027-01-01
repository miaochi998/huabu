package characterstudio

import (
	"strings"
	"testing"
)

const (
	defaultPromptZh = "写实人物角色设定图，干净浅色背景，自然柔和光，完整人物。"
	defaultPromptEn = "Realistic character design sheet, clean light background, natural soft light, full figure."
	envPromptZh     = "写实人物角色设定图，完整人物；场景、背景与陈设以环境参考图为准，人物自然置身于该环境中。"
	envPromptEn     = "Realistic character design sheet, full figure; follow the environment reference for the scene, background and props, with the character naturally placed in that environment."
	lightPromptZh   = "写实人物角色设定图，完整人物，干净简洁背景；光线方向、明暗与色温氛围以光影参考图为准。"
	lightPromptEn   = "Realistic character design sheet, full figure on a clean simple backdrop; follow the lighting reference for light direction, contrast and color temperature."
	bothPromptZh    = "写实人物角色设定图，完整人物；场景、背景与陈设以环境参考图为准，光线方向、明暗与色温氛围以光影参考图为准，人物自然置身于该环境中。"
	bothPromptEn    = "Realistic character design sheet, full figure; follow the environment reference for the scene, background and props, and the lighting reference for light direction, contrast and color temperature, with the character naturally placed in that environment."
)

func TestComposeMatchesFrontendExamples(t *testing.T) {
	// 完整组合（中文）：乱序传入仍按固定槽位顺序编号。
	zhRefs := []PromptReference{
		{Slot: SlotScene, Variant: "single"},
		{Slot: SlotPose, Variant: "line", AngleLabel: "正面"},
		{Slot: SlotPerson, Variant: "single"},
		{Slot: SlotDetail, Variant: "single"},
		{Slot: SlotPerson, Variant: "single"},
		{Slot: SlotOutfit, Variant: "single"},
		{Slot: SlotPerson, Variant: "single"},
	}
	zh := ComposeCharacterPrompt("一位黑金晚宴歌姬，气质成熟", zhRefs, "studio", "full", "多余手指、水印", "zh")
	wantZh := strings.Join([]string{
		"参考图说明：图1-图3为人物形象参考；图4为服饰参考；图5为姿势参考（正面）；图6为发型/表情细节参考；图7为环境与物件参考。请保持人物参考的五官、发型与身份一致，服装参考的款式颜色一致，姿势参考的动作与机位一致，发型与表情细节参考的造型特征一致，场景、背景与陈设和环境参考一致。",
		"一位黑金晚宴歌姬，气质成熟",
		"风格：高端时尚影棚，柔和主光，浅灰无缝背景，杂志画册质感。",
		"镜头：全身构图，完整呈现头顶至鞋履。",
		"避免：多余手指、水印",
	}, "\n")
	if zh.FinalPrompt != wantZh {
		t.Fatalf("zh finalPrompt:\n got: %q\nwant: %q", zh.FinalPrompt, wantZh)
	}
	if zh.Language != "zh" || zh.ReferenceCount != 7 {
		t.Fatalf("zh meta = %+v", zh)
	}
	if len(zh.Parts) != 5 || zh.Parts[0].Kind != PromptKindReferences || zh.Parts[1].Kind != PromptKindDescription || zh.Parts[2].Kind != PromptKindStyle || zh.Parts[3].Kind != PromptKindShot || zh.Parts[4].Kind != PromptKindNegative {
		t.Fatalf("zh parts kinds = %+v", zh.Parts)
	}

	// 无参考图：只输出描述，不出现参考图说明与图号。
	empty := ComposeCharacterPrompt("", nil, "", "", "", "")
	if empty.FinalPrompt != defaultPromptZh || len(empty.Parts) != 1 || empty.Parts[0] != (PromptPart{Kind: PromptKindDescription, Text: defaultPromptZh}) || empty.ReferenceCount != 0 {
		t.Fatalf("empty compose = %+v", empty)
	}
	if got := ComposeCharacterPrompt("   ", nil, "", "", "", ""); got.FinalPrompt != defaultPromptZh {
		t.Fatalf("whitespace custom = %q", got.FinalPrompt)
	}
	trimmed := ComposeCharacterPrompt("  只画一位骑士  ", nil, "", "", "  ", "zh")
	if trimmed.FinalPrompt != "只画一位骑士" || len(trimmed.Parts) != 1 {
		t.Fatalf("trimmed custom = %+v", trimmed)
	}
	if got := ComposeCharacterPrompt("", nil, "not-exist", "not-exist", "", "en"); got.FinalPrompt != defaultPromptEn || strings.Contains(got.FinalPrompt, "Style:") || strings.Contains(got.FinalPrompt, "Camera:") {
		t.Fatalf("unknown presets ignored = %q", got.FinalPrompt)
	}

	// 英文：参考图说明、默认描述、风格/镜头/负向均为英文片段。
	en := ComposeCharacterPrompt("", []PromptReference{
		{Slot: SlotPerson, Variant: "single"},
		{Slot: SlotPerson, Variant: "single"},
		{Slot: SlotOutfit, Variant: "single"},
		{Slot: SlotPose, Variant: "line", AngleLabel: "正面", AngleLabelEn: "front view"},
	}, "cyber", "low", "watermark, extra fingers", "en")
	wantEn := strings.Join([]string{
		"Reference guide: Images 1-2 are character appearance references; Image 3 is the outfit reference; Image 4 is the pose reference (front view). Keep the facial features, hairstyle, and identity consistent with the character references; keep the style and colors consistent with the outfit references; keep the pose and camera angle consistent with the pose references.",
		defaultPromptEn,
		"Style: cinematic night street scene, cyan and magenta neon reflections on wet pavement, moody atmospheric depth.",
		"Camera: low-angle hero shot looking slightly upward for dynamic presence.",
		"Avoid: watermark, extra fingers",
	}, "\n")
	if en.FinalPrompt != wantEn || en.Language != "en" {
		t.Fatalf("en finalPrompt:\n got: %q\nwant: %q", en.FinalPrompt, wantEn)
	}
	for index, kind := range []string{PromptKindReferences, PromptKindDescription, PromptKindStyle, PromptKindShot, PromptKindNegative} {
		if en.Parts[index].Kind != kind {
			t.Fatalf("en part %d kind = %s", index, en.Parts[index].Kind)
		}
	}
}

func TestComposeReferenceDetailsMatchFrontend(t *testing.T) {
	// 英文角度缺失时回退中文角度；单张与多张角色的动词/复数正确。
	en := ComposeCharacterPrompt("a knight", []PromptReference{
		{Slot: SlotPose, Variant: "line", AngleLabel: "正面"},
		{Slot: SlotPose, Variant: "depth", AngleLabel: "斜侧", AngleLabelEn: "three-quarter view"},
		{Slot: SlotDetail, Variant: "single"},
		{Slot: SlotScene, Variant: "single"},
		{Slot: SlotOutfit, Variant: "single"},
	}, "", "", "", "en")
	wantFirst := "Reference guide: Image 1 is the outfit reference; Images 2-3 are pose references (正面, three-quarter view, depth map); Image 4 is the hair/expression detail reference; Image 5 is the environment and prop reference. Keep the style and colors consistent with the outfit references; keep the pose and camera angle consistent with the pose references; keep the hairstyle and expression details consistent with the detail references; keep the scene, background and props consistent with the environment references."
	if got := strings.Split(en.FinalPrompt, "\n")[0]; got != wantFirst {
		t.Fatalf("en fallback labels:\n got: %q\nwant: %q", got, wantFirst)
	}

	// 按实际已选槽位生成：仅服饰 + 深度姿态。
	poseOutfit := ComposeCharacterPrompt("", []PromptReference{
		{Slot: SlotPose, Variant: "depth", AngleLabel: "正面"},
		{Slot: SlotOutfit, Variant: "single"},
	}, "", "", "", "")
	if poseOutfit.FinalPrompt != "参考图说明：图1为服饰参考；图2为姿势参考（正面，深度图）。请保持服装参考的款式颜色一致，姿势参考的动作与机位一致。\n"+defaultPromptZh {
		t.Fatalf("pose+outfit prompt = %q", poseOutfit.FinalPrompt)
	}
	firstLine := strings.Split(poseOutfit.FinalPrompt, "\n")[0]
	if strings.Contains(firstLine, "人物") || strings.Contains(firstLine, "场景") || strings.Contains(poseOutfit.FinalPrompt, "图3") {
		t.Fatalf("prompt mentioned unselected slots: %q", poseOutfit.FinalPrompt)
	}

	// 多张姿态：合并图号范围并列出各角度；仅深度图无角度时的文案。
	multi := ComposeCharacterPrompt("x", []PromptReference{
		{Slot: SlotPose, Variant: "line", AngleLabel: "正面"},
		{Slot: SlotPose, Variant: "depth", AngleLabel: "斜侧"},
		{Slot: SlotPose, Variant: "line", AngleLabel: "正面"},
	}, "", "", "", "")
	if got := strings.Split(multi.FinalPrompt, "\n")[0]; got != "参考图说明：图1-图3为姿势参考（正面、斜侧，深度图）。请保持姿势参考的动作与机位一致。" {
		t.Fatalf("multi pose = %q", got)
	}
	noAngle := ComposeCharacterPrompt("x", []PromptReference{{Slot: SlotPose, Variant: "depth"}}, "", "", "", "")
	if got := strings.Split(noAngle.FinalPrompt, "\n")[0]; got != "参考图说明：图1为姿势参考（深度图）。请保持姿势参考的动作与机位一致。" {
		t.Fatalf("no-angle depth = %q", got)
	}
	detailOnly := ComposeCharacterPrompt("x", []PromptReference{{Slot: SlotDetail, Variant: "single"}}, "", "", "", "")
	if got := strings.Split(detailOnly.FinalPrompt, "\n")[0]; got != "参考图说明：图1为发型/表情细节参考。请保持发型与表情细节参考的造型特征一致。" {
		t.Fatalf("detail only = %q", got)
	}
	sceneOnly := ComposeCharacterPrompt("x", []PromptReference{{Slot: SlotScene, Variant: "single"}, {Slot: SlotScene, Variant: "single"}}, "", "", "", "")
	if got := strings.Split(sceneOnly.FinalPrompt, "\n")[0]; got != "参考图说明：图1-图2为环境与物件参考。请保持场景、背景与陈设和环境参考一致。" {
		t.Fatalf("scene only = %q", got)
	}
}

func TestDefaultDescriptionAndEnvironmentLightRules(t *testing.T) {
	if DefaultCharacterDescription("zh", false, false) != defaultPromptZh || DefaultCharacterDescription("en", false, false) != defaultPromptEn {
		t.Fatal("base defaults differ")
	}
	if DefaultCharacterDescription("zh", true, false) != envPromptZh || DefaultCharacterDescription("en", true, false) != envPromptEn {
		t.Fatal("environment defaults differ")
	}
	if DefaultCharacterDescription("zh", false, true) != lightPromptZh || DefaultCharacterDescription("en", false, true) != lightPromptEn {
		t.Fatal("light defaults differ")
	}
	if DefaultCharacterDescription("zh", true, true) != bothPromptZh || DefaultCharacterDescription("en", true, true) != bothPromptEn {
		t.Fatal("environment+light defaults differ")
	}
	if strings.Contains(DefaultCharacterDescription("zh", true, false), "浅色背景") || strings.Contains(DefaultCharacterDescription("zh", true, false), "柔和光") {
		t.Fatal("environment default kept hard-coded background/light")
	}
	for _, text := range []string{defaultPromptZh, defaultPromptEn, envPromptZh, envPromptEn, lightPromptZh, lightPromptEn, bothPromptZh, bothPromptEn, "", "   "} {
		if !IsDefaultCharacterDescription(text) {
			t.Fatalf("default text not recognized: %q", text)
		}
	}
	if IsDefaultCharacterDescription("一位黑金晚宴歌姬") {
		t.Fatal("custom description treated as default")
	}
	if source := func() string { _, source := ResolveCharacterDescription("", nil, "zh"); return source }(); source != "default" {
		t.Fatalf("default source = %s", source)
	}
	if description, source := ResolveCharacterDescription(" 手写描述 ", nil, "zh"); description != "手写描述" || source != "user" {
		t.Fatalf("user description = %q, %s", description, source)
	}

	// 选了环境参考：即使传入旧默认文案也自动换成环境默认描述，自定义描述保持不变。
	refs := []PromptReference{{Slot: SlotPerson, Variant: "single"}, {Slot: SlotScene, Variant: "single", Lib: "scenes"}}
	legacy := ComposeCharacterPrompt(defaultPromptZh, refs, "", "", "", "zh")
	if strings.Contains(legacy.FinalPrompt, "浅色背景") || strings.Contains(legacy.FinalPrompt, "自然柔和光") || !strings.Contains(legacy.FinalPrompt, envPromptZh) {
		t.Fatalf("legacy default not replaced: %q", legacy.FinalPrompt)
	}
	if !strings.Contains(legacy.FinalPrompt, "请保持人物参考的五官、发型与身份一致，场景、背景与陈设和环境参考一致。") {
		t.Fatalf("legacy keep sentences missing: %q", legacy.FinalPrompt)
	}
	custom := ComposeCharacterPrompt("在雨夜霓虹街头撑伞的女孩", refs, "", "", "", "zh")
	if !strings.Contains(custom.FinalPrompt, "在雨夜霓虹街头撑伞的女孩") || strings.Contains(custom.FinalPrompt, envPromptZh) {
		t.Fatalf("custom description overridden: %q", custom.FinalPrompt)
	}
	if description, source := ResolveCharacterDescription("", refs, "en"); description != envPromptEn || source != "default" {
		t.Fatalf("en env resolve = %q, %s", description, source)
	}

	// 光影库单独识别为「光影参考」；环境与光影同选时按图号分别给出说明与默认描述。
	mixedRefs := []PromptReference{
		{Slot: SlotPerson, Variant: "single"},
		{Slot: SlotScene, Variant: "single", Lib: "scenes", Name: "现代客厅"},
		{Slot: SlotScene, Variant: "single", Lib: "lights", Name: "暖色黄昏"},
	}
	mixedZh := ComposeCharacterPrompt("", mixedRefs, "", "", "", "zh")
	wantMixedFirst := "参考图说明：图1为人物形象参考；图2为环境与物件参考（现代客厅）；图3为光影参考（暖色黄昏）。请保持人物参考的五官、发型与身份一致，场景、背景与陈设和环境参考一致，光影参考的光线方向、明暗与色温氛围一致。"
	if got := strings.Split(mixedZh.FinalPrompt, "\n")[0]; got != wantMixedFirst {
		t.Fatalf("mixed zh first line:\n got: %q\nwant: %q", got, wantMixedFirst)
	}
	if mixedZh.Parts[1] != (PromptPart{Kind: PromptKindDescription, Text: bothPromptZh}) {
		t.Fatalf("mixed zh description = %+v", mixedZh.Parts[1])
	}
	mixedEn := ComposeCharacterPrompt("", mixedRefs, "", "", "", "en")
	mixedEnFirst := strings.Split(mixedEn.FinalPrompt, "\n")[0]
	if !strings.Contains(mixedEnFirst, "Image 2 is the environment and prop reference; Image 3 is the lighting reference.") ||
		!strings.Contains(mixedEnFirst, "keep the lighting direction, contrast and color temperature consistent with the lighting references") {
		t.Fatalf("mixed en first line = %q", mixedEnFirst)
	}
	if strings.Contains(mixedEnFirst, "（现代客厅）") || strings.Contains(mixedEnFirst, "（暖色黄昏）") {
		t.Fatalf("en reference guide must not add zh scene names: %q", mixedEnFirst)
	}
	if mixedEn.Parts[1] != (PromptPart{Kind: PromptKindDescription, Text: bothPromptEn}) {
		t.Fatalf("mixed en description = %+v", mixedEn.Parts[1])
	}
	// 光影在前、环境在后：按连续区段拆成两组（光影→环境）。
	reversed := ComposeCharacterPrompt("", []PromptReference{
		{Slot: SlotScene, Variant: "single", Lib: "lights", Name: "暖色黄昏"},
		{Slot: SlotScene, Variant: "single", Lib: "scenes", Name: "现代客厅"},
	}, "", "", "", "zh")
	wantReversed := "参考图说明：图1为光影参考（暖色黄昏）；图2为环境与物件参考（现代客厅）。请保持光影参考的光线方向、明暗与色温氛围一致，场景、背景与陈设和环境参考一致。"
	if got := strings.Split(reversed.FinalPrompt, "\n")[0]; got != wantReversed {
		t.Fatalf("reversed mixed first line:\n got: %q\nwant: %q", got, wantReversed)
	}
	lightOnly := ComposeCharacterPrompt("", []PromptReference{{Slot: SlotScene, Variant: "single", Lib: "lights"}}, "", "", "", "zh")
	if lightOnly.Parts[0].Text != "参考图说明：图1为光影参考。请保持光影参考的光线方向、明暗与色温氛围一致。" || lightOnly.Parts[1].Text != lightPromptZh {
		t.Fatalf("light only parts = %+v", lightOnly.Parts)
	}
}

func TestAllStyleAndShotPresetsChineseAndEnglish(t *testing.T) {
	if len(StylePresets) != 12 || len(ShotPresets) != 9 {
		t.Fatalf("preset counts = %d/%d", len(StylePresets), len(ShotPresets))
	}
	for _, style := range StylePresets {
		if style.Zh == "" || style.En == "" || style.Name == "" {
			t.Fatalf("incomplete style preset %+v", style)
		}
		zh := ComposeCharacterPrompt("", nil, style.ID, "", "", "zh")
		en := ComposeCharacterPrompt("", nil, style.ID, "", "", "en")
		if !strings.Contains(zh.FinalPrompt, "风格："+style.Zh+"。") {
			t.Fatalf("style %s zh missing: %q", style.ID, zh.FinalPrompt)
		}
		if !strings.Contains(en.FinalPrompt, "Style: "+style.En+".") {
			t.Fatalf("style %s en missing: %q", style.ID, en.FinalPrompt)
		}
	}
	for _, shot := range ShotPresets {
		if shot.Name == "" {
			t.Fatalf("incomplete shot preset %+v", shot)
		}
		if shot.ID == "auto" {
			if zh := ComposeCharacterPrompt("", nil, "", shot.ID, "", "zh"); strings.Contains(zh.FinalPrompt, "镜头：") {
				t.Fatalf("auto shot appended zh: %q", zh.FinalPrompt)
			}
			if en := ComposeCharacterPrompt("", nil, "", shot.ID, "", "en"); strings.Contains(en.FinalPrompt, "Camera:") {
				t.Fatalf("auto shot appended en: %q", en.FinalPrompt)
			}
			continue
		}
		if zh := ComposeCharacterPrompt("", nil, "", shot.ID, "", "zh"); !strings.Contains(zh.FinalPrompt, "镜头："+shot.Zh+"。") {
			t.Fatalf("shot %s zh missing: %q", shot.ID, zh.FinalPrompt)
		}
		if en := ComposeCharacterPrompt("", nil, "", shot.ID, "", "en"); !strings.Contains(en.FinalPrompt, "Camera: "+shot.En+".") {
			t.Fatalf("shot %s en missing: %q", shot.ID, en.FinalPrompt)
		}
	}
	// 语言缺省为中文；不修改传入切片；同槽位保持传入顺序。
	refs := []PromptReference{{Slot: SlotOutfit, Variant: "single"}, {Slot: SlotPerson, Variant: "single"}}
	copyRefs := append([]PromptReference(nil), refs...)
	result := ComposeCharacterPrompt("", refs, "", "", "", "")
	if result.Language != "zh" || !strings.HasPrefix(result.FinalPrompt, "参考图说明：图1为人物形象参考；图2为服饰参考。") {
		t.Fatalf("default language/order = %+v", result)
	}
	for i := range refs {
		if refs[i] != copyRefs[i] {
			t.Fatal("ComposeCharacterPrompt mutated input slice")
		}
	}
}

func draftSelections(pairs ...any) []SlotSelection {
	out := make([]SlotSelection, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, SlotSelection{Lib: pairs[i].(string), AssetID: pairs[i+1].(string)})
	}
	return out
}

func TestDraftBasicZhAndRecipeShape(t *testing.T) {
	snapshot := loadSyntheticSnapshot(t)
	result, err := Draft(snapshot, DraftRequest{Slots: draftSelections("portraits", "f71f", "costumes", "SPR-0001", "poses", "P001", "scenes", "E001")})
	if err != nil {
		t.Fatal(err)
	}
	if result.CatalogVersion != "test-1" {
		t.Fatalf("catalog version = %q", result.CatalogVersion)
	}
	if result.Counts != (DraftCounts{Person: 1, Outfit: 1, Pose: 1, Detail: 0, Scene: 1}) {
		t.Fatalf("counts = %+v", result.Counts)
	}
	if result.Description != envPromptZh || result.DescriptionSource != "default" {
		t.Fatalf("description = %q / %s", result.Description, result.DescriptionSource)
	}
	wantFirst := "参考图说明：图1为人物形象参考；图2为服饰参考；图3为姿势参考（正面）；图4为环境与物件参考（现代客厅）。请保持人物参考的五官、发型与身份一致，服装参考的款式颜色一致，姿势参考的动作与机位一致，场景、背景与陈设和环境参考一致。"
	if result.FinalPrompt != wantFirst+"\n"+envPromptZh {
		t.Fatalf("finalPrompt:\n got: %q\nwant: %q", result.FinalPrompt, wantFirst+"\n"+envPromptZh)
	}
	if len(result.Parts) != 2 || result.Parts[0].Kind != PromptKindReferences || result.Parts[0].Text != wantFirst || result.Parts[1] != (PromptPart{Kind: PromptKindDescription, Text: envPromptZh}) {
		t.Fatalf("parts = %+v", result.Parts)
	}
	if result.Style != nil || result.Shot != nil || result.Negative != "" || result.Language != "zh" {
		t.Fatalf("empty presets must be null/empty: %+v", result)
	}
	if result.PromptChars != len([]rune(result.FinalPrompt)) {
		t.Fatalf("promptChars = %d, want %d", result.PromptChars, len([]rune(result.FinalPrompt)))
	}
	if !strings.Contains(result.ModelNote, "不指定模型") || !strings.Contains(result.ModelNote, "/character-studio") {
		t.Fatalf("modelNote = %q", result.ModelNote)
	}
	if len(result.Slots) != 4 {
		t.Fatalf("slots = %+v", result.Slots)
	}
	first := result.Slots[0]
	if first.Order != 1 || first.Slot != "person" || first.SlotLabel != "人物" || first.Lib != "portraits" || first.AssetID != "f71f" || first.Variant != "single" || first.Angle != 0 || first.Name != "短发 · 正脸" || first.AngleLabel != nil || first.AngleLabelEn != nil || first.Adult {
		t.Fatalf("slot[0] = %+v", first)
	}
	poseSlot := result.Slots[2]
	if poseSlot.Order != 3 || poseSlot.Slot != "pose" || poseSlot.SlotLabel != "姿态" || poseSlot.AngleLabel == nil || *poseSlot.AngleLabel != "正面" || poseSlot.AngleLabelEn == nil || *poseSlot.AngleLabelEn != "front view" {
		t.Fatalf("slot[2] = %+v", poseSlot)
	}
	sceneSlot := result.Slots[3]
	if sceneSlot.Slot != "scene" || sceneSlot.AngleLabel == nil || *sceneSlot.AngleLabel != "平视" || *sceneSlot.AngleLabelEn != "eye-level view" {
		t.Fatalf("slot[3] = %+v", sceneSlot)
	}
	refs := result.Recipe.Slots
	if len(refs) != 4 {
		t.Fatalf("recipe refs = %d", len(refs))
	}
	personRef := refs[0]
	if personRef.UID != "person:portraits:f71f:0" || personRef.Slot != "person" || personRef.Lib != "portraits" || personRef.AssetID != "f71f" || personRef.Variant != "single" || personRef.Angle != 0 || personRef.AngleLabel != "" || personRef.Name != "短发 · 正脸" || personRef.NameEn != "young woman portrait" || personRef.Subtitle != "正脸 · 短发" || personRef.Category != "正脸" || personRef.Adult || personRef.Alternative != nil {
		t.Fatalf("person ref = %+v", personRef)
	}
	if personRef.ThumbURL != "/yizi/assets/r/t/f71f.webp" || personRef.DetailURL != "/yizi/assets/r/m/f71f.webp" || personRef.ImageURL != "/yizi/assets/r/m/f71f.webp" {
		t.Fatalf("person ref urls = %+v", personRef)
	}
	outfitRef := refs[1]
	if outfitRef.UID != "outfit:costumes:SPR-0001:0" || outfitRef.Subtitle != "春季" || outfitRef.Category != "春季" || outfitRef.ThumbURL != "/yizi/assets/c/t/SPR-0001.webp" || outfitRef.DetailURL != "/yizi/assets/c/i/SPR-0001.webp" || outfitRef.ImageURL != "/yizi/assets/c/i/SPR-0001.webp" {
		t.Fatalf("outfit ref = %+v", outfitRef)
	}
	poseRef := refs[2]
	if poseRef.UID != "pose:P001" || poseRef.Slot != "pose" || poseRef.Lib != "poses" || poseRef.Variant != "line" || poseRef.Angle != 0 || poseRef.AngleLabel != "正面" || poseRef.AngleLabelEn != "front view" || poseRef.ThumbURL != "/yizi/assets/p/t/P001_front.webp" || poseRef.DetailURL != "/yizi/assets/p/i/P001_front.webp" || poseRef.ImageURL != "/yizi/assets/p/i/P001_front.webp" || poseRef.Subtitle != "P001 · 全身·标准 · 站姿" || poseRef.Category != "站姿" {
		t.Fatalf("pose ref = %+v", poseRef)
	}
	if poseRef.Alternative == nil {
		t.Fatal("pose ref missing alternative")
	}
	alt := poseRef.Alternative
	if alt.Variant != "depth" || alt.Lib != "depths" || alt.Angle != 0 || alt.AngleLabel != "正面" || alt.AngleLabelEn != "front view" || alt.ThumbURL != "/yizi/assets/d/thumbs/P001_front.jpg" || alt.DetailURL != "/yizi/assets/d/img/P001_front.png" {
		t.Fatalf("pose alternative = %+v", alt)
	}
	sceneRef := refs[3]
	if sceneRef.UID != "scene:scenes:E001:0" || sceneRef.AngleLabel != "平视" || sceneRef.AngleLabelEn != "eye-level view" || sceneRef.Name != "现代客厅" || sceneRef.Subtitle != "居家 · 室内" || sceneRef.Category != "室内" || sceneRef.ThumbURL != "/yizi/assets/s/t/E001_eye.webp" || sceneRef.DetailURL != "/yizi/assets/s/i/E001_eye.webp" {
		t.Fatalf("scene ref = %+v", sceneRef)
	}
	recipe := result.Recipe
	if recipe.Schema != RecipeSchema || recipe.StyleID != nil || recipe.ShotID != nil || recipe.Language != "zh" || recipe.CustomPrompt != "" || recipe.Negative != "" || recipe.Ratio != "1:1" || recipe.Quality != "" || recipe.ImageResolution != "" || recipe.Count != 1 || recipe.FinalPrompt != result.FinalPrompt || recipe.PromptEdited || recipe.SavedAt != "" {
		t.Fatalf("recipe = %+v", recipe)
	}
	rawRecipe, err := recipe.JSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"schema":"huabu.character-studio-recipe/1"`, `"styleId":null`, `"shotId":null`, `"customPrompt":""`, `"ratio":"1:1"`, `"count":1`, `"promptEdited":false`, `"imageUrl":"/yizi/assets/p/i/P001_front.webp"`, `"alternative":{`} {
		if !strings.Contains(rawRecipe, want) {
			t.Fatalf("recipe JSON missing %s: %s", want, rawRecipe)
		}
	}
	for _, forbidden := range []string{`"savedAt"`, `"quality"`, `"imageResolution"`, `"model"`} {
		if strings.Contains(rawRecipe, forbidden) {
			t.Fatalf("draft recipe must omit %s: %s", forbidden, rawRecipe)
		}
	}
	resultJSON := marshalForTest(t, result)
	for _, key := range []string{`"catalogVersion"`, `"counts"`, `"slots"`, `"description"`, `"descriptionSource"`, `"style":null`, `"shot":null`, `"negative"`, `"language"`, `"parts"`, `"finalPrompt"`, `"recipe"`, `"modelNote"`} {
		if !strings.Contains(resultJSON, key) {
			t.Fatalf("draft result JSON missing %s", key)
		}
	}
}

func TestDraftPoseDepthPairsAngleByLabel(t *testing.T) {
	snapshot := loadSyntheticSnapshot(t)
	result, err := Draft(snapshot, DraftRequest{Slots: []SlotSelection{{Lib: "depths", AssetID: "P001", Angle: intPtr(1)}}})
	if err != nil {
		t.Fatal(err)
	}
	ref := result.Recipe.Slots[0]
	if ref.UID != "pose:P001" || ref.Lib != "depths" || ref.Variant != "depth" || ref.Angle != 1 || ref.AngleLabel != "斜侧" || ref.AngleLabelEn != "three-quarter view" || ref.ThumbURL != "/yizi/assets/d/thumbs/P001_diag.jpg" || ref.DetailURL != "/yizi/assets/d/img/P001_diag.png" || ref.ImageURL != "/yizi/assets/d/img/P001_diag.png" {
		t.Fatalf("depth ref = %+v", ref)
	}
	alt := ref.Alternative
	if alt == nil || alt.Variant != "line" || alt.Lib != "poses" || alt.Angle != 2 || alt.AngleLabel != "斜侧" || alt.AngleLabelEn != "three-quarter view" || alt.ThumbURL != "/yizi/assets/p/t/P001_diag.webp" || alt.DetailURL != "/yizi/assets/p/i/P001_diag.webp" {
		t.Fatalf("depth alternative = %+v", alt)
	}
	if got := strings.Split(result.FinalPrompt, "\n")[0]; got != "参考图说明：图1为姿势参考（斜侧，深度图）。请保持姿势参考的动作与机位一致。" {
		t.Fatalf("depth prompt first line = %q", got)
	}
	if result.Description != defaultPromptZh || result.DescriptionSource != "default" || result.FinalPrompt != "参考图说明：图1为姿势参考（斜侧，深度图）。请保持姿势参考的动作与机位一致。\n"+defaultPromptZh {
		t.Fatalf("depth finalPrompt = %q / %q", result.Description, result.FinalPrompt)
	}
	// 线稿选「斜侧」（下标 2）沿角度名称配对到深度图的「斜侧」（下标 1）。
	line, err := Draft(snapshot, DraftRequest{Slots: []SlotSelection{{Lib: "poses", AssetID: "P001", Angle: intPtr(2)}}})
	if err != nil {
		t.Fatal(err)
	}
	lineAlt := line.Recipe.Slots[0].Alternative
	if line.Recipe.Slots[0].AngleLabel != "斜侧" || lineAlt == nil || lineAlt.Lib != "depths" || lineAlt.Angle != 1 || lineAlt.AngleLabel != "斜侧" || lineAlt.ThumbURL != "/yizi/assets/d/thumbs/P001_diag.jpg" {
		t.Fatalf("line paired alternative = %+v", lineAlt)
	}
}

func TestDraftEnvironmentLightAndCustomPrompt(t *testing.T) {
	snapshot := loadSyntheticSnapshot(t)
	// lights 在前、scenes 在后：同槽位保持入参顺序，按连续区段拆分。
	lightsFirst, err := Draft(snapshot, DraftRequest{Slots: draftSelections("portraits", "f71f", "lights", "L001", "scenes", "E001")})
	if err != nil {
		t.Fatal(err)
	}
	wantFirst := "参考图说明：图1为人物形象参考；图2为光影参考（暖色黄昏）；图3为环境与物件参考（现代客厅）。请保持人物参考的五官、发型与身份一致，光影参考的光线方向、明暗与色温氛围一致，场景、背景与陈设和环境参考一致。"
	if got := strings.Split(lightsFirst.FinalPrompt, "\n")[0]; got != wantFirst {
		t.Fatalf("lights-first first line:\n got: %q\nwant: %q", got, wantFirst)
	}
	if lightsFirst.Description != bothPromptZh || lightsFirst.DescriptionSource != "default" {
		t.Fatalf("mixed description = %q / %s", lightsFirst.Description, lightsFirst.DescriptionSource)
	}
	if lightsFirst.Slots[1].Lib != "lights" || lightsFirst.Slots[2].Lib != "scenes" || lightsFirst.Counts.Scene != 2 {
		t.Fatalf("scene slot order = %+v", lightsFirst.Slots)
	}
	if lightsFirst.Recipe.Slots[1].UID != "scene:lights:L001:0" || lightsFirst.Recipe.Slots[1].Variant != "single" || lightsFirst.Recipe.Slots[1].AngleLabel != "正面" {
		t.Fatalf("lights ref = %+v", lightsFirst.Recipe.Slots[1])
	}
	// scenes 在前、lights 在后。
	scenesFirst, err := Draft(snapshot, DraftRequest{Slots: draftSelections("portraits", "f71f", "scenes", "E001", "lights", "L001")})
	if err != nil {
		t.Fatal(err)
	}
	wantScenesFirst := "参考图说明：图1为人物形象参考；图2为环境与物件参考（现代客厅）；图3为光影参考（暖色黄昏）。请保持人物参考的五官、发型与身份一致，场景、背景与陈设和环境参考一致，光影参考的光线方向、明暗与色温氛围一致。"
	if got := strings.Split(scenesFirst.FinalPrompt, "\n")[0]; got != wantScenesFirst {
		t.Fatalf("scenes-first first line:\n got: %q\nwant: %q", got, wantScenesFirst)
	}
	// 仅光影。
	lightOnly, err := Draft(snapshot, DraftRequest{Slots: draftSelections("lights", "L001")})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Split(lightOnly.FinalPrompt, "\n")[0]; got != "参考图说明：图1为光影参考（暖色黄昏）。请保持光影参考的光线方向、明暗与色温氛围一致。" {
		t.Fatalf("light-only first line = %q", got)
	}
	if lightOnly.Description != lightPromptZh || lightOnly.DescriptionSource != "default" {
		t.Fatalf("light-only description = %q / %s", lightOnly.Description, lightOnly.DescriptionSource)
	}
	// 仅环境。
	envOnly, err := Draft(snapshot, DraftRequest{Slots: draftSelections("scenes", "E001")})
	if err != nil {
		t.Fatal(err)
	}
	if envOnly.Description != envPromptZh || envOnly.DescriptionSource != "default" {
		t.Fatalf("env-only description = %q / %s", envOnly.Description, envOnly.DescriptionSource)
	}
	// 手写描述逐字优先并写入 recipe.customPrompt。
	custom, err := Draft(snapshot, DraftRequest{Slots: draftSelections("portraits", "f71f", "scenes", "E001"), CustomPrompt: "  一位黑金晚宴歌姬，气质成熟  "})
	if err != nil {
		t.Fatal(err)
	}
	if custom.Description != "一位黑金晚宴歌姬，气质成熟" || custom.DescriptionSource != "user" || custom.Recipe.CustomPrompt != "一位黑金晚宴歌姬，气质成熟" {
		t.Fatalf("custom description = %+v", custom)
	}
	if !strings.Contains(custom.FinalPrompt, "\n一位黑金晚宴歌姬，气质成熟\n") && !strings.HasSuffix(custom.FinalPrompt, "\n一位黑金晚宴歌姬，气质成熟") {
		t.Fatalf("custom description missing in finalPrompt: %q", custom.FinalPrompt)
	}
	// 传入旧默认文案（即使有环境参考）仍按自动默认处理，recipe.customPrompt 存空串。
	legacy, err := Draft(snapshot, DraftRequest{Slots: draftSelections("portraits", "f71f", "scenes", "E001"), CustomPrompt: defaultPromptZh})
	if err != nil {
		t.Fatal(err)
	}
	if legacy.Description != envPromptZh || legacy.DescriptionSource != "default" || legacy.Recipe.CustomPrompt != "" {
		t.Fatalf("legacy default handling = %+v", legacy)
	}
}

func TestDraftStyleShotNegativeLanguageAndRecipeFields(t *testing.T) {
	snapshot := loadSyntheticSnapshot(t)
	zh, err := Draft(snapshot, DraftRequest{
		Slots: draftSelections("costumes", "SPR-0001"), CustomPrompt: "一位歌手", StyleID: "studio", ShotID: "full",
		Negative: "多余手指、水印", Language: "zh", Ratio: "3:4", Quality: "high", ImageResolution: "2K", Count: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantZh := strings.Join([]string{
		"参考图说明：图1为服饰参考。请保持服装参考的款式颜色一致。",
		"一位歌手",
		"风格：高端时尚影棚，柔和主光，浅灰无缝背景，杂志画册质感。",
		"镜头：全身构图，完整呈现头顶至鞋履。",
		"避免：多余手指、水印",
	}, "\n")
	if zh.FinalPrompt != wantZh {
		t.Fatalf("zh styled prompt:\n got: %q\nwant: %q", zh.FinalPrompt, wantZh)
	}
	kinds := make([]string, len(zh.Parts))
	for i, part := range zh.Parts {
		kinds[i] = part.Kind
	}
	if strings.Join(kinds, ",") != "references,description,style,shot,negative" {
		t.Fatalf("parts kinds = %v", kinds)
	}
	if zh.Style == nil || zh.Style.ID != "studio" || zh.Style.Name != "影棚大片" || zh.Style.Text != "风格：高端时尚影棚，柔和主光，浅灰无缝背景，杂志画册质感。" {
		t.Fatalf("style summary = %+v", zh.Style)
	}
	if zh.Shot == nil || zh.Shot.ID != "full" || zh.Shot.Name != "全身" || zh.Shot.Text != "镜头：全身构图，完整呈现头顶至鞋履。" {
		t.Fatalf("shot summary = %+v", zh.Shot)
	}
	recipe := zh.Recipe
	if recipe.StyleID == nil || *recipe.StyleID != "studio" || recipe.ShotID == nil || *recipe.ShotID != "full" || recipe.Language != "zh" || recipe.CustomPrompt != "一位歌手" || recipe.Negative != "多余手指、水印" || recipe.Ratio != "3:4" || recipe.Quality != "high" || recipe.ImageResolution != "2K" || recipe.Count != 4 || recipe.FinalPrompt != wantZh || recipe.PromptEdited {
		t.Fatalf("recipe fields = %+v", recipe)
	}
	raw, err := recipe.JSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"styleId":"studio"`, `"shotId":"full"`, `"quality":"high"`, `"imageResolution":"2K"`, `"count":4`, `"ratio":"3:4"`, `"negative":"多余手指、水印"`} {
		if !strings.Contains(raw, want) {
			t.Fatalf("recipe JSON missing %s: %s", want, raw)
		}
	}
	// 英文风格/镜头/负向。
	en, err := Draft(snapshot, DraftRequest{Slots: draftSelections("costumes", "SPR-0001"), StyleID: "cyber", ShotID: "low", Negative: "watermark", Language: "en"})
	if err != nil {
		t.Fatal(err)
	}
	wantEn := strings.Join([]string{
		"Reference guide: Image 1 is the outfit reference. Keep the style and colors consistent with the outfit references.",
		defaultPromptEn,
		"Style: cinematic night street scene, cyan and magenta neon reflections on wet pavement, moody atmospheric depth.",
		"Camera: low-angle hero shot looking slightly upward for dynamic presence.",
		"Avoid: watermark",
	}, "\n")
	if en.FinalPrompt != wantEn || en.Language != "en" || en.Recipe.Language != "en" || en.Recipe.CustomPrompt != "" {
		t.Fatalf("en draft:\n got: %q\nwant: %q\nrecipe=%+v", en.FinalPrompt, wantEn, en.Recipe)
	}
	// shotId=auto：不追加镜头段，但 recipe 保留 "auto"；空 styleId/shotId 存 null。
	auto, err := Draft(snapshot, DraftRequest{Slots: draftSelections("costumes", "SPR-0001"), ShotID: "auto"})
	if err != nil {
		t.Fatal(err)
	}
	if auto.Shot != nil || strings.Contains(auto.FinalPrompt, "镜头：") || auto.Recipe.ShotID == nil || *auto.Recipe.ShotID != "auto" || auto.Recipe.StyleID != nil {
		t.Fatalf("auto shot draft = %+v", auto)
	}
	// 默认 count=1、language=zh 已由其它用例覆盖；显式 count=4 上限可接受（本用例）。
}

func TestDraftValidationAndAdultGate(t *testing.T) {
	snapshot := loadSyntheticSnapshot(t)
	mustErr := func(name string, req DraftRequest, contains ...string) error {
		t.Helper()
		_, err := Draft(snapshot, req)
		if err == nil {
			t.Fatalf("%s accepted", name)
		}
		for _, text := range contains {
			if !strings.Contains(err.Error(), text) {
				t.Fatalf("%s error = %q, want contains %q", name, err.Error(), text)
			}
		}
		return err
	}
	mustErr("empty slots", DraftRequest{}, "1 到 15")
	sixteen := make([]SlotSelection, 16)
	for i := range sixteen {
		sixteen[i] = SlotSelection{Lib: "portraits", AssetID: "f71f"}
	}
	mustErr("too many slots", DraftRequest{Slots: sixteen}, "1 到 15")
	mustErr("missing asset", DraftRequest{Slots: []SlotSelection{{Lib: "portraits", AssetID: "nope"}}}, "资源不存在：portraits/nope", "character_studio_search")
	mustErr("invalid lib", DraftRequest{Slots: []SlotSelection{{Lib: "badlib", AssetID: "f71f"}}}, "lib 无效")
	mustErr("empty assetId", DraftRequest{Slots: []SlotSelection{{Lib: "portraits", AssetID: "  "}}}, "assetId 不能为空")
	mustErr("long assetId", DraftRequest{Slots: []SlotSelection{{Lib: "portraits", AssetID: strings.Repeat("a", 161)}}}, "不能超过 160")
	mustErr("poses variant mismatch", DraftRequest{Slots: []SlotSelection{{Lib: "poses", AssetID: "P001", Variant: "depth"}}}, "variant 与库不符", "line")
	mustErr("depths variant mismatch", DraftRequest{Slots: []SlotSelection{{Lib: "depths", AssetID: "P001", Variant: "line"}}}, "variant 与库不符", "depth")
	mustErr("ghil variant mismatch", DraftRequest{Slots: []SlotSelection{{Lib: "ghil:hanfu", AssetID: "hanfu:1", Variant: "single"}}}, "variant 与库不符", "ghil")
	mustErr("portraits variant mismatch", DraftRequest{Slots: []SlotSelection{{Lib: "portraits", AssetID: "f71f", Variant: "line"}}}, "variant 与库不符", "single")
	mustErr("pose angle out of range", DraftRequest{Slots: []SlotSelection{{Lib: "poses", AssetID: "P001", Angle: intPtr(3)}}}, "共 3 个角度", "0=正面", "1=俯拍", "2=斜侧")
	mustErr("negative angle", DraftRequest{Slots: []SlotSelection{{Lib: "poses", AssetID: "P001", Angle: intPtr(-1)}}}, "不能为负数")
	mustErr("single-angle asset out of range", DraftRequest{Slots: []SlotSelection{{Lib: "portraits", AssetID: "f71f", Angle: intPtr(1)}}}, "只有 1 个角度")

	// 槽位上限：person 3 / outfit 2 / pose 6 / detail 2 / scene 2。
	mustErr("person limit", DraftRequest{Slots: draftSelections("portraits", "f71f", "portraits", "f72a", "portraits", "f73b", "portraits", "f74c")}, "人物槽位最多 3 张参考")
	mustErr("outfit limit", DraftRequest{Slots: draftSelections("costumes", "SPR-0001", "costumes", "SPR-0003", "ghil:hanfu", "hanfu:1")}, "服饰槽位最多 2 张参考")
	mustErr("pose limit", DraftRequest{Slots: draftSelections("poses", "P001", "poses", "P003", "poses", "P004", "poses", "P005", "poses", "P006", "poses", "P007", "poses", "P008")}, "姿态槽位最多 6 张参考")
	mustErr("detail limit", DraftRequest{Slots: draftSelections("hair", "H001", "expressions", "angry-024", "ghil:hair", "hair:1")}, "人物造型补充槽位最多 2 张参考")
	mustErr("scene limit", DraftRequest{Slots: draftSelections("scenes", "E001", "lights", "L001", "props", "T001")}, "环境与物件槽位最多 2 张参考")

	// 重复项：同槽位同 lib+assetId 报错（即使角度不同）；pose 按 assetId 跨线稿/深度去重。
	mustErr("duplicate same lib", DraftRequest{Slots: draftSelections("portraits", "f71f", "portraits", "f71f")}, "重复参考")
	mustErr("duplicate different angle", DraftRequest{Slots: []SlotSelection{{Lib: "expressions", AssetID: "angry-024", Angle: intPtr(0)}, {Lib: "expressions", AssetID: "angry-024", Angle: intPtr(1)}}}, "重复参考")
	mustErr("duplicate pose across libs", DraftRequest{Slots: draftSelections("poses", "P001", "depths", "P001")}, "姿态资源重复")

	// 18+：未确认直接拒绝且不泄露成人名称/ID；确认后通过并保留 adult 标记。
	adultErr := mustErr("adult unconfirmed", DraftRequest{Slots: draftSelections("costumes", "SPR-0002")}, "18+", "adultConfirmed=true")
	if strings.Contains(adultErr.Error(), "羽绒服") || strings.Contains(adultErr.Error(), "SPR-0002") || strings.Contains(adultErr.Error(), "黑色") {
		t.Fatalf("adult gate leaked adult name/id: %q", adultErr.Error())
	}
	mustErr("adult mixed unconfirmed", DraftRequest{Slots: draftSelections("portraits", "f71f", "costumes", "SPR-0002")}, "18+")
	adultOK, err := Draft(snapshot, DraftRequest{Slots: draftSelections("costumes", "SPR-0002"), AdultConfirmed: true})
	if err != nil {
		t.Fatalf("confirmed adult draft rejected: %v", err)
	}
	if !adultOK.Slots[0].Adult || !adultOK.Recipe.Slots[0].Adult || adultOK.Recipe.Slots[0].UID != "outfit:costumes:SPR-0002:0" {
		t.Fatalf("adult draft shape = %+v", adultOK)
	}

	// 字段边界。
	mustErr("customPrompt too long", DraftRequest{Slots: draftSelections("portraits", "f71f"), CustomPrompt: strings.Repeat("字", 4001)}, "customPrompt 不能超过 4000")
	mustErr("negative too long", DraftRequest{Slots: draftSelections("portraits", "f71f"), Negative: strings.Repeat("x", 501)}, "negative 不能超过 500")
	mustErr("ratio too long", DraftRequest{Slots: draftSelections("portraits", "f71f"), Ratio: strings.Repeat("1", 17)}, "ratio 不能超过 16")
	mustErr("quality too long", DraftRequest{Slots: draftSelections("portraits", "f71f"), Quality: strings.Repeat("q", 25)}, "quality 不能超过 24")
	mustErr("imageResolution too long", DraftRequest{Slots: draftSelections("portraits", "f71f"), ImageResolution: strings.Repeat("r", 25)}, "imageResolution 不能超过 24")
	mustErr("invalid language", DraftRequest{Slots: draftSelections("portraits", "f71f"), Language: "fr"}, "language")
	mustErr("count too high", DraftRequest{Slots: draftSelections("portraits", "f71f"), Count: 5}, "count")
	mustErr("count negative", DraftRequest{Slots: draftSelections("portraits", "f71f"), Count: -1}, "count")
	mustErr("invalid style", DraftRequest{Slots: draftSelections("portraits", "f71f"), StyleID: "nope"}, "styleId")
	mustErr("invalid shot", DraftRequest{Slots: draftSelections("portraits", "f71f"), ShotID: "nope"}, "shotId")

	// 合法边界：显式 variant 与库一致、angle=0、单角度资源、count=1/4。
	if _, err := Draft(snapshot, DraftRequest{Slots: []SlotSelection{{Lib: "poses", AssetID: "P001", Variant: "line", Angle: intPtr(0)}, {Lib: "depths", AssetID: "P002", Variant: "depth", Angle: intPtr(0)}, {Lib: "ghil:hanfu", AssetID: "hanfu:1", Variant: "ghil"}}, AdultConfirmed: true, Count: 4}); err != nil {
		t.Fatalf("valid boundary draft rejected: %v", err)
	}
}

func TestDraftGhilAssetsAndURLs(t *testing.T) {
	snapshot := loadSyntheticSnapshot(t)
	result, err := Draft(snapshot, DraftRequest{Slots: draftSelections("ghil:hanfu", "hanfu:1", "ghil:hair", "hair:1")})
	if err != nil {
		t.Fatal(err)
	}
	if result.Counts.Outfit != 1 || result.Counts.Detail != 1 {
		t.Fatalf("ghil counts = %+v", result.Counts)
	}
	hanfu := result.Recipe.Slots[0]
	if hanfu.UID != "outfit:ghil:hanfu:hanfu:1:0" || hanfu.Lib != "ghil:hanfu" || hanfu.Variant != "ghil" || hanfu.Slot != "outfit" || hanfu.Name != "汉服 · 交领" || hanfu.Subtitle != "单人 · 交领长袍" || hanfu.Category != "solo" || hanfu.ThumbURL != "/yizi/assets/ghil/hanfu/thumbs/1.webp" || hanfu.DetailURL != "/yizi/assets/ghil/hanfu/img/1.jpg" || hanfu.ImageURL != "/yizi/assets/ghil/hanfu/img/1.jpg" || hanfu.Adult || hanfu.Alternative != nil {
		t.Fatalf("ghil hanfu ref = %+v", hanfu)
	}
	ghilHair := result.Recipe.Slots[1]
	if ghilHair.UID != "detail:ghil:hair:hair:1:0" || ghilHair.Name != "假人短发" || ghilHair.Subtitle != "假人发型 · 短发" || ghilHair.Category != "mannequin" || ghilHair.ThumbURL != "/yizi/assets/ghil/hair/thumbs/h1.webp" || ghilHair.DetailURL != "/yizi/assets/ghil/hair/img/h1.jpg" {
		t.Fatalf("ghil hair ref = %+v", ghilHair)
	}
	// 归一化 searchText 覆盖 GHIL tags、标题、sub/facet。
	search, err := snapshot.Search(SearchRequest{Library: "ghil:hanfu", Query: "交领 汉服"})
	if err != nil || search.Total != 1 || search.Items[0].ID != "hanfu:1" || search.Items[0].Name != "汉服 · 交领" || search.Items[0].Facet != "单人" || search.Items[0].Angles == nil {
		t.Fatalf("ghil search = %+v, %v", search, err)
	}
	detailSearch, err := snapshot.Search(SearchRequest{Slot: "detail", Query: "假人 短发", Library: "ghil:hair"})
	if err != nil || detailSearch.Total != 1 || detailSearch.Items[0].ID != "hair:1" {
		t.Fatalf("ghil detail search = %+v, %v", detailSearch, err)
	}
}
