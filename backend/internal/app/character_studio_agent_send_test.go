package app

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"gorm.io/gorm"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

func characterStudioSendCall(t *testing.T, id string, args map[string]any) cloudAgentCall {
	t.Helper()
	return cloudAgentStoryboardCall(t, "character_studio_send", id, args)
}

func characterStudioSendAssertArgumentError(t *testing.T, name string, err error, contains ...string) {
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

func assertCharacterStudioPreviewShape(t *testing.T, preview cloudAgentApprovalPreview, title string, descriptionContains ...string) {
	t.Helper()
	if preview.Title != title || len(preview.Items) == 0 || preview.Description == "" {
		t.Fatalf("preview = %+v", preview)
	}
	if utf8.RuneCountInString(preview.Description) > 500 {
		t.Fatalf("preview description exceeds 500 runes: %d", utf8.RuneCountInString(preview.Description))
	}
	for _, want := range append([]string{"不生成", "不扣费"}, descriptionContains...) {
		if !strings.Contains(preview.Description, want) {
			t.Fatalf("preview description missing %q: %s", want, preview.Description)
		}
	}
	for index, item := range preview.Items {
		if item.Operation != "character_studio_send" || item.Summary == "" || len(item.Details) == 0 {
			t.Fatalf("preview item %d = %+v", index, item)
		}
		for _, detail := range item.Details {
			if utf8.RuneCountInString(detail) > 180 {
				t.Fatalf("preview item %d detail exceeds 180 runes: %q", index, detail)
			}
		}
	}
}

func characterStudioSendSeedResources(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, record := range []any{
		&model.Resource{ID: "img-1", UserID: "user", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png", Width: 800, Height: 600, Size: 2048},
		&model.Resource{ID: "img-2", UserID: "user", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/webp", Width: 300, Height: 400, Size: 512},
		&model.Resource{ID: "img-pending", UserID: "user", Kind: "image", Status: model.ResourceStatusPending, MimeType: "image/png"},
		&model.Resource{ID: "img-text", UserID: "user", Kind: "text", Status: model.ResourceStatusReady, MimeType: "text/plain"},
		&model.Resource{ID: "img-other", UserID: "other", Kind: "image", Status: model.ResourceStatusReady, MimeType: "image/png"},
	} {
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func TestCharacterStudioSendCanvasPreviewApplyIdempotencyAndRecorder(t *testing.T) {
	s, db, _, _ := creationTestService(t)
	characterStudioSendSeedResources(t, db)
	policy, err := s.RuntimePolicy()
	if err != nil {
		t.Fatal(err)
	}
	existing := map[string]any{"id": "existing", "type": "image", "title": "已有图片", "position": map[string]any{"x": 0.0, "y": 0.0}, "width": 300.0, "height": 200.0, "metadata": map[string]any{}}
	rawDoc, _ := json.Marshal(map[string]any{"nodes": []any{existing}, "connections": []any{}})
	for _, record := range []any{
		&model.CanvasProject{ID: "canvas-1", UserID: "user", Title: "我的画布", PayloadJSON: string(rawDoc), Revision: 1},
		&model.CanvasProject{ID: "canvas-2", UserID: "user", Title: "另一个画布", PayloadJSON: `{"nodes":[],"connections":[]}`, Revision: 1},
		&model.CanvasProject{ID: "canvas-other", UserID: "other", Title: "他人画布", PayloadJSON: `{"nodes":[],"connections":[]}`, Revision: 1},
	} {
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	readNodes := func(canvasID string) []map[string]any {
		t.Helper()
		canvas, err := s.repo.CanvasProjectForUser("user", canvasID)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := creationDocument(canvas.PayloadJSON)
		if err != nil {
			t.Fatal(err)
		}
		return creationMaps(doc["nodes"])
	}
	args := map[string]any{"resourceId": "img-1", "target": "canvas", "canvasId": "canvas-1"}
	call := characterStudioSendCall(t, "send-canvas-1", args)
	// 预览：不写画布。
	preview, err := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", call)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Kind != "canvas_mutation" {
		t.Fatalf("canvas preview kind = %q", preview.Kind)
	}
	assertCharacterStudioPreviewShape(t, preview, "确认发送到画布", "我的画布", "不生成、不扣费")
	if preview.Items[0].Operation != "character_studio_send" || preview.Items[0].NodeType != "image" || !strings.Contains(preview.Items[0].Summary, "发送图片到画布《我的画布》") {
		t.Fatalf("canvas preview item = %+v", preview.Items[0])
	}
	if len(readNodes("canvas-1")) != 1 {
		t.Fatal("canvas preview wrote a node")
	}
	// run 画布与参数 canvasId：有 run 画布时可不传；不一致拒绝；无 run 画布时必填。
	if _, err := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "canvas-1", characterStudioSendCall(t, "p1", map[string]any{"resourceId": "img-1", "target": "canvas"})); err != nil {
		t.Fatalf("run canvas without canvasId rejected: %v", err)
	}
	_, mismatchErr := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "canvas-1", characterStudioSendCall(t, "p2", map[string]any{"resourceId": "img-1", "target": "canvas", "canvasId": "canvas-2"}))
	characterStudioSendAssertArgumentError(t, "canvas mismatch", mismatchErr, "不一致")
	_, missingCanvasErr := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", characterStudioSendCall(t, "p3", map[string]any{"resourceId": "img-1", "target": "canvas"}))
	characterStudioSendAssertArgumentError(t, "missing canvasId", missingCanvasErr, "canvasId")
	_, otherCanvasErr := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", characterStudioSendCall(t, "p4", map[string]any{"resourceId": "img-1", "target": "canvas", "canvasId": "canvas-other"}))
	characterStudioSendAssertArgumentError(t, "other canvas", otherCanvasErr, "画布不存在或无权访问")
	_, unknownCanvasErr := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", characterStudioSendCall(t, "p5", map[string]any{"resourceId": "img-1", "target": "canvas", "canvasId": "canvas-missing"}))
	characterStudioSendAssertArgumentError(t, "unknown canvas", unknownCanvasErr, "画布不存在或无权访问")

	// 执行：写入图片节点并登记画布撤销记录。
	var recorded []cloudAgentMutationInput
	recorder := func(repo *repository.Repository, input cloudAgentMutationInput) error {
		recorded = append(recorded, input)
		return cloudAgentMutationRecorderForRun("run-send")(repo, input)
	}
	applyCall := characterStudioSendCall(t, "send-canvas-apply", args)
	result, err := applyCloudAgentCharacterStudioSend(s.repo, "user", "", applyCall, policy, recorder)
	if err != nil {
		t.Fatal(err)
	}
	payload := result.(map[string]any)
	if payload["target"] != "canvas" || payload["canvasId"] != "canvas-1" || stringValue(payload["nodeId"]) == "" || payload["title"] != "人物角色图片" || stringValue(payload["snapshotHash"]) == "" {
		t.Fatalf("canvas send result = %+v", payload)
	}
	if _, exists := payload["alreadyExists"]; exists {
		t.Fatalf("first canvas send reported alreadyExists: %+v", payload)
	}
	nodes := readNodes("canvas-1")
	if len(nodes) != 2 {
		t.Fatalf("canvas nodes = %d, want 2", len(nodes))
	}
	var node map[string]any
	for _, candidate := range nodes {
		if stringValue(candidate["id"]) == stringValue(payload["nodeId"]) {
			node = candidate
		}
	}
	if node == nil {
		t.Fatalf("new node not found in canvas: %+v", nodes)
	}
	if node["type"] != "image" || node["title"] != "人物角色图片" {
		t.Fatalf("node = %+v", node)
	}
	if node["width"] != 360.0 || node["height"] != 270.0 {
		t.Fatalf("node size = %v x %v, want 360x270", node["width"], node["height"])
	}
	position := node["position"].(map[string]any)
	if position["x"].(float64) < 320 || position["y"].(float64) < 0 {
		t.Fatalf("node position overlaps existing node: %+v", position)
	}
	meta := node["metadata"].(map[string]any)
	for key, want := range map[string]any{
		"content": "/api/resources/img-1/file", "storageKey": "resource:img-1", "naturalWidth": 800.0, "naturalHeight": 600.0,
		"durationMs": 0.0, "bytes": 2048.0, "mimeType": "image/png", "status": "success", "source": "character-studio-send",
	} {
		if meta[key] != want {
			t.Fatalf("node metadata[%s] = %#v, want %#v (all=%+v)", key, meta[key], want, meta)
		}
	}
	if len(recorded) != 1 {
		t.Fatalf("recorder calls = %d, want 1", len(recorded))
	}
	mutation := recorded[0]
	if mutation.UserID != "user" || mutation.CanvasID != "canvas-1" || mutation.StepID != applyCall.ID || mutation.Operation != "character_studio_send" || mutation.BeforeJSON == "" || mutation.BeforeSnapshotHash == mutation.AfterSnapshotHash || mutation.AfterSnapshotHash != stringValue(payload["snapshotHash"]) || mutation.Preview == nil || mutation.Preview.Status != "applied" {
		t.Fatalf("recorded mutation = %+v", mutation)
	}
	var mutationRow model.CloudAgentCanvasMutation
	if err := db.First(&mutationRow, "run_id = ? OR operation = ?", "run-send", "character_studio_send").Error; err != nil {
		t.Fatalf("canvas mutation undo record missing: %v", err)
	}
	if mutationRow.RunID != "run-send" || mutationRow.Operation != "character_studio_send" || mutationRow.Status != "applied" || mutationRow.BeforeJSON == "" {
		t.Fatalf("undo record = %+v", mutationRow)
	}
	// 防重复：同图同标题已存在则返回已有节点，不新增节点也不登记新撤销。
	replayCall := characterStudioSendCall(t, "send-canvas-replay", args)
	replay, err := applyCloudAgentCharacterStudioSend(s.repo, "user", "canvas-1", replayCall, policy, recorder)
	if err != nil {
		t.Fatal(err)
	}
	replayPayload := replay.(map[string]any)
	if replayPayload["alreadyExists"] != true || stringValue(replayPayload["nodeId"]) != stringValue(payload["nodeId"]) || replayPayload["target"] != "canvas" {
		t.Fatalf("canvas replay = %+v", replayPayload)
	}
	if len(readNodes("canvas-1")) != 2 || len(recorded) != 1 {
		t.Fatalf("canvas replay duplicated node/undo: nodes=%d recorded=%d", len(readNodes("canvas-1")), len(recorded))
	}
	// 同名不同图或同图不同名允许再发一张。
	otherName := characterStudioSendCall(t, "send-canvas-title", map[string]any{"resourceId": "img-1", "target": "canvas", "canvasId": "canvas-1", "name": "  节点标题A  "})
	if _, err := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", otherName); err != nil {
		t.Fatal(err)
	}
	_, err = cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", characterStudioSendCall(t, "send-canvas-badname", map[string]any{"resourceId": "img-1", "target": "canvas", "canvasId": "canvas-1", "name": strings.Repeat("名", 121)}))
	characterStudioSendAssertArgumentError(t, "canvas node title too long", err, "120")
	longResult, err := applyCloudAgentCharacterStudioSend(s.repo, "user", "canvas-1", otherName, policy)
	if err != nil {
		t.Fatal(err)
	}
	longPayload := longResult.(map[string]any)
	if longPayload["title"] != "节点标题A" || longPayload["alreadyExists"] != nil || len(readNodes("canvas-1")) != 3 {
		t.Fatalf("second canvas node = %+v nodes=%d", longPayload, len(readNodes("canvas-1")))
	}
}

func TestCharacterStudioSendDramaPreviewApplyAndOwnership(t *testing.T) {
	s, db, _, _ := creationTestService(t)
	characterStudioSendSeedResources(t, db)
	for _, record := range []any{
		&model.Project{ID: "proj-1", UserID: "user", Name: "短剧甲", Type: "drama"},
		&model.Project{ID: "proj-other", UserID: "other", Name: "他人短剧", Type: "drama"},
		&model.DramaProduction{ProjectID: "proj-1", UserID: "user"},
		&model.DramaProduction{ProjectID: "proj-other", UserID: "other"},
		&model.DramaCast{ID: "cast-1", ProjectID: "proj-1", Kind: "character", Name: "女主"},
		&model.DramaCast{ID: "cast-prop", ProjectID: "proj-1", Kind: "prop", Name: "道具"},
		&model.DramaCast{ID: "cast-scene", ProjectID: "proj-1", Kind: "scene", Name: "场景"},
		&model.DramaCast{ID: "cast-child", ProjectID: "proj-1", Kind: "character", ParentID: "cast-1", Name: "子角色"},
		&model.DramaCast{ID: "cast-other", ProjectID: "proj-other", Kind: "character", Name: "他剧角色"},
	} {
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	args := map[string]any{"resourceId": "img-1", "target": "drama", "projectId": "proj-1", "castId": "cast-1"}
	call := characterStudioSendCall(t, "send-drama-1", args)
	preview, err := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", call)
	if err != nil {
		t.Fatal(err)
	}
	assertCharacterStudioPreviewShape(t, preview, "确认用于短剧角色", "短剧甲", "女主", "参考图", "不生成、不扣费")
	if preview.Items[0].TargetNodeID != "cast-1" || !strings.Contains(strings.Join(preview.Items[0].Details, "|"), "character") || !strings.Contains(strings.Join(preview.Items[0].Details, "|"), "只更新角色参考图") {
		t.Fatalf("drama preview item = %+v", preview.Items[0])
	}
	var takeCount int64
	db.Model(&model.DramaTake{}).Count(&takeCount)
	castBefore, _ := s.repo.DramaCast("proj-1", "cast-1")
	if takeCount != 0 || castBefore.ImageResourceID != "" || castBefore.Locked {
		t.Fatalf("drama preview wrote DB: takes=%d cast=%+v", takeCount, castBefore)
	}
	// restyleSegments=true 时预览说明会提示过期重做。
	restylePreview, err := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", characterStudioSendCall(t, "send-drama-preview-restyle", map[string]any{"resourceId": "img-1", "target": "drama", "projectId": "proj-1", "castId": "cast-1", "restyleSegments": true}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(restylePreview.Items[0].Details, "|"), "过期待重做") {
		t.Fatalf("restyle preview details = %+v", restylePreview.Items[0].Details)
	}
	policy, err := s.RuntimePolicy()
	if err != nil {
		t.Fatal(err)
	}
	result, err := applyCloudAgentCharacterStudioSend(s.repo, "user", "", call, policy)
	if err != nil {
		t.Fatal(err)
	}
	payload := result.(map[string]any)
	if payload["target"] != "drama" || payload["projectId"] != "proj-1" || payload["castId"] != "cast-1" || payload["resourceId"] != "img-1" || payload["affectedSegments"] != 0 || payload["unchanged"] != nil {
		t.Fatalf("drama send result = %+v", payload)
	}
	if !strings.Contains(stringValue(payload["summary"]), "短剧甲") || !strings.Contains(stringValue(payload["summary"]), "女主") {
		t.Fatalf("drama summary = %q", payload["summary"])
	}
	cast, err := s.repo.DramaCast("proj-1", "cast-1")
	if err != nil {
		t.Fatal(err)
	}
	if cast.ImageResourceID != "img-1" || cast.ImageStatus != model.DramaMediaReady || !cast.Locked || cast.ImageVersion != 1 {
		t.Fatalf("cast after send = %+v", cast)
	}
	var takes []model.DramaTake
	if err := db.Where("project_id = ? AND owner_id = ?", "proj-1", "cast-1").Find(&takes).Error; err != nil {
		t.Fatal(err)
	}
	if len(takes) != 1 || takes[0].ResourceID != "img-1" || takes[0].Kind != "cast" {
		t.Fatalf("drama takes = %+v", takes)
	}
	// 重复采用同一张图幂等：unchanged=true，不新增版本。
	replay, err := applyCloudAgentCharacterStudioSend(s.repo, "user", "", characterStudioSendCall(t, "send-drama-replay", args), policy)
	if err != nil {
		t.Fatal(err)
	}
	replayPayload := replay.(map[string]any)
	if replayPayload["unchanged"] != true || replayPayload["affectedSegments"] != 0 {
		t.Fatalf("drama replay = %+v", replayPayload)
	}
	var takeCountAfter int64
	db.Model(&model.DramaTake{}).Count(&takeCountAfter)
	if takeCountAfter != 1 {
		t.Fatalf("drama replay created a take: %d", takeCountAfter)
	}
	// 换图并 restyleSegments=true：允许更新，不返回 unchanged。
	second, err := applyCloudAgentCharacterStudioSend(s.repo, "user", "", characterStudioSendCall(t, "send-drama-2", map[string]any{"resourceId": "img-2", "target": "drama", "projectId": "proj-1", "castId": "cast-1", "restyleSegments": true}), policy)
	if err != nil {
		t.Fatal(err)
	}
	secondPayload := second.(map[string]any)
	if secondPayload["resourceId"] != "img-2" || secondPayload["unchanged"] != nil || secondPayload["affectedSegments"] != 0 {
		t.Fatalf("drama second send = %+v", secondPayload)
	}
	cast, _ = s.repo.DramaCast("proj-1", "cast-1")
	if cast.ImageResourceID != "img-2" || cast.ImageVersion != 2 {
		t.Fatalf("cast after second send = %+v", cast)
	}
	// 错误：非角色本体、他剧 cast、他人项目、缺失字段、越权资源。
	expectArg := func(name string, args map[string]any, contains ...string) {
		t.Helper()
		_, err := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", characterStudioSendCall(t, "drama-bad-"+name, args))
		characterStudioSendAssertArgumentError(t, name, err, contains...)
	}
	expectArg("prop cast", map[string]any{"resourceId": "img-1", "target": "drama", "projectId": "proj-1", "castId": "cast-prop"}, "角色")
	expectArg("scene cast", map[string]any{"resourceId": "img-1", "target": "drama", "projectId": "proj-1", "castId": "cast-scene"}, "角色")
	expectArg("child cast", map[string]any{"resourceId": "img-1", "target": "drama", "projectId": "proj-1", "castId": "cast-child"}, "本体设定")
	expectArg("foreign cast", map[string]any{"resourceId": "img-1", "target": "drama", "projectId": "proj-1", "castId": "cast-other"}, "短剧设定不存在")
	expectArg("missing cast", map[string]any{"resourceId": "img-1", "target": "drama", "projectId": "proj-1", "castId": "cast-missing"}, "短剧设定不存在")
	expectArg("missing projectId", map[string]any{"resourceId": "img-1", "target": "drama", "castId": "cast-1"}, "projectId")
	expectArg("missing castId", map[string]any{"resourceId": "img-1", "target": "drama", "projectId": "proj-1"}, "castId")
	for name, args := range map[string]map[string]any{
		"missing project": {"resourceId": "img-1", "target": "drama", "projectId": "proj-missing", "castId": "cast-1"},
		"other project":   {"resourceId": "img-1", "target": "drama", "projectId": "proj-other", "castId": "cast-other"},
	} {
		_, err := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", characterStudioSendCall(t, "drama-bad-"+name, args))
		if err == nil || !strings.Contains(err.Error(), "不存在") {
			t.Fatalf("%s error = %v", name, err)
		}
	}
	expectArg("other resource", map[string]any{"resourceId": "img-other", "target": "drama", "projectId": "proj-1", "castId": "cast-1"}, "不存在、未就绪、不是图片或无权使用")
	if _, err := applyCloudAgentCharacterStudioSend(s.repo, "other", "", characterStudioSendCall(t, "drama-other-user", map[string]any{"resourceId": "img-other", "target": "drama", "projectId": "proj-1", "castId": "cast-1"}), policy); err == nil {
		t.Fatal("cross-user drama send accepted")
	}
}

func TestCharacterStudioSendAssetsPreviewApplyRecipeAndIdempotency(t *testing.T) {
	s, db, _, _ := creationTestService(t)
	characterStudioSendSeedResources(t, db)
	recipe, err := s.CreateCharacterStudioRecipe(&model.User{ID: "user"}, "我的方案", `{"schema":"huabu.character-studio-recipe/1","slots":[{"uid":"person:portraits:f71f:0","slot":"person","lib":"portraits","assetId":"f71f","variant":"single","angle":0,"name":"短发 · 正脸","thumbUrl":"/yizi/assets/r/t/f71f.webp","detailUrl":"/yizi/assets/r/m/f71f.webp","imageUrl":"/yizi/assets/r/m/f71f.webp","adult":false}],"styleId":null,"shotId":null,"language":"zh","customPrompt":"","negative":"","ratio":"1:1","count":1,"finalPrompt":"x","promptEdited":false}`)
	if err != nil {
		t.Fatal(err)
	}
	otherRecipe, err := s.CreateCharacterStudioRecipe(&model.User{ID: "other"}, "他人方案", recipe.RecipeJSON)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := s.RuntimePolicy()
	if err != nil {
		t.Fatal(err)
	}
	countRoles := func() int64 {
		var count int64
		db.Model(&model.CharacterRole{}).Count(&count)
		return count
	}
	args := map[string]any{"resourceId": "img-1", "target": "assets", "name": "  新角色资产  ", "recipeId": recipe.ID}
	call := characterStudioSendCall(t, "send-assets-1", args)
	preview, err := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", call)
	if err != nil {
		t.Fatal(err)
	}
	assertCharacterStudioPreviewShape(t, preview, "确认保存为人物角色资产", "新角色资产", "人物角色资产")
	if !strings.Contains(strings.Join(preview.Items[0].Details, "|"), "附带本人方案："+recipe.ID) || !strings.Contains(strings.Join(preview.Items[0].Details, "|"), "img-1") {
		t.Fatalf("assets preview details = %+v", preview.Items[0].Details)
	}
	if countRoles() != 0 {
		t.Fatal("assets preview created a role")
	}
	result, err := applyCloudAgentCharacterStudioSend(s.repo, "user", "", call, policy)
	if err != nil {
		t.Fatal(err)
	}
	payload := result.(map[string]any)
	roleID := stringValue(payload["roleId"])
	if payload["target"] != "assets" || roleID == "" || payload["name"] != "新角色资产" || payload["resourceId"] != "img-1" || payload["saved"] != true || payload["alreadyExists"] != nil || payload["summary"] == "" {
		t.Fatalf("assets send result = %+v", payload)
	}
	var role model.CharacterRole
	if err := db.First(&role, "id = ?", roleID).Error; err != nil {
		t.Fatal(err)
	}
	if role.UserID != "user" || role.Name != "新角色资产" || role.CoverResourceID != "img-1" || role.ImageResourceIDsJSON != `["img-1"]` || role.RecipeJSON != recipe.RecipeJSON || role.ModelSnapshotJSON != "" || role.Source != CharacterStudioSource {
		t.Fatalf("stored role = %+v", role)
	}
	if countRoles() != 1 {
		t.Fatalf("role count = %d", countRoles())
	}
	// roleId 已存在：幂等返回，不新建角色；预览说明已存在且不写库。
	existingCall := characterStudioSendCall(t, "send-assets-existing", map[string]any{"roleId": roleID, "target": "assets"})
	existingPreview, err := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", existingCall)
	if err != nil {
		t.Fatal(err)
	}
	assertCharacterStudioPreviewShape(t, existingPreview, "确认保存为人物角色资产", "新角色资产")
	if !strings.Contains(strings.Join(existingPreview.Items[0].Details, "|"), "已存在") {
		t.Fatalf("existing assets preview details = %+v", existingPreview.Items[0].Details)
	}
	existing, err := applyCloudAgentCharacterStudioSend(s.repo, "user", "", existingCall, policy)
	if err != nil {
		t.Fatal(err)
	}
	existingPayload := existing.(map[string]any)
	if existingPayload["alreadyExists"] != true || existingPayload["roleId"] != roleID || existingPayload["saved"] != true || existingPayload["name"] != "新角色资产" || existingPayload["resourceId"] != "img-1" || countRoles() != 1 {
		t.Fatalf("existing assets replay = %+v roles=%d", existingPayload, countRoles())
	}
	// 默认名称：人物角色-MM-DD HH:mm。
	defaultResult, err := applyCloudAgentCharacterStudioSend(s.repo, "user", "", characterStudioSendCall(t, "send-assets-default", map[string]any{"resourceId": "img-1", "target": "assets"}), policy)
	if err != nil {
		t.Fatal(err)
	}
	defaultName := stringValue(defaultResult.(map[string]any)["name"])
	if !strings.HasPrefix(defaultName, "人物角色-") || utf8.RuneCountInString(defaultName) > 120 || countRoles() != 2 {
		t.Fatalf("default asset name = %q roles=%d", defaultName, countRoles())
	}
	// 无封面但有图片列表时取首张；两者皆空拒绝。
	roleListOnly := &model.CharacterRole{ID: "role-list-only", UserID: "user", Name: "列表角色", CoverResourceID: "", ImageResourceIDsJSON: `["","img-2"]`, Source: CharacterStudioSource}
	roleEmpty := &model.CharacterRole{ID: "role-empty", UserID: "user", Name: "无图角色", CoverResourceID: "", ImageResourceIDsJSON: `[]`, Source: CharacterStudioSource}
	rolePrivate := &model.CharacterRole{ID: "role-other", UserID: "other", Name: "他人角色", CoverResourceID: "img-other", ImageResourceIDsJSON: `["img-other"]`, Source: CharacterStudioSource}
	for _, record := range []any{roleListOnly, roleEmpty, rolePrivate} {
		if err := db.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	fromList, err := applyCloudAgentCharacterStudioSend(s.repo, "user", "", characterStudioSendCall(t, "send-role-list", map[string]any{"roleId": "role-list-only", "target": "assets"}), policy)
	if err != nil {
		t.Fatal(err)
	}
	if fromList.(map[string]any)["resourceId"] != "img-2" || fromList.(map[string]any)["alreadyExists"] != true {
		t.Fatalf("role list-only result = %+v", fromList)
	}
	expectArg := func(name string, args map[string]any, contains ...string) {
		t.Helper()
		_, err := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", characterStudioSendCall(t, "assets-bad-"+name, args))
		characterStudioSendAssertArgumentError(t, name, err, contains...)
	}
	expectArg("empty role", map[string]any{"roleId": "role-empty", "target": "assets"}, "没有可发送的图片")
	expectArg("other role", map[string]any{"roleId": "role-other", "target": "assets"}, "人物角色资产不存在或无权使用")
	expectArg("missing role", map[string]any{"roleId": "role-missing", "target": "assets"}, "人物角色资产不存在或无权使用")
	expectArg("other recipe", map[string]any{"resourceId": "img-1", "target": "assets", "recipeId": otherRecipe.ID}, "方案不存在或无权使用")
	expectArg("missing recipe", map[string]any{"resourceId": "img-1", "target": "assets", "recipeId": "recipe-missing"}, "方案不存在或无权使用")
	expectArg("name too long", map[string]any{"resourceId": "img-1", "target": "assets", "name": strings.Repeat("名", 121)}, "120")
	expectArg("blank name", map[string]any{"resourceId": "img-1", "target": "assets", "name": "   "}, "名称不能为空")
	expectArg("missing resource", map[string]any{"target": "assets"}, "resourceId 或 roleId")
	expectArg("both sources", map[string]any{"resourceId": "img-1", "roleId": "role-list-only", "target": "assets"}, "只能二选一")
	expectArg("other resource", map[string]any{"resourceId": "img-other", "target": "assets"}, "不存在、未就绪、不是图片或无权使用")
	expectArg("pending resource", map[string]any{"resourceId": "img-pending", "target": "assets"}, "不存在、未就绪、不是图片或无权使用")
	expectArg("text resource", map[string]any{"resourceId": "img-text", "target": "assets"}, "不存在、未就绪、不是图片或无权使用")
	expectArg("unknown resource", map[string]any{"resourceId": "img-missing", "target": "assets"}, "不存在、未就绪、不是图片或无权使用")
	expectArg("bad target", map[string]any{"resourceId": "img-1", "target": "somewhere"}, "canvas、drama 或 assets")
	expectArg("missing target", map[string]any{"resourceId": "img-1"}, "canvas、drama 或 assets")
	// 未知字段拒绝。
	unknown := cloudAgentCall{ID: "send-unknown"}
	unknown.Function.Name, unknown.Function.Arguments = "character_studio_send", `{"resourceId":"img-1","target":"assets","snapshotHash":"x"}`
	if _, err := cloudAgentPreviewCharacterStudioSend(s.repo, "user", "", unknown); err == nil {
		t.Fatal("send accepted unknown field")
	}
	_ = gorm.ErrRecordNotFound
}
