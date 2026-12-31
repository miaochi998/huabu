/**
 * 画风参考与提示词的拼接规则（各创作入口共用）。
 *
 * 约定：原样写入「画风要求：<原版 core>」这一段（单行；2400 条 core 均无换行）；
 * - 用户原文全部保留；
 * - 已有「画风要求：…」段时只整段替换，不重复叠加，不碰「构图要求：」「表情要求：」等其他段；
 * - 空提示词直接写入该段；
 * - 卡号不写进提示词。
 */

export const STYLE_BLOCK_PREFIX = "画风要求：";

const STYLE_LINE = /^[ \t]*画风要求[：:][^\n]*/gm;

const STYLE_LINE_TEST = /^[ \t]*画风要求[：:]/m;

export type StyleSelection = {
    cardId: string;
    name: string;
    core: string;
};

export function hasStyleBlock(prompt: string): boolean {
    return STYLE_LINE_TEST.test(prompt || "");
}

/** 返回提示词里的「画风要求」段落（整行），没有则返回空字符串。 */
export function extractStyleBlock(prompt: string): string {
    if (!hasStyleBlock(prompt)) return "";
    const match = (prompt || "").match(/^[ \t]*画风要求[：:][^\n]*/m);
    return match ? match[0].trim() : "";
}

/**
 * 把选中的原版核心画风（core）写入当前提示词。
 * 已有「画风要求：…」段则整段替换为新内容（重复段只保留一段），否则在末尾空两行后追加。
 * core 只做首尾空白清理，正文逐字保留。
 */
export function applyStyleToPrompt(prompt: string, core: string): string {
    const text = String(core || "").trim();
    if (!text) return prompt || "";
    const block = `${STYLE_BLOCK_PREFIX}${text}`;
    const current = prompt || "";
    if (hasStyleBlock(current)) {
        let replaced = false;
        const next = current
            .replace(STYLE_LINE, () => {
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

/** 移除提示词里的「画风要求」段落，其余用户原文（包括「构图要求」「表情要求」段）保持不变。 */
export function removeStyleFromPrompt(prompt: string): string {
    const current = prompt || "";
    if (!hasStyleBlock(current)) return current;
    return current
        .replace(STYLE_LINE, "")
        .replace(/\n{3,}/g, "\n\n")
        .replace(/^\s+/, "")
        .replace(/\s+$/, "");
}
