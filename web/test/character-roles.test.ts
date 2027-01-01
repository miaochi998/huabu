import { describe, expect, it } from "bun:test";

import type { CharacterRole } from "@/services/api/character-studio";
import {
    buildRoleDetail,
    emptyModelSnapshot,
    extractRoleReferences,
    filterRolesByName,
    formatParameterValue,
    formatRoleTime,
    parseModelSnapshot,
    parseRoleImages,
    parseRoleRecipe,
    roleCardCoverId,
    roleImageCount,
    roleModelName,
    roleSlotLabel,
    ROLE_SLOT_LABELS,
} from "@/pages/character-roles/role-format";

function makeRole(overrides: Partial<CharacterRole> = {}): CharacterRole {
    return {
        id: "role-1",
        name: "黑金晚宴·歌姬",
        coverResourceId: "res-cover",
        imageResourceIdsJson: JSON.stringify(["res-1", "res-2"]),
        recipeJson: JSON.stringify({
            schema: "huabu.character-studio-recipe/1",
            slots: [
                {
                    uid: "person:portraits:p1:0",
                    slot: "person",
                    lib: "portraits",
                    assetId: "p1",
                    variant: "single",
                    angle: 0,
                    name: "短发正脸",
                    imageUrl: "/yizi/assets/portraits/p1.jpg",
                    thumbUrl: "/yizi/assets/portraits/p1-thumb.jpg",
                    detailUrl: "/yizi/assets/portraits/p1.jpg",
                },
            ],
            styleId: "studio",
            shotId: "half",
            language: "zh",
            customPrompt: "自定义人物描述",
            negative: "",
            ratio: "4:5",
            count: 2,
            model: "doubao-seedream-5-5-261028",
            modelLabel: "seedream 5.5",
            finalPrompt: "最终提示词：高端时尚影棚，柔和主光",
            savedAt: "2027-01-01T12:00:00.000Z",
        }),
        modelSnapshotJson: JSON.stringify({
            model: "doubao-seedream-5-5-261028",
            modelLabel: "seedream 5.5",
            logicalModelId: "logical-1",
            channelId: "channel-1",
            parameters: { size: "1024x1280", quality: "high", n: 2, transparent: false },
            generatedAt: "2027-01-01T12:34:00.000Z",
            taskId: "task-1",
        }),
        source: "character-studio",
        createdAt: "2027-01-01T12:34:00.000Z",
        updatedAt: "2027-01-01T12:34:00.000Z",
        ...overrides,
    };
}

describe("character roles · 图片与模型快照解析", () => {
    it("解析图片数组时去空白、去重、忽略非字符串项", () => {
        expect(parseRoleImages(JSON.stringify([" res-1 ", "res-2", "", "res-1", 42, null, "res-3"]))).toEqual(["res-1", "res-2", "res-3"]);
    });

    it("非法 JSON、非数组与空值都降级为空数组", () => {
        expect(parseRoleImages("{not json")).toEqual([]);
        expect(parseRoleImages('{"0":"res-1"}')).toEqual([]);
        expect(parseRoleImages("null")).toEqual([]);
        expect(parseRoleImages("")).toEqual([]);
        expect(parseRoleImages(null)).toEqual([]);
        expect(parseRoleImages(undefined)).toEqual([]);
    });

    it("图片数量按解析后的数组计数", () => {
        expect(roleImageCount(makeRole({ imageResourceIdsJson: JSON.stringify(["a", "a", "b"]) }))).toBe(2);
        expect(roleImageCount(makeRole({ imageResourceIdsJson: "not-json" }))).toBe(0);
        expect(roleImageCount(null)).toBe(0);
    });

    it("解析模型快照并保留参数对象", () => {
        const snapshot = parseModelSnapshot(makeRole().modelSnapshotJson);
        expect(snapshot.model).toBe("doubao-seedream-5-5-261028");
        expect(snapshot.modelLabel).toBe("seedream 5.5");
        expect(snapshot.logicalModelId).toBe("logical-1");
        expect(snapshot.channelId).toBe("channel-1");
        expect(snapshot.taskId).toBe("task-1");
        expect(snapshot.generatedAt).toBe("2027-01-01T12:34:00.000Z");
        expect(snapshot.parameters).toEqual({ size: "1024x1280", quality: "high", n: 2, transparent: false });
    });

    it("模型快照非法或参数类型不符时返回稳定的空值", () => {
        expect(parseModelSnapshot("not-json")).toEqual(emptyModelSnapshot());
        expect(parseModelSnapshot("[]")).toEqual(emptyModelSnapshot());
        expect(parseModelSnapshot(undefined)).toEqual(emptyModelSnapshot());
        expect(parseModelSnapshot('{"model":123,"parameters":["x"]}')).toEqual(emptyModelSnapshot());
        expect(parseModelSnapshot('{"parameters":{"seed":7}}').parameters).toEqual({ seed: 7 });
    });

    it("参数值格式化容错", () => {
        expect(formatParameterValue(" 1024x1024 ")).toBe("1024x1024");
        expect(formatParameterValue("")).toBe("—");
        expect(formatParameterValue(0)).toBe("0");
        expect(formatParameterValue(false)).toBe("false");
        expect(formatParameterValue(null)).toBe("—");
        expect(formatParameterValue({ a: 1 })).toBe('{"a":1}');
    });
});

describe("character roles · 配方解析", () => {
    it("空配方视为未保存且不算错误", () => {
        expect(parseRoleRecipe("")).toEqual({ recipe: null, error: "" });
        expect(parseRoleRecipe("   ")).toEqual({ recipe: null, error: "" });
        expect(parseRoleRecipe(undefined)).toEqual({ recipe: null, error: "" });
    });

    it("合法配方可读出提示词、规格与槽位", () => {
        const { recipe, error } = parseRoleRecipe(makeRole().recipeJson);
        expect(error).toBe("");
        expect(recipe?.finalPrompt).toBe("最终提示词：高端时尚影棚，柔和主光");
        expect(recipe?.customPrompt).toBe("自定义人物描述");
        expect(recipe?.styleId).toBe("studio");
        expect(recipe?.shotId).toBe("half");
        expect(recipe?.ratio).toBe("4:5");
        expect(recipe?.count).toBe(2);
        expect(recipe?.language).toBe("zh");
        expect(recipe?.slots).toHaveLength(1);
        expect(recipe?.slots[0]?.name).toBe("短发正脸");
    });

    it("非法 JSON 或缺槽位返回错误文案而不抛异常", () => {
        const invalid = parseRoleRecipe("{broken");
        expect(invalid.recipe).toBeNull();
        expect(invalid.error.length).toBeGreaterThan(0);
        const missingSlots = parseRoleRecipe('{"styleId":"studio"}');
        expect(missingSlots.recipe).toBeNull();
        expect(missingSlots.error.length).toBeGreaterThan(0);
    });
});

describe("character roles · 槽位映射与参考摘要", () => {
    it("五个槽位映射为约定的中文名", () => {
        expect(ROLE_SLOT_LABELS).toMatchObject({
            person: "人物",
            outfit: "服饰",
            pose: "姿态",
            detail: "人物造型补充",
            scene: "环境与物件",
            external: "画布图片",
        });
        expect(roleSlotLabel("person")).toBe("人物");
        expect(roleSlotLabel("outfit")).toBe("服饰");
        expect(roleSlotLabel("pose")).toBe("姿态");
        expect(roleSlotLabel("detail")).toBe("人物造型补充");
        expect(roleSlotLabel("scene")).toBe("环境与物件");
    });

    it("external 参考（lib 或 slot）标为画布图片，未知槽位回退原值", () => {
        expect(roleSlotLabel("person", "external")).toBe("画布图片");
        expect(roleSlotLabel("external")).toBe("画布图片");
        expect(roleSlotLabel("custom")).toBe("custom");
        expect(roleSlotLabel("")).toBe("参考素材");
        expect(roleSlotLabel(undefined)).toBe("参考素材");
    });

    it("从原始配方提取参考列表并保留 external 画布图片", () => {
        const recipeJson = JSON.stringify({
            slots: [
                { uid: "p1", slot: "person", lib: "portraits", assetId: "a1", name: "人物参考", imageUrl: "/a.jpg" },
                { uid: "o1", slot: "outfit", lib: "costumes", assetId: "a2", name: "服饰参考", imageUrl: "/b.jpg", thumbUrl: "/b-thumb.jpg" },
                { uid: "pose1", slot: "pose", lib: "poses", assetId: "a3", name: "姿态参考", imageUrl: "/c.jpg" },
                { uid: "d1", slot: "detail", lib: "hair", assetId: "a4", name: "发型参考", imageUrl: "/d.jpg" },
                { uid: "s1", slot: "scene", lib: "scenes", assetId: "a5", name: "场景参考", imageUrl: "/e.jpg" },
                { uid: "ext1", slot: "person", lib: "external", assetId: "res-canvas", name: "画布图片参考", imageUrl: "/api/resources/res-canvas/file" },
                { uid: "ext2", slot: "external", lib: "", assetId: "res-canvas-2", imageUrl: "/api/resources/res-canvas-2/file" },
                null,
                "bad",
                { uid: "p1", slot: "person", lib: "portraits", assetId: "a1", name: "重复 uid", imageUrl: "/dup.jpg" },
                {},
            ],
        });
        const { references, skipped } = extractRoleReferences(recipeJson);
        expect(references.map((reference) => reference.slotLabel)).toEqual(["人物", "服饰", "姿态", "人物造型补充", "环境与物件", "画布图片", "画布图片"]);
        expect(references[0]).toMatchObject({ uid: "p1", name: "人物参考", imageUrl: "/a.jpg", thumbUrl: "/a.jpg", external: false });
        expect(references[1]).toMatchObject({ name: "服饰参考", thumbUrl: "/b-thumb.jpg" });
        expect(references[5]).toMatchObject({ external: true, slotLabel: "画布图片", name: "画布图片参考" });
        expect(references[6]).toMatchObject({ external: true, slotLabel: "画布图片", name: "res-canvas-2" });
        expect(skipped).toBe(4);
    });

    it("参考缺名称时回退 assetId 或序号，非法配方不抛异常", () => {
        const { references } = extractRoleReferences(
            JSON.stringify({
                slots: [
                    { slot: "person", lib: "portraits", assetId: "asset-x" },
                    { slot: "scene", lib: "scenes", imageUrl: "/only-image.jpg" },
                ],
            }),
        );
        expect(references[0]?.name).toBe("asset-x");
        expect(references[1]?.name).toBe("参考 2");
        expect(references[1]?.imageUrl).toBe("/only-image.jpg");
        expect(extractRoleReferences("{broken")).toEqual({ references: [], skipped: 0 });
        expect(extractRoleReferences('{"slots":"oops"}')).toEqual({ references: [], skipped: 0 });
        expect(extractRoleReferences(undefined)).toEqual({ references: [], skipped: 0 });
    });
});

describe("character roles · 模型名、时间与过滤", () => {
    it("模型名优先快照标签，其次快照 key、配方标签、配方 key，最后未知模型", () => {
        expect(roleModelName(makeRole())).toBe("seedream 5.5");
        expect(roleModelName(makeRole({ modelSnapshotJson: JSON.stringify({ model: "model-a" }), recipeJson: "" }))).toBe("model-a");
        expect(roleModelName(makeRole({ modelSnapshotJson: "{bad", recipeJson: JSON.stringify({ slots: [], modelLabel: "配方标签" }) }))).toBe("配方标签");
        expect(roleModelName(makeRole({ modelSnapshotJson: "{}", recipeJson: JSON.stringify({ slots: [], model: "recipe-model" }) }))).toBe("recipe-model");
        expect(roleModelName(makeRole({ modelSnapshotJson: "not-json", recipeJson: "not-json" }))).toBe("未知模型");
        expect(roleModelName(null)).toBe("未知模型");
    });

    it("创建时间缺失或非法时回退，合法时间按本地时区展示", () => {
        expect(formatRoleTime(undefined)).toBe("—");
        expect(formatRoleTime("")).toBe("—");
        expect(formatRoleTime("not-a-date")).toBe("not-a-date");
        const local = new Date(2027, 0, 2, 3, 4, 5);
        expect(formatRoleTime(local.toISOString())).toBe("2027-01-02 03:04");
    });

    it("封面优先主图，主图缺失时退回第一张输出图片", () => {
        expect(roleCardCoverId(makeRole())).toBe("res-cover");
        expect(roleCardCoverId(makeRole({ coverResourceId: "  " }))).toBe("res-1");
        expect(roleCardCoverId(makeRole({ coverResourceId: "", imageResourceIdsJson: "not-json" }))).toBe("");
        expect(roleCardCoverId(null)).toBe("");
    });

    it("按名称过滤忽略首尾空白与英文大小写，空关键词返回全部", () => {
        const roles = [makeRole({ id: "1", name: "黑金晚宴·歌姬" }), makeRole({ id: "2", name: "Lady Evening" }), makeRole({ id: "3", name: "民国学生" })];
        expect(filterRolesByName(roles, "").map((role) => role.id)).toEqual(["1", "2", "3"]);
        expect(filterRolesByName(roles, "   ").map((role) => role.id)).toEqual(["1", "2", "3"]);
        expect(filterRolesByName(roles, " 晚宴 ").map((role) => role.id)).toEqual(["1"]);
        expect(filterRolesByName(roles, "lady").map((role) => role.id)).toEqual(["2"]);
        expect(filterRolesByName(roles, "EVENING").map((role) => role.id)).toEqual(["2"]);
        expect(filterRolesByName(roles, "不存在")).toEqual([]);
        expect(filterRolesByName(null, "x")).toEqual([]);
        expect(filterRolesByName([makeRole({ name: undefined as unknown as string })], "黑金")).toEqual([]);
        expect(filterRolesByName([makeRole({ name: undefined as unknown as string })], "")).toHaveLength(1);
    });
});

describe("character roles · 详情聚合", () => {
    it("聚合图片、提示词、生成设置、参考与模型快照", () => {
        const role = makeRole({ coverResourceId: "res-1" });
        const detail = buildRoleDetail(role);
        expect(detail.name).toBe("黑金晚宴·歌姬");
        expect(detail.images).toEqual(["res-1", "res-2"]);
        expect(detail.imageCount).toBe(2);
        expect(detail.coverId).toBe("res-1");
        expect(detail.prompt).toBe("最终提示词：高端时尚影棚，柔和主光");
        expect(detail.finalPrompt).toBe("最终提示词：高端时尚影棚，柔和主光");
        expect(detail.customPrompt).toBe("自定义人物描述");
        expect(detail.recipeError).toBe("");
        expect(detail.styleLabel).toBe("影棚大片");
        expect(detail.shotLabel).toBe("半身肖像");
        expect(detail.ratioLabel).toBe("4:5");
        expect(detail.countLabel).toBe("2 张");
        expect(detail.languageLabel).toBe("中文");
        expect(detail.references).toHaveLength(1);
        expect(detail.references[0]?.slotLabel).toBe("人物");
        expect(detail.modelName).toBe("seedream 5.5");
        expect(detail.parameters).toEqual([
            { key: "size", value: "1024x1280" },
            { key: "quality", value: "high" },
            { key: "n", value: "2" },
            { key: "transparent", value: "false" },
        ]);
    });

    it("主图不在输出列表时补到最前；提示词缺失时回退 customPrompt", () => {
        const recipeJson = JSON.stringify({ slots: [], styleId: "film", shotId: "full", language: "en", customPrompt: "仅自定义描述", ratio: "16:9", count: 1 });
        const detail = buildRoleDetail(makeRole({ coverResourceId: "res-cover", imageResourceIdsJson: JSON.stringify(["res-1", "res-2"]), recipeJson, modelSnapshotJson: "" }));
        expect(detail.images).toEqual(["res-cover", "res-1", "res-2"]);
        expect(detail.imageCount).toBe(2);
        expect(detail.prompt).toBe("仅自定义描述");
        expect(detail.finalPrompt).toBe("");
        expect(detail.styleLabel).toBe("胶片氛围");
        expect(detail.shotLabel).toBe("全身");
        expect(detail.ratioLabel).toBe("16:9");
        expect(detail.countLabel).toBe("1 张");
        expect(detail.languageLabel).toBe("English");
        expect(detail.modelName).toBe("未知模型");
        expect(detail.parameters).toEqual([]);
    });

    it("配方与快照都损坏时不崩，全部降级为默认值与错误文案", () => {
        const detail = buildRoleDetail(
            makeRole({
                coverResourceId: "",
                imageResourceIdsJson: "not-json",
                recipeJson: "{broken",
                modelSnapshotJson: "not-json",
            }),
        );
        expect(detail.images).toEqual([]);
        expect(detail.imageCount).toBe(0);
        expect(detail.coverId).toBe("");
        expect(detail.recipe).toBeNull();
        expect(detail.recipeError.length).toBeGreaterThan(0);
        expect(detail.prompt).toBe("");
        expect(detail.references).toEqual([]);
        expect(detail.styleLabel).toBe("未指定");
        expect(detail.shotLabel).toBe("未指定");
        expect(detail.ratioLabel).toBe("未指定");
        expect(detail.countLabel).toBe("未指定");
        expect(detail.languageLabel).toBe("未指定");
        expect(detail.modelName).toBe("未知模型");
        expect(detail.modelSnapshot).toEqual(emptyModelSnapshot());
        expect(detail.parameters).toEqual([]);
    });

    it("未知风格或镜头 id 原样展示，缺失名称时给出占位", () => {
        const detail = buildRoleDetail(makeRole({ recipeJson: JSON.stringify({ slots: [], styleId: "future-style", shotId: "future-shot", ratio: "", count: 3 }), name: "" }));
        expect(detail.styleLabel).toBe("future-style");
        expect(detail.shotLabel).toBe("future-shot");
        expect(detail.ratioLabel).toBe("1:1");
        expect(detail.countLabel).toBe("3 张");
        expect(detail.languageLabel).toBe("中文");
        expect(detail.name).toBe("未命名人物角色");
    });
});
