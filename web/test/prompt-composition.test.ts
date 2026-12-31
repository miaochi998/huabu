import { describe, expect, test } from "bun:test";
import { applyCompositionToPrompt, extractCompositionBlock, hasCompositionBlock, removeCompositionFromPrompt } from "../src/components/composition/prompt-composition";

const CORE_A = "唯一主体的视觉中心位于画面正中央，四周间距近似均衡；背景简化，不设置第二个竞争焦点。";
const CORE_B = "大体量实体占据左右两边，中间只留一条竖向空隙；主视觉落在空隙中的小主体。";

describe("prompt composition block", () => {
    test("空提示词直接写入构图要求段，不加卡号", () => {
        const result = applyCompositionToPrompt("", CORE_A);
        expect(result).toBe(`构图要求：${CORE_A}`);
        expect(result).not.toContain("C011");
    });

    test("已有提示词在末尾空两行追加，原文逐字保留", () => {
        const prompt = "一块浅绿色清洁海绵放在纯白台面上，柔和棚拍光，1:1 方形构图。";
        const result = applyCompositionToPrompt(prompt, CORE_A);
        expect(result).toBe(`${prompt}\n\n构图要求：${CORE_A}`);
        expect(result.startsWith(prompt)).toBe(true);
    });

    test("已有构图要求段时整段替换，不重复叠加、不动其余文字", () => {
        const prompt = `一块浅绿色清洁海绵放在纯白台面上。\n\n构图要求：${CORE_A}\n\n光线：柔和棚拍光。`;
        const result = applyCompositionToPrompt(prompt, CORE_B);
        expect(result).toBe(`一块浅绿色清洁海绵放在纯白台面上。\n\n构图要求：${CORE_B}\n\n光线：柔和棚拍光。`);
        expect(result.split("构图要求：").length - 1).toBe(1);
        expect(result).not.toContain(CORE_A);
    });

    test("兼容半角冒号写法并替换为一处", () => {
        const prompt = `主体居中。\n构图要求: ${CORE_A}`;
        const result = applyCompositionToPrompt(prompt, CORE_B);
        expect(result).toBe(`主体居中。\n构图要求：${CORE_B}`);
    });

    test("重复的构图要求段只保留一段", () => {
        const prompt = `主体居中。\n\n构图要求：${CORE_A}\n\n构图要求：${CORE_B}`;
        const result = applyCompositionToPrompt(prompt, CORE_A);
        expect(result.split("构图要求：").length - 1).toBe(1);
        expect(result).toContain(CORE_A);
        expect(result).not.toContain(CORE_B);
    });

    test("空 core 不改动提示词", () => {
        const prompt = "原提示词不改";
        expect(applyCompositionToPrompt(prompt, "   ")).toBe(prompt);
    });

    test("移除构图要求段后可恢复用户原文", () => {
        const prompt = "一块浅绿色清洁海绵放在纯白台面上。";
        const applied = applyCompositionToPrompt(prompt, CORE_A);
        expect(hasCompositionBlock(applied)).toBe(true);
        expect(extractCompositionBlock(applied)).toBe(`构图要求：${CORE_A}`);
        expect(removeCompositionFromPrompt(applied)).toBe(prompt);
        expect(removeCompositionFromPrompt(applied)).not.toContain("构图要求");
    });

    test("只有构图要求段时移除后为空", () => {
        const applied = applyCompositionToPrompt("", CORE_A);
        expect(removeCompositionFromPrompt(applied)).toBe("");
    });

    test("二次选卡（替换后再替换）结果稳定", () => {
        const prompt = "主体在海边，黄昏光线。";
        const first = applyCompositionToPrompt(prompt, CORE_A);
        const second = applyCompositionToPrompt(first, CORE_B);
        const third = applyCompositionToPrompt(second, CORE_A);
        expect(third).toBe(first);
    });
});
