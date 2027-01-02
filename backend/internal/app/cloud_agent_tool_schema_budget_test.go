package app

import (
	"bytes"
	"encoding/json"
	"testing"
)

// 工具 schema 是每一步都要发出去（并且是前缀缓存的第一段）的固定开销，因此值得钉住体积：
// 平台工具全集按 auto + canvas + 技能 + 视觉工具构造，覆盖最大条件工具集。
func platformToolSchema(t *testing.T) ([]map[string]any, []byte) {
	t.Helper()
	req := CloudAgentRequest{PermissionMode: "auto", ContextScope: []string{"canvas"}, SkillsEnabled: true, MemoryMode: "auto", VisionEnabled: true}
	req.Budget.MaxGenerationTasks = 1
	tools := cloudAgentTools(req)
	raw, err := json.Marshal(tools)
	if err != nil {
		t.Fatal(err)
	}
	return tools, raw
}

func TestCloudAgentToolSchemaStaysCompact(t *testing.T) {
	tools, raw := platformToolSchema(t)
	t.Logf("platform tool schema: %d tools, %d bytes", len(tools), len(raw))

	// 条件必填不是 type 枚举能表达的约束，压缩描述不能删掉协议语义。
	found := false
	foundVision := false
	for _, tool := range tools {
		function, _ := tool["function"].(map[string]any)
		if function["name"] == "canvas_inspect_image" {
			foundVision = true
		}
		if function["name"] != "canvas_apply_ops" {
			continue
		}
		found = true
		parameters, _ := function["parameters"].(map[string]any)
		ops, _ := parameters["properties"].(map[string]any)
		items, _ := ops["ops"].(map[string]any)
		opItem, _ := items["items"].(map[string]any)
		want := []map[string]any{
			{"properties": map[string]any{"type": map[string]any{"const": "add_node"}}, "required": []string{"nodeType"}},
			{"properties": map[string]any{"type": map[string]any{"const": "update_node"}}, "required": []string{"patch"}},
			{"properties": map[string]any{"type": map[string]any{"const": "connect_nodes"}}, "required": []string{"fromNodeId", "toNodeId"}},
		}
		gotJSON, _ := json.Marshal(opItem["oneOf"])
		wantJSON, _ := json.Marshal(want)
		if !bytes.Equal(gotJSON, wantJSON) {
			t.Fatalf("操作类型条件必填约束丢失: %#v", opItem["oneOf"])
		}
		if props, ok := opItem["properties"].(map[string]any); !ok || len(props) == 0 {
			t.Fatal("canvas_apply_ops 的 ops.items 必须保留 properties")
		}
	}
	if !found {
		t.Fatal("canvas_apply_ops 未暴露")
	}
	if !foundVision {
		t.Fatal("启用视觉能力后 canvas_inspect_image 未暴露")
	}

	// 体积预算：
	// 之后能力注册表加入角色卡（图片/视频/音频接受 character 输入）到 28,979 字节；再新增
	// canvas_create_character（角色卡打包创建，设定字段已压成一行描述）后为 25 个工具、29,938
	// 字节；本轮加入 previs_scene_create 与 previs_apply_patch 后为 27 个工具、34,171 字节，
	// 因此显式上调到 35,000；视频生成支持 Agent 设置首尾帧（#696）后为 35,050 字节，
	// 再显式上调到 36,000，保留约2.7%的余量。skill_search 补触发时机与零命中行为
	// 描述后为 36,072 字节；启用视觉工具后为 29 个工具、36,883 字节，预算显式上调到
	// 37,500，保留约1.7%的余量。技能检索改为按需查询且零命中返回空结果；长期记忆改用 memory_update（替换 remember_lesson /
	// recall_lessons）并新增 skill_market_search、skill_recommend 后为 30 个工具、37,277 字节，
	// 预算不变。新增 generate_media_batch、media_batch_control、canvas_build_board、
	// canvas_preflight（描述已压缩，批量参数复用同一份结构）并把 ask_user 放宽到 16 个字段后为
	// 34 个工具、44,091 字节，预算显式上调到 45,000，保留约2%的余量。新增工具或字段时请重新测量并有意识地
	// 调整这个数字，而不是让 schema 悄悄膨胀（它每一步都要发、还在前缀最前面）。本次合并保留
	// 世界引擎扩展与主分支批量工具后为 37 个工具、47,545 字节，预算显式上调到 49,000，保留约3%的余量。
	// ask_user 单选选项补 recommended 后为 41 个工具、48,917 字节，预算不变，余量约 80 字节：
	// 再加字段前请先压缩描述，或显式上调这个数字。
	// 人物角色创作新增 4 个工具（character_studio_search/draft/prefill/models，始终可用且不要求
	// 画布/技能）并为 17 个库枚举、槽位上限、18+ 门控与提示词逐字复用写了必要描述，schema 变为
	// 45 个工具、56,356 字节（+7,439）；预算显式上调到 57,500，保留约 2% 余量。Phase B 新增
	// character_studio_generate/task_get/send 三个工具（generate 复用 draft 的槽位/参数 schema 并带
	// modelSelection；send 覆盖三目标参数）后为 48 个工具、61,920 字节（+4,420），预算显式上调到
	// 63,000，保留约 1.7% 余量。新增字段前请先压缩描述，或再次有意识地调整这个数字。
	if len(raw) > 63000 {
		t.Fatalf("平台工具 schema 体积 %d 字节超出预算 63000：请压缩描述或显式调整预算", len(raw))
	}
}

func TestCloudAgentToolSchemaScopesBySurface(t *testing.T) {
	requests := map[string]CloudAgentRequest{
		"platform":  {PermissionMode: "auto"},
		"canvas":    {PermissionMode: "auto", ContextScope: []string{"canvas"}, SkillsEnabled: true, MemoryMode: "auto", VisionEnabled: true},
		"drama":     {PermissionMode: "auto", PageContext: &CloudAgentPageContext{Kind: "drama", ProjectID: "project", View: "script"}},
		"workspace": {PermissionMode: "auto", PageContext: &CloudAgentPageContext{Kind: "workspace", PageID: "home"}},
		"admin":     {PermissionMode: "auto", PageContext: &CloudAgentPageContext{Kind: "workspace", PageID: "channels"}, WorkspaceAdmin: true},
	}
	for name, req := range requests {
		raw, err := json.Marshal(cloudAgentTools(req))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s tool schema: %d tools, %d bytes", name, len(cloudAgentTools(req)), len(raw))
	}
	contains := func(req CloudAgentRequest, name string) bool {
		for _, item := range cloudAgentTools(req) {
			if item["function"].(map[string]any)["name"] == name {
				return true
			}
		}
		return false
	}
	if contains(requests["platform"], "canvas_get_state") || contains(requests["platform"], "drama_chapter_read") {
		t.Fatal("platform scope exposed canvas or drama tools")
	}
	if !contains(requests["canvas"], "canvas_get_state") || contains(requests["canvas"], "drama_chapter_read") || contains(requests["canvas"], "workspace_page_control") {
		t.Fatal("canvas scope exposed the wrong page tools")
	}
	if !contains(requests["drama"], "drama_chapter_read") || contains(requests["drama"], "canvas_get_state") {
		t.Fatal("drama scope exposed the wrong canvas tools")
	}
	if !contains(requests["admin"], "admin_channel_read") || !contains(requests["admin"], "admin_channel_update") {
		t.Fatal("admin scope lost channel tools")
	}
}
