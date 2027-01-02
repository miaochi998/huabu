package characterstudio

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDraftSupportsExternalCanvasReferences(t *testing.T) {
	snapshot := loadSyntheticSnapshot(t)
	external := SlotSelection{Lib: ExternalLibrary, AssetID: "res_Ab-123"}
	draft, err := Draft(snapshot, DraftRequest{Slots: []SlotSelection{external}})
	if err != nil {
		t.Fatal(err)
	}
	if draft.FinalPrompt != "参考图说明：图1为人物形象参考。请保持人物参考的五官、发型与身份一致。\n写实人物角色设定图，干净浅色背景，自然柔和光，完整人物。" {
		t.Fatalf("external prompt = %q", draft.FinalPrompt)
	}
	if draft.Counts.Person != 1 || len(draft.Recipe.Slots) != 1 {
		t.Fatalf("external counts = %+v slots=%d", draft.Counts, len(draft.Recipe.Slots))
	}
	ref := draft.Recipe.Slots[0]
	if ref.UID != "external:res_Ab-123" || ref.Slot != SlotPerson || ref.Lib != ExternalLibrary || ref.AssetID != "res_Ab-123" ||
		ref.Variant != "single" || ref.Angle != 0 || ref.Name != ExternalReferenceName || ref.Adult ||
		ref.ImageURL != "/api/resources/res_Ab-123/file" || ref.DetailURL != "/api/resources/res_Ab-123/file" ||
		ref.ThumbURL != "/api/resources/res_Ab-123/file?variant=thumbnail" {
		t.Fatalf("external reference = %+v", ref)
	}
	if len(draft.Slots) != 1 || draft.Slots[0].Slot != SlotPerson || draft.Slots[0].Lib != ExternalLibrary || draft.Slots[0].Name != ExternalReferenceName || draft.Slots[0].Adult {
		t.Fatalf("external draft slot = %+v", draft.Slots)
	}

	// 与目录参考混用：外部参考可保留 recipe 中的槽位与展示名，顺序仍按槽位排序。
	mixed, err := Draft(snapshot, DraftRequest{Slots: []SlotSelection{
		{Lib: "portraits", AssetID: "f71f"},
		{Lib: ExternalLibrary, AssetID: "res_Ab-123", Slot: SlotScene, Name: "画布带入场景"},
		{Lib: "costumes", AssetID: "SPR-0001"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if mixed.Counts.Person != 1 || mixed.Counts.Outfit != 1 || mixed.Counts.Scene != 1 || len(mixed.Recipe.Slots) != 3 {
		t.Fatalf("mixed counts=%+v", mixed.Counts)
	}
	if mixed.Recipe.Slots[0].Lib != "portraits" || mixed.Recipe.Slots[1].Lib != "costumes" || mixed.Recipe.Slots[2].Lib != ExternalLibrary || mixed.Recipe.Slots[2].Slot != SlotScene || mixed.Recipe.Slots[2].Name != "画布带入场景" {
		t.Fatalf("mixed order = %+v", mixed.Recipe.Slots)
	}
	if !strings.Contains(mixed.FinalPrompt, "图3为环境与物件参考（画布带入场景）") {
		t.Fatalf("mixed prompt = %q", mixed.FinalPrompt)
	}

	// 非法外部参考被拒绝。
	for name, selection := range map[string]SlotSelection{
		"bad resource id": {Lib: ExternalLibrary, AssetID: "bad/id"},
		"too long":        {Lib: ExternalLibrary, AssetID: strings.Repeat("a", 81)},
		"bad variant":     {Lib: ExternalLibrary, AssetID: "res_1", Variant: "depth"},
		"bad angle":       {Lib: ExternalLibrary, AssetID: "res_1", Angle: intPointer(1)},
		"bad slot":        {Lib: ExternalLibrary, AssetID: "res_1", Slot: "nope"},
	} {
		if _, err := Draft(snapshot, DraftRequest{Slots: []SlotSelection{selection}}); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := Draft(snapshot, DraftRequest{Slots: []SlotSelection{
		{Lib: ExternalLibrary, AssetID: "res_1"}, {Lib: ExternalLibrary, AssetID: "res_1"},
	}}); err == nil || !strings.Contains(err.Error(), "重复参考") {
		t.Fatalf("duplicate external error = %v", err)
	}
}

func intPointer(value int) *int { return &value }

func TestParseRecipeValidatesAndRoundTrips(t *testing.T) {
	snapshot := loadSyntheticSnapshot(t)
	draft, err := Draft(snapshot, DraftRequest{Slots: []SlotSelection{
		{Lib: "portraits", AssetID: "f71f"},
		{Lib: ExternalLibrary, AssetID: "res_Ab-123", Slot: SlotScene, Name: "画布带入"},
	}, Ratio: "3:4", Quality: "high", ImageResolution: "2k", Count: 2, StyleID: "studio"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := draft.Recipe.JSON()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Slots) != 2 || parsed.Ratio != "3:4" || parsed.Quality != "high" || parsed.ImageResolution != "2k" || parsed.Count != 2 || parsed.StyleID == nil || *parsed.StyleID != "studio" {
		t.Fatalf("parsed recipe = %+v", parsed)
	}
	if parsed.Slots[1].Lib != ExternalLibrary || parsed.Slots[1].Slot != SlotScene || parsed.Slots[1].Name != "画布带入" {
		t.Fatalf("parsed external slot = %+v", parsed.Slots[1])
	}
	// 重新以 recipe 字段重建 Draft 输入，结果逐字一致（提示词由服务端重算）。
	rebuilt := DraftRequest{Ratio: parsed.Ratio, Quality: parsed.Quality, ImageResolution: parsed.ImageResolution, Count: parsed.Count}
	for _, ref := range parsed.Slots {
		angle := ref.Angle
		rebuilt.Slots = append(rebuilt.Slots, SlotSelection{Lib: ref.Lib, AssetID: ref.AssetID, Angle: &angle, Variant: ref.Variant, Slot: ref.Slot, Name: ref.Name})
	}
	if parsed.StyleID != nil {
		rebuilt.StyleID = *parsed.StyleID
	}
	again, err := Draft(snapshot, rebuilt)
	if err != nil {
		t.Fatal(err)
	}
	if again.FinalPrompt != draft.FinalPrompt {
		t.Fatalf("rebuilt finalPrompt = %q, want %q", again.FinalPrompt, draft.FinalPrompt)
	}
	// 前端附加字段（model/modelLabel/promptEdited）被容忍；不信任保存的 finalPrompt。
	var stored map[string]any
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		t.Fatal(err)
	}
	stored["model"] = "some-model"
	stored["modelLabel"] = "某模型"
	stored["promptEdited"] = true
	stored["finalPrompt"] = "伪造的提示词"
	tolerant, err := json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseRecipe(string(tolerant)); err != nil {
		t.Fatalf("frontend extras rejected: %v", err)
	}
	// 非法方案。
	for name, value := range map[string]string{
		"empty":        "",
		"not json":     "{",
		"wrong schema": `{"schema":"other/1","slots":[{"slot":"person","lib":"portraits","assetId":"f71f"}]}`,
		"no slots":     `{"schema":"huabu.character-studio-recipe/1","slots":[]}`,
		"bad slot":     `{"schema":"huabu.character-studio-recipe/1","slots":[{"slot":"nope","lib":"portraits","assetId":"f71f"}]}`,
		"bad lib":      `{"schema":"huabu.character-studio-recipe/1","slots":[{"slot":"person","lib":"nope","assetId":"f71f"}]}`,
		"bad external": `{"schema":"huabu.character-studio-recipe/1","slots":[{"slot":"person","lib":"external","assetId":"../x"}]}`,
		"missing id":   `{"schema":"huabu.character-studio-recipe/1","slots":[{"slot":"person","lib":"portraits"}]}`,
	} {
		if _, err := ParseRecipe(value); err == nil {
			t.Errorf("%s recipe accepted", name)
		}
	}
}
