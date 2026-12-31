/**
 * 构图参考与提示词的拼接规则（各创作入口共用）。
 *
 * 约定：原样写入「构图要求：<原版 core>」这一段；
 * - 用户原文全部保留；
 * - 已有「构图要求：…」段时只整段替换，不重复叠加；
 * - 空提示词直接写入该段；
 * - 卡号不写进提示词。
 */

export const COMPOSITION_BLOCK_PREFIX = "构图要求：";

const COMPOSITION_LINE = /^[ \t]*构图要求[：:][^\n]*/gm;

const COMPOSITION_LINE_TEST = /^[ \t]*构图要求[：:]/m;

export type CompositionSelection = {
    cardId: string;
    name: string;
    core: string;
};

export function hasCompositionBlock(prompt: string): boolean {
    return COMPOSITION_LINE_TEST.test(prompt || "");
}

/** 返回提示词里的「构图要求」段落（整行），没有则返回空字符串。 */
export function extractCompositionBlock(prompt: string): string {
    if (!hasCompositionBlock(prompt)) return "";
    const match = (prompt || "").match(/^[ \t]*构图要求[：:][^\n]*/m);
    return match ? match[0].trim() : "";
}

/**
 * 把选中的构图提示词写入当前提示词。
 * 已有「构图要求：…」段则整段替换为新内容（重复段只保留一段），否则在末尾空两行后追加。
 */
export function applyCompositionToPrompt(prompt: string, core: string): string {
    const text = String(core || "").trim();
    if (!text) return prompt;
    const block = `${COMPOSITION_BLOCK_PREFIX}${text}`;
    const current = prompt || "";
    if (hasCompositionBlock(current)) {
        let replaced = false;
        const next = current
            .replace(COMPOSITION_LINE, () => {
                if (replaced) return "";
                replaced = true;
                return block;
            })
            .replace(/\n{3,}/g, "\n\n");
        return next;
    }
    const base = current.replace(/\s+$/, "");
    return base ? `${base}\n\n${block}` : block;
}

/** 移除提示词里的「构图要求」段落，其余用户原文保持不变。 */
export function removeCompositionFromPrompt(prompt: string): string {
    const current = prompt || "";
    if (!hasCompositionBlock(current)) return current;
    return current
        .replace(COMPOSITION_LINE, "")
        .replace(/\n{3,}/g, "\n\n")
        .replace(/^\s+/, "")
        .replace(/\s+$/, "");
}
