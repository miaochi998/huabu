import { describe, expect, it } from "bun:test";

import { agentApprovalPresentation } from "@/lib/canvas/agent-approval-presentation";
import { agentImageApproval, agentVideoApproval } from "@/lib/canvas/agent-media-approval";

describe("Agent approval presentation", () => {
    const args = JSON.stringify({
        snapshotHash: "private-hash",
        ops: [
            { type: "add_node", id: "image-node", nodeType: "image", title: "开场分镜", content: "private script" },
            { type: "update_node", id: "video-node-1789310237935", patch: { title: "结尾台词", content: "private dialogue" } },
        ],
    });

    it("prefers the server-authored preview and exposes the target and changed fields", () => {
        const view = agentApprovalPresentation({
            call: { function: { name: "canvas_apply_ops", arguments: args } },
            preview: {
                kind: "canvas_mutation",
                title: "确认画布修改",
                description: "请确认目标节点和修改字段；批准后才会写入画布。",
                items: [
                    {
                        operation: "update_node",
                        nodeId: "video-node-1789310237935",
                        nodeTitle: "满月庆祝视频草稿",
                        nodeType: "video",
                        nodeTypeLabel: "视频",
                        fields: ["节点名称", "下一版提示词"],
                        resultTitle: "满月庆祝视频草稿（舒缓呼吸感）",
                        summary: "修改视频《满月庆祝视频草稿》的节点名称、下一版提示词",
                    },
                ],
            },
        });
        expect(view.source).toBe("server");
        expect(view.items[0]).toMatchObject({ nodeTitle: "满月庆祝视频草稿", nodeTypeLabel: "视频", fields: ["节点名称", "下一版提示词"] });
        expect(view.items[0].summary).toContain("满月庆祝视频草稿");
        expect(JSON.stringify(view)).not.toContain("private");
    });

    it("summarizes a legacy persisted approval without exposing content or tool names", () => {
        const view = agentApprovalPresentation({ call: { function: { name: "canvas_apply_ops", arguments: args } } });
        expect(view.title).toBe("确认画布修改");
        expect(view.description).toContain("新增 1 个节点，修改 1 个节点");
        expect(view.items.map((item) => item.summary).join(" ")).toContain("目标节点");
        expect(view.items.find((item) => item.operation === "update_node")?.fields).toEqual(["节点名称", "正文"]);
        expect(JSON.stringify(view)).not.toContain("private");
        expect(JSON.stringify(view)).not.toContain("canvas_apply_ops");
        expect(JSON.stringify(view)).not.toContain("video-node-1789310237935");
    });

    it("shows both endpoints for legacy reference connections", () => {
        const view = agentApprovalPresentation({ toolName: "canvas_apply_ops", arguments: { ops: [{ type: "connect_nodes", fromNodeId: "reference-image-node", toNodeId: "video-node" }] } });
        expect(view.items[0].summary).toContain("来源");
        expect(view.items[0].summary).toContain("目标");
        expect(view.description).toContain("建立 1 条引用连线");
    });

    it("summarizes an event approval and media request", () => {
        expect(agentApprovalPresentation({ toolName: "generate_media", arguments: { mode: "video" } }).title).toBe("确认生成视频");
    });

    it("uses an explicit safe state when arguments are malformed", () => {
        const view = agentApprovalPresentation({ toolName: "canvas_apply_ops", arguments: "{" });
        expect(view.description).toContain("无法确认具体修改目标");
        expect(view.description).not.toContain("修改当前画布");
    });

    it("shows approved media specifications and references without exposing prompts or IDs", () => {
        const view = agentApprovalPresentation({
            toolName: "generate_media",
            arguments: {
                mode: "video",
                title: "镜头1",
                durationSeconds: 12,
                size: "9:16",
                quality: "720p",
                videoGenerateAudio: false,
                referenceNodeIds: ["private-cat", "private-hero"],
                prompt: "private prompt",
            },
        });
        expect(view.description).toContain("结果自动回写画布");
        expect(view.items[0].details).toEqual(["引用 2 个画布资产，并建立连线", "时长：12 秒", "画幅：9:16", "质量：720p", "音频：关闭"]);
        expect(JSON.stringify(view)).not.toContain("private");
    });

    it("keeps an arrange_nodes preview item instead of dropping it as an unknown operation", () => {
        // 未知 operation 会被 operation() 判成 null 并丢掉整条预览项，因此新增的
        // arrange_nodes 必须同时进联合类型与判据，否则审批卡只剩"生成"这个兜底标签。
        const view = agentApprovalPresentation({
            preview: {
                kind: "canvas_mutation",
                title: "确认整理画布",
                description: "请确认要整理的节点。",
                items: [{ operation: "arrange_nodes", nodeId: "text-1", nodeTitle: "开场分镜", nodeTypeLabel: "文本", summary: "整理《开场分镜》" }],
            },
        });
        expect(view.items).toHaveLength(1);
        expect(view.items[0].operation).toBe("arrange_nodes");
        expect(view.items[0].nodeTitle).toBe("开场分镜");
    });

    it("keeps world-engine preview items with operation details instead of the unrecognized fallback", () => {
        // 世界引擎补丁（含 camera_move）的审批项若被丢掉，卡片会退成「审批参数无法识别」且看不到任何运镜摘要。
        const view = agentApprovalPresentation({
            call: { function: { name: "previs_apply_patch", arguments: "{}" } },
            preview: {
                kind: "previs_mutation",
                title: "确认世界引擎修改",
                description: "Agent 准备修改世界引擎场景《御剑》。批准后才会写入当前画布。",
                items: [{ operation: "previs_apply_patch", nodeId: "scene-1", nodeTitle: "御剑", details: ["摄影机《主摄影机》0.0–6.0s follow 跟拍，主体《主角》（side=behind）"], summary: "修改世界引擎场景《御剑》" }],
            },
        });
        expect(view.source).toBe("server");
        expect(view.title).toBe("确认世界引擎修改");
        expect(view.items).toHaveLength(1);
        expect(view.items[0].operation).toBe("previs_apply_patch");
        // nodeId 是场景 ID，不能变成「定位到画布节点」按钮。
        expect(view.items[0].nodeId).toBeUndefined();
        expect(view.items[0].details?.[0]).toContain("follow");
    });

    it("states when an unknown approval cannot identify a target", () => {
        const view = agentApprovalPresentation({ toolName: "unknown_tool", arguments: {} });
        expect(view.items).toHaveLength(0);
        expect(view.description).toContain("无法识别");
    });

    it("preserves the server's drama shot target and changed fields", () => {
        const longChange = `首帧提示词：${"原".repeat(2000)} → ${"新".repeat(1999)}终`;
        const view = agentApprovalPresentation({
            preview: {
                kind: "drama_shot",
                title: "确认修改分镜",
                description: "批准后保存分镜，本段提示词和视频需要重新确认。",
                items: [{ operation: "update_drama_shot", nodeId: "shot-1", nodeTitle: "第 1 集 · 镜头 1", nodeTypeLabel: "短剧分镜", fields: ["对白", "动作"], details: ["对白：把长台词改成短句", longChange], summary: "修改第 1 集镜头 1 的对白和动作" }],
            },
        });
        expect(view.source).toBe("server");
        expect(view.kind).toBe("drama_shot");
        expect(view.items).toHaveLength(1);
        expect(view.items[0]).toMatchObject({ operation: "update_drama_shot", nodeId: "shot-1", fields: ["对白", "动作"], details: ["对白：把长台词改成短句", longChange] });
    });

    it("keeps character studio slot preview items with their summaries and details, never as canvas-node targets", () => {
        // 人物角色方案预填的审批预览项若被当成未知 operation 丢掉，审批卡会退成通用兜底且看不到参考清单/最终提示词。
        const view = agentApprovalPresentation({
            call: { function: { name: "character_studio_prefill", arguments: "{}" } },
            preview: {
                kind: "character_studio_prefill",
                title: "确认预填人物角色创作方案",
                description: "小影准备把方案《黑金晚宴》保存到你的「我的方案」：1 张参考，不生成图片、不扣积分。",
                items: [
                    { operation: "character_studio_slot", nodeId: "slot-1", nodeTitle: "图1 人物：黑金晚宴", fields: ["人物"], details: ["短发 · 正脸", "角度：正脸"], summary: "图1 人物：portraits:f71f 短发 · 正脸" },
                    { operation: "character_studio_slot", nodeTitle: "最终提示词", details: ["黑金晚宴歌姬，棚拍柔光"], summary: "最终提示词" },
                ],
            },
        });
        expect(view.source).toBe("server");
        expect(view.kind).toBe("character_studio_prefill");
        expect(view.title).toBe("确认预填人物角色创作方案");
        expect(view.description).toContain("不生成图片、不扣积分");
        expect(view.items).toHaveLength(2);
        expect(view.items[0]).toMatchObject({
            operation: "character_studio_slot",
            nodeTitle: "图1 人物：黑金晚宴",
            fields: ["人物"],
            details: ["短发 · 正脸", "角度：正脸"],
            summary: "图1 人物：portraits:f71f 短发 · 正脸",
        });
        expect(view.items[1]).toMatchObject({ operation: "character_studio_slot", nodeTitle: "最终提示词", details: ["黑金晚宴歌姬，棚拍柔光"], summary: "最终提示词" });
        // 即使服务端误传了 nodeId，也不能变成「定位到画布节点」的按钮目标。
        expect(view.items[0].nodeId).toBeUndefined();
        expect(view.items[1].nodeId).toBeUndefined();
    });

    it("keeps character studio generation/send preview items intact, strips nodeIds and never treats them as editable media settings", () => {
        const detail = {
            call: { function: { name: "character_studio_generate", arguments: JSON.stringify({ mode: "image", size: "1024x1536", prompt: "private character prompt", characterName: "歌姬" }) } },
            preview: {
                kind: "character_studio_generation",
                title: "确认生成人物角色图",
                description: "小影准备按当前方案生成人物角色图，批准后扣积分并可在任务里查看。",
                items: [
                    { operation: "character_studio_generation", nodeId: "generation-1", nodeTitle: "图1 人物：黑金晚宴", fields: ["人物"], details: ["短发 · 正脸", `最终提示词：${"长".repeat(200)}`], summary: "生成图1人物角色图" },
                    { operation: "character_studio_generation", nodeId: "generation-2", nodeTitle: "图2 人物：歌姬", details: ["长卷发", "角度：侧脸"], summary: "生成图2人物角色图" },
                    { operation: "character_studio_send", nodeId: "send-1", nodeTitle: "发送到对话", details: ["附带到当前会话"], summary: "发送人物角色图到当前会话" },
                ],
            },
        };
        const view = agentApprovalPresentation(detail);
        expect(view.source).toBe("server");
        expect(view.kind).toBe("character_studio_generation");
        expect(view.title).toBe("确认生成人物角色图");
        expect(view.description).toBe("小影准备按当前方案生成人物角色图，批准后扣积分并可在任务里查看。");
        expect(view.items).toHaveLength(3);
        expect(view.items.map((item) => item.operation)).toEqual(["character_studio_generation", "character_studio_generation", "character_studio_send"]);
        expect(view.items[0]).toMatchObject({ nodeTitle: "图1 人物：黑金晚宴", fields: ["人物"], summary: "生成图1人物角色图" });
        expect(view.items[0].details?.[0]).toBe("短发 · 正脸");
        // details 仍按 180 字符截断。
        expect(view.items[0].details?.[1]).toBe(`最终提示词：${"长".repeat(200)}`.slice(0, 180) + "…");
        expect(view.items[2]).toMatchObject({ operation: "character_studio_send", nodeTitle: "发送到对话", details: ["附带到当前会话"], summary: "发送人物角色图到当前会话" });
        // 即使服务端误传 nodeId，也不能变成「定位到画布节点」的按钮目标。
        for (const item of view.items) expect(item.nodeId).toBeUndefined();

        // 人物角色图生成/发送不是可编辑的图片/视频生成设置：即使参数长得像生图也不能命中。
        expect(agentImageApproval(detail)).toBeNull();
        expect(agentVideoApproval(detail)).toBeNull();
        const sendDetail = { toolName: "character_studio_send", arguments: { mode: "image", size: "1024x1024", prompt: "人物角色图" } };
        expect(agentImageApproval(sendDetail)).toBeNull();
        expect(agentVideoApproval(sendDetail)).toBeNull();
        expect(agentImageApproval({ preview: detail.preview })).toBeNull();
        expect(agentVideoApproval({ preview: detail.preview })).toBeNull();
    });
});
