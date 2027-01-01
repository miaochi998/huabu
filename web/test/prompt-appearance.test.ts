import { describe, expect, test } from "bun:test";
import {
    applyAppearanceRefinement,
    applyAppearanceToPrompt,
    extractAppearanceBlock,
    extractAppearanceRefinement,
    hasAppearanceBlock,
    hasAppearanceRefinement,
    removeAppearanceFromPrompt,
    removeAppearanceRefinement,
} from "../src/components/composition/prompt-appearance";
import { applyCompositionToPrompt } from "../src/components/composition/prompt-composition";
import { applyExpressionToPrompt } from "../src/components/composition/prompt-expression";
import { applyStyleToPrompt } from "../src/components/composition/prompt-style";
import { applyWardrobeToPrompt } from "../src/components/composition/prompt-wardrobe";

const APP_ZH = "长发盘成高髻，珠顶簪横穿侧髻，两条短细链垂在髻侧；佩戴珠顶双链发簪，固定在高盘髻侧部。";
const APP_MULTI = ["精工细作的低盘发，木素簪压住发髻。", "淡棕眉、细眼线，低饱和朱砂唇。", "双脚均衡站立，双手身前交叠。"].join("\n");
const WARDROBE_T61F =
    "上装：黑色绉纱及膝连衣裙，方领、细肩带、轻收腰。下装：一条黑色半透明全脚连裤袜，完整腰部与双腿平铺展示。外搭：奶油白轻薄羊绒长披肩，平整展开。鞋履：一双黑色缎面尖头细高跟鞋，完整鞋跟。包袋：黑色硬壳小晚宴手包，双珍珠框口扣。配饰：一对银托珍珠垂坠耳饰。发型：复古侧分波浪，露出耳饰。妆容：细黑眼线，清晰红唇，克制高光。";

describe("prompt appearance block", () => {
    test("空提示词直接写入外观要求段", () => {
        const result = applyAppearanceToPrompt("", APP_ZH);
        expect(result).toBe(`外观要求：${APP_ZH}`);
        expect(hasAppearanceBlock(result)).toBe(true);
        expect(extractAppearanceBlock(result)).toBe(`外观要求：${APP_ZH}`);
    });

    test("已有提示词末尾空两行追加，原文逐字保留", () => {
        const prompt = "雨夜街头，一位女性撑着透明伞回头。";
        const result = applyAppearanceToPrompt(prompt, APP_ZH);
        expect(result).toBe(`${prompt}\n\n外观要求：${APP_ZH}`);
        expect(result.startsWith(prompt)).toBe(true);
    });

    test("多行外观块整段替换，保留后面的画风段", () => {
        const prompt = `雨夜街头。\n\n外观要求：旧的第一行\n旧的第二行\n\n画风要求：雨夜霓虹电影感。`;
        const result = applyAppearanceToPrompt(prompt, APP_MULTI);
        expect(result).toBe(`雨夜街头。\n\n外观要求：${APP_MULTI}\n\n画风要求：雨夜霓虹电影感。`);
        expect(result).not.toContain("旧的第一行");
        expect(result.split("外观要求：").length - 1).toBe(1);
    });

    test("重复外观段只保留第一段位置（后续删除）", () => {
        const dup = `开头\n外观要求：旧一\n画风要求：A\n中间\n外观要求：旧二\n光线要求：B\n结尾`;
        const fixed = applyAppearanceToPrompt(dup, APP_ZH);
        expect(fixed.split("外观要求：").length - 1).toBe(1);
        expect(fixed).toContain(`外观要求：${APP_ZH}`);
        expect(fixed).toContain("开头");
        expect(fixed).toContain("画风要求：A");
        expect(fixed).toContain("中间");
        expect(fixed).toContain("光线要求：B");
        expect(fixed).toContain("结尾");
        expect(fixed).not.toContain("旧一");
        expect(fixed).not.toContain("旧二");
    });

    test("半角冒号识别", () => {
        const result = applyAppearanceToPrompt("人物\n外观要求:旧的\n画风要求：自然光", APP_ZH);
        expect(result).toContain(`外观要求：${APP_ZH}`);
        expect(result).toContain("画风要求：自然光");
        expect(result).not.toContain("旧的");
    });

    test("与构图/表情/画风/妆造段并存：互不覆盖", () => {
        const base = "人物站在海边，日落侧逆光。";
        let prompt = applyCompositionToPrompt(base, "主体居中，四周留白均衡。");
        prompt = applyExpressionToPrompt(prompt, "嘴角只是很轻地上扬。\n\n动作幅度：克制、低幅度。");
        prompt = applyStyleToPrompt(prompt, "日光彩色负片观感，细小不规则银盐颗粒。");
        prompt = applyWardrobeToPrompt(prompt, WARDROBE_T61F);
        const withAppearance = applyAppearanceToPrompt(prompt, APP_ZH);
        expect(withAppearance).toContain("构图要求：主体居中，四周留白均衡。");
        expect(withAppearance).toContain("表情要求：嘴角只是很轻地上扬。");
        expect(withAppearance).toContain("画风要求：日光彩色负片观感，细小不规则银盐颗粒。");
        expect(withAppearance).toContain(`妆造要求：${WARDROBE_T61F}`);
        expect(withAppearance).toContain(`外观要求：${APP_ZH}`);
        const replaced = applyAppearanceToPrompt(withAppearance, APP_MULTI);
        expect(replaced).toContain(`妆造要求：${WARDROBE_T61F}`);
        expect(replaced).toContain(`外观要求：${APP_MULTI}`);
        expect(replaced).not.toContain(APP_ZH);
        const removed = removeAppearanceFromPrompt(replaced);
        expect(removed).toBe(prompt);
        expect(hasAppearanceBlock(removed)).toBe(false);
        expect(extractAppearanceBlock(removed)).toBe("");
    });

    test("空外观文本忽略", () => {
        expect(applyAppearanceToPrompt("原句", "")).toBe("原句");
        expect(applyAppearanceToPrompt("原句", "  \n ")).toBe("原句");
        expect(applyAppearanceToPrompt("", "")).toBe("");
        expect(removeAppearanceFromPrompt("原句")).toBe("原句");
    });
});

describe("appearance refinement block (短剧造型外观)", () => {
    test("在妆造间整套设定后空两行追加外观细化，主体逐字保留", () => {
        const result = applyAppearanceRefinement(WARDROBE_T61F, APP_ZH);
        expect(result).toBe(`${WARDROBE_T61F}\n\n外观细化：${APP_ZH}`);
        expect(result.startsWith(WARDROBE_T61F)).toBe(true);
        expect(hasAppearanceRefinement(result)).toBe(true);
        expect(extractAppearanceRefinement(result)).toBe(`外观细化：${APP_ZH}`);
        expect(hasAppearanceBlock(result)).toBe(false);
    });

    test("再次选外观细化整块替换，不触碰妆造间主体", () => {
        const first = applyAppearanceRefinement(WARDROBE_T61F, APP_ZH);
        const second = applyAppearanceRefinement(first, APP_MULTI);
        expect(second).toBe(`${WARDROBE_T61F}\n\n外观细化：${APP_MULTI}`);
        expect(second.split("外观细化：").length - 1).toBe(1);
        expect(second).not.toContain(APP_ZH);
        expect(second.startsWith(WARDROBE_T61F)).toBe(true);
    });

    test("空造型外观直接写细化块；多行替换保留后面的要求段", () => {
        expect(applyAppearanceRefinement("", APP_ZH)).toBe(`外观细化：${APP_ZH}`);
        const prompt = `旧主体\n\n外观细化：旧一\n旧二\n\n画风要求：保持。`;
        const result = applyAppearanceRefinement(prompt, APP_MULTI);
        expect(result).toBe(`旧主体\n\n外观细化：${APP_MULTI}\n\n画风要求：保持。`);
    });

    test("重复细化块只留第一段；移除只删细化块，主体与其它段保留", () => {
        const dup = `整套主体\n\n外观细化：旧一\n\n说明要求：保留我\n\n外观细化：旧二\n光线要求：保留后文\n结尾`;
        const fixed = applyAppearanceRefinement(dup, APP_ZH);
        expect(fixed.split("外观细化：").length - 1).toBe(1);
        expect(fixed).toContain(`外观细化：${APP_ZH}`);
        expect(fixed).toContain("整套主体");
        expect(fixed).toContain("说明要求：保留我");
        expect(fixed).toContain("光线要求：保留后文");
        expect(fixed).not.toContain("旧一");
        expect(fixed).not.toContain("旧二");
        const removed = removeAppearanceRefinement(fixed);
        expect(removed).toContain("整套主体");
        expect(removed).toContain("说明要求：保留我");
        expect(removed).toContain("光线要求：保留后文");
        expect(removed).toContain("结尾");
        expect(removed).not.toContain("外观细化");
        expect(hasAppearanceRefinement(removed)).toBe(false);
    });

    test("半角冒号识别与空白忽略", () => {
        const result = applyAppearanceRefinement("旧主体\n外观细化:旧内容", APP_ZH);
        expect(result).toContain(`外观细化：${APP_ZH}`);
        expect(result).not.toContain("旧内容");
        expect(applyAppearanceRefinement("主体", "")).toBe("主体");
        expect(applyAppearanceRefinement("主体", "   ")).toBe("主体");
        expect(removeAppearanceRefinement("主体")).toBe("主体");
    });
});
