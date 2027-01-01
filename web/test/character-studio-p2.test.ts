import { describe, expect, test } from "bun:test";

import { parseAssetRecord } from "../src/lib/asset-record";
import { createSelectedReference, SLOT_LIMITS, type SelectedReference, type StudioAsset } from "../src/pages/character-studio/catalog";
import { parseCharacterStudioSearchParams, withoutSearchParam } from "../src/pages/character-studio/deep-link";
import { CHARACTER_RESOURCE_ID_PATTERN, createExternalReference, EXTERNAL_LIBRARY, externalReferenceUrls, isExternalReference, isValidCharacterResourceId, restoreExternalReference } from "../src/pages/character-studio/external-reference";
import { clearCharacterReferenceUploadCache, resourceIdFromOutput, uploadCharacterReferences } from "../src/pages/character-studio/generation";
import { CHARACTER_RECIPE_SCHEMA, createRecipeSnapshot, parseRecipe, serializeRecipe, type CharacterRecipeSnapshot } from "../src/pages/character-studio/recipe";
import { restoreRecipeReferences } from "../src/pages/character-studio/recipe-restore";
import { buildCharacterResultImageAsset, characterCanvasHandoffPath, characterResultAssetTitle, normalizeResultImageMime, resultResourceStorageKey } from "../src/pages/character-studio/result-handoff";

function fakeAsset(overrides: Partial<StudioAsset> & Pick<StudioAsset, "slot" | "lib" | "id" | "name">): StudioAsset {
    return {
        key: `${overrides.lib}:${overrides.id}`,
        sourceLib: overrides.lib,
        kind: "single",
        facet: "",
        tags: [],
        searchText: "",
        adult: false,
        angles: [],
        thumbUrl: `/assets/${overrides.id}-thumb.webp`,
        detailUrl: `/assets/${overrides.id}.webp`,
        raw: {},
        ...overrides,
    } as StudioAsset;
}

const externalRef = createExternalReference("res_canvas_1", "画布人物")!;

describe("character-studio · URL 带入解析", () => {
    test("from=canvas：合并所有合法 resourceId，过滤非法值并去重", () => {
        const search = new URLSearchParams("from=canvas&canvasId=canvas-1&resourceId=res_1&resourceId=bad%20id&resourceId=res-2&resourceId=res-1&resourceId=res_3,res_4&name=%E7%94%BB%E5%B8%83%E4%BA%BA%E7%89%A9");
        const parsed = parseCharacterStudioSearchParams(search);
        expect(parsed.canvas).toEqual({
            canvasId: "canvas-1",
            resourceIds: ["res_1", "res-2", "res-1", "res_3", "res_4"],
            name: "画布人物",
        });
        expect(parsed.drama).toBeNull();
        expect(parsed.roleId).toBe("");
    });

    test("from=canvas：name 缺省回退「画布图片」，解码非法转义不抛错；没有合法 resourceId 不产生带入", () => {
        expect(parseCharacterStudioSearchParams(new URLSearchParams("from=canvas&canvasId=c1&resourceId=r1")).canvas).toEqual({
            canvasId: "c1",
            resourceIds: ["r1"],
            name: "画布图片",
        });
        expect(parseCharacterStudioSearchParams(new URLSearchParams("from=canvas&resourceId=r1&name=100%25")).canvas?.name).toBe("100%");
        expect(parseCharacterStudioSearchParams(new URLSearchParams("from=canvas&canvasId=c1&resourceId=bad%20id")).canvas).toBeNull();
        expect(parseCharacterStudioSearchParams(new URLSearchParams("from=canvas&canvasId=c1")).canvas).toBeNull();
        expect(parseCharacterStudioSearchParams(new URLSearchParams("from=other&resourceId=r1")).canvas).toBeNull();
    });

    test("from=drama：解析项目、角色名与可选 castId；不修改提示词或槽位", () => {
        const parsed = parseCharacterStudioSearchParams(new URLSearchParams("from=drama&projectId=p_1&castName=%E6%AD%8C%E5%A7%AC&castId=cast_9"));
        expect(parsed.drama).toEqual({ projectId: "p_1", castName: "歌姬", castId: "cast_9" });
        expect(parsed.canvas).toBeNull();
        expect(parsed.roleId).toBe("");
        expect(parseCharacterStudioSearchParams(new URLSearchParams("from=drama&projectId=p_1")).drama).toEqual({
            projectId: "p_1",
            castName: "未命名角色",
            castId: "",
        });
        expect(parseCharacterStudioSearchParams(new URLSearchParams("from=drama&castName=%E6%AD%8C%E5%A7%AC")).drama).toBeNull();
    });

    test("role 参数与删除单个参数辅助", () => {
        const parsed = parseCharacterStudioSearchParams(new URLSearchParams("role=role_123&from=drama&projectId=p1"));
        expect(parsed.roleId).toBe("role_123");
        expect(withoutSearchParam(new URLSearchParams("role=role_123&from=drama"), "role").toString()).toBe("from=drama");
    });
});

describe("character-studio · external 外部参考", () => {
    test("resourceId 规则与外部参考字段", () => {
        expect(CHARACTER_RESOURCE_ID_PATTERN.test("res_1-A")).toBe(true);
        expect(isValidCharacterResourceId("res_1")).toBe(true);
        expect(isValidCharacterResourceId("../bad")).toBe(false);
        expect(isValidCharacterResourceId("a".repeat(81))).toBe(false);
        expect(isValidCharacterResourceId("")).toBe(false);
        expect(createExternalReference("bad id")).toBeNull();
        expect(externalReferenceUrls("rid_1")).toEqual({
            thumbUrl: "/api/resources/rid_1/file?variant=thumbnail",
            detailUrl: "/api/resources/rid_1/file",
            imageUrl: "/api/resources/rid_1/file",
        });
        expect(externalRef).toEqual({
            uid: "external:res_canvas_1",
            slot: "person",
            lib: EXTERNAL_LIBRARY,
            assetId: "res_canvas_1",
            variant: "single",
            angle: 0,
            name: "画布人物",
            thumbUrl: "/api/resources/res_canvas_1/file?variant=thumbnail",
            detailUrl: "/api/resources/res_canvas_1/file",
            imageUrl: "/api/resources/res_canvas_1/file",
            adult: false,
        });
        expect(isExternalReference(externalRef)).toBe(true);
        expect(isExternalReference({ lib: "external", assetId: "bad id" })).toBe(false);
        expect(isExternalReference({ lib: "portraits", assetId: "res_1" })).toBe(false);
    });

    test("restoreExternalReference 保留已保存的槽位与 URL；非法项返回 null", () => {
        const saved: SelectedReference = {
            ...externalRef,
            slot: "outfit",
            uid: "external:res_canvas_1",
            name: "自定义名称",
            thumbUrl: "/api/resources/res_canvas_1/file?variant=thumbnail&w=1",
            detailUrl: "/api/resources/res_canvas_1/file?v=2",
            imageUrl: "/api/resources/res_canvas_1/file?v=2",
        };
        expect(restoreExternalReference(saved)).toEqual({
            uid: "external:res_canvas_1",
            slot: "outfit",
            lib: "external",
            assetId: "res_canvas_1",
            variant: "single",
            angle: 0,
            name: "自定义名称",
            thumbUrl: "/api/resources/res_canvas_1/file?variant=thumbnail&w=1",
            detailUrl: "/api/resources/res_canvas_1/file?v=2",
            imageUrl: "/api/resources/res_canvas_1/file?v=2",
            adult: false,
        });
        expect(restoreExternalReference({ ...externalRef, slot: "unknown" as SelectedReference["slot"] })?.slot).toBe("person");
        expect(restoreExternalReference({ ...externalRef, assetId: "bad id" })).toBeNull();
        expect(restoreExternalReference({ ...externalRef, lib: "portraits" })).toBeNull();
    });

    test("生成时 external 参考直接复用 resourceId，不触发 fetch/重新上传", async () => {
        clearCharacterReferenceUploadCache();
        const originalFetch = globalThis.fetch;
        let fetchCalls = 0;
        globalThis.fetch = (async () => {
            fetchCalls += 1;
            throw new Error("external 参考不应发起网络请求");
        }) as typeof fetch;
        try {
            const progress: Array<[number, number]> = [];
            const result = await uploadCharacterReferences([externalRef], (done, total) => progress.push([done, total]));
            expect(result.ok).toBe(true);
            if (!result.ok) return;
            expect(fetchCalls).toBe(0);
            expect(result.uploaded).toHaveLength(1);
            expect(result.uploaded[0].resourceId).toBe("res_canvas_1");
            expect(result.uploaded[0].ref).toBe(externalRef);
            expect(progress).toEqual([[1, 1]]);
        } finally {
            globalThis.fetch = originalFetch;
        }
    });

    test("resourceIdFromOutput 支持 resourceId 字段或资源文件 URL", () => {
        expect(resourceIdFromOutput({ resourceId: "res_1", url: "" })).toBe("res_1");
        expect(resourceIdFromOutput({ url: "/api/resources/res_2/file?variant=thumbnail" })).toBe("res_2");
        expect(resourceIdFromOutput({ url: "blob:https://example.invalid/x" })).toBe("");
    });
});

describe("character-studio · recipe external 往返", () => {
    const portrait = fakeAsset({ slot: "person", lib: "portraits", id: "f71f", name: "人物肖像" });

    test("保存方案/角色 recipe 含 external 参考，parseRecipe 后不丢失", () => {
        const snapshot = createRecipeSnapshot({
            slots: [externalRef, createSelectedReference(portrait, 0)],
            styleId: "studio",
            shotId: "full",
            language: "zh",
            customPrompt: "黑金晚宴歌姬",
            negative: "水印",
            ratio: "3:4",
            count: 1,
            model: "image-model",
            modelLabel: "示例模型",
            finalPrompt: "最终提示词",
            promptEdited: false,
            savedAt: "2027-01-01T00:00:00.000Z",
        });
        expect(snapshot.schema).toBe(CHARACTER_RECIPE_SCHEMA);
        expect(snapshot.slots.map((ref) => ref.slot)).toEqual(["person", "person"]);
        expect(snapshot.slots[0].lib).toBe("external");
        const parsed = parseRecipe(serializeRecipe(snapshot));
        expect(parsed.ok).toBe(true);
        if (!parsed.ok) return;
        expect(parsed.skipped).toBe(0);
        expect(parsed.recipe.slots[0]).toEqual(externalRef);
        expect(parsed.recipe.slots[1]).toMatchObject({ lib: "portraits", assetId: "f71f", slot: "person" });
        expect(parsed.recipe.customPrompt).toBe("黑金晚宴歌姬");
        expect(parsed.recipe.finalPrompt).toBe("最终提示词");
    });

    test("restoreRecipeReferences：external 不查目录也能恢复；目录素材缺失计入 missing", () => {
        const snapshot: CharacterRecipeSnapshot = {
            schema: CHARACTER_RECIPE_SCHEMA,
            slots: [externalRef, createSelectedReference(portrait, 0)],
            styleId: null,
            shotId: null,
            language: "zh",
            customPrompt: "",
            negative: "",
            ratio: "1:1",
            count: 1,
        };
        const parsed = parseRecipe(serializeRecipe(snapshot));
        expect(parsed.ok).toBe(true);
        if (!parsed.ok) return;

        // 目录查不到任何素材：external 仍然恢复，目录素材计入 missing。
        const externalOnly = restoreRecipeReferences(parsed.recipe.slots, () => undefined, parsed.skipped);
        expect(externalOnly.missing).toBe(1);
        expect(externalOnly.references).toHaveLength(1);
        expect(externalOnly.references[0]).toEqual(externalRef);

        // 目录素材可用时一并恢复，external 仍在且顺序保持。
        const lookup = (lib: string, assetId: string) => (lib === "portraits" && assetId === "f71f" ? portrait : undefined);
        const restored = restoreRecipeReferences(parsed.recipe.slots, lookup, parsed.skipped);
        expect(restored.missing).toBe(0);
        expect(restored.references.map((ref) => [ref.lib, ref.assetId, ref.slot])).toEqual([
            ["external", "res_canvas_1", "person"],
            ["portraits", "f71f", "person"],
        ]);
        expect(restored.references[1]).toMatchObject({ uid: "person:portraits:f71f:0", imageUrl: "/assets/f71f.webp" });
    });

    test("external 参考保存进角色 recipe 后可再次解析与恢复", () => {
        const roleRecipe = serializeRecipe(
            createRecipeSnapshot({
                slots: [externalRef],
                styleId: null,
                shotId: null,
                language: "zh",
                customPrompt: "画布人物继续生成",
                negative: "",
                ratio: "4:5",
                count: 2,
                finalPrompt: "画布人物继续生成",
            }),
        );
        const parsed = parseRecipe(roleRecipe);
        expect(parsed.ok).toBe(true);
        if (!parsed.ok) return;
        const restored = restoreRecipeReferences(parsed.recipe.slots, () => undefined, parsed.skipped);
        expect(restored.missing).toBe(0);
        expect(restored.references[0]).toEqual(externalRef);
        // 槽位上限仍受约束：同一 person 外部参考重复 uid 会被 parseRecipe 去重。
        const duplicated = parseRecipe(JSON.stringify({ ...JSON.parse(roleRecipe), slots: [externalRef, externalRef] }));
        expect(duplicated.ok).toBe(true);
        if (!duplicated.ok) return;
        expect(duplicated.recipe.slots).toHaveLength(1);
        expect(duplicated.skipped).toBe(1);
        expect(SLOT_LIMITS.person).toBe(3);
    });
});

describe("character-studio · 结果素材登记与画布 handoff", () => {
    test("buildCharacterResultImageAsset 生成可被 parseAssetRecord 校验通过的图片素材", () => {
        const asset = buildCharacterResultImageAsset({
            resourceId: "res_out_1",
            title: "人物角色-01-01 12:30",
            width: 1024,
            height: 1536,
            bytes: 2048,
            mimeType: "image/webp",
            resultId: "result_1",
            taskId: "task_1",
        });
        expect(asset).toMatchObject({
            kind: "image",
            title: "人物角色-01-01 12:30",
            coverUrl: "/api/resources/res_out_1/file",
            tags: ["人物角色"],
            category: "material",
            status: "confirmed",
            source: "人物角色创作",
            data: {
                dataUrl: "/api/resources/res_out_1/file",
                storageKey: "resource:res_out_1",
                width: 1024,
                height: 1536,
                bytes: 2048,
                mimeType: "image/webp",
            },
            metadata: { source: "character-studio", resourceId: "res_out_1", resultId: "result_1", taskId: "task_1" },
        });
        const parsed = parseAssetRecord({ ...asset, id: "asset_1", createdAt: "2027-01-01T00:00:00.000Z", updatedAt: "2027-01-01T00:00:00.000Z" });
        expect(parsed.kind).toBe("image");
        if (parsed.kind !== "image") return;
        expect(parsed.data.storageKey).toBe("resource:res_out_1");
        expect(parsed.data.dataUrl).toBe("/api/resources/res_out_1/file");
    });

    test("素材字段兜底：非法尺寸/MIME 回填合法值，title 缺省使用「人物角色-时间」", () => {
        const asset = buildCharacterResultImageAsset({ resourceId: "res_out_2", title: "   ", width: 0, height: -1, bytes: -5, mimeType: "video/mp4" });
        expect(asset.title).toMatch(/^人物角色-\d{2}-\d{2} \d{2}:\d{2}$/);
        if (asset.kind !== "image") return;
        expect(asset.data.width).toBe(1024);
        expect(asset.data.height).toBe(1024);
        expect(asset.data.bytes).toBe(0);
        expect(asset.data.mimeType).toBe("image/png");
        expect(normalizeResultImageMime("IMAGE/PNG")).toBe("image/png");
        expect(normalizeResultImageMime("image/*")).toBe("image/png");
        expect(normalizeResultImageMime(undefined)).toBe("image/png");
        expect(resultResourceStorageKey("res_out_2")).toBe("resource:res_out_2");
        expect(characterResultAssetTitle(new Date(2027, 0, 2, 8, 5))).toBe("人物角色-01-02 08:05");
    });

    test("画布 handoff 路径：新建画布与指定已有画布", () => {
        expect(characterCanvasHandoffPath("asset_1")).toBe("/canvas?mode=handoff&asset=asset_1");
        expect(characterCanvasHandoffPath("asset_1", "")).toBe("/canvas?mode=handoff&asset=asset_1");
        expect(characterCanvasHandoffPath("asset_1", "canvas_2")).toBe("/canvas/canvas_2?mode=handoff&asset=asset_1");
        expect(characterCanvasHandoffPath("asset 1", "canvas/2")).toBe("/canvas/canvas%2F2?mode=handoff&asset=asset%201");
        expect(() => characterCanvasHandoffPath("  ")).toThrow("素材编号为空");
    });
});
