import { describe, expect, test } from "bun:test";
import { applyExpressionToPrompt, hasExpressionBlock, removeExpressionFromPrompt } from "../src/components/composition/prompt-expression";
import { applyCompositionToPrompt } from "../src/components/composition/prompt-composition";

const ZH_IMAGE = "眉头内侧轻抬并向中间靠拢，嘴角小幅下沉，双唇闭住。\n\n动作幅度：克制、低幅度。";
const ZH_VIDEO = "眉头内侧轻抬并向中间靠拢，嘴角小幅下沉，双唇闭住。\n\n动作幅度：明显、强烈但不变形。\n\n动作过程：听见话语 → 内眉轻抬嘴角下落 → 把回应咽回去。\n\n动作出现后短暂停留，再自然收回；保持呼吸与面部结构稳定。";
const EN_IMAGE = "Inner brows lift and draw together slightly, mouth corners fall a little and lips stay closed as if stopping a reply.\n\nMovement amplitude: restrained and subtle.";
const COMPOSITION = "唯一主体的视觉中心位于画面正中央，四周间距近似均衡；背景简化，不设置第二个竞争焦点。";

describe("prompt expression block", () => {
    test("空提示词直接写入表情要求段，不加卡号", () => {
        const result = applyExpressionToPrompt("", ZH_IMAGE);
        expect(result).toBe(`表情要求：${ZH_IMAGE}`);
        expect(result).not.toContain("e017");
    });

    test("已有提示词在末尾空两行追加，原文逐字保留", () => {
        const prompt = "片场：夜晚便利店门口，女主刚下班，镜头缓慢推近。";
        const result = applyExpressionToPrompt(prompt, ZH_IMAGE);
        expect(result).toBe(`${prompt}\n\n表情要求：${ZH_IMAGE}`);
        expect(result.startsWith(prompt)).toBe(true);
        expect(hasExpressionBlock(result)).toBe(true);
    });

    test("多行视频表情段可整块替换，不重复叠加", () => {
        const prompt = "女主独自站在便利店门口。";
        const first = applyExpressionToPrompt(prompt, ZH_IMAGE);
        const second = applyExpressionToPrompt(first, ZH_VIDEO);
        expect(second).toBe(`${prompt}\n\n表情要求：${ZH_VIDEO}`);
        expect(second.split("表情要求：").length - 1).toBe(1);
        expect(second).not.toContain("克制、低幅度");
        expect(second).toContain("动作过程：听见话语");
    });

    test("英文表情同样支持追加与替换", () => {
        const prompt = "Night convenience store entrance, a tired young woman alone.";
        const first = applyExpressionToPrompt(prompt, EN_IMAGE);
        expect(first).toBe(`${prompt}\n\n表情要求：${EN_IMAGE}`);
        const second = applyExpressionToPrompt(first, "Inner brows lift.\n\nMovement amplitude: strong but anatomically stable.");
        expect(second).toContain("表情要求：Inner brows lift.");
        expect(second).not.toContain("lips stay closed");
        expect(second.startsWith(prompt)).toBe(true);
    });

    test("与构图要求段并存：先构图后表情、先表情后构图互不覆盖", () => {
        const base = "一块浅绿色清洁海绵放在纯白台面上。";
        const withComposition = applyCompositionToPrompt(base, COMPOSITION);
        const withBoth = applyExpressionToPrompt(withComposition, ZH_IMAGE);
        expect(withBoth).toContain(`构图要求：${COMPOSITION}`);
        expect(withBoth).toContain(`表情要求：${ZH_IMAGE}`);

        // 替换表情块时构图段原样保留
        const replaced = applyExpressionToPrompt(withBoth, ZH_VIDEO);
        expect(replaced).toContain(`构图要求：${COMPOSITION}`);
        expect(replaced).toContain(`表情要求：${ZH_VIDEO}`);
        expect(replaced).not.toContain("克制、低幅度");

        // 替换构图块时表情块原样保留
        const newComposition = "大体量实体占据左右两边，中间只留一条竖向空隙。";
        const replacedComposition = applyCompositionToPrompt(replaced, newComposition);
        expect(replacedComposition).toContain(`构图要求：${newComposition}`);
        expect(replacedComposition).not.toContain(COMPOSITION);
        expect(replacedComposition).toContain(`表情要求：${ZH_VIDEO}`);
        expect(replacedComposition.split("表情要求：").length - 1).toBe(1);
    });

    test("先表情后构图：替换表情时后面的构图段保留", () => {
        const base = "女主站在展厅里。";
        const withExpression = applyExpressionToPrompt(base, ZH_IMAGE);
        const withComposition = applyCompositionToPrompt(withExpression, COMPOSITION);
        const replaced = applyExpressionToPrompt(withComposition, ZH_VIDEO);
        expect(replaced.startsWith(base)).toBe(true);
        expect(replaced).toContain(`构图要求：${COMPOSITION}`);
        expect(replaced).toContain(`表情要求：${ZH_VIDEO}`);
        expect(replaced.split("表情要求：").length - 1).toBe(1);
        expect(replaced.split("构图要求：").length - 1).toBe(1);
    });

    test("移除表情段恢复原文，且不动构图段", () => {
        const base = "女主站在展厅里。";
        const withExpression = applyExpressionToPrompt(base, ZH_VIDEO);
        expect(removeExpressionFromPrompt(withExpression)).toBe(base);
        expect(removeExpressionFromPrompt(withExpression)).not.toContain("表情要求");

        const withBoth = applyExpressionToPrompt(applyCompositionToPrompt(base, COMPOSITION), ZH_VIDEO);
        expect(removeExpressionFromPrompt(withBoth)).toBe(`${base}\n\n构图要求：${COMPOSITION}`);
    });

    test("只有表情段时移除后为空；空 text 不改动提示词", () => {
        expect(removeExpressionFromPrompt(applyExpressionToPrompt("", ZH_IMAGE))).toBe("");
        const prompt = "原提示词不改";
        expect(applyExpressionToPrompt(prompt, "   ")).toBe(prompt);
    });

    test("二次替换结果稳定（替换后再替换回第一版）", () => {
        const prompt = "女主在海边，黄昏光线。";
        const a = applyExpressionToPrompt(prompt, ZH_IMAGE);
        const b = applyExpressionToPrompt(a, ZH_VIDEO);
        expect(applyExpressionToPrompt(b, ZH_IMAGE)).toBe(a);
    });
});
