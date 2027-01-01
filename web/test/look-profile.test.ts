import { describe, expect, test } from "bun:test";
import { applyLookProfileSource, buildLookProfile, describeLookProfileSources, parseLookProfile, previewLookProfileJson, sourcesFromLookProfile, stringifyLookProfile, LOOK_PROFILE_SCHEMA } from "../src/lib/drama/look-profile";

const NOW = "2027-01-01T05:00:00.000Z";

describe("drama look profile", () => {
    test("无来源不生成档案；只有妆造间整套也可生成", () => {
        expect(buildLookProfile({}, { name: "造型一", appearance: "上装：衬衫。", now: NOW })).toBeNull();
        expect(buildLookProfile(null, { name: "x", appearance: "y", now: NOW })).toBeNull();
        const p = buildLookProfile({ wardrobe: { lookId: "t41-f", name: "都会谈判桌" } }, { name: "女总裁", appearance: "上装：黑色西装。", now: NOW });
        expect(p).not.toBeNull();
        expect(p!.schema).toBe(LOOK_PROFILE_SCHEMA);
        expect(p!.name).toBe("女总裁");
        expect(p!.lookBase).toEqual({ source: "wardrobe", version: "local", lookId: "t41-f", name: "都会谈判桌" });
        expect(p!.resolved).toEqual({ appearanceText: "上装：黑色西装。", chars: 8, buildAt: NOW });
        expect(p!.roleBase).toBeUndefined();
        expect(p!.refinements).toBeUndefined();
    });

    test("累积整套+角色本体+细化来源；空 lookId 不覆盖已有整套", () => {
        let s = applyLookProfileSource(null, { wardrobe: { lookId: "t41-f", name: "都会谈判桌" } });
        s = applyLookProfileSource(s, { role: { entryIds: ["AG002", "BO011", "AG002", "", " BO021 "], cardName: "女总裁外观" } });
        s = applyLookProfileSource(s, { refine: { entryIds: ["HS014"], sourceName: "秋日旧书店的文科助教" } });
        s = applyLookProfileSource(s, { wardrobe: { lookId: "", name: "不应覆盖" } });
        expect(s.wardrobe).toEqual({ lookId: "t41-f", name: "都会谈判桌" });
        expect(s.role).toEqual({ entryIds: ["AG002", "BO011", "BO021"], cardName: "女总裁外观" });
        expect(s.refine).toEqual({ entryIds: ["HS014"], sourceName: "秋日旧书店的文科助教" });
        const p = buildLookProfile(s, { name: "林晚", appearance: "上装：象牙白衬衫。 \n", gender: "女装", now: NOW });
        expect(p!.gender).toBe("女装");
        expect(p!.roleBase).toEqual({ source: "female-atlas", version: "81.2", entryIds: ["AG002", "BO011", "BO021"], cardName: "女总裁外观" });
        expect(p!.refinements).toEqual({ entryIds: ["HS014"], sourceName: "秋日旧书店的文科助教" });
        expect(p!.resolved.appearanceText).toBe("上装：象牙白衬衫。");
        expect(p!.resolved.chars).toBe(9);
    });

    test("再次应用替换同类来源（新整套/新细化覆盖旧的）", () => {
        let s = applyLookProfileSource(null, { wardrobe: { lookId: "t41-f", name: "都会谈判桌" } });
        s = applyLookProfileSource(s, { refine: { entryIds: ["HS014"], sourceName: "A" } });
        s = applyLookProfileSource(s, { wardrobe: { lookId: "t61-f", name: "黑色晚宴 · 女士" } });
        s = applyLookProfileSource(s, { refine: { entryIds: ["HN010"], sourceName: "B" } });
        expect(s.wardrobe?.lookId).toBe("t61-f");
        expect(s.refine?.entryIds).toEqual(["HN010"]);
    });

    test("序列化后可解析还原来源；非法/空/非本 schema 返回 null", () => {
        const s = applyLookProfileSource(null, { wardrobe: { lookId: "t41-f", name: "都会谈判桌" }, refine: { entryIds: ["HS014"], sourceName: "示例" } });
        const p = buildLookProfile(s, { name: "林晚", appearance: "外观文本", now: NOW })!;
        const raw = stringifyLookProfile(p);
        expect(raw).toContain('"schema":"huabu.look-profile/1"');
        expect(raw).not.toContain("外观要求：");
        const parsed = parseLookProfile(raw);
        expect(parsed).not.toBeNull();
        expect(sourcesFromLookProfile(parsed)).toEqual(s);
        expect(parseLookProfile("")).toBeNull();
        expect(parseLookProfile("not-json")).toBeNull();
        expect(parseLookProfile('{"schema":"other"}')).toBeNull();
        expect(parseLookProfile("[]")).toBeNull();
        expect(parseLookProfile(null)).toBeNull();
        expect(stringifyLookProfile(null)).toBe("");
        expect(sourcesFromLookProfile(null)).toEqual({});
    });

    test("界面摘要与命名兜底", () => {
        const s = applyLookProfileSource(null, { wardrobe: { lookId: "l02", name: "陶土午后" }, refine: { entryIds: ["HC001"], sourceName: "寸短发" } });
        expect(describeLookProfileSources(s)).toBe("造型档案：妆造间整套 陶土午后 · 女性之美细化 1 条词条");
        expect(describeLookProfileSources(null)).toBe("");
        const p = buildLookProfile({ role: { entryIds: ["FA001"], cardName: "角色示例" } }, { name: "  ", appearance: "", now: NOW });
        expect(p!.resolved.chars).toBe(0);
        expect(p!.roleBase?.entryIds).toEqual(["FA001"]);
        expect(p!.name).toBe("角色示例");
        const s2 = applyLookProfileSource(null, { role: { entryIds: ["FA001", "SK001"] } });
        expect(describeLookProfileSources(s2)).toContain("女性之美本体 2 条词条");
    });

    test("画布角色卡造型档案文本域的即时校验与摘要", () => {
        expect(previewLookProfileJson("")).toEqual({ state: "empty" });
        expect(previewLookProfileJson("   ")).toEqual({ state: "empty" });
        expect(previewLookProfileJson(null)).toEqual({ state: "empty" });
        expect(previewLookProfileJson("not-json")).toEqual({ state: "invalid", message: "造型档案 JSON 格式有误" });
        expect(previewLookProfileJson("[1,2]")).toEqual({ state: "invalid", message: "造型档案必须是 JSON 对象" });
        expect(previewLookProfileJson('"text"')).toEqual({ state: "invalid", message: "造型档案必须是 JSON 对象" });
        expect(previewLookProfileJson('{"foo":"bar"}')).toEqual({ state: "object" });
        const p = buildLookProfile({ wardrobe: { lookId: "l02", name: "陶土午后" }, refine: { entryIds: ["HC001"], sourceName: "寸短发" } }, { name: "林晚", appearance: "上装：衬衫。", now: NOW });
        const preview = previewLookProfileJson(JSON.stringify(p));
        expect(preview).toEqual({ state: "valid", summary: "造型档案：妆造间整套 陶土午后 · 女性之美细化 1 条词条", name: "林晚", chars: 6 });
        // 对象（画布 definition.lookProfile 里存的形态）经 JSON.stringify 后同样识别为 valid。
        expect(previewLookProfileJson(JSON.stringify(p, null, 2))).toEqual(preview);
    });
});
