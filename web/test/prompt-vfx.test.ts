import { describe, expect, test } from "bun:test";
import { applyVfxToPrompt, buildVfxLine, buildVfxRequirement, extractVfxBlock, hasVfxBlock, removeVfxFromPrompt } from "../src/components/composition/prompt-vfx";

const BEATS_A = ["暗红绒幕前，一只戴黑手套的手停在画面中央，拇指上亮起一粒橙光", "火苗依次踏过四个指关节，在小指上卷出细小的火冠", "手掌摊开，火冠散成上升的余烬"];
const BEATS_B = ["清晨茶园石槽底部鼓起一片圆泡", "泉水顶开细沙直上半人高，外侧细流分层垂回", "主水柱缩成短涌，浅沙在泉眼边重新堆出小丘"];
const LINE_A = `开场，${BEATS_A[0]}；推进，${BEATS_A[1]}；收束，${BEATS_A[2]}。`;

describe("prompt vfx block", () => {
    test("三拍写成开场/推进/收束，不带 4 秒、绝对秒点、编号或机位", () => {
        const result = applyVfxToPrompt("", BEATS_A, "固定近景");
        expect(result).toBe(`特效要求：${LINE_A}`);
        expect(result).not.toContain("4秒");
        expect(result).not.toContain("0–1秒");
        expect(result).not.toContain("1–3秒");
        expect(result).not.toContain("3–4秒");
        expect(result).not.toContain("FX-");
        expect(result).not.toContain("固定近景");
        expect(result).not.toContain("机位建议");
        expect(result.split("\n").length).toBe(1);
        expect(hasVfxBlock(result)).toBe(true);
        expect(buildVfxLine(BEATS_A)).toBe(LINE_A);
    });

    test("已有提示词末尾空两行追加，原文逐字保留", () => {
        const prompt = "水槽里的绿色清洁海绵被水流冲过，产品标签清晰。";
        const result = applyVfxToPrompt(prompt, BEATS_B, "侧面中景");
        expect(result).toBe(`${prompt}\n\n特效要求：开场，${BEATS_B[0]}；推进，${BEATS_B[1]}；收束，${BEATS_B[2]}。`);
        expect(result.startsWith(prompt)).toBe(true);
    });

    test("再次选特效整段替换，不重复叠加，不残留旧拍文", () => {
        const prompt = "商品视频：一瓶清洁剂立在台面。";
        const first = applyVfxToPrompt(prompt, BEATS_A);
        const second = applyVfxToPrompt(first, BEATS_B);
        expect(second).toBe(`${prompt}\n\n特效要求：开场，${BEATS_B[0]}；推进，${BEATS_B[1]}；收束，${BEATS_B[2]}。`);
        expect(second.split("特效要求：").length - 1).toBe(1);
        expect(second).not.toContain("火冠");
        expect(second).toContain("清洁剂");
    });

    test("与其他参考段共存：只替换特效块，不动构图/画风/妆造/外观段", () => {
        const prompt = `水花冲过台面。\n\n构图要求：主体居中。\n\n画风要求：日光彩色负片观感。\n\n妆造要求：白色围裙。\n\n外观要求：短发。`;
        const once = applyVfxToPrompt(prompt, BEATS_A);
        expect(once).toContain("构图要求：主体居中。");
        expect(once).toContain("画风要求：日光彩色负片观感。");
        expect(once).toContain("妆造要求：白色围裙。");
        expect(once).toContain("外观要求：短发。");
        const twice = applyVfxToPrompt(once, BEATS_B);
        expect(twice).toContain("构图要求：主体居中。");
        expect(twice).toContain("外观要求：短发。");
        expect(twice).toContain(`特效要求：开场，${BEATS_B[0]}`);
        expect(twice).not.toContain("火冠");
        expect(twice.split("特效要求：").length - 1).toBe(1);
    });

    test("withCamera 时另起一行写机位建议；改回不带机位时旧机位行一起移除", () => {
        const withCamera = applyVfxToPrompt("商品特写。", BEATS_B, "宽幅中远景，保留前后两次效果的因果", true);
        expect(withCamera).toContain("特效要求：开场，");
        expect(withCamera).toContain("\n机位建议：宽幅中远景，保留前后两次效果的因果。");
        expect(extractVfxBlock(withCamera)).toBe(`特效要求：开场，${BEATS_B[0]}；推进，${BEATS_B[1]}；收束，${BEATS_B[2]}。\n机位建议：宽幅中远景，保留前后两次效果的因果。`);
        const withoutCamera = applyVfxToPrompt(withCamera, BEATS_A);
        expect(withoutCamera).not.toContain("机位建议");
        expect(withoutCamera).not.toContain("宽幅中远景");
        expect(withoutCamera).toBe(`商品特写。\n\n特效要求：${LINE_A}`);
    });

    test("重复的特效块只保留第一处，其余移除", () => {
        const duplicate = `开头\n特效要求：开场，旧一；推进，旧二；收束，旧三。\n中间\n特效要求：开场，旧甲；推进，旧乙；收束，旧丙。\n结尾`;
        const fixed = applyVfxToPrompt(duplicate, BEATS_A);
        expect(fixed.split("特效要求：").length - 1).toBe(1);
        expect(fixed).toContain(`特效要求：${LINE_A}`);
        expect(fixed).toContain("开头");
        expect(fixed).toContain("中间");
        expect(fixed).toContain("结尾");
        expect(fixed).not.toContain("旧一");
        expect(fixed).not.toContain("旧甲");
    });

    test("半角冒号「特效要求:」也识别并整段替换", () => {
        const prompt = "商品台面。\n特效要求: 开场，旧；推进，旧；收束，旧。";
        const result = applyVfxToPrompt(prompt, BEATS_B);
        expect(result).toBe(`商品台面。\n特效要求：开场，${BEATS_B[0]}；推进，${BEATS_B[1]}；收束，${BEATS_B[2]}。`);
        expect(hasVfxBlock(result)).toBe(true);
    });

    test("removeVfxFromPrompt 移除特效块（含可选机位行），其他段与用户原文保持不变", () => {
        const prompt = "商品台面。\n\n构图要求：主体居中。";
        const withVfx = applyVfxToPrompt(prompt, BEATS_B, "低角度中景", true);
        expect(removeVfxFromPrompt(withVfx)).toBe(prompt);
        expect(removeVfxFromPrompt(prompt)).toBe(prompt);
        expect(removeVfxFromPrompt("")).toBe("");
    });

    test("空拍文不写入；拍文内换行折叠为空格，最多取三拍", () => {
        expect(applyVfxToPrompt("原文", [])).toBe("原文");
        expect(buildVfxRequirement(["", "  "])).toBe("");
        expect(applyVfxToPrompt("原文", ["第一行\n第二行", " 推进 ", "收束", "第四拍"])).toBe("原文\n\n特效要求：开场，第一行 第二行；推进，推进；收束，收束。");
        expect(buildVfxLine(["只有一拍"])).toBe("开场，只有一拍。");
    });
});
