import { describe, expect, test } from "bun:test";

import { isAgentPageContext, workspaceAgentDestination, workspaceAgentPage } from "@/lib/agent-page-context";
import { AGENT_TOOL_METADATA, AGENT_TOOL_NAMES, agentToolCategory, agentToolCategoryLabel, friendlyAgentToolSummary } from "@/lib/canvas/agent-tool-presentation";
import { useUserStore } from "@/stores/use-user-store";

import { CHARACTER_RECIPE_ID_PATTERN, isValidCharacterRecipeId, parseCharacterStudioSearchParams, withoutSearchParam } from "../src/pages/character-studio/deep-link";

const RECIPE_ID = "0123456789abcdef0123456789abcdef";

describe("character-studio · ?recipeId= 深链解析", () => {
    test("合法方案 ID 原样返回并去掉首尾空白，未提供时为空串", () => {
        expect(parseCharacterStudioSearchParams(new URLSearchParams(`recipeId=${RECIPE_ID}`)).recipeId).toBe(RECIPE_ID);
        expect(parseCharacterStudioSearchParams(new URLSearchParams("recipeId=my-recipe_01")).recipeId).toBe("my-recipe_01");
        expect(parseCharacterStudioSearchParams(new URLSearchParams("recipeId=%20abc%20")).recipeId).toBe("abc");
        expect(parseCharacterStudioSearchParams(new URLSearchParams("from=canvas&resourceId=r1")).recipeId).toBe("");
        expect(parseCharacterStudioSearchParams(new URLSearchParams("")).recipeId).toBe("");
    });

    test("非法方案 ID 被丢弃，且不影响既有 from/canvas/drama/role 字段", () => {
        for (const bad of ["bad id", "../x", "a/b", "a?b", "a#b", "x".repeat(65), "id\u0000x", "中文"]) {
            expect(isValidCharacterRecipeId(bad)).toBe(false);
            expect(parseCharacterStudioSearchParams(new URLSearchParams({ recipeId: bad })).recipeId).toBe("");
        }
        expect(CHARACTER_RECIPE_ID_PATTERN.test(RECIPE_ID)).toBe(true);
        expect(CHARACTER_RECIPE_ID_PATTERN.test("x".repeat(64))).toBe(true);
        expect(isValidCharacterRecipeId(undefined)).toBe(false);

        const canvasLink = parseCharacterStudioSearchParams(new URLSearchParams(`from=canvas&canvasId=c1&resourceId=r1&role=role_1&recipeId=${RECIPE_ID}`));
        expect(canvasLink.canvas).toEqual({ canvasId: "c1", resourceIds: ["r1"], name: "画布图片" });
        expect(canvasLink.roleId).toBe("role_1");
        expect(canvasLink.recipeId).toBe(RECIPE_ID);
        expect(canvasLink.drama).toBeNull();

        const dramaLink = parseCharacterStudioSearchParams(new URLSearchParams(`from=drama&projectId=p1&castName=%E6%AD%8C%E5%A7%AC&recipeId=${RECIPE_ID}`));
        expect(dramaLink.drama).toEqual({ projectId: "p1", castName: "歌姬", castId: "" });
        expect(dramaLink.recipeId).toBe(RECIPE_ID);
        expect(dramaLink.roleId).toBe("");
        expect(dramaLink.canvas).toBeNull();

        // 非法 recipeId 与 role 同时出现：role 仍按原行为解析，不被 recipeId 影响。
        const withRole = parseCharacterStudioSearchParams(new URLSearchParams("role=role_1&recipeId=bad%20id"));
        expect(withRole.roleId).toBe("role_1");
        expect(withRole.recipeId).toBe("");
    });

    test("withoutSearchParam 只清掉 recipeId，保留其余参数", () => {
        const cleared = withoutSearchParam(new URLSearchParams(`from=drama&projectId=p1&role=role_1&recipeId=${RECIPE_ID}`), "recipeId");
        expect(cleared.toString()).toBe("from=drama&projectId=p1&role=role_1");
        expect(cleared.get("recipeId")).toBeNull();
    });
});

describe("character-studio · Agent 页面注册", () => {
    const features = useUserStore.getState().features;
    const enabled = { admin: false, features: { ...features, imageWorkbenchEnabled: true } };
    const disabled = { admin: false, features: { ...features, imageWorkbenchEnabled: false } };

    test("characterStudio 可定位到 /character-studio，受 imageWorkbenchEnabled 控制", () => {
        expect(workspaceAgentPage("/character-studio", enabled)).toEqual({ context: { kind: "workspace", pageId: "characterStudio" }, label: "人物角色创作" });
        expect(workspaceAgentPage("/character-studio/", enabled)).toEqual({ context: { kind: "workspace", pageId: "characterStudio" }, label: "人物角色创作" });
        expect(workspaceAgentDestination({ pageId: "characterStudio" }, enabled)).toBe("/character-studio");
        expect(isAgentPageContext({ kind: "workspace", pageId: "characterStudio" })).toBe(true);

        expect(workspaceAgentPage("/character-studio", disabled)).toBeUndefined();
        expect(workspaceAgentDestination({ pageId: "characterStudio" }, disabled)).toBeUndefined();
        // 新页面项不是通用命令页：不接受 setup 之类的额外目的地字段。
        expect(workspaceAgentDestination({ pageId: "characterStudio", setup: true }, enabled)).toBeUndefined();
    });
});

describe("character-studio · Agent 工具展示", () => {
    const names = ["character_studio_draft", "character_studio_models", "character_studio_prefill", "character_studio_search"];
    const registeredIndex = (name: string) => (AGENT_TOOL_NAMES as readonly string[]).indexOf(name);

    test("四个工具按字母序登记，且都位于 canvas_* 与 drama_* 之间", () => {
        const indexes = names.map(registeredIndex);
        expect(indexes.every((index) => index >= 0)).toBe(true);
        expect([...indexes].sort((left, right) => left - right)).toEqual(indexes);
        for (let position = 0; position < indexes.length - 1; position += 1) expect(indexes[position]).toBeLessThan(indexes[position + 1]);
        expect(indexes[0]).toBeGreaterThan(registeredIndex("canvas_read_storyboard"));
        expect(indexes[indexes.length - 1]).toBeLessThan(registeredIndex("drama_open_view"));
        for (const name of names) expect(AGENT_TOOL_METADATA[name]).toBeDefined();
    });

    test("检索/组装/查模型是只读信息类，prefill 是写入但绝不标成修改画布", () => {
        for (const name of ["character_studio_search", "character_studio_draft", "character_studio_models"]) {
            expect(agentToolCategory(name, { eventType: "tool_completed" })).toBe("read");
            expect(agentToolCategoryLabel(name, "read")).toBe("读取信息");
        }
        expect(agentToolCategory("character_studio_prefill", { eventType: "tool_completed" })).toBe("other");
        expect(agentToolCategoryLabel("character_studio_prefill", "other")).toBe("保存人物角色方案");
        expect(agentToolCategoryLabel("character_studio_prefill", "other")).not.toContain("画布");
    });

    test("四项工具都有 pending/非 pending 摘要与失败文案，prefill 文案保持中性", () => {
        expect(friendlyAgentToolSummary("character_studio_search", "", undefined, true)).toBe("查询人物角色资源");
        expect(friendlyAgentToolSummary("character_studio_search", "", { eventType: "tool_completed" })).toBe("已检索人物角色资源");
        expect(friendlyAgentToolSummary("character_studio_search", "", { eventType: "tool_failed" })).toBe("检索人物角色资源失败");

        expect(friendlyAgentToolSummary("character_studio_draft", "", undefined, true)).toBe("准备人物角色方案");
        expect(friendlyAgentToolSummary("character_studio_draft", "", { eventType: "tool_completed" })).toBe("已校验并组装人物角色提示词");
        expect(friendlyAgentToolSummary("character_studio_draft", "", { eventType: "tool_failed" })).toBe("人物角色方案校验失败");

        expect(friendlyAgentToolSummary("character_studio_models", "", undefined, true)).toBe("查询可用图片模型");
        expect(friendlyAgentToolSummary("character_studio_models", "", { eventType: "tool_completed" })).toBe("已读取可用图片模型");
        expect(friendlyAgentToolSummary("character_studio_models", "", { eventType: "tool_failed" })).toBe("读取可用图片模型失败");

        expect(friendlyAgentToolSummary("character_studio_prefill", "", undefined, true)).toBe("准备预填人物角色方案");
        expect(friendlyAgentToolSummary("character_studio_prefill", "", { eventType: "tool_completed", result: { saved: true } })).toBe("人物角色方案已处理");
        // 已批准保存与拒绝/未完成都走非 pending 分支；拒绝时只中性地说未完成，不声称已保存。
        expect(friendlyAgentToolSummary("character_studio_prefill", "", { eventType: "tool_completed", result: { saved: false } })).toBe("人物角色方案已处理");
        expect(friendlyAgentToolSummary("character_studio_prefill", "", { eventType: "tool_failed" })).toBe("预填人物角色方案未完成");
        expect(friendlyAgentToolSummary("character_studio_prefill", "用户拒绝", { eventType: "tool_failed" })).toBe("预填人物角色方案未完成");

        for (const name of names) {
            const summary = friendlyAgentToolSummary(name, "", { eventType: "tool_completed" });
            expect(summary).not.toContain("画布");
            expect(summary).not.toContain("已完成");
            expect(summary).not.toContain("积分已扣");
            expect(friendlyAgentToolSummary(name, "", { eventType: "tool_completed" }).length).toBeGreaterThan(0);
        }
    });
});
