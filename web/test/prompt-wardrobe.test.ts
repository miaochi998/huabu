import { describe, expect, test } from "bun:test";
import { applyWardrobeToPrompt, extractWardrobeBlock, hasWardrobeBlock, removeWardrobeFromPrompt, suggestLookName } from "../src/components/composition/prompt-wardrobe";
import { applyCompositionToPrompt } from "../src/components/composition/prompt-composition";
import { applyExpressionToPrompt } from "../src/components/composition/prompt-expression";
import { applyStyleToPrompt } from "../src/components/composition/prompt-style";

const SETTING_T61F =
    "上装：黑色绉纱及膝连衣裙，方领、细肩带、轻收腰。下装：一条黑色半透明全脚连裤袜，完整腰部与双腿平铺展示。外搭：奶油白轻薄羊绒长披肩，平整展开。鞋履：一双黑色缎面尖头细高跟鞋，完整鞋跟。包袋：黑色硬壳小晚宴手包，双珍珠框口扣。配饰：一对银托珍珠垂坠耳饰。发型：复古侧分波浪，露出耳饰。妆容：细黑眼线，清晰红唇，克制高光。";
const SETTING_EN = [
    "TOP: women black crepe knee-length little black dress, square neckline, slim shoulder straps and defined waist.",
    "BOTTOM: one complete pair of sheer black pantyhose, waistband and both covered feet fully visible, laid flat without body.",
    "Hair and makeup: vintage side-parted waves with visible earrings, fine black eyeliner, defined red lips, restrained highlight.",
].join("\n");
const SETTING_OTHER = "上装：浅蓝棉质商务长袖衬衫，尖领，干净门襟。外搭：深蓝色羊毛单排扣西装，两粒扣，平驳领。发型：整齐侧分短发，发顶适度蓬松。妆容：自然底妆，整齐眉形。";

describe("prompt wardrobe block", () => {
    test("空提示词直接写入妆造要求段，不含造型编号", () => {
        const result = applyWardrobeToPrompt("", SETTING_T61F);
        expect(result).toBe(`妆造要求：${SETTING_T61F}`);
        expect(hasWardrobeBlock(result)).toBe(true);
        expect(extractWardrobeBlock(result)).toBe(`妆造要求：${SETTING_T61F}`);
        expect(result).not.toContain("t61-f");
        expect(result).not.toContain("全身定妆照");
        expect(result).not.toContain("影棚");
    });

    test("已有提示词在末尾空两行追加，原文逐字保留", () => {
        const prompt = "雨夜街角，一名女子撑伞回头，电影感霓虹。";
        const result = applyWardrobeToPrompt(prompt, SETTING_T61F);
        expect(result).toBe(`${prompt}\n\n妆造要求：${SETTING_T61F}`);
        expect(result.startsWith(prompt)).toBe(true);
        expect(result.split("妆造要求：").length - 1).toBe(1);
    });

    test("再次选妆造整段替换，不重复叠加，不残留旧造型", () => {
        const prompt = "人物站在海边，日落侧逆光。";
        const first = applyWardrobeToPrompt(prompt, SETTING_T61F);
        const second = applyWardrobeToPrompt(first, SETTING_OTHER);
        expect(second).toBe(`${prompt}\n\n妆造要求：${SETTING_OTHER}`);
        expect(second.split("妆造要求：").length - 1).toBe(1);
        expect(second).not.toContain("黑色绉纱");
        expect(second.startsWith(prompt)).toBe(true);
    });

    test("多行妆造块只替换到下一个「…要求：」段之前，后续段落保留", () => {
        const prompt = `雨夜街角，一名女子撑伞回头。\n\n妆造要求：旧的上装。\n旧的发型。\n\n画风要求：雨夜霓虹电影感。`;
        const result = applyWardrobeToPrompt(prompt, SETTING_EN);
        expect(result).toBe(`雨夜街角，一名女子撑伞回头。\n\n妆造要求：${SETTING_EN}\n\n画风要求：雨夜霓虹电影感。`);
        expect(result).not.toContain("旧的上装");
        expect(result).not.toContain("旧的发型");
        expect(extractWardrobeBlock(result)).toBe(`妆造要求：${SETTING_EN}`);
    });

    test("多行妆造块移除时不影响后面的画风段", () => {
        const prompt = `雨夜街角。\n\n妆造要求：${SETTING_EN}\n\n画风要求：雨夜霓虹电影感。`;
        const removed = removeWardrobeFromPrompt(prompt);
        expect(removed).toBe("雨夜街角。\n\n画风要求：雨夜霓虹电影感。");
        expect(removed).not.toContain("TOP:");
        expect(hasWardrobeBlock(removed)).toBe(false);
    });

    test("重复的妆造段只保留一段（保留第一个位置，其余删除）", () => {
        const duplicate = `开头\n妆造要求：旧一\n画风要求：A\n中间\n妆造要求：旧二\n光线要求：B\n结尾`;
        const fixed = applyWardrobeToPrompt(duplicate, SETTING_OTHER);
        expect(fixed.split("妆造要求：").length - 1).toBe(1);
        expect(fixed).toContain(`妆造要求：${SETTING_OTHER}`);
        expect(fixed).toContain("开头");
        expect(fixed).toContain("中间");
        expect(fixed).toContain("结尾");
        expect(fixed).toContain("画风要求：A");
        expect(fixed).toContain("光线要求：B");
        expect(fixed).not.toContain("旧一");
        expect(fixed).not.toContain("旧二");
    });

    test("半角冒号「妆造要求:」也按妆造段识别并整段替换", () => {
        const prompt = `人物肖像\n妆造要求:旧的造型\n画风要求：自然光`;
        const result = applyWardrobeToPrompt(prompt, SETTING_OTHER);
        expect(result.split("妆造要求").length - 1).toBe(1);
        expect(result).toContain(`妆造要求：${SETTING_OTHER}`);
        expect(result).toContain("画风要求：自然光");
        expect(result).not.toContain("旧的造型");
    });

    test("与构图/表情/画风段并存：互不覆盖", () => {
        const base = "绿色三层清洁海绵放在白色台面上，柔和棚拍光。";
        const composition = "唯一主体的视觉中心位于画面正中央，四周间距近似均衡；背景简化，不设置第二个竞争焦点。";
        const expression = "双侧嘴角小幅斜向上提，嘴唇闭合。\n\n动作幅度：克制、低幅度。";
        const style = "日光彩色负片观感，细小不规则银盐颗粒，柔和高光滚降。";
        let prompt = applyCompositionToPrompt(base, composition);
        prompt = applyExpressionToPrompt(prompt, expression);
        prompt = applyStyleToPrompt(prompt, style);
        const withWardrobe = applyWardrobeToPrompt(prompt, SETTING_T61F);
        expect(withWardrobe).toContain(`构图要求：${composition}`);
        expect(withWardrobe).toContain(`表情要求：${expression}`);
        expect(withWardrobe).toContain(`画风要求：${style}`);
        expect(withWardrobe).toContain(`妆造要求：${SETTING_T61F}`);
        // 再换一套妆造，前三段逐字不变
        const replaced = applyWardrobeToPrompt(withWardrobe, SETTING_OTHER);
        expect(replaced).toContain(`构图要求：${composition}`);
        expect(replaced).toContain(`表情要求：${expression}`);
        expect(replaced).toContain(`画风要求：${style}`);
        expect(replaced).toContain(`妆造要求：${SETTING_OTHER}`);
        expect(replaced).not.toContain("黑色绉纱");
        // 移除妆造后其余三段保留
        const removed = removeWardrobeFromPrompt(replaced);
        expect(removed).toBe(prompt);
        expect(removed).not.toContain("妆造要求");
    });

    test("空造型文本不写入、不报错", () => {
        const prompt = "人物肖像";
        expect(applyWardrobeToPrompt(prompt, "")).toBe(prompt);
        expect(applyWardrobeToPrompt(prompt, "   \n ")).toBe(prompt);
        expect(applyWardrobeToPrompt("", "")).toBe("");
        expect(removeWardrobeFromPrompt(prompt)).toBe(prompt);
        expect(hasWardrobeBlock(prompt)).toBe(false);
        expect(extractWardrobeBlock(prompt)).toBe("");
    });
});

describe("wardrobe look name suggestion", () => {
    test("造型名为空时带入妆造名（如「黑色晚宴 · 女士」）", () => {
        expect(suggestLookName("", "黑色晚宴 · 女士")).toBe("黑色晚宴 · 女士");
        expect(suggestLookName("   ", "陶土午后")).toBe("陶土午后");
    });

    test("已填写的造型名不被覆盖（保留原值）", () => {
        expect(suggestLookName("外门弟子", "黑色晚宴 · 女士")).toBe("外门弟子");
        expect(suggestLookName(" 霸道总裁 ", "黑色晚宴 · 女士")).toBe(" 霸道总裁 ");
    });

    test("超过上限截断到 60 字；妆造名为空时保持原样", () => {
        const longName = "很长的妆造名".repeat(20);
        expect(suggestLookName("", longName)).toBe(longName.slice(0, 60));
        expect(suggestLookName("", "")).toBe("");
        expect(suggestLookName("", "   ")).toBe("");
        expect(suggestLookName("已有名", "")).toBe("已有名");
    });
});
