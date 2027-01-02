package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/gorm"
	agenttool "yingce/backend/internal/agent/tool"
	"yingce/backend/internal/characterstudio"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

func characterStudioTestPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(40 + x*10), G: uint8(80 + y*10), B: 160, A: 255})
		}
	}
	var buffer strings.Builder
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return []byte(buffer.String())
}

// setupCharacterStudioGenerateCatalog 建立 <base>/catalogs 与 <base>/assets 布局并写入真实图片字节。
func setupCharacterStudioGenerateCatalog(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	catalogRoot := filepath.Join(base, "catalogs")
	if err := os.MkdirAll(filepath.Join(catalogRoot, "app-test-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(catalogRoot, "app-test-1", "manifest.json"), []byte(appCharacterManifestJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, content := range appCharacterLibraryJSON {
		if err := os.WriteFile(filepath.Join(catalogRoot, "app-test-1", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("app-test-1", filepath.Join(catalogRoot, "current")); err != nil {
		t.Fatal(err)
	}
	pngBytes := characterStudioTestPNG(t, 4, 2)
	for _, relative := range []string{
		"r/t/f71f.webp", "r/m/f71f.webp", "c/t/SPR-0001.webp", "c/m/SPR-0001.webp", "c/i/SPR-0001.webp",
		"c/t/SPR-0002.webp", "c/m/SPR-0002.webp", "c/i/SPR-0002.webp",
		"p/t/P001_front.webp", "p/i/P001_front.webp", "p/t/P001_diag.webp", "p/i/P001_diag.webp",
		"d/thumbs/P001_front.jpg", "d/img/P001_front.png",
		"s/t/E001_eye.webp", "s/i/E001_eye.webp", "l/t/L001_front.webp", "l/i/L001_front.webp",
	} {
		target := filepath.Join(base, "assets", filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, pngBytes, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CANVAS_CHARACTER_CATALOG_DIR", catalogRoot)
	t.Setenv("CANVAS_PUBLIC_BASE_URL", "")
	resetCharacterStudioCatalogCache()
	t.Cleanup(resetCharacterStudioCatalogCache)
	return base
}

func characterStudioGenerateCall(t *testing.T, id string, args map[string]any) cloudAgentCall {
	t.Helper()
	return cloudAgentStoryboardCall(t, "character_studio_generate", id, args)
}

func characterStudioGenerateBaseArgs(extra map[string]any) map[string]any {
	args := map[string]any{
		"modelSelection": map[string]any{"logicalModelId": "agent-sunburst"},
		"slots": []any{
			map[string]any{"lib": "portraits", "assetId": "f71f"},
			map[string]any{"lib": "costumes", "assetId": "SPR-0001"},
		},
	}
	for key, value := range extra {
		args[key] = value
	}
	return args
}

// seedCharacterStudioGenerateImageModel 准备可用图片模型与工作台生图功能开关。
func seedCharacterStudioGenerateImageModel(t *testing.T, s *Service, db *gorm.DB) {
	t.Helper()
	seedAgentLogicalImageModel(t, s, db)
	if err := db.Model(&model.SystemSetting{}).Where("key = ?", featureAvailabilitySettingKey).Update("value_json", `{"frontendModelsEnabled":true,"imageWorkbenchEnabled":true}`).Error; err != nil {
		t.Fatal(err)
	}
}

func approvedCharacterStudioGenerateState(runID string, call cloudAgentCall, mode string) *cloudAgentRuntime {
	return &cloudAgentRuntime{
		RuntimeRunID: runID,
		Request:      CloudAgentRequest{PermissionMode: mode},
		Approval: &cloudAgentApproval{
			ID: "approval-1", Call: call, CallHash: cloudAgentApprovalCallHash(call), Decision: "approve",
		},
	}
}

func assertCharacterStudioArgumentError(t *testing.T, name string, err error, contains ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s accepted", name)
	}
	var argumentErr *cloudAgentArgumentError
	var fieldErr *cloudAgentFieldArgumentError
	if !errors.As(err, &argumentErr) && !errors.As(err, &fieldErr) {
		t.Fatalf("%s error is not a repairable argument error: %T %v", name, err, err)
	}
	for _, text := range contains {
		if !strings.Contains(err.Error(), text) {
			t.Fatalf("%s error = %q, want contains %q", name, err.Error(), text)
		}
	}
}

func TestCharacterStudioGenerateToolRegistrationAndPolicies(t *testing.T) {
	registry := cloudAgentRegistry()
	for _, name := range []string{agenttool.CharacterStudioGenerate, agenttool.CharacterStudioTaskGet, agenttool.CharacterStudioSend} {
		binding, ok := registry.Lookup(name)
		if !ok {
			t.Fatalf("%s missing from registry/handler bindings", name)
		}
		switch name {
		case agenttool.CharacterStudioGenerate:
			if binding.Handler.Read == nil || binding.Handler.Write == nil || binding.Handler.PageWrite == nil || binding.Handler.PagePreview == nil {
				t.Fatalf("generate binding = %+v, want outside-transaction Read, write adapter, page preview", binding.Handler)
			}
		case agenttool.CharacterStudioTaskGet:
			if binding.Handler.Read == nil || binding.Handler.Write != nil || binding.Handler.Preview != nil {
				t.Fatalf("task_get binding = %+v", binding.Handler)
			}
		case agenttool.CharacterStudioSend:
			if binding.Handler.Write == nil || binding.Handler.Preview == nil || binding.Handler.Read != nil {
				t.Fatalf("send binding = %+v", binding.Handler)
			}
		}
	}
	generate := agenttool.Of(agenttool.CharacterStudioGenerate)
	if generate.Kind != agenttool.KindWrite || !generate.RequiresWorkspace || !generate.AlwaysApprove || !generate.OutsideTransaction || generate.Media() || generate.Cacheable || generate.ReadOnly() {
		t.Fatalf("generate policy = %+v", generate)
	}
	if !generate.Write() || !generate.ApprovalRequired("auto") || !generate.ApprovalRequired("request_approval") {
		t.Fatal("generate must always require approval and count as write")
	}
	taskGet := agenttool.Of(agenttool.CharacterStudioTaskGet)
	if taskGet.Kind != agenttool.KindRead || !taskGet.RequiresWorkspace || !taskGet.OutsideTransaction || taskGet.Cacheable || taskGet.AlwaysApprove || taskGet.Write() {
		t.Fatalf("task_get policy = %+v", taskGet)
	}
	send := agenttool.Of(agenttool.CharacterStudioSend)
	if send.Kind != agenttool.KindWrite || !send.RequiresWorkspace || !send.AlwaysApprove || send.OutsideTransaction || send.Media() || !send.Write() {
		t.Fatalf("send policy = %+v", send)
	}
	advertised := func(req CloudAgentRequest) map[string]bool {
		out := map[string]bool{}
		for _, tool := range cloudAgentTools(req) {
			out[tool["function"].(map[string]any)["name"].(string)] = true
		}
		return out
	}
	platform := advertised(CloudAgentRequest{PermissionMode: "auto"})
	for _, name := range []string{"character_studio_generate", "character_studio_task_get", "character_studio_send"} {
		if !platform[name] {
			t.Fatalf("%s not exposed without canvas/skills", name)
		}
	}
	readOnly := advertised(CloudAgentRequest{PermissionMode: "read_only"})
	if !readOnly["character_studio_task_get"] {
		t.Fatal("task_get should be exposed in read_only")
	}
	if readOnly["character_studio_generate"] || readOnly["character_studio_send"] {
		t.Fatal("generate/send must not be exposed or executable in read_only")
	}
	readScope := agenttool.Scope{Workspace: true, ReadOnly: true}
	if generate.Allowed(readScope) || send.Allowed(readScope) || !taskGet.Allowed(readScope) {
		t.Fatal("read_only scope authorization mismatch")
	}
	// 未批准时执行器一律拒绝。
	call := characterStudioGenerateCall(t, "guard", characterStudioGenerateBaseArgs(nil))
	if _, err := cloudAgentHandleCharacterStudioGenerate(nil, "user", &cloudAgentRuntime{}, call); err == nil {
		t.Fatal("unapproved generate call accepted")
	}
}

func TestCharacterStudioGeneratePreviewQuoteAndNoSideEffects(t *testing.T) {
	setupCharacterStudioGenerateCatalog(t)
	s, db, _, _ := creationTestService(t)
	seedCharacterStudioGenerateImageModel(t, s, db)
	call := characterStudioGenerateCall(t, "preview-1", characterStudioGenerateBaseArgs(map[string]any{"styleId": "studio", "shotId": "full", "count": 2}))
	var taskBefore, resourceBefore, roleBefore, orderBefore, recipeBefore int64
	db.Model(&model.Task{}).Count(&taskBefore)
	db.Model(&model.Resource{}).Count(&resourceBefore)
	db.Model(&model.CharacterRole{}).Count(&roleBefore)
	db.Model(&model.BillingOrder{}).Count(&orderBefore)
	db.Model(&model.CharacterStudioRecipe{}).Count(&recipeBefore)
	var accountBefore model.CreditAccount
	if err := db.First(&accountBefore, "user_id = ?", "user").Error; err != nil {
		t.Fatal(err)
	}
	preview, err := cloudAgentPreviewCharacterStudioGenerate(s.repo, "user", nil, call, s)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Kind != "character_studio_generation" || preview.Title != "确认生成人物角色图" {
		t.Fatalf("preview meta = %+v", preview)
	}
	for _, want := range []string{"Sunburst", "2 张", "2 张参考图", "预计", "积分", "实际预扣/结算", "实际扣费", "不会自动发送", "不会自动保存"} {
		if !strings.Contains(preview.Description, want) {
			t.Fatalf("preview description missing %q: %s", want, preview.Description)
		}
	}
	if runes := len([]rune(preview.Description)); runes > 500 {
		t.Fatalf("preview description exceeds 500 runes: %d", runes)
	}
	if len(preview.Items) != 4 {
		t.Fatalf("preview items = %d, want 2 refs + prompt + model: %+v", len(preview.Items), preview.Items)
	}
	for index, item := range preview.Items {
		if item.Operation != "character_studio_generation" || item.Summary == "" || len(item.Details) == 0 {
			t.Fatalf("item %d = %+v", index, item)
		}
		for _, detail := range item.Details {
			if len([]rune(detail)) > 180 {
				t.Fatalf("item %d detail exceeds 180 runes: %q", index, detail)
			}
		}
	}
	if !strings.Contains(preview.Items[0].Summary, "图1 人物：短发 · 正脸") || !strings.Contains(strings.Join(preview.Items[0].Details, "|"), "库：portraits") {
		t.Fatalf("first ref item = %+v", preview.Items[0])
	}
	if !strings.Contains(preview.Items[1].Summary, "图2 服饰：大衣 + 短裙") {
		t.Fatalf("second ref item = %+v", preview.Items[1])
	}
	promptItem := preview.Items[2]
	if !strings.Contains(promptItem.Summary, "最终提示词") || !strings.Contains(strings.Join(promptItem.Details, "\n"), "参考图说明：图1为人物形象参考") {
		t.Fatalf("prompt item = %+v", promptItem)
	}
	modelItem := preview.Items[3]
	if !strings.Contains(modelItem.Summary, "模型：Sunburst") || !strings.Contains(modelItem.Summary, "2 张") || !strings.Contains(modelItem.Summary, "预计 0.0001 积分") {
		t.Fatalf("model item summary = %q", modelItem.Summary)
	}
	if !strings.Contains(strings.Join(modelItem.Details, "|"), "画幅 1:1") || !strings.Contains(strings.Join(modelItem.Details, "|"), "质量 自动") {
		t.Fatalf("model item details = %+v", modelItem.Details)
	}
	// 该模型固定按次计费 100 微积分；count 作为生成张数进入任务参数。
	// 预览阶段不得上传资源/创建任务/扣费/写角色或方案。
	var taskAfter, resourceAfter, roleAfter, orderAfter, recipeAfter int64
	db.Model(&model.Task{}).Count(&taskAfter)
	db.Model(&model.Resource{}).Count(&resourceAfter)
	db.Model(&model.CharacterRole{}).Count(&roleAfter)
	db.Model(&model.BillingOrder{}).Count(&orderAfter)
	db.Model(&model.CharacterStudioRecipe{}).Count(&recipeAfter)
	if taskAfter != taskBefore || resourceAfter != resourceBefore || roleAfter != roleBefore || orderAfter != orderBefore || recipeAfter != recipeBefore {
		t.Fatalf("preview side effects: tasks %d->%d resources %d->%d roles %d->%d orders %d->%d recipes %d->%d", taskBefore, taskAfter, resourceBefore, resourceAfter, roleBefore, roleAfter, orderBefore, orderAfter, recipeBefore, recipeAfter)
	}
	var accountAfter model.CreditAccount
	if err := db.First(&accountAfter, "user_id = ?", "user").Error; err != nil {
		t.Fatal(err)
	}
	if accountAfter.AvailableMicrocredits != accountBefore.AvailableMicrocredits {
		t.Fatalf("preview changed credits: %d -> %d", accountBefore.AvailableMicrocredits, accountAfter.AvailableMicrocredits)
	}
	if characterStudioCatalog().CachedSnapshot() == nil {
		t.Fatal("preview did not load catalog snapshot")
	}

	// 18+ 未确认在预览阶段即拒绝；确认后预览标出 18+。
	adultArgs := map[string]any{"modelSelection": map[string]any{"logicalModelId": "agent-sunburst"}, "slots": []any{map[string]any{"lib": "costumes", "assetId": "SPR-0002"}}}
	_, adultErr := cloudAgentPreviewCharacterStudioGenerate(s.repo, "user", nil, characterStudioGenerateCall(t, "adult-no", adultArgs), s)
	assertCharacterStudioArgumentError(t, "adult unconfirmed", adultErr, "18+", "adultConfirmed=true")
	if adultErr != nil && (strings.Contains(adultErr.Error(), "成人羽绒服") || strings.Contains(adultErr.Error(), "SPR-0002")) {
		t.Fatalf("adult gate leaked adult name/id: %v", adultErr)
	}
	adultArgs["adultConfirmed"] = true
	adultPreview, err := cloudAgentPreviewCharacterStudioGenerate(s.repo, "user", nil, characterStudioGenerateCall(t, "adult-ok", adultArgs), s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(adultPreview.Items[0].Details, "|"), "18+：是（用户已确认）") {
		t.Fatalf("adult preview details = %+v", adultPreview.Items[0].Details)
	}
}

func TestCharacterStudioGenerateValidationRejections(t *testing.T) {
	setupCharacterStudioGenerateCatalog(t)
	s, db, _, _ := creationTestService(t)
	seedCharacterStudioGenerateImageModel(t, s, db)
	if _, err := s.CharacterStudioSearch("user", CharacterStudioSearchRequest{}); err != nil {
		t.Fatal(err)
	}
	// 为另一用户准备方案（验证跨用户不可用）。
	otherRecipe, err := s.CreateCharacterStudioRecipe(&model.User{ID: "other"}, "别人的方案", `{"schema":"huabu.character-studio-recipe/1","slots":[{"uid":"person:portraits:f71f:0","slot":"person","lib":"portraits","assetId":"f71f","variant":"single","angle":0,"name":"短发 · 正脸","thumbUrl":"/yizi/assets/r/t/f71f.webp","detailUrl":"/yizi/assets/r/m/f71f.webp","imageUrl":"/yizi/assets/r/m/f71f.webp","adult":false}],"language":"zh","customPrompt":"","negative":"","ratio":"1:1","count":1,"finalPrompt":"x","promptEdited":false}`)
	if err != nil {
		t.Fatal(err)
	}
	// 外部参考资源：本人就绪图片、他人图片、未就绪图片、文本资源。
	for _, record := range []any{
		&model.Resource{ID: "ext-ready", UserID: "user", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png"},
		&model.Resource{ID: "ext-other", UserID: "other", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png"},
		&model.Resource{ID: "ext-pending", UserID: "user", Kind: "image", Status: model.ResourceStatusPending, MimeType: "image/png"},
		&model.Resource{ID: "ext-text", UserID: "user", Kind: "text", Status: model.ResourceStatusReady, MimeType: "text/plain"},
	} {
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	expectError := func(name string, args map[string]any, contains ...string) {
		t.Helper()
		_, err := cloudAgentPreviewCharacterStudioGenerate(s.repo, "user", nil, characterStudioGenerateCall(t, "bad-"+name, args), s)
		assertCharacterStudioArgumentError(t, name, err, contains...)
	}
	// modelSelection 缺失/混用/不完整/未知/非图片模型。
	deleteCase := characterStudioGenerateBaseArgs(nil)
	delete(deleteCase, "modelSelection")
	expectError("missing modelSelection", deleteCase, "modelSelection")
	expectError("mixed selection", characterStudioGenerateBaseArgs(map[string]any{"modelSelection": map[string]any{"logicalModelId": "agent-sunburst", "channelId": "agent-image-channel", "channelModelKey": "gpt-image-2.5-sunburst"}}), "只能给一种")
	expectError("partial channel selection", characterStudioGenerateBaseArgs(map[string]any{"modelSelection": map[string]any{"channelId": "agent-image-channel"}}), "channelModelKey")
	expectError("unknown model", characterStudioGenerateBaseArgs(map[string]any{"modelSelection": map[string]any{"logicalModelId": "missing-model"}}), "所选模型不在当前账号可用图片模型目录中", "character_studio_models")
	expectError("non-image model", characterStudioGenerateBaseArgs(map[string]any{"modelSelection": map[string]any{"channelId": "channel", "channelModelKey": "text-test"}}), "所选模型不在当前账号可用图片模型目录中")
	// recipeId 与 slots 二选一。
	expectError("both recipe and slots", characterStudioGenerateBaseArgs(map[string]any{"recipeId": otherRecipe.ID}), "只能二选一")
	none := characterStudioGenerateBaseArgs(nil)
	delete(none, "slots")
	expectError("neither recipe nor slots", none, "必须提供 recipeId 或 slots")
	expectError("missing recipe", map[string]any{"modelSelection": map[string]any{"logicalModelId": "agent-sunburst"}, "recipeId": "no-such-recipe"}, "方案不存在或无权使用")
	expectError("other user's recipe", map[string]any{"modelSelection": map[string]any{"logicalModelId": "agent-sunburst"}, "recipeId": otherRecipe.ID}, "方案不存在或无权使用")
	expectError("recipe with overrides", map[string]any{"modelSelection": map[string]any{"logicalModelId": "agent-sunburst"}, "recipeId": otherRecipe.ID, "styleId": "studio"}, "只能再传")
	// 未知/注入字段。
	expectError("unknown field", characterStudioGenerateBaseArgs(map[string]any{"name": "x"}), "不支持的字段")
	expectError("model injection", characterStudioGenerateBaseArgs(map[string]any{"model": "gpt-x"}), "不支持的字段")
	expectError("finalPrompt injection", characterStudioGenerateBaseArgs(map[string]any{"finalPrompt": "伪造"}), "不支持的字段")
	expectError("userId injection", characterStudioGenerateBaseArgs(map[string]any{"userId": "other"}), "不支持的字段")
	expectError("missing asset", map[string]any{"modelSelection": map[string]any{"logicalModelId": "agent-sunburst"}, "slots": []any{map[string]any{"lib": "portraits", "assetId": "nope"}}}, "资源不存在：portraits/nope")
	// 外部参考必须属于本人且就绪、为图片。
	for name, ref := range map[string]string{"external other": "ext-other", "external pending": "ext-pending", "external text": "ext-text", "external missing": "ext-missing"} {
		expectError(name, map[string]any{"modelSelection": map[string]any{"logicalModelId": "agent-sunburst"}, "slots": []any{map[string]any{"lib": "external", "assetId": ref}}}, "外部参考资源不存在、未就绪、不是图片或无权使用")
	}
	if _, err := cloudAgentPreviewCharacterStudioGenerate(s.repo, "user", nil, characterStudioGenerateCall(t, "external-ok", map[string]any{"modelSelection": map[string]any{"logicalModelId": "agent-sunburst"}, "slots": []any{map[string]any{"lib": "external", "assetId": "ext-ready"}}}), s); err != nil {
		t.Fatalf("own ready external reference rejected: %v", err)
	}
	// 校验失败不落库。
	var taskCount, resourceCount int64
	db.Model(&model.Task{}).Count(&taskCount)
	db.Model(&model.Resource{}).Where("upload_key IS NOT NULL").Count(&resourceCount)
	if taskCount != 0 || resourceCount != 0 {
		t.Fatalf("rejected previews created side effects: tasks=%d uploads=%d", taskCount, resourceCount)
	}
}

func TestCharacterStudioGenerateQuoteFailureIsRepairable(t *testing.T) {
	setupCharacterStudioGenerateCatalog(t)
	s, db, _, _ := creationTestService(t)
	seedCharacterStudioGenerateImageModel(t, s, db)
	// 目录仍列出该模型与规格档，但价格档计费方式与图片能力不兼容时，报价失败必须可让模型修正并带原因。
	if err := db.Model(&model.ChannelModelPriceTier{}).Where("id = ?", "agent-image-1k-high").Update("billing_mode", "per_second").Error; err != nil {
		t.Fatal(err)
	}
	s.invalidateRouteCatalog()
	call := characterStudioGenerateCall(t, "quote-fail", characterStudioGenerateBaseArgs(map[string]any{"quality": "high", "imageResolution": "1k"}))
	_, err := cloudAgentPreviewCharacterStudioGenerate(s.repo, "user", nil, call, s)
	assertCharacterStudioArgumentError(t, "quote failure", err, "报价失败")
}

func TestCharacterStudioGenerateApprovalGuardAndExecution(t *testing.T) {
	setupCharacterStudioGenerateCatalog(t)
	s, db, _, _ := creationTestService(t)
	seedCharacterStudioGenerateImageModel(t, s, db)
	call := characterStudioGenerateCall(t, "gen-call-1", characterStudioGenerateBaseArgs(nil))
	countTasks := func() int64 {
		var count int64
		db.Model(&model.Task{}).Count(&count)
		return count
	}
	countResources := func() int64 {
		var count int64
		db.Model(&model.Resource{}).Where("user_id = ?", "user").Count(&count)
		return count
	}
	// 审批守卫：无状态、未批准、read_only、或调用载荷不一致都必须拒绝且不产生任何副作用。
	for name, state := range map[string]*cloudAgentRuntime{
		"nil state":   nil,
		"no approval": {RuntimeRunID: "run-1", Request: CloudAgentRequest{PermissionMode: "auto"}},
		"pending": {RuntimeRunID: "run-1", Request: CloudAgentRequest{PermissionMode: "auto"}, Approval: &cloudAgentApproval{
			ID: "a", Decision: "", Call: call, CallHash: cloudAgentApprovalCallHash(call),
		}},
		"read only": approvedCharacterStudioGenerateState("run-1", call, "read_only"),
		"hash mismatch": {RuntimeRunID: "run-1", Request: CloudAgentRequest{PermissionMode: "auto"}, Approval: &cloudAgentApproval{
			ID: "a", Decision: "approve", Call: call, CallHash: "tampered",
		}},
		"decision rejected": {RuntimeRunID: "run-1", Request: CloudAgentRequest{PermissionMode: "auto"}, Approval: &cloudAgentApproval{
			ID: "a", Decision: "reject", Call: call, CallHash: cloudAgentApprovalCallHash(call),
		}},
	} {
		if _, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", state, call, s); err == nil {
			t.Fatalf("%s accepted", name)
		} else {
			var appErr *AppError
			if !errors.As(err, &appErr) || appErr.Status != 403 {
				t.Fatalf("%s error = %v, want 403 Forbidden", name, err)
			}
		}
	}
	// 载荷被篡改（同 call ID 不同参数）也必须拒绝。
	tamperedArgs := characterStudioGenerateBaseArgs(map[string]any{"count": 4})
	tamperedCall := characterStudioGenerateCall(t, "gen-call-1", tamperedArgs)
	if _, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", approvedCharacterStudioGenerateState("run-1", call, "auto"), tamperedCall, s); err == nil {
		t.Fatal("tampered call arguments accepted under another approval")
	}
	if countTasks() != 0 || countResources() != 0 {
		t.Fatalf("guarded calls created side effects: tasks=%d resources=%d", countTasks(), countResources())
	}

	state := approvedCharacterStudioGenerateState("run-1", call, "auto")
	result, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", state, call, s)
	if err != nil {
		t.Fatal(err)
	}
	payload, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("result type = %T", result)
	}
	taskID := stringValue(payload["taskId"])
	if taskID == "" || payload["status"] != "queued" || payload["model"] != "Sunburst" || payload["count"] != 1 || payload["referenceCount"] != 2 {
		t.Fatalf("result = %+v", payload)
	}
	selection, _ := payload["modelSelection"].(map[string]any)
	if selection["logicalModelId"] != "agent-sunburst" {
		t.Fatalf("modelSelection = %+v", selection)
	}
	params := payload["parameters"].(map[string]any)
	if params["size"] != "1:1" || params["count"] != 1 || len(params) != 2 {
		t.Fatalf("parameters = %+v", params)
	}
	if payload["estimatedCredits"] != "0.0001" {
		t.Fatalf("estimatedCredits = %v", payload["estimatedCredits"])
	}
	quote := payload["quote"].(map[string]any)
	if quote["amountMicrocredits"] != int64(100) || quote["credits"] != "0.0001" || quote["billingMode"] != "fixed_request" || quote["estimated"] != false {
		t.Fatalf("quote = %+v", quote)
	}
	guidance := stringValue(payload["guidance"])
	for _, want := range []string{"character_studio_task_get(taskId)", "character_studio_send", "不会自动保存为人物角色或发送画布/短剧"} {
		if !strings.Contains(guidance, want) {
			t.Fatalf("guidance missing %q: %s", want, guidance)
		}
	}
	refs := payload["referenceResources"].([]characterStudioGenerateReference)
	if len(refs) != 2 || refs[0].Order != 1 || refs[0].Lib != "portraits" || refs[0].AssetID != "f71f" || refs[0].Name != "短发 · 正脸" || refs[0].ResourceID == "" || refs[1].Lib != "costumes" || refs[1].AssetID != "SPR-0001" || refs[1].ResourceID == "" || refs[0].ResourceID == refs[1].ResourceID {
		t.Fatalf("referenceResources = %+v", refs)
	}
	// 已创建 1 个真实 image 任务，引用与提示词按服务端重算结果落库。
	var task model.Task
	if err := db.First(&task, "id = ?", taskID).Error; err != nil {
		t.Fatal(err)
	}
	expectedRequestID := "character-studio-gen:" + hex.EncodeToString(func() []byte { sum := sha256.Sum256([]byte("run-1:gen-call-1")); return sum[:16] }())
	if task.RequestID != expectedRequestID || len(task.RequestID) > 96 || !strings.HasPrefix(task.RequestID, "character-studio-gen:") {
		t.Fatalf("task RequestID = %q, want %q", task.RequestID, expectedRequestID)
	}
	if task.UserID != "user" || task.Type != "canvas_image" || task.WorkbenchKind != "image" || task.Operation != "image" || task.LogicalModelID != "agent-sunburst" || task.ProjectID != "" {
		t.Fatalf("task fields = %+v", task)
	}
	if task.Prompt != payload["prompt"] || !strings.Contains(task.Prompt, "参考图说明：图1为人物形象参考") || task.TraceID != "run-1" {
		t.Fatalf("task prompt/trace = %q / %q", task.Prompt, task.TraceID)
	}
	var input struct {
		Mode            string `json:"mode"`
		Prompt          string `json:"prompt"`
		Config          map[string]any
		Metadata        map[string]any `json:"metadata"`
		ReferenceImages []struct {
			ResourceID string `json:"resourceId"`
			Role       string `json:"role"`
		} `json:"referenceImages"`
	}
	if err := json.Unmarshal([]byte(task.InputJSON), &input); err != nil {
		t.Fatal(err)
	}
	if input.Mode != "image" || input.Prompt != task.Prompt || len(input.ReferenceImages) != 2 || input.ReferenceImages[0].ResourceID != refs[0].ResourceID || input.ReferenceImages[1].ResourceID != refs[1].ResourceID || input.ReferenceImages[0].Role != "reference" {
		t.Fatalf("task input = %+v", input)
	}
	workbenchSnapshot, _ := input.Metadata["workbench"].(map[string]any)
	if workbenchSnapshot["kind"] != "image" {
		t.Fatalf("workbench metadata = %+v", workbenchSnapshot)
	}
	refsSnapshot := workbenchSnapshot["references"].([]any)
	if len(refsSnapshot) != 2 {
		t.Fatalf("workbench references = %+v", refsSnapshot)
	}
	// 参考图上传为本人资源：2 张，Mime 由真实字节探测，上传身份确定。
	var resources []model.Resource
	if err := db.Where("user_id = ?", "user").Order("created_at asc, id asc").Find(&resources).Error; err != nil {
		t.Fatal(err)
	}
	if len(resources) != 2 {
		t.Fatalf("uploaded resources = %d, want 2", len(resources))
	}
	expectedKeys := map[string]bool{}
	for _, identity := range []string{"character-studio:app-test-1:portraits:f71f:0", "character-studio:app-test-1:costumes:SPR-0001:0"} {
		sum := sha256.Sum256([]byte(identity))
		expectedKeys[hex.EncodeToString(sum[:])] = true
	}
	resourceByID := map[string]model.Resource{}
	for _, resource := range resources {
		if resource.Kind != "image" || resource.Status != model.ResourceStatusReady || resource.MimeType != "image/png" || resource.UploadKey == nil || !expectedKeys[*resource.UploadKey] {
			t.Fatalf("uploaded resource = %+v", resource)
		}
		resourceByID[resource.ID] = resource
	}
	if _, ok := resourceByID[refs[0].ResourceID]; !ok {
		t.Fatalf("reference resource %s not persisted: %+v", refs[0].ResourceID, resources)
	}
	if _, ok := resourceByID[refs[1].ResourceID]; !ok {
		t.Fatalf("reference resource %s not persisted", refs[1].ResourceID)
	}
	if task.BillingOrderID == "" {
		t.Fatal("task has no billing order")
	}
	var order model.BillingOrder
	if err := db.First(&order, "id = ?", task.BillingOrderID).Error; err != nil {
		t.Fatal(err)
	}
	if order.UserID != "user" || order.AmountMicrocredits != 100 {
		t.Fatalf("billing order = %+v", order)
	}
	// 幂等：同一 run+call 重放返回同一 taskId，不新增任务/资源/订单。
	var orderCountBefore int64
	db.Model(&model.BillingOrder{}).Count(&orderCountBefore)
	replay, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", state, call, s)
	if err != nil {
		t.Fatal(err)
	}
	replayPayload := replay.(map[string]any)
	if stringValue(replayPayload["taskId"]) != taskID {
		t.Fatalf("replay taskId = %v, want %s", replayPayload["taskId"], taskID)
	}
	replayRefs := replayPayload["referenceResources"].([]characterStudioGenerateReference)
	if len(replayRefs) != 2 || replayRefs[0].ResourceID != refs[0].ResourceID || replayRefs[1].ResourceID != refs[1].ResourceID {
		t.Fatalf("replay referenceResources = %+v", replayRefs)
	}
	if countTasks() != 1 || countResources() != 2 {
		t.Fatalf("replay created side effects: tasks=%d resources=%d", countTasks(), countResources())
	}
	var orderCountAfter int64
	db.Model(&model.BillingOrder{}).Count(&orderCountAfter)
	if orderCountAfter != orderCountBefore {
		t.Fatalf("replay created billing orders: %d -> %d", orderCountBefore, orderCountAfter)
	}
	// 不同 callId 会得到不同的幂等键并提交新任务，但确定性上传身份复用同一批资源。
	secondCall := characterStudioGenerateCall(t, "gen-call-2", characterStudioGenerateBaseArgs(nil))
	secondState := approvedCharacterStudioGenerateState("run-1", secondCall, "auto")
	secondResult, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", secondState, secondCall, s)
	if err != nil {
		t.Fatal(err)
	}
	secondPayload := secondResult.(map[string]any)
	if stringValue(secondPayload["taskId"]) == taskID || countTasks() != 2 || countResources() != 2 {
		t.Fatalf("second call result = %v tasks=%d resources=%d", secondPayload["taskId"], countTasks(), countResources())
	}
	// 渠道模型选择（channelId+channelModelKey）同样可用：按渠道型号提交，不退化为逻辑模型。
	channelCall := characterStudioGenerateCall(t, "gen-call-channel", map[string]any{
		"modelSelection": map[string]any{"channelId": "agent-image-channel", "channelModelKey": "gpt-image-2.5-sunburst"},
		"slots":          []any{map[string]any{"lib": "portraits", "assetId": "f71f"}},
	})
	channelState := approvedCharacterStudioGenerateState("run-1", channelCall, "auto")
	channelResult, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", channelState, channelCall, s)
	if err != nil {
		t.Fatalf("channel model generate failed: %v", err)
	}
	channelPayload := channelResult.(map[string]any)
	channelSelection, _ := channelPayload["modelSelection"].(map[string]any)
	if channelPayload["model"] != "Sunburst" || channelSelection["channelId"] != "agent-image-channel" || channelSelection["channelModelKey"] != "gpt-image-2.5-sunburst" || channelPayload["referenceCount"] != 1 || countTasks() != 3 || countResources() != 2 {
		t.Fatalf("channel generate payload = %+v tasks=%d resources=%d", channelPayload, countTasks(), countResources())
	}
	var channelTask model.Task
	if err := db.First(&channelTask, "id = ?", stringValue(channelPayload["taskId"])).Error; err != nil {
		t.Fatal(err)
	}
	var channelInput struct {
		Config map[string]any `json:"config"`
	}
	if err := json.Unmarshal([]byte(channelTask.InputJSON), &channelInput); err != nil {
		t.Fatal(err)
	}
	if channelTask.LogicalModelID != "" || channelInput.Config["channelId"] != "agent-image-channel" || channelInput.Config["model"] != "gpt-image-2.5-sunburst" {
		t.Fatalf("channel task = %+v config=%+v", channelTask, channelInput.Config)
	}
	// 任务创建被拒（积分不足）时透传错误且不新增任务。
	if err := db.Model(&model.CreditAccount{}).Where("user_id = ?", "user").Update("available_microcredits", 0).Error; err != nil {
		t.Fatal(err)
	}
	rejectedCall := characterStudioGenerateCall(t, "gen-call-3", characterStudioGenerateBaseArgs(nil))
	rejectedState := approvedCharacterStudioGenerateState("run-1", rejectedCall, "auto")
	tasksBeforeReject := countTasks()
	if _, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", rejectedState, rejectedCall, s); err == nil {
		t.Fatal("generate accepted when credit account cannot reserve")
	}
	if countTasks() != tasksBeforeReject {
		t.Fatalf("rejected task still created a row: %d -> %d", tasksBeforeReject, countTasks())
	}
	// 幂等重放先查已有任务：即使模型之后被停用、目录无法重算，也返回已有 taskId 而不重复提交。
	if err := db.Model(&model.LogicalModel{}).Where("id = ?", "agent-sunburst").Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	s.invalidateRouteCatalog()
	fallback, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", state, call, s)
	if err != nil {
		t.Fatalf("idempotent replay after model disabled failed: %v", err)
	}
	if fallbackPayload := fallback.(map[string]any); stringValue(fallbackPayload["taskId"]) != taskID || countTasks() != tasksBeforeReject {
		t.Fatalf("fallback replay = %+v tasks=%d", fallbackPayload, countTasks())
	}
}

func TestCharacterStudioGenerateUploadFailureDoesNotCreateTask(t *testing.T) {
	base := setupCharacterStudioGenerateCatalog(t)
	s, db, _, _ := creationTestService(t)
	seedCharacterStudioGenerateImageModel(t, s, db)
	call := characterStudioGenerateCall(t, "upload-fail", characterStudioGenerateBaseArgs(nil))
	state := approvedCharacterStudioGenerateState("run-upload", call, "auto")
	// 参考图文件缺失：读取失败即返回清晰错误，不创建任务/资源/订单。
	missing := filepath.Join(base, "assets", "r", "m", "f71f.webp")
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}
	_, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", state, call, s)
	if err == nil || !strings.Contains(err.Error(), "读取图1 参考图失败") {
		t.Fatalf("missing asset error = %v", err)
	}
	var taskCount, resourceCount, orderCount int64
	db.Model(&model.Task{}).Count(&taskCount)
	db.Model(&model.Resource{}).Count(&resourceCount)
	db.Model(&model.BillingOrder{}).Count(&orderCount)
	if taskCount != 0 || resourceCount != 0 || orderCount != 0 {
		t.Fatalf("upload failure side effects: tasks=%d resources=%d orders=%d", taskCount, resourceCount, orderCount)
	}
	// 非图片字节：上传后不是 image，拒绝且不建任务。
	if err := os.WriteFile(missing, []byte("this is not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", state, call, s); err == nil || !strings.Contains(err.Error(), "不是有效图片") && !strings.Contains(err.Error(), "上传图1 参考图失败") {
		t.Fatalf("non-image upload error = %v", err)
	}
	var orderCount2 int64
	db.Model(&model.Task{}).Count(&taskCount)
	db.Model(&model.BillingOrder{}).Count(&orderCount2)
	if taskCount != 0 || orderCount2 != 0 {
		t.Fatalf("non-image upload created task/order: tasks=%d orders=%d", taskCount, orderCount2)
	}
}

func TestCharacterStudioGenerateExternalReferenceAndRecipeFlow(t *testing.T) {
	setupCharacterStudioGenerateCatalog(t)
	s, db, _, _ := creationTestService(t)
	seedCharacterStudioGenerateImageModel(t, s, db)
	if err := db.Create(&model.Resource{ID: "ext-ready", UserID: "user", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png", Size: 123, Width: 100, Height: 100}).Error; err != nil {
		t.Fatal(err)
	}
	// 外部参考 + 目录参考：外部直接复用，不重复上传；仅目录参考上传为资源。
	externalArgs := map[string]any{
		"modelSelection": map[string]any{"logicalModelId": "agent-sunburst"},
		"slots": []any{
			map[string]any{"lib": "external", "assetId": "ext-ready"},
			map[string]any{"lib": "portraits", "assetId": "f71f"},
		},
	}
	call := characterStudioGenerateCall(t, "external-gen", externalArgs)
	preview, err := cloudAgentPreviewCharacterStudioGenerate(s.repo, "user", nil, call, s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(preview.Items[0].Summary, "图1 人物：画布图片") || !strings.Contains(preview.Items[1].Summary, "图2 人物：短发 · 正脸") {
		t.Fatalf("external preview items = %+v", preview.Items)
	}
	state := approvedCharacterStudioGenerateState("run-ext", call, "auto")
	result, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", state, call, s)
	if err != nil {
		t.Fatal(err)
	}
	payload := result.(map[string]any)
	refs := payload["referenceResources"].([]characterStudioGenerateReference)
	if len(refs) != 2 || refs[0].Lib != "external" || refs[0].AssetID != "ext-ready" || refs[0].ResourceID != "ext-ready" || refs[1].Lib != "portraits" || refs[1].ResourceID == "" || refs[1].ResourceID == "ext-ready" {
		t.Fatalf("external referenceResources = %+v", refs)
	}
	var uploaded int64
	db.Model(&model.Resource{}).Where("user_id = ? AND id <> ?", "user", "ext-ready").Count(&uploaded)
	if uploaded != 1 {
		t.Fatalf("uploaded resources = %d, want only 1 directory reference", uploaded)
	}
	var task model.Task
	if err := db.First(&task, "id = ?", stringValue(payload["taskId"])).Error; err != nil {
		t.Fatal(err)
	}
	var input struct {
		ReferenceImages []struct {
			ResourceID string `json:"resourceId"`
		} `json:"referenceImages"`
	}
	if err := json.Unmarshal([]byte(task.InputJSON), &input); err != nil {
		t.Fatal(err)
	}
	if len(input.ReferenceImages) != 2 || input.ReferenceImages[0].ResourceID != "ext-ready" || input.ReferenceImages[1].ResourceID != refs[1].ResourceID {
		t.Fatalf("task references = %+v", input.ReferenceImages)
	}

	// 方案流程：prefill 保存的 recipe，generate 用 recipeId 载入并重算提示词。
	prefillArgs := decodedPrefillArgs(map[string]any{"styleId": "studio", "ratio": "3:4", "count": 2})
	policy, err := s.RuntimePolicy()
	if err != nil {
		t.Fatal(err)
	}
	prefillResult, err := applyCloudAgentCharacterStudioPrefill(s.repo, "user", "", characterStudioPrefillCall(t, prefillArgs), policy)
	if err != nil {
		t.Fatal(err)
	}
	prefillSummary := prefillResult.(map[string]any)
	recipeID := stringValue(prefillSummary["recipeId"])
	recipeCall := characterStudioGenerateCall(t, "recipe-gen", map[string]any{
		"modelSelection": map[string]any{"logicalModelId": "agent-sunburst"}, "recipeId": recipeID,
	})
	recipePreview, err := cloudAgentPreviewCharacterStudioGenerate(s.repo, "user", nil, recipeCall, s)
	if err != nil {
		t.Fatal(err)
	}
	recipeState := approvedCharacterStudioGenerateState("run-recipe", recipeCall, "auto")
	recipeResult, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", recipeState, recipeCall, s)
	if err != nil {
		t.Fatal(err)
	}
	recipePayload := recipeResult.(map[string]any)
	if recipePayload["prompt"] != prefillSummary["finalPrompt"] || recipePayload["referenceCount"] != 5 || recipePayload["count"] != 2 {
		t.Fatalf("recipe generate payload = %+v", recipePayload)
	}
	recipeParams := recipePayload["parameters"].(map[string]any)
	if recipeParams["size"] != "3:4" || recipeParams["count"] != 2 {
		t.Fatalf("recipe parameters = %+v", recipeParams)
	}
	if len(recipePreview.Items) != 7 {
		t.Fatalf("recipe preview items = %d, want 5 refs + prompt + model", len(recipePreview.Items))
	}
	// 方案含 18+ 参考：即使方案已保存，generate 仍需用户本轮确认 adultConfirmed。
	adultRecipeJSON := `{"schema":"huabu.character-studio-recipe/1","slots":[{"uid":"outfit:costumes:SPR-0002:0","slot":"outfit","lib":"costumes","assetId":"SPR-0002","variant":"single","angle":0,"name":"成人羽绒服","thumbUrl":"/yizi/assets/c/t/SPR-0002.webp","detailUrl":"/yizi/assets/c/i/SPR-0002.webp","imageUrl":"/yizi/assets/c/i/SPR-0002.webp","adult":true}],"styleId":null,"shotId":null,"language":"zh","customPrompt":"","negative":"","ratio":"1:1","count":1,"finalPrompt":"x","promptEdited":false}`
	adultRecipe, err := s.CreateCharacterStudioRecipe(&model.User{ID: "user"}, "含18+方案", adultRecipeJSON)
	if err != nil {
		t.Fatal(err)
	}
	adultCall := characterStudioGenerateCall(t, "recipe-adult", map[string]any{"modelSelection": map[string]any{"logicalModelId": "agent-sunburst"}, "recipeId": adultRecipe.ID})
	_, adultErr := cloudAgentPreviewCharacterStudioGenerate(s.repo, "user", nil, adultCall, s)
	assertCharacterStudioArgumentError(t, "adult recipe unconfirmed", adultErr, "18+", "adultConfirmed=true")
	adultCall = characterStudioGenerateCall(t, "recipe-adult-ok", map[string]any{"modelSelection": map[string]any{"logicalModelId": "agent-sunburst"}, "recipeId": adultRecipe.ID, "adultConfirmed": true})
	if _, err := cloudAgentPreviewCharacterStudioGenerate(s.repo, "user", nil, adultCall, s); err != nil {
		t.Fatalf("confirmed adult recipe rejected: %v", err)
	}
	// 外部参考方案：finalPrompt 由服务端重算，不信任 recipe.finalPrompt。
	externalRecipeJSON := `{"schema":"huabu.character-studio-recipe/1","slots":[{"uid":"external:ext-ready","slot":"person","lib":"external","assetId":"ext-ready","variant":"single","angle":0,"name":"画布带入","thumbUrl":"/api/resources/ext-ready/file?variant=thumbnail","detailUrl":"/api/resources/ext-ready/file","imageUrl":"/api/resources/ext-ready/file","adult":false}],"styleId":null,"shotId":null,"language":"zh","customPrompt":"","negative":"","ratio":"1:1","count":1,"finalPrompt":"伪造提示词","promptEdited":true}`
	externalRecipe, err := s.CreateCharacterStudioRecipe(&model.User{ID: "user"}, "外部参考方案", externalRecipeJSON)
	if err != nil {
		t.Fatal(err)
	}
	extRecipeCall := characterStudioGenerateCall(t, "recipe-external", map[string]any{"modelSelection": map[string]any{"logicalModelId": "agent-sunburst"}, "recipeId": externalRecipe.ID})
	extRecipePreview, err := cloudAgentPreviewCharacterStudioGenerate(s.repo, "user", nil, extRecipeCall, s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(extRecipePreview.Description, "伪造提示词") {
		t.Fatalf("saved finalPrompt leaked into preview: %+v", extRecipePreview)
	}
	extRecipeState := approvedCharacterStudioGenerateState("run-recipe-ext", extRecipeCall, "auto")
	extRecipeResult, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", extRecipeState, extRecipeCall, s)
	if err != nil {
		t.Fatal(err)
	}
	extRecipePayload := extRecipeResult.(map[string]any)
	if strings.Contains(stringValue(extRecipePayload["prompt"]), "伪造提示词") || !strings.Contains(stringValue(extRecipePayload["prompt"]), "图1为人物形象参考") {
		t.Fatalf("external recipe prompt not recomputed: %q", extRecipePayload["prompt"])
	}
	extRefs := extRecipePayload["referenceResources"].([]characterStudioGenerateReference)
	if len(extRefs) != 1 || extRefs[0].Lib != "external" || extRefs[0].ResourceID != "ext-ready" || extRefs[0].Name != "画布带入" {
		t.Fatalf("external recipe refs = %+v", extRefs)
	}
}

func TestCharacterStudioGeneratePromptPreviewChunksAndItemCap(t *testing.T) {
	prompt := strings.Repeat("甲", 179) + strings.Repeat("乙", 1800)
	details := characterStudioGeneratePromptDetails(prompt)
	if len(details) > 10 {
		t.Fatalf("prompt details = %d, want <= 10", len(details))
	}
	for index, detail := range details {
		if len([]rune(detail)) > 180 {
			t.Fatalf("detail %d exceeds 180 runes: %d", index, len([]rune(detail)))
		}
	}
	if !strings.Contains(details[len(details)-1], "完整提示词共 1979 字") {
		t.Fatalf("long prompt last detail = %q", details[len(details)-1])
	}
	if len(characterStudioGeneratePromptDetails("")) != 1 || characterStudioGeneratePromptDetails("")[0] != "（空提示词）" {
		t.Fatal("empty prompt placeholder mismatch")
	}
	// 构造 12 张参考的预览，items 仍不得超过 12，且每条 detail 不超过 180 字。
	slots := make([]characterstudio.DraftSlot, 0, 12)
	refs := make([]characterstudio.SelectedReference, 0, 12)
	for index := 0; index < 12; index++ {
		slots = append(slots, characterstudio.DraftSlot{Order: index + 1, Slot: characterstudio.SlotDetail, SlotLabel: "人物造型补充", Lib: "expressions", AssetID: "asset-id", Variant: "single", Name: strings.Repeat("名", 200), Adult: index == 0})
		refs = append(refs, characterstudio.SelectedReference{Lib: "expressions", AssetID: "asset-id", Slot: characterstudio.SlotDetail})
	}
	plan := &characterStudioGeneratePlan{
		ModelName: strings.Repeat("模", 300),
		Draft: &characterstudio.DraftResult{
			Slots: slots, FinalPrompt: strings.Repeat("文", 2500),
			Recipe: characterstudio.Recipe{Slots: refs, Count: 2, Ratio: "3:4", Quality: "high", ImageResolution: "2k"},
		},
		Quote:   &LogicalModelQuote{AmountMicrocredits: 1500000, BillingMode: "fixed_request", Quantity: 2},
		Credits: "1.5",
	}
	preview := characterStudioGeneratePreview(plan)
	if len(preview.Items) != 12 {
		t.Fatalf("12-reference preview items = %d, want 12", len(preview.Items))
	}
	if !strings.Contains(preview.Items[10].Summary, "最终提示词") || !strings.Contains(preview.Items[11].Summary, "模型：") || !strings.Contains(preview.Items[11].Summary, "2 张") || !strings.Contains(preview.Items[11].Summary, "预计 1.5 积分") {
		t.Fatalf("capped preview tail = %+v / %+v", preview.Items[10], preview.Items[11])
	}
	if len(preview.Items[9].Details) == 0 || len(preview.Items[9].Details) > 6 || !strings.Contains(preview.Items[9].Summary, "其余 3 张参考") {
		t.Fatalf("rest references item = %+v", preview.Items[9])
	}
	for index, item := range preview.Items {
		for _, detail := range item.Details {
			if len([]rune(detail)) > 180 {
				t.Fatalf("item %d detail exceeds 180 runes: %d", index, len([]rune(detail)))
			}
		}
	}
	if runes := len([]rune(preview.Description)); runes > 500 {
		t.Fatalf("description exceeds 500 runes: %d", runes)
	}
	// 目录外部参考的文件名生成不含路径分隔符且不超过 120 字符。
	name := characterStudioGenerateReferenceFileName(characterstudio.SelectedReference{Lib: "ghil:hanfu", ImageURL: "/yizi/assets/ghil/图 片?.webp"}, 3)
	if strings.ContainsAny(name, "/\\") || len([]rune(name)) > 120 || !strings.HasPrefix(name, "character-studio-ghil_hanfu-3-") {
		t.Fatalf("reference filename = %q", name)
	}
}

func TestCharacterStudioTaskGetOutputsOwnershipAndGuidance(t *testing.T) {
	setupCharacterStudioGenerateCatalog(t)
	s, db, _, _ := creationTestService(t)
	seedCharacterStudioGenerateImageModel(t, s, db)
	call := characterStudioGenerateCall(t, "task-get-gen", characterStudioGenerateBaseArgs(nil))
	state := approvedCharacterStudioGenerateState("run-task-get", call, "auto")
	result, err := cloudAgentHandleCharacterStudioGenerate(s.repo, "user", state, call, s)
	if err != nil {
		t.Fatal(err)
	}
	taskID := stringValue(result.(map[string]any)["taskId"])
	// 为结果准备用户资源（用于补全尺寸/MIME/大小）与另一资源。
	for _, record := range []any{
		&model.Resource{ID: "out-1", UserID: "user", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png", Width: 512, Height: 768, Size: 4321},
		&model.Resource{ID: "out-2", UserID: "user", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/webp", Width: 256, Height: 256, Size: 999},
	} {
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	resultJSON := `{"images":[{"resourceId":"out-1","url":"https://internal.example/secret-token/out.png","width":100,"height":100,"mimeType":"image/png"},{"storageKey":"resource:out-2","mimeType":"image/webp","width":256,"height":256,"bytes":999}],"unused":"x"}`
	if err := db.Model(&model.Task{}).Where("id = ?", taskID).Updates(map[string]any{
		"status": model.TaskStatusSucceeded, "stage": "完成", "progress": 100, "result_json": resultJSON, "model": "gpt-image-2.5-sunburst",
	}).Error; err != nil {
		t.Fatal(err)
	}
	getCall := cloudAgentStoryboardCall(t, "character_studio_task_get", "get-1", map[string]any{"taskId": taskID})
	got, err := cloudAgentHandleCharacterStudioTaskGet(s.repo, "user", nil, getCall, s)
	if err != nil {
		t.Fatal(err)
	}
	payload := got.(map[string]any)
	if payload["taskId"] != taskID || payload["status"] != "succeeded" || payload["stage"] != "完成" || payload["progress"] != 100 || payload["model"] != "gpt-image-2.5-sunburst" {
		t.Fatalf("task_get payload = %+v", payload)
	}
	if !strings.Contains(stringValue(payload["prompt"]), "参考图说明") {
		t.Fatalf("task_get prompt = %q", payload["prompt"])
	}
	for _, key := range []string{"taskStatus", "taskSubmitted", "submissionOutcome", "createdAt", "billing", "guidance"} {
		if _, ok := payload[key]; !ok {
			t.Fatalf("task_get missing key %s: %+v", key, payload)
		}
	}
	outputs, ok := payload["outputs"].([]map[string]any)
	if !ok || len(outputs) != 2 {
		t.Fatalf("task_get outputs = %#v", payload["outputs"])
	}
	if outputs[0]["index"] != 0 || outputs[0]["resourceId"] != "out-1" || outputs[0]["url"] != "/api/resources/out-1/file" || outputs[0]["width"] != 512 || outputs[0]["height"] != 768 || outputs[0]["mimeType"] != "image/png" || outputs[0]["bytes"] != int64(4321) {
		t.Fatalf("output[0] = %+v", outputs[0])
	}
	if outputs[1]["index"] != 1 || outputs[1]["resourceId"] != "out-2" || outputs[1]["url"] != "/api/resources/out-2/file" || outputs[1]["mimeType"] != "image/webp" || outputs[1]["bytes"] != int64(999) {
		t.Fatalf("output[1] = %+v", outputs[1])
	}
	guidance := stringValue(payload["guidance"])
	if !strings.Contains(guidance, "outputs[].resourceId") || !strings.Contains(guidance, "character_studio_send") {
		t.Fatalf("succeeded guidance = %s", guidance)
	}
	if strings.Contains(stringValue(payload["prompt"]), "secret-token") {
		t.Fatal("task_get leaked unrelated result field")
	}
	// 失败任务：返回安全错误信息与不自动重试指引，不暴露内网 URL/Token。
	if err := db.Model(&model.Task{}).Where("id = ?", taskID).Updates(map[string]any{
		"status": model.TaskStatusFailed, "error": "upstream timeout https://secret.internal/path token=abc", "result_json": "",
	}).Error; err != nil {
		t.Fatal(err)
	}
	failed, err := cloudAgentHandleCharacterStudioTaskGet(s.repo, "user", nil, getCall, s)
	if err != nil {
		t.Fatal(err)
	}
	failedPayload := failed.(map[string]any)
	if failedPayload["status"] != "failed" {
		t.Fatalf("failed status = %v", failedPayload["status"])
	}
	failedError := stringValue(failedPayload["error"])
	if failedError == "" || strings.Contains(failedError, "secret.internal") || strings.Contains(failedError, "token=") {
		t.Fatalf("failed task error = %q", failedError)
	}
	if failedOutputs, ok := failedPayload["outputs"].([]map[string]any); !ok || len(failedOutputs) != 0 {
		t.Fatalf("failed outputs = %#v", failedPayload["outputs"])
	}
	if !strings.Contains(stringValue(failedPayload["guidance"]), "不要自动重试") {
		t.Fatalf("failed guidance = %s", failedPayload["guidance"])
	}
	// pending 指引。
	if err := db.Model(&model.Task{}).Where("id = ?", taskID).Updates(map[string]any{"status": model.TaskStatusRunning, "stage": "生成中", "progress": 50}).Error; err != nil {
		t.Fatal(err)
	}
	pending, err := cloudAgentHandleCharacterStudioTaskGet(s.repo, "user", nil, getCall, s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stringValue(pending.(map[string]any)["guidance"]), "不要重复调用 character_studio_generate") {
		t.Fatalf("pending guidance = %s", pending.(map[string]any)["guidance"])
	}
	// 其它任务（非本前缀/无前缀）不能通过本工具读取。
	for _, other := range []*model.Task{
		{ID: "other-prefix", UserID: "user", RequestID: "other:1", Type: "canvas_image", Status: model.TaskStatusQueued},
		{ID: "empty-prefix", UserID: "user", RequestID: "", Type: "canvas_image", Status: model.TaskStatusQueued},
	} {
		if err := db.Create(other).Error; err != nil {
			t.Fatal(err)
		}
		prefixCall := cloudAgentStoryboardCall(t, "character_studio_task_get", "get-bad-"+other.ID, map[string]any{"taskId": other.ID})
		_, prefixErr := cloudAgentHandleCharacterStudioTaskGet(s.repo, "user", nil, prefixCall, s)
		assertCharacterStudioArgumentError(t, "task_get "+other.ID, prefixErr, "character_studio_generate")
	}
	missingCall := cloudAgentStoryboardCall(t, "character_studio_task_get", "get-bad-missing", map[string]any{"taskId": "missing-task"})
	_, missingErr := cloudAgentHandleCharacterStudioTaskGet(s.repo, "user", nil, missingCall, s)
	assertCharacterStudioArgumentError(t, "task_get missing", missingErr, "任务不存在或无权查看")
	// 跨用户：不能读取他人任务（即使任务属于本工具创建）。
	otherGet := cloudAgentStoryboardCall(t, "character_studio_task_get", "get-other", map[string]any{"taskId": taskID})
	if _, err := cloudAgentHandleCharacterStudioTaskGet(s.repo, "other", nil, otherGet, s); err == nil || !strings.Contains(err.Error(), "任务不存在或无权查看") {
		t.Fatalf("cross-user task_get error = %v", err)
	}
	// 参数校验。
	missing := cloudAgentCall{ID: "get-missing"}
	missing.Function.Name, missing.Function.Arguments = "character_studio_task_get", `{}`
	assertCharacterStudioArgumentError(t, "task_get missing taskId", func() error {
		_, err := cloudAgentHandleCharacterStudioTaskGet(s.repo, "user", nil, missing, s)
		return err
	}(), "taskId")
	unknown := cloudAgentCall{ID: "get-unknown"}
	unknown.Function.Name, unknown.Function.Arguments = "character_studio_task_get", `{"taskId":"x","extra":1}`
	if _, err := cloudAgentHandleCharacterStudioTaskGet(s.repo, "user", nil, unknown, s); err == nil {
		t.Fatal("task_get accepted unknown field")
	}
}

func TestCharacterStudioGenerateRuntimeApprovalPreviewUsesServiceQuote(t *testing.T) {
	setupCharacterStudioGenerateCatalog(t)
	s, db, _, _ := creationTestService(t)
	seedCharacterStudioGenerateImageModel(t, s, db)
	s.legacyCloudAgentRootTask = false
	req := unboundAgentTestRequest("cs-gen-runtime")
	req.PermissionMode = "auto"
	run, err := s.CreateCloudAgentRun("user", req, "")
	if err != nil {
		t.Fatal(err)
	}
	execution, state := agentInterjectionState(t, s, run.ID)
	call := characterStudioGenerateCall(t, "runtime-gen-1", characterStudioGenerateBaseArgs(nil))
	state.Calls, state.CallIndex, state.Approval, state.ActiveTaskID = []cloudAgentCall{call}, 0, nil, ""
	state.Step++
	if err := s.repo.MutateCloudAgent("user", execution.ID, execution.Revision, func(current *model.CloudAgentExecution, _ *repository.Repository) error {
		current.Status = "running"
		return cloudAgentSave(current, &state)
	}); err != nil {
		t.Fatal(err)
	}
	execution, state = agentInterjectionState(t, s, execution.ID)
	if err := s.advanceCloudAgentTool(execution, &state); err != nil {
		t.Fatal(err)
	}
	execution, state = agentInterjectionState(t, s, execution.ID)
	if execution.Status != "waiting_approval" || state.Approval == nil || state.Approval.Decision != "" {
		t.Fatalf("runtime did not request approval: status=%s approval=%+v", execution.Status, state.Approval)
	}
	preview := state.Approval.Preview
	if preview.Kind != "character_studio_generation" || preview.Title != "确认生成人物角色图" || !strings.Contains(preview.Description, "Sunburst") || !strings.Contains(preview.Description, "预计") || !strings.Contains(preview.Description, "积分") {
		t.Fatalf("runtime PagePreview did not quote/describe model: %+v", preview)
	}
	var taskCount, resourceCount int64
	db.Model(&model.Task{}).Where("request_id LIKE ? OR workbench_kind = ?", "character-studio-gen:%", "image").Count(&taskCount)
	db.Model(&model.Resource{}).Where("user_id = ?", "user").Count(&resourceCount)
	if taskCount != 0 || resourceCount != 0 {
		t.Fatalf("approval preview created generation side effects: tasks=%d resources=%d", taskCount, resourceCount)
	}
}
