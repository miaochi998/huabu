package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	agenttool "yingce/backend/internal/agent/tool"
	"yingce/backend/internal/model"
)

const appCharacterManifestJSON = `{
  "schema": "huabu.character-studio-catalog/1",
  "version": "app-test-1",
  "assetsBase": "/yizi/assets/",
  "ghilAssetsBase": "/yizi/assets/ghil/",
  "classes": [
    {"id": "pose", "label": "姿态", "libraries": ["poses", "depths"]},
    {"id": "outfit", "label": "服饰", "libraries": ["costumes"]},
    {"id": "persona", "label": "人物造型", "libraries": ["portraits"]},
    {"id": "environment", "label": "环境与物件", "libraries": ["scenes", "lights"]}
  ],
  "libraries": {
    "portraits": {"label": "人像", "file": "portraits.json", "total": 1, "adult": 0},
    "costumes": {"label": "服装", "file": "costumes.json", "total": 2, "adult": 1},
    "poses": {"label": "姿势", "file": "poses.json", "total": 1, "adult": 0},
    "depths": {"label": "深度姿势", "file": "depths.json", "total": 1, "adult": 0},
    "scenes": {"label": "场景", "file": "scenes.json", "total": 1, "adult": 0},
    "lights": {"label": "光影", "file": "lights.json", "total": 1, "adult": 0}
  },
  "totalEntries": 7,
  "totalAdult": 1
}`

var appCharacterLibraryJSON = map[string]string{
	"portraits.json": `[{"id":"f71f","no":"F001","sec":"正脸","len":"短发","ti":"短发 · 正脸","zh":"年轻女性正面肖像","en":"young woman portrait","t":"r/t/f71f.webp","m":"r/m/f71f.webp","i":"r/m/f71f.webp","o":"o/r/f71f.png"}]`,
	"costumes.json": `[
      {"id":"SPR-0001","cat":"春季","ti":"大衣 + 短裙","zh":"象牙白大衣配短裙","en":"ivory coat with mini skirt","kw":"ivory coat denim","t":"c/t/SPR-0001.webp","m":"c/m/SPR-0001.webp","i":"c/i/SPR-0001.webp","o":"o/c/SPR-0001.png"},
      {"id":"SPR-0002","cat":"冬季","ti":"成人羽绒服","zh":"黑色成人羽绒服","en":"black adult puffer","kw":"puffer winter","t":"c/t/SPR-0002.webp","m":"c/m/SPR-0002.webp","i":"c/i/SPR-0002.webp","o":"o/c/SPR-0002.png","a":1}
    ]`,
	"poses.json": `[{"id":"P001","no":"P001","line":"全身·标准","cat":"站姿","zh":"自然站立","en":"standing naturally","angles":[
      {"zh":"正面","en":"front view","t":"p/t/P001_front.webp","i":"p/i/P001_front.webp"},
      {"zh":"斜侧","en":"three-quarter view","t":"p/t/P001_diag.webp","i":"p/i/P001_diag.webp"}
    ]}]`,
	"depths.json": `{"items":[{"id":"P001","no":"P001","zh":"自然站立","en":"standing naturally","cat":"站姿","angles":[
      {"zh":"正面","en":"front view","t":"d/thumbs/P001_front.jpg","i":"d/img/P001_front.png"},
      {"zh":"斜侧","en":"three-quarter view","t":"d/thumbs/P001_diag.jpg","i":"d/img/P001_diag.png"}
    ]}]}`,
	"scenes.json": `[{"id":"E001","no":"E001","cat":"室内","line":"居家","ti":"现代客厅（白天）","zh":"现代客厅（白天）","en":"modern living room","angles":[{"zh":"平视","en":"eye-level view","t":"s/t/E001_eye.webp","i":"s/i/E001_eye.webp"}]}]`,
	"lights.json": `[{"id":"L001","no":"L001","cat":"时段","line":"日出日落","ti":"暖色黄昏","zh":"暖色黄昏","en":"warm sunset","angles":[{"zh":"正面","en":"front view","t":"l/t/L001_front.webp","i":"l/i/L001_front.webp"}]}]`,
}

func writeAppCharacterCatalogFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	versionDir := filepath.Join(root, "app-test-1")
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(versionDir, "manifest.json"), []byte(appCharacterManifestJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, content := range appCharacterLibraryJSON {
		if err := os.WriteFile(filepath.Join(versionDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("app-test-1", filepath.Join(root, "current")); err != nil {
		t.Fatal(err)
	}
	return root
}

func useAppCharacterCatalogFixture(t *testing.T) string {
	t.Helper()
	root := writeAppCharacterCatalogFixture(t)
	t.Setenv("CANVAS_CHARACTER_CATALOG_DIR", root)
	t.Setenv("CANVAS_PUBLIC_BASE_URL", "")
	resetCharacterStudioCatalogCache()
	t.Cleanup(resetCharacterStudioCatalogCache)
	return root
}

func TestCharacterStudioToolRegistrationAndPolicies(t *testing.T) {
	registry := cloudAgentRegistry()
	for _, name := range []string{"character_studio_search", "character_studio_draft", "character_studio_models", "character_studio_prefill"} {
		binding, ok := registry.Lookup(name)
		if !ok || binding.Handler.Read == nil && binding.Handler.Write == nil {
			t.Fatalf("%s missing from registry/handler bindings", name)
		}
	}
	for _, name := range []string{agenttool.CharacterStudioSearch, agenttool.CharacterStudioDraft, agenttool.CharacterStudioModels} {
		policy := agenttool.Of(name)
		if policy.Kind != agenttool.KindRead || !policy.Cacheable || !policy.RequiresWorkspace || !policy.OutsideTransaction || policy.RequiresCanvas || policy.RequiresSkills || policy.AlwaysApprove {
			t.Fatalf("%s policy = %+v", name, policy)
		}
	}
	prefill := agenttool.Of(agenttool.CharacterStudioPrefill)
	if prefill.Kind != agenttool.KindWrite || !prefill.RequiresWorkspace || !prefill.AlwaysApprove || prefill.OutsideTransaction || prefill.RequiresCanvas || prefill.RequiresSkills {
		t.Fatalf("prefill policy = %+v", prefill)
	}
	if !prefill.ApprovalRequired("auto") || !prefill.ApprovalRequired("request_approval") || !prefill.Write() {
		t.Fatal("prefill must always require approval in auto mode")
	}
	binding, _ := registry.Lookup(agenttool.CharacterStudioPrefill)
	if binding.Handler.Write == nil || binding.Handler.Preview == nil {
		t.Fatal("prefill requires both write and preview handlers")
	}
	// 无画布、未启用技能、未开记忆时也暴露；read_only 下不暴露写入。
	advertised := func(req CloudAgentRequest) map[string]bool {
		out := map[string]bool{}
		for _, tool := range cloudAgentTools(req) {
			out[tool["function"].(map[string]any)["name"].(string)] = true
		}
		return out
	}
	platform := advertised(CloudAgentRequest{PermissionMode: "auto"})
	for _, name := range []string{"character_studio_search", "character_studio_draft", "character_studio_models", "character_studio_prefill"} {
		if !platform[name] {
			t.Fatalf("%s not exposed without canvas/skills", name)
		}
	}
	readOnly := advertised(CloudAgentRequest{PermissionMode: "read_only"})
	for _, name := range []string{"character_studio_search", "character_studio_draft", "character_studio_models"} {
		if !readOnly[name] {
			t.Fatalf("%s not exposed in read_only", name)
		}
	}
	if readOnly["character_studio_prefill"] {
		t.Fatal("prefill must not be exposed in read_only")
	}
}

func TestCharacterStudioSearchDraftHandlersAndValidation(t *testing.T) {
	useAppCharacterCatalogFixture(t)
	s, db, _, _ := creationTestService(t)
	searchCall := cloudAgentStoryboardCall(t, "character_studio_search", "search-1", map[string]any{"slot": "outfit", "library": "costumes"})
	result, err := cloudAgentHandleCharacterStudioSearch(s.repo, "user", nil, searchCall, s)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(result)
	var decoded struct {
		CatalogVersion string `json:"catalogVersion"`
		Total          int    `json:"total"`
		IncludeAdult   bool   `json:"includeAdult"`
		Items          []struct {
			ID     string `json:"id"`
			Adult  bool   `json:"adult"`
			Angles []any  `json:"angles"`
		} `json:"items"`
		Guidance string `json:"guidance"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.CatalogVersion != "app-test-1" || decoded.Total != 1 || decoded.IncludeAdult || len(decoded.Items) != 1 || decoded.Items[0].ID != "SPR-0001" || decoded.Items[0].Adult {
		t.Fatalf("adult-hidden search = %s", raw)
	}
	// 18+ 只有 includeAdult=true 才返回。
	adultSearchCall := cloudAgentStoryboardCall(t, "character_studio_search", "search-2", map[string]any{"library": "costumes", "includeAdult": true, "query": "成人"})
	adultResult, err := cloudAgentHandleCharacterStudioSearch(s.repo, "user", nil, adultSearchCall, s)
	if err != nil {
		t.Fatal(err)
	}
	adultRaw, _ := json.Marshal(adultResult)
	if !strings.Contains(string(adultRaw), `"id":"SPR-0002"`) || !strings.Contains(string(adultRaw), `"adult":true`) {
		t.Fatalf("adult search = %s", adultRaw)
	}
	// 参数错误与未知字段。
	for name, args := range map[string]string{
		"unknown field": `{"bad":1}`,
		"bad slot":      `{"slot":"nope"}`,
		"bad library":   `{"library":"nope"}`,
		"limit too big": `{"limit":21}`,
		"not object":    `[]`,
	} {
		call := cloudAgentCall{ID: name}
		call.Function.Name, call.Function.Arguments = "character_studio_search", args
		if _, err := cloudAgentHandleCharacterStudioSearch(s.repo, "user", nil, call, s); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// 无筛选返回 overview。
	overviewCall := cloudAgentStoryboardCall(t, "character_studio_search", "search-3", map[string]any{})
	overviewResult, err := cloudAgentHandleCharacterStudioSearch(s.repo, "user", nil, overviewCall, s)
	if err != nil {
		t.Fatal(err)
	}
	overviewRaw, _ := json.Marshal(overviewResult)
	if !strings.Contains(string(overviewRaw), `"overview"`) || !strings.Contains(string(overviewRaw), `"totalEntries":7`) || !strings.Contains(string(overviewRaw), `"items":[]`) {
		t.Fatalf("overview = %s", overviewRaw)
	}

	draftCall := cloudAgentStoryboardCall(t, "character_studio_draft", "draft-1", map[string]any{
		"slots": []any{
			map[string]any{"lib": "portraits", "assetId": "f71f"},
			map[string]any{"lib": "costumes", "assetId": "SPR-0001"},
			map[string]any{"lib": "poses", "assetId": "P001"},
			map[string]any{"lib": "scenes", "assetId": "E001", "angle": 0},
		},
		"styleId":        "studio",
		"shotId":         "full",
		"negative":       "水印",
		"language":       "zh",
		"adultConfirmed": false,
	})
	draftResult, err := cloudAgentHandleCharacterStudioDraft(s.repo, "user", nil, draftCall, s)
	if err != nil {
		t.Fatal(err)
	}
	draftRaw, _ := json.Marshal(draftResult)
	for _, want := range []string{`"catalogVersion":"app-test-1"`, `"finalPrompt":"参考图说明：图1为人物形象参考；图2为服饰参考；图3为姿势参考（正面）；图4为环境与物件参考（现代客厅（白天））。`, `"styleId":"studio"`, `"shotId":"full"`, `"promptEdited":false`, `"modelNote"`} {
		if !strings.Contains(string(draftRaw), want) {
			t.Fatalf("draft result missing %s: %s", want, draftRaw)
		}
	}
	if strings.Contains(string(draftRaw), `"model":`) || strings.Contains(string(draftRaw), `"savedAt"`) {
		t.Fatalf("draft must not include model or savedAt: %s", draftRaw)
	}
	// 18+ 未确认在 draft 中拒绝且不泄露名称；确认后通过。
	adultDraftCall := cloudAgentStoryboardCall(t, "character_studio_draft", "draft-adult", map[string]any{"slots": []any{map[string]any{"lib": "costumes", "assetId": "SPR-0002"}}})
	if _, err := cloudAgentHandleCharacterStudioDraft(s.repo, "user", nil, adultDraftCall, s); err == nil || strings.Contains(err.Error(), "成人羽绒服") || strings.Contains(err.Error(), "SPR-0002") {
		t.Fatalf("adult draft error = %v", err)
	}
	adultConfirmedCall := cloudAgentStoryboardCall(t, "character_studio_draft", "draft-adult-ok", map[string]any{"slots": []any{map[string]any{"lib": "costumes", "assetId": "SPR-0002"}}, "adultConfirmed": true})
	if _, err := cloudAgentHandleCharacterStudioDraft(s.repo, "user", nil, adultConfirmedCall, s); err != nil {
		t.Fatalf("confirmed adult draft rejected: %v", err)
	}
	// 拒绝模型不能注入的权威字段。
	for _, field := range []string{"model", "finalPrompt", "recipe", "userId"} {
		args := map[string]any{"slots": []any{map[string]any{"lib": "portraits", "assetId": "f71f"}}, field: "x"}
		call := cloudAgentStoryboardCall(t, "character_studio_draft", "draft-bad-"+field, args)
		if _, err := cloudAgentHandleCharacterStudioDraft(s.repo, "user", nil, call, s); err == nil {
			t.Errorf("draft accepted injected field %s", field)
		}
	}
	var taskCount, roleCount int64
	db.Model(&model.Task{}).Count(&taskCount)
	db.Model(&model.CharacterRole{}).Count(&roleCount)
	if taskCount != 0 || roleCount != 0 {
		t.Fatalf("read-only tools created tasks/roles: %d/%d", taskCount, roleCount)
	}
}

func characterStudioPrefillCall(t *testing.T, args map[string]any) cloudAgentCall {
	t.Helper()
	return cloudAgentStoryboardCall(t, "character_studio_prefill", "prefill-1", args)
}

func decodedPrefillArgs(extra map[string]any) map[string]any {
	args := map[string]any{
		"slots": []any{
			map[string]any{"lib": "portraits", "assetId": "f71f"},
			map[string]any{"lib": "costumes", "assetId": "SPR-0001"},
			map[string]any{"lib": "poses", "assetId": "P001"},
			map[string]any{"lib": "lights", "assetId": "L001"},
			map[string]any{"lib": "scenes", "assetId": "E001"},
		},
		"name": "小影测试方案",
	}
	for key, value := range extra {
		args[key] = value
	}
	return args
}

func TestCharacterStudioPrefillPrepareApprovalPreviewAndApply(t *testing.T) {
	useAppCharacterCatalogFixture(t)
	s, db, _, _ := creationTestService(t)
	// 预热目录（search 读内存缓存前的唯一 I/O 入口）。
	if _, err := s.CharacterStudioSearch("user", CharacterStudioSearchRequest{}); err != nil {
		t.Fatal(err)
	}
	args := decodedPrefillArgs(nil)
	call := characterStudioPrefillCall(t, args)
	plan, err := prepareCharacterStudioPrefill(s.repo, "user", "", call)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Name != "小影测试方案" || plan.Draft == nil {
		t.Fatalf("plan = %+v", plan)
	}
	preview := plan.Preview
	if preview.Kind != "canvas_mutation" || preview.Title != "确认预填人物角色创作方案" {
		t.Fatalf("preview meta = %+v", preview)
	}
	for _, want := range []string{"小影测试方案", "只保存方案", "不生成图片", "不扣积分", "5 张参考", "人物 1", "服饰 1", "姿态 1", "环境与物件 2"} {
		if !strings.Contains(preview.Description, want) {
			t.Fatalf("preview description missing %q: %s", want, preview.Description)
		}
	}
	if utf8.RuneCountInString(preview.Description) > 500 {
		t.Fatalf("preview description exceeds frontend 500-char presentation limit: %d", utf8.RuneCountInString(preview.Description))
	}
	if len(preview.Items) != 6 {
		t.Fatalf("preview items = %d, want 5 refs + 1 prompt: %+v", len(preview.Items), preview.Items)
	}
	for index, item := range preview.Items {
		if item.Operation != "character_studio_slot" {
			t.Fatalf("item %d operation = %q", index, item.Operation)
		}
		if item.Summary == "" || len(item.Details) == 0 {
			t.Fatalf("item %d missing summary/details: %+v", index, item)
		}
		for _, detail := range item.Details {
			if utf8.RuneCountInString(detail) > 180 {
				t.Fatalf("item %d detail exceeds frontend 180-char truncation: %q", index, detail)
			}
		}
	}
	first := preview.Items[0]
	if !strings.Contains(first.Summary, "图1 人物") || !strings.Contains(first.Summary, "portraits/f71f") || !strings.Contains(first.Summary, "短发 · 正脸") {
		t.Fatalf("first reference item = %+v", first)
	}
	if strings.Join(first.Details, "|") != "槽位：人物|库：portraits · 资源 ID：f71f|名称：短发 · 正脸" {
		t.Fatalf("first reference details = %+v", first.Details)
	}
	poseItem := preview.Items[2]
	if !strings.Contains(strings.Join(poseItem.Details, "|"), "角度：正面 / front view") {
		t.Fatalf("pose item details = %+v", poseItem.Details)
	}
	promptItem := preview.Items[len(preview.Items)-1]
	if !strings.Contains(promptItem.Summary, "最终提示词") || !strings.Contains(promptItem.Summary, "字") {
		t.Fatalf("prompt item summary = %q", promptItem.Summary)
	}
	wantPrompt := plan.Draft.FinalPrompt
	var rebuilt strings.Builder
	for index, detail := range promptItem.Details {
		if index > 0 {
			rebuilt.WriteString("\n")
		}
		rebuilt.WriteString(detail)
	}
	if rebuilt.String() != wantPrompt {
		t.Fatalf("prompt preview details do not reconstruct finalPrompt:\n got: %q\nwant: %q", rebuilt.String(), wantPrompt)
	}
	// 预览/审批前不得写库。
	var recipeCount int64
	db.Model(&model.CharacterStudioRecipe{}).Count(&recipeCount)
	if recipeCount != 0 {
		t.Fatalf("preview wrote recipes: %d", recipeCount)
	}
	// 审批前上下文：预览入口（真实运行时调用路径）同样不写库。
	if _, err := cloudAgentPreviewCharacterStudioPrefill(s.repo, "user", "", call); err != nil {
		t.Fatal(err)
	}
	db.Model(&model.CharacterStudioRecipe{}).Count(&recipeCount)
	if recipeCount != 0 {
		t.Fatalf("approval preview wrote recipes: %d", recipeCount)
	}
	var taskBefore, roleBefore, assetBefore int64
	db.Model(&model.Task{}).Count(&taskBefore)
	db.Model(&model.CharacterRole{}).Count(&roleBefore)
	db.Model(&model.Asset{}).Count(&assetBefore)

	policy, err := s.RuntimePolicy()
	if err != nil {
		t.Fatal(err)
	}
	result, err := applyCloudAgentCharacterStudioPrefill(s.repo, "user", "", call, policy)
	if err != nil {
		t.Fatal(err)
	}
	summary := result.(map[string]any)
	recipeID := stringValue(summary["recipeId"])
	if summary["saved"] != true || recipeID == "" || summary["name"] != "小影测试方案" || summary["catalogVersion"] != "app-test-1" || summary["generated"] != false || summary["creditsCharged"] != 0 {
		t.Fatalf("apply result = %+v", summary)
	}
	if summary["url"] != "/character-studio?recipeId="+recipeID {
		t.Fatalf("apply url = %v", summary["url"])
	}
	if summary["finalPrompt"] != wantPrompt {
		t.Fatalf("apply finalPrompt diverged from preview")
	}
	guidance := stringValue(summary["guidance"])
	for _, want := range []string{"/character-studio?recipeId=" + recipeID, "没有生成图片", "没有消耗积分", "确认当前账号已启用的图片模型"} {
		if !strings.Contains(guidance, want) {
			t.Fatalf("guidance missing %q: %s", want, guidance)
		}
	}
	slots := summary["slots"].([]characterStudioPrefillSlot)
	if len(slots) != 5 || slots[0].Order != 1 || slots[0].Slot != "person" || slots[0].Lib != "portraits" || slots[0].AssetID != "f71f" || slots[0].Name != "短发 · 正脸" || slots[0].AngleLabel != nil || slots[0].Adult {
		t.Fatalf("summary slots = %+v", slots)
	}
	if slots[2].AngleLabel == nil || *slots[2].AngleLabel != "正面" {
		t.Fatalf("pose summary = %+v", slots[2])
	}

	// 当前用户自己的方案库新增一条，其他用户不可见；不写角色库/任务/资产。
	var recipe model.CharacterStudioRecipe
	if err := db.Where("id = ?", recipeID).First(&recipe).Error; err != nil {
		t.Fatal(err)
	}
	if recipe.UserID != "user" || recipe.Name != "小影测试方案" {
		t.Fatalf("stored recipe = %+v", recipe)
	}
	if len(recipe.RecipeJSON) > CharacterStudioMaxRecipeBytes {
		t.Fatalf("stored recipe json too large: %d", len(recipe.RecipeJSON))
	}
	var stored map[string]any
	if err := json.Unmarshal([]byte(recipe.RecipeJSON), &stored); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"schema": "huabu.character-studio-recipe/1", "language": "zh", "customPrompt": "", "negative": "", "ratio": "1:1",
		"count": float64(1), "finalPrompt": wantPrompt, "promptEdited": false, "styleId": nil, "shotId": nil,
	} {
		if stored[key] != want {
			t.Fatalf("stored recipe[%s] = %#v, want %#v", key, stored[key], want)
		}
	}
	if savedAt := stringValue(stored["savedAt"]); savedAt == "" {
		t.Fatal("prefill recipe missing savedAt")
	}
	storedSlots := stored["slots"].([]any)
	if len(storedSlots) != 5 {
		t.Fatalf("stored slots = %d", len(storedSlots))
	}
	firstStored := storedSlots[0].(map[string]any)
	if firstStored["uid"] != "person:portraits:f71f:0" || firstStored["thumbUrl"] != "/yizi/assets/r/t/f71f.webp" || firstStored["detailUrl"] != "/yizi/assets/r/m/f71f.webp" || firstStored["imageUrl"] != "/yizi/assets/r/m/f71f.webp" || firstStored["adult"] != false {
		t.Fatalf("stored first ref = %+v", firstStored)
	}
	poseStored := storedSlots[2].(map[string]any)
	if poseStored["uid"] != "pose:P001" || poseStored["angleLabel"] != "正面" || poseStored["alternative"] == nil {
		t.Fatalf("stored pose ref = %+v", poseStored)
	}
	recipes, err := s.CharacterStudioRecipes(&model.User{ID: "user"})
	if err != nil || len(recipes) != 1 || recipes[0].ID != recipeID {
		t.Fatalf("user recipes = %+v, err=%v", recipes, err)
	}
	otherRecipes, err := s.CharacterStudioRecipes(&model.User{ID: "other"})
	if err != nil || len(otherRecipes) != 0 {
		t.Fatalf("other user recipes = %+v, err=%v", otherRecipes, err)
	}
	if _, err := s.repo.CharacterStudioRecipe("other", recipeID); err == nil {
		t.Fatal("recipe readable by another user")
	}
	var taskAfter, roleAfter, assetAfter int64
	db.Model(&model.Task{}).Count(&taskAfter)
	db.Model(&model.CharacterRole{}).Count(&roleAfter)
	db.Model(&model.Asset{}).Count(&assetAfter)
	if taskAfter != taskBefore || roleAfter != roleBefore || assetAfter != assetBefore {
		t.Fatalf("prefill created side effects: tasks %d->%d roles %d->%d assets %d->%d", taskBefore, taskAfter, roleBefore, roleAfter, assetBefore, assetAfter)
	}
	// 再次调用写第二条（无唯一名约束），且其他用户写入只属于自己的方案。
	if _, err := applyCloudAgentCharacterStudioPrefill(s.repo, "user", "", call, policy); err != nil {
		t.Fatal(err)
	}
	otherCall := characterStudioPrefillCall(t, decodedPrefillArgs(map[string]any{"name": "另一个用户的方案"}))
	otherResult, err := applyCloudAgentCharacterStudioPrefill(s.repo, "other", "", otherCall, policy)
	if err != nil {
		t.Fatal(err)
	}
	_ = otherResult
	recipes, _ = s.CharacterStudioRecipes(&model.User{ID: "user"})
	otherRecipes, _ = s.CharacterStudioRecipes(&model.User{ID: "other"})
	if len(recipes) != 2 || len(otherRecipes) != 1 || otherRecipes[0].UserID != "other" || otherRecipes[0].Name != "另一个用户的方案" {
		t.Fatalf("per-user isolation broken: user=%d other=%+v", len(recipes), otherRecipes)
	}
}

func TestCharacterStudioPrefillRejectionsNameAndAdultGate(t *testing.T) {
	useAppCharacterCatalogFixture(t)
	s, db, _, _ := creationTestService(t)
	recipesBefore, _ := s.CharacterStudioRecipes(&model.User{ID: "user"})
	if len(recipesBefore) != 0 {
		t.Fatalf("unexpected initial recipes: %d", len(recipesBefore))
	}
	assertArgError := func(name string, call cloudAgentCall, contains ...string) {
		t.Helper()
		_, err := prepareCharacterStudioPrefill(s.repo, "user", "", call)
		if err == nil {
			t.Fatalf("%s accepted", name)
		}
		var argumentErr *cloudAgentArgumentError
		if !errors.As(err, &argumentErr) {
			t.Fatalf("%s error is not a repairable argument error: %T %v", name, err, err)
		}
		for _, text := range contains {
			if !strings.Contains(err.Error(), text) {
				t.Fatalf("%s error = %q, want contains %q", name, err.Error(), text)
			}
		}
	}

	// 冷缓存：必须明确提示先预热，且不做任何写入。此时还未调用 search/draft。
	coldCall := characterStudioPrefillCall(t, decodedPrefillArgs(nil))
	assertArgError("cold cache", coldCall, "character_studio_search", "character_studio_draft", "预热")
	var recipeCount int64
	db.Model(&model.CharacterStudioRecipe{}).Count(&recipeCount)
	if recipeCount != 0 {
		t.Fatalf("cold-cache prefill wrote recipe: %d", recipeCount)
	}

	// 预热后可校验业务错误。
	if _, err := s.CharacterStudioSearch("user", CharacterStudioSearchRequest{}); err != nil {
		t.Fatal(err)
	}
	assertArgError("missing asset", characterStudioPrefillCall(t, decodedPrefillArgs(map[string]any{
		"slots": []any{map[string]any{"lib": "portraits", "assetId": "nope"}},
	})), "资源不存在：portraits/nope")
	assertArgError("adult unconfirmed", characterStudioPrefillCall(t, map[string]any{
		"slots": []any{map[string]any{"lib": "costumes", "assetId": "SPR-0002"}}, "name": "成人方案",
	}), "18+", "adultConfirmed=true")
	// 确认错误不泄露成人名称/ID/方案名以外的成人内容。
	_, adultErr := prepareCharacterStudioPrefill(s.repo, "user", "", characterStudioPrefillCall(t, map[string]any{
		"slots": []any{map[string]any{"lib": "costumes", "assetId": "SPR-0002"}},
	}))
	if adultErr == nil || strings.Contains(adultErr.Error(), "成人羽绒服") || strings.Contains(adultErr.Error(), "SPR-0002") {
		t.Fatalf("adult gate leaked adult name/id: %v", adultErr)
	}
	assertArgError("name too long", characterStudioPrefillCall(t, decodedPrefillArgs(map[string]any{"name": strings.Repeat("名", 121)})), "120")
	// 显式空白名称（非省略）按空名称报错。
	assertArgError("blank name", characterStudioPrefillCall(t, decodedPrefillArgs(map[string]any{"name": "   "})), "名称不能为空")
	assertArgError("unknown field injected", characterStudioPrefillCall(t, decodedPrefillArgs(map[string]any{"finalPrompt": "伪造"})), "不支持的字段")
	assertArgError("model injection", characterStudioPrefillCall(t, decodedPrefillArgs(map[string]any{"model": "gpt-x"})), "不支持的字段")
	assertArgError("userId injection", characterStudioPrefillCall(t, decodedPrefillArgs(map[string]any{"userId": "other"})), "不支持的字段")
	assertArgError("invalid style", characterStudioPrefillCall(t, decodedPrefillArgs(map[string]any{"styleId": "nope"})), "styleId")
	assertArgError("slot limit", characterStudioPrefillCall(t, map[string]any{
		"slots": []any{
			map[string]any{"lib": "portraits", "assetId": "f71f"}, map[string]any{"lib": "portraits", "assetId": "f71f"},
		},
	}), "重复参考")

	// 失败均不落库。
	db.Model(&model.CharacterStudioRecipe{}).Count(&recipeCount)
	if recipeCount != 0 {
		t.Fatalf("failed validation wrote recipes: %d", recipeCount)
	}

	// 显式 name 会 trim；省略/空串生成「小影方案 · 人物角色 · MM-DD HH:mm」。
	policy, err := s.RuntimePolicy()
	if err != nil {
		t.Fatal(err)
	}
	trimmedCall := characterStudioPrefillCall(t, decodedPrefillArgs(map[string]any{"name": "  我的方案  "}))
	trimmedResult, err := applyCloudAgentCharacterStudioPrefill(s.repo, "user", "", trimmedCall, policy)
	if err != nil {
		t.Fatal(err)
	}
	if stringValue(trimmedResult.(map[string]any)["name"]) != "我的方案" {
		t.Fatalf("trimmed name = %v", trimmedResult.(map[string]any)["name"])
	}
	for _, args := range []map[string]any{
		{"slots": []any{map[string]any{"lib": "portraits", "assetId": "f71f"}}},
		{"slots": []any{map[string]any{"lib": "portraits", "assetId": "f71f"}}, "name": ""},
	} {
		result, err := applyCloudAgentCharacterStudioPrefill(s.repo, "user", "", characterStudioPrefillCall(t, args), policy)
		if err != nil {
			t.Fatal(err)
		}
		name := stringValue(result.(map[string]any)["name"])
		if !strings.HasPrefix(name, "小影方案 · 人物角色 · ") || utf8.RuneCountInString(name) > 120 || len(name) != len("小影方案 · 人物角色 · ")+len("01-02 15:04") {
			t.Fatalf("default name = %q", name)
		}
	}
	// 确认 18+ 后通过：预览与结果都带 18+ 标记，落库 recipe slots[].adult=true。
	adultOKCall := characterStudioPrefillCall(t, map[string]any{
		"slots": []any{map[string]any{"lib": "costumes", "assetId": "SPR-0002"}}, "adultConfirmed": true, "name": "已确认成人方案",
	})
	adultPlan, err := prepareCharacterStudioPrefill(s.repo, "user", "", adultOKCall)
	if err != nil {
		t.Fatal(err)
	}
	lastButOne := adultPlan.Preview.Items[0]
	if !strings.Contains(strings.Join(lastButOne.Details, "|"), "18+：是（用户已确认）") {
		t.Fatalf("adult preview details = %+v", lastButOne.Details)
	}
	adultResult, err := applyCloudAgentCharacterStudioPrefill(s.repo, "user", "", adultOKCall, policy)
	if err != nil {
		t.Fatal(err)
	}
	adultSummary := adultResult.(map[string]any)
	adultSlots := adultSummary["slots"].([]characterStudioPrefillSlot)
	if len(adultSlots) != 1 || !adultSlots[0].Adult {
		t.Fatalf("adult saved slots = %+v", adultSlots)
	}
	recipes, err := s.CharacterStudioRecipes(&model.User{ID: "user"})
	if err != nil || len(recipes) != 4 {
		t.Fatalf("recipes count = %d, want 4 (1 trimmed + 2 defaults + 1 adult): %v", len(recipes), err)
	}
	var adultRecipe model.CharacterStudioRecipe
	if err := db.Where("id = ?", stringValue(adultSummary["recipeId"])).First(&adultRecipe).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(adultRecipe.RecipeJSON, `"adult":true`) {
		t.Fatalf("adult recipe JSON missing adult flag: %s", adultRecipe.RecipeJSON)
	}
}

func TestCharacterStudioPrefillDoesNoNetworkIOInTransaction(t *testing.T) {
	root := writeAppCharacterCatalogFixture(t)
	var mu sync.Mutex
	requests := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		mu.Lock()
		requests = append(requests, request.URL.Path)
		mu.Unlock()
		const prefix = "/yizi/catalogs/current/"
		if !strings.HasPrefix(request.URL.Path, prefix) {
			http.NotFound(writer, request)
			return
		}
		name := strings.TrimPrefix(request.URL.Path, prefix)
		data, err := os.ReadFile(filepath.Join(root, "current", filepath.FromSlash(name)))
		if err != nil {
			http.NotFound(writer, request)
			return
		}
		_, _ = writer.Write(data)
	}))
	t.Cleanup(server.Close)
	t.Setenv("CANVAS_CHARACTER_CATALOG_DIR", "")
	t.Setenv("CANVAS_PUBLIC_BASE_URL", server.URL)
	resetCharacterStudioCatalogCache()
	t.Cleanup(resetCharacterStudioCatalogCache)

	s, db, _, _ := creationTestService(t)
	// 首次 search 走 HTTP 加载并预热缓存。
	if _, err := s.CharacterStudioSearch("user", CharacterStudioSearchRequest{Library: "portraits"}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	warmRequests := len(requests)
	requests = nil
	mu.Unlock()
	if warmRequests < 2 {
		t.Fatalf("expected manifest + library HTTP requests during warmup, got %d", warmRequests)
	}
	call := characterStudioPrefillCall(t, decodedPrefillArgs(nil))
	if _, err := prepareCharacterStudioPrefill(s.repo, "user", "", call); err != nil {
		t.Fatal(err)
	}
	policy, err := s.RuntimePolicy()
	if err != nil {
		t.Fatal(err)
	}
	result, err := applyCloudAgentCharacterStudioPrefill(s.repo, "user", "", call, policy)
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	duringPrefill := append([]string(nil), requests...)
	mu.Unlock()
	if len(duringPrefill) != 0 {
		t.Fatalf("prefill performed network I/O inside approval/transaction: %v", duringPrefill)
	}
	var count int64
	db.Model(&model.CharacterStudioRecipe{}).Count(&count)
	if count != 1 || stringValue(result.(map[string]any)["catalogVersion"]) != "app-test-1" {
		t.Fatalf("prefill result/count = %v / %d", result, count)
	}
}

func TestCharacterStudioModelsExposedWithoutCanvasAndDynamic(t *testing.T) {
	s, db, _, _ := creationTestService(t)
	uid := testGroupUserID(s)
	// 空模型：返回空列表 + 说明，不报错。
	emptyResult, err := s.CharacterStudioModels(uid)
	if err != nil {
		t.Fatal(err)
	}
	emptyMap := emptyResult.(map[string]any)
	emptyModels := emptyMap["models"].([]map[string]any)
	if len(emptyModels) != 0 || !strings.Contains(stringValue(emptyMap["guidance"]), "没有已启用且可用") {
		t.Fatalf("empty model result = %+v", emptyMap)
	}
	// 动态读取当前账号可用图片模型：不硬编码名称/价格。
	seedAgentLogicalImageModel(t, s, db)
	result, err := s.CharacterStudioModels(uid)
	if err != nil {
		t.Fatal(err)
	}
	payload := result.(map[string]any)
	models := payload["models"].([]map[string]any)
	if len(models) == 0 {
		t.Fatalf("models empty after seed: %+v", payload)
	}
	if payload["pricingUnit"] != "credits" || payload["pricingScale"] != int64(CreditScale) {
		t.Fatalf("pricing contract = %+v", payload)
	}
	for _, item := range models {
		if normalizeCapability(stringValue(item["capability"])) != "image" {
			t.Fatalf("non-image model returned: %+v", item)
		}
		for _, key := range []string{"name", "capability", "selection", "priceLabel", "priceTiers", "options"} {
			if _, ok := item[key]; !ok {
				t.Fatalf("model missing public field %s: %+v", key, item)
			}
		}
		if _, ok := item["generationArguments"]; ok {
			t.Fatalf("character_studio_models must not include generationArguments: %+v", item)
		}
		selection := item["selection"].(map[string]any)
		if len(selection) == 0 {
			t.Fatalf("model selection empty: %+v", item)
		}
		// 逻辑模型与渠道模型的价格档类型不同，统一用 JSON 检查公开的 priceCredits。
		tiersRaw, _ := json.Marshal(item["priceTiers"])
		if !strings.Contains(string(tiersRaw), "priceCredits") {
			t.Fatalf("price tiers missing priceCredits: %s", tiersRaw)
		}
	}
	raw, _ := json.Marshal(payload)
	for _, forbidden := range []string{`"apiKey"`, `"api_key"`, `"baseUrl"`, `"baseURL"`, `"secret"`, `"authorization"`, `"generationArguments"`} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("models result leaked sensitive/generation field %s: %s", forbidden, raw)
		}
	}
	if !strings.Contains(string(raw), "仅供回答与推荐") || !strings.Contains(string(raw), "不要在 character_studio_draft/prefill 中写 model 字段") {
		t.Fatalf("guidance missing model restriction: %s", raw)
	}
	// 动态变化：模型改名并失效路由缓存后，下一次调用返回新名称。
	if err := db.Model(&model.LogicalModel{}).Where("id = ?", "agent-sunburst").Update("name", "动态改名模型").Error; err != nil {
		t.Fatal(err)
	}
	s.invalidateRouteCatalog()
	changed, err := s.CharacterStudioModels(uid)
	if err != nil {
		t.Fatal(err)
	}
	changedRaw, _ := json.Marshal(changed)
	if !strings.Contains(string(changedRaw), "动态改名模型") {
		t.Fatalf("models result not dynamic after rename: %s", changedRaw)
	}
	// 作为工具在无画布上下文的 run 中可执行（handler 空参数）。
	call := cloudAgentStoryboardCall(t, "character_studio_models", "models-1", map[string]any{})
	toolResult, err := cloudAgentHandleCharacterStudioModels(s.repo, uid, &cloudAgentRuntime{}, call, s)
	if err != nil {
		t.Fatal(err)
	}
	if len(toolResult.(map[string]any)["models"].([]map[string]any)) == 0 {
		t.Fatal("handler returned no models")
	}
	badCall := cloudAgentCall{ID: "models-bad"}
	badCall.Function.Name, badCall.Function.Arguments = "character_studio_models", `{"x":1}`
	if _, err := cloudAgentHandleCharacterStudioModels(s.repo, uid, &cloudAgentRuntime{}, badCall, s); err == nil {
		t.Fatal("models accepted unknown argument")
	}
}
