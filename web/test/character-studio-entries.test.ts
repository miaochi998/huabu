import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { buildCanvasCharacterStudioUrl, canvasIdFromPathname, characterStudioCanvasEntryUrl, resolveCharacterStudioCanvasId } from "../src/components/canvas/canvas-node-prompt-panel";
import { buildDramaCharacterStudioUrl } from "../src/pages/projects/studio/cast-create-dialog";

const source = (path: string) => readFileSync(resolve(import.meta.dir, path), "utf8");

describe("人物角色创作 · 画布带入链接契约", () => {
    test("按 from=canvas&canvasId&resourceId&name 顺序编码字段", () => {
        const url = buildCanvasCharacterStudioUrl({ canvasId: "canvas-1", resourceId: "res-123", name: "女主 特写/甲&乙" });
        expect(url).toBe(`/character-studio?from=canvas&canvasId=canvas-1&resourceId=res-123&name=${encodeURIComponent("女主 特写/甲&乙")}`);
        expect(url).toContain("name=%E5%A5%B3%E4%B8%BB%20%E7%89%B9%E5%86%99%2F%E7%94%B2%26%E4%B9%99");
        expect(url).not.toContain("女主");
    });

    test("画布 id 与资源 id 里的特殊字符会被编码", () => {
        const url = buildCanvasCharacterStudioUrl({ canvasId: "a/b c", resourceId: "r?x=1&y=2", name: "图" });
        expect(url.startsWith("/character-studio?from=canvas&canvasId=a%2Fb%20c&resourceId=r%3Fx%3D1%26y%3D2&name=%E5%9B%BE")).toBe(true);
    });

    test("标题为空时回退默认名称「画布图片」", () => {
        for (const name of [undefined, ""]) {
            const url = buildCanvasCharacterStudioUrl({ canvasId: "canvas-1", resourceId: "res-123", name });
            expect(url).toBe(`/character-studio?from=canvas&canvasId=canvas-1&resourceId=res-123&name=${encodeURIComponent("画布图片")}`);
        }
    });

    test("仅图片节点且 storageKey 能解析到资源 id 时生成入口链接", () => {
        const resourceId = "0123456789abcdef0123456789abcdef";
        const base = { projectId: "canvas-9", pathname: "/canvas/canvas-9", title: "主角参考" };

        expect(characterStudioCanvasEntryUrl({ ...base, nodeType: "image", storageKey: `resource:${resourceId}` })).toBe(`/character-studio?from=canvas&canvasId=canvas-9&resourceId=${resourceId}&name=${encodeURIComponent("主角参考")}`);
        expect(characterStudioCanvasEntryUrl({ ...base, nodeType: "image", storageKey: resourceId.toUpperCase() })).toContain(`resourceId=${resourceId}`);
        expect(characterStudioCanvasEntryUrl({ ...base, nodeType: "video", storageKey: `resource:${resourceId}` })).toBe("");
        expect(characterStudioCanvasEntryUrl({ ...base, nodeType: "image", storageKey: "" })).toBe("");
        expect(characterStudioCanvasEntryUrl({ ...base, nodeType: "image", storageKey: "local-upload-file" })).toBe("");
        expect(characterStudioCanvasEntryUrl({ ...base, nodeType: "image", storageKey: undefined })).toBe("");
        expect(characterStudioCanvasEntryUrl({ ...base, nodeType: "image", storageKey: `resource:${resourceId}`, projectId: "", pathname: "/projects/p1" })).toBe("");
    });

    test("画布 id 从 /canvas/:id 路由解析，兼容团队前缀、编码与尾斜杠", () => {
        expect(canvasIdFromPathname("/canvas/abc123")).toBe("abc123");
        expect(canvasIdFromPathname("/canvas/abc123/")).toBe("abc123");
        expect(canvasIdFromPathname("/teams/team-1/canvas/abc%20123")).toBe("abc 123");
        expect(canvasIdFromPathname("/share/canvas/token-1")).toBe("");
        expect(canvasIdFromPathname("/projects/p1")).toBe("");
        expect(canvasIdFromPathname("/")).toBe("");
    });

    test("解析当前画布 id 时优先取路由，非画布路由回退 props 的 projectId", () => {
        expect(resolveCharacterStudioCanvasId("canvas-prop", "/canvas/canvas-route")).toBe("canvas-route");
        expect(resolveCharacterStudioCanvasId("canvas-prop", "/projects/p1")).toBe("canvas-prop");
        expect(resolveCharacterStudioCanvasId("", "/canvas/canvas-route")).toBe("canvas-route");
        expect(resolveCharacterStudioCanvasId("", "/")).toBe("");
    });
});

describe("人物角色创作 · 短剧入口链接契约", () => {
    test("新建设定按 from=drama&projectId&castName 编码，不携带 castId", () => {
        expect(buildDramaCharacterStudioUrl({ projectId: "project-1", castName: "林 晚/女主" })).toBe(`/character-studio?from=drama&projectId=project-1&castName=${encodeURIComponent("林 晚/女主")}`);
        expect(buildDramaCharacterStudioUrl({ projectId: "project-1", castName: "" })).toBe("/character-studio?from=drama&projectId=project-1&castName=");
        expect(buildDramaCharacterStudioUrl({ projectId: "project-1", castName: undefined })).toBe("/character-studio?from=drama&projectId=project-1&castName=");
    });

    test("角色编辑附加 castId，并编码 projectId/castName/castId", () => {
        const url = buildDramaCharacterStudioUrl({ projectId: "p 1", castName: "主角&配角", castId: "cast/1" });
        expect(url).toBe(`/character-studio?from=drama&projectId=p%201&castName=${encodeURIComponent("主角&配角")}&castId=cast%2F1`);
        expect(url).toContain("&castName=%E4%B8%BB%E8%A7%92%26%E9%85%8D%E8%A7%92&castId=cast%2F1");
    });
});

describe("人物角色创作入口接线（源码守卫）", () => {
    test("画布面板头部带入口按钮、仅非放大态渲染并用新标签打开", () => {
        const panel = source("../src/components/canvas/canvas-node-prompt-panel.tsx");
        expect(panel).toContain('aria-label="带入人物角色创作"');
        expect(panel).toContain("<span>带入人物角色创作</span>");
        expect(panel).toContain("{!expanded && characterStudioUrl ? (");
        expect(panel).toContain('window.open(characterStudioUrl, "_blank", "noopener,noreferrer")');
    });

    test("新增设定只在角色类型显示入口，URL 使用表单实时名称", () => {
        const dialog = source("../src/pages/projects/studio/cast-create-dialog.tsx");
        expect(dialog).toContain('{kind === "character" ? (');
        expect(dialog).toContain('aria-label="去人物角色创作"');
        expect(dialog).toContain("buildDramaCharacterStudioUrl({ projectId, castName: name })");
        expect(dialog).toContain('target="_blank"');
        expect(dialog).toContain('rel="noopener noreferrer"');
    });

    test("角色编辑面板只在角色本体显示入口，附加 castId 且名称取 cast.name", () => {
        const panels = source("../src/pages/projects/studio/panels.tsx");
        expect(panels).toContain('aria-label="去人物角色创作"');
        expect(panels).toContain("buildDramaCharacterStudioUrl({ projectId, castName: cast.name, castId: cast.id })");
        expect(panels).toContain("{isCharacter ? (");
        expect(panels).toContain('target="_blank"');
        expect(panels).toContain('rel="noopener noreferrer"');
    });
});
