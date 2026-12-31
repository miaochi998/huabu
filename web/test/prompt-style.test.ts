import { describe, expect, test } from "bun:test";
import { applyStyleToPrompt, extractStyleBlock, hasStyleBlock, removeStyleFromPrompt } from "../src/components/composition/prompt-style";
import { applyCompositionToPrompt, removeCompositionFromPrompt } from "../src/components/composition/prompt-composition";
import { applyExpressionToPrompt, removeExpressionFromPrompt } from "../src/components/composition/prompt-expression";

const CORE_S0001 = "日光彩色负片观感，细小不规则银盐颗粒，柔和高光滚降，肤色自然，饱和度克制，真实摄影细节。细颗粒和清透的中间调，局部细节锐而不过度，亮部平滑收束。";
const CORE_S1201 = "撕纸拼贴插画，用可见毛边的彩纸组成形体，纸片层叠投影轻微，颜色清楚，边缘自然不规则，保留纸纤维。在原材料允许的范围内突出明亮表面细节与清楚轮廓，小尺度光影鲜明。";
const CORE_S2400 = "铅笔与三维融合配方，角色为简洁三维形体，表面用真实铅笔排线替代平滑明暗，纸白背景、石墨灰与少量色点。加强干性笔痕和天然纸面颗粒，降低表面光泽，形体保留安静的旧物感。";
const COMPOSITION = "唯一主体的视觉中心位于画面正中央，四周间距近似均衡；背景简化，不设置第二个竞争焦点。";
const EXPRESSION = "双侧嘴角小幅斜向上提，嘴唇闭合，面颊略抬，眉心放松。\n\n动作幅度：克制、低幅度。";

describe("prompt style block", () => {
    test("空提示词直接写入画风要求段，单行、不带卡号", () => {
        const result = applyStyleToPrompt("", CORE_S0001);
        expect(result).toBe(`画风要求：${CORE_S0001}`);
        expect(result).not.toContain("S0001");
        expect(result.split("\n").length).toBe(1);
        expect(hasStyleBlock(result)).toBe(true);
        expect(extractStyleBlock(result)).toBe(`画风要求：${CORE_S0001}`);
    });

    test("已有提示词在末尾空两行追加，原文逐字保留", () => {
        const prompt = "一块绿色三层清洁海绵放在白色台面上，柔和棚拍光。";
        const result = applyStyleToPrompt(prompt, CORE_S0001);
        expect(result).toBe(`${prompt}\n\n画风要求：${CORE_S0001}`);
        expect(result.startsWith(prompt)).toBe(true);
        expect(hasStyleBlock(result)).toBe(true);
    });

    test("再次选画风整段替换，不重复叠加，不残留旧画风", () => {
        const prompt = "撕纸拼贴风格的商品海报：绿色清洁海绵。";
        const first = applyStyleToPrompt(prompt, CORE_S1201);
        const second = applyStyleToPrompt(first, CORE_S2400);
        expect(second).toBe(`${prompt}\n\n画风要求：${CORE_S2400}`);
        expect(second.split("画风要求：").length - 1).toBe(1);
        expect(second).not.toContain("撕纸拼贴插画");
        expect(second.startsWith(prompt)).toBe(true);
    });

    test("重复的画风段只保留一段（保留第一个位置，其余删除）", () => {
        const duplicate = `开头\n画风要求：${CORE_S0001}\n中间\n画风要求：${CORE_S1201}\n结尾`;
        const fixed = applyStyleToPrompt(duplicate, CORE_S2400);
        expect(fixed.split("画风要求：").length - 1).toBe(1);
        expect(fixed).toContain(`画风要求：${CORE_S2400}`);
        expect(fixed).toContain("开头");
        expect(fixed).toContain("中间");
        expect(fixed).toContain("结尾");
    });

    test("半角冒号「画风要求:」也按画风段识别并整段替换", () => {
        const prompt = `商品主图\n画风要求:${CORE_S0001}\n光线自然`;
        const result = applyStyleToPrompt(prompt, CORE_S1201);
        expect(result.split("画风要求").length - 1).toBe(1);
        expect(result).toContain(`画风要求：${CORE_S1201}`);
        expect(result).toContain("光线自然");
        expect(result).not.toContain("日光彩色负片观感");
    });

    test("与构图要求段并存：互不覆盖", () => {
        const base = "绿色三层清洁海绵，三层结构清楚可见。";
        const withComposition = applyCompositionToPrompt(base, COMPOSITION);
        const withStyle = applyStyleToPrompt(withComposition, CORE_S0001);
        expect(withStyle).toContain(`构图要求：${COMPOSITION}`);
        expect(withStyle).toContain(`画风要求：${CORE_S0001}`);

        // 替换画风段时构图段原样保留
        const replacedStyle = applyStyleToPrompt(withStyle, CORE_S1201);
        expect(replacedStyle).toContain(`构图要求：${COMPOSITION}`);
        expect(replacedStyle).toContain(`画风要求：${CORE_S1201}`);
        expect(replacedStyle).not.toContain("日光彩色负片观感");

        // 替换构图段时画风段原样保留
        const newComposition = "大体量实体占据左右两边，中间只留一条竖向空隙。";
        const replacedComposition = applyCompositionToPrompt(replacedStyle, newComposition);
        expect(replacedComposition).toContain(`构图要求：${newComposition}`);
        expect(replacedComposition).toContain(`画风要求：${CORE_S1201}`);
        expect(replacedComposition).not.toContain(COMPOSITION);

        // 移除构图段后画风段仍在
        const withoutComposition = removeCompositionFromPrompt(replacedComposition);
        expect(withoutComposition).not.toContain("构图要求：");
        expect(withoutComposition).toContain(`画风要求：${CORE_S1201}`);
    });

    test("与表情要求多行块并存：追加在表情块之后，替换/移除画风不啃表情块", () => {
        const base = "夜晚便利店门口，一位刚下班的年轻女生独自站着，镜头缓慢推近。";
        const withExpression = applyExpressionToPrompt(base, EXPRESSION);
        const withStyle = applyStyleToPrompt(withExpression, CORE_S2400);
        expect(withStyle).toContain(`表情要求：${EXPRESSION}`);
        expect(withStyle).toContain(`画风要求：${CORE_S2400}`);
        expect(withStyle.endsWith(`\n\n画风要求：${CORE_S2400}`)).toBe(true);

        // 替换画风：表情块完整保留
        const replaced = applyStyleToPrompt(withStyle, CORE_S0001);
        expect(replaced).toContain(`表情要求：${EXPRESSION}`);
        expect(replaced).toContain(`画风要求：${CORE_S0001}`);
        expect(replaced).not.toContain("铅笔与三维融合配方");

        // 移除画风：表情块还在
        const withoutStyle = removeStyleFromPrompt(replaced);
        expect(withoutStyle).not.toContain("画风要求：");
        expect(withoutStyle).toContain(`表情要求：${EXPRESSION}`);
        expect(withoutStyle.startsWith(base)).toBe(true);

        // 移除表情：画风段还在（画风在前、表情在后时）
        const withStyleFirst = applyStyleToPrompt(base, CORE_S0001);
        const both = applyExpressionToPrompt(withStyleFirst, EXPRESSION);
        const withoutExpression = removeExpressionFromPrompt(both);
        expect(withoutExpression).not.toContain("表情要求：");
        expect(withoutExpression).toContain(`画风要求：${CORE_S0001}`);
    });

    test("三段共存：构图 + 表情 + 画风，各自独立替换", () => {
        const base = "绿色三层清洁海绵的产品主图。";
        const all = applyStyleToPrompt(applyExpressionToPrompt(applyCompositionToPrompt(base, COMPOSITION), EXPRESSION), CORE_S0001);
        expect(all).toContain(`构图要求：${COMPOSITION}`);
        expect(all).toContain(`表情要求：${EXPRESSION}`);
        expect(all).toContain(`画风要求：${CORE_S0001}`);
        expect(all.split("画风要求：").length - 1).toBe(1);
        expect(all.split("构图要求：").length - 1).toBe(1);
        expect(all.split("表情要求：").length - 1).toBe(1);

        const next = applyStyleToPrompt(all, CORE_S2400);
        expect(next).toContain(`构图要求：${COMPOSITION}`);
        expect(next).toContain(`表情要求：${EXPRESSION}`);
        expect(next).toContain(`画风要求：${CORE_S2400}`);
        expect(next).not.toContain("日光彩色负片观感");
    });

    test("只移除画风段：没有画风段时原样返回，空 core 忽略", () => {
        const prompt = `主体描述\n\n画风要求：${CORE_S0001}`;
        expect(removeStyleFromPrompt(prompt)).toBe("主体描述");
        const noStyle = `主体描述\n\n构图要求：${COMPOSITION}`;
        expect(removeStyleFromPrompt(noStyle)).toBe(noStyle);
        expect(hasStyleBlock(noStyle)).toBe(false);
        expect(applyStyleToPrompt(noStyle, "   ")).toBe(noStyle);
        expect(applyStyleToPrompt("", "")).toBe("");
    });

    test("core 正文逐字保留（含标点/英文/数字），仅清理首尾空白", () => {
        const core = "官方新版 core 示例：用 3D 与铅笔排线，150% 保留纸纤维；不出现可读文字。";
        const result = applyStyleToPrompt("主体", `  ${core}  `);
        expect(result).toBe(`主体\n\n画风要求：${core}`);
        expect(extractStyleBlock(result)).toBe(`画风要求：${core}`);
    });
});
