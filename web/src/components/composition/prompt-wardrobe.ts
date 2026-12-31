/**
 * 妆造参考与提示词的拼接规则（与构图/表情/画风要求段互不干扰）。
 *
 * 约定：写入「妆造要求：<造型设定>」。造型设定由「妆造助手」静态页按原版妆造间语料生成
 * （单品清单 + 发型 + 妆容），只包含服装与妆发主体，不包含画幅、影棚背景或画质尾句。
 * - 用户原文全部保留；
 * - 已有「妆造要求：…」块时整块替换，不重复叠加，也不碰其他「…要求：」段；
 * - 造型设定可能多行（英文版每件单品一行），按「妆造要求：」标题行起、
 *   到下一个已知「…要求：」段标题行或提示词末尾为止作为一块；
 * - 空提示词直接写入该段；
 * - 造型编号（lookId）不写进提示词。
 */

export const WARDROBE_BLOCK_PREFIX = "妆造要求：";

/** 短剧「造型名」输入上限（与 cast-looks.tsx 的 Input maxLength 一致）。 */
export const LOOK_NAME_MAX_LENGTH = 60;

/**
 * 选定妆造后给短剧「造型名」的建议：只在造型名还是空的时候带入（不覆盖用户已填写的名字），
 * 取妆造名（如「黑色晚宴 · 女士」），超出上限截断；妆造名为空时保持原样。
 */
export function suggestLookName(currentName: string, appliedName: string, maxLength = LOOK_NAME_MAX_LENGTH): string {
    const current = String(currentName || "");
    if (current.trim()) return current;
    const next = String(appliedName || "")
        .trim()
        .slice(0, Math.max(0, maxLength));
    return next || current;
}

const WARDROBE_HEADING = /^[ \t]*妆造要求[：:]/;
/** 下一个段标题：短的「二到十字中文/英文 + 要求：」段（构图要求、表情要求、画风要求、以后新增的参考段）。 */
const SECTION_HEADING = /^[ \t]*[A-Za-z\u4e00-\u9fa5]{2,10}要求[：:]/;

export function hasWardrobeBlock(prompt: string): boolean {
    return /^[ \t]*妆造要求[：:]/m.test(prompt || "");
}

type BlockRange = { startLine: number; endLine: number };

function findWardrobeRange(lines: string[]): BlockRange | null {
    let startLine = -1;
    for (let i = 0; i < lines.length; i++) {
        if (WARDROBE_HEADING.test(lines[i])) {
            startLine = i;
            break;
        }
    }
    if (startLine < 0) return null;
    let endLine = lines.length;
    for (let i = startLine + 1; i < lines.length; i++) {
        if (SECTION_HEADING.test(lines[i])) {
            endLine = i;
            break;
        }
    }
    // 段尾的空行不属于妆造段，留给后续内容/文末。
    while (endLine - 1 > startLine && lines[endLine - 1].trim() === "") endLine -= 1;
    return { startLine, endLine };
}

/** 返回提示词里的「妆造要求」整块（标题行到下一个段标题前后的空行之前），没有则返回空字符串。 */
export function extractWardrobeBlock(prompt: string): string {
    const current = prompt || "";
    if (!hasWardrobeBlock(current)) return "";
    const range = findWardrobeRange(current.split("\n"));
    if (!range) return "";
    return current.split("\n").slice(range.startLine, range.endLine).join("\n");
}

/**
 * 把当前选中的造型设定写入当前提示词。
 * 已有「妆造要求：…」块则整块替换为新的多行块，否则在末尾空两行后追加。
 * text 只做首尾空白清理，正文逐字保留。
 */
export function applyWardrobeToPrompt(prompt: string, text: string): string {
    const content = String(text || "").trim();
    if (!content) return prompt || "";
    const blockLines = `${WARDROBE_BLOCK_PREFIX}${content}`.split("\n");
    const current = prompt || "";
    const lines = current.split("\n");
    const range = findWardrobeRange(lines);
    if (range) {
        // 重复的妆造段只保留第一段：先移除所有后续段，再替换第一段。
        const withoutRest: string[] = [];
        let seen = false;
        for (let i = 0; i < lines.length; i++) {
            if (i === range.startLine) {
                seen = true;
                withoutRest.push(...blockLines);
                i = range.endLine - 1;
                continue;
            }
            if (seen && WARDROBE_HEADING.test(lines[i])) {
                let endLine = lines.length;
                for (let j = i + 1; j < lines.length; j++) {
                    if (SECTION_HEADING.test(lines[j])) {
                        endLine = j;
                        break;
                    }
                }
                while (endLine - 1 > i && lines[endLine - 1].trim() === "") endLine -= 1;
                i = endLine - 1;
                continue;
            }
            withoutRest.push(lines[i]);
        }
        return withoutRest.join("\n").replace(/\n{3,}/g, "\n\n");
    }
    const base = current.replace(/\s+$/, "");
    return base ? `${base}\n\n${blockLines.join("\n")}` : blockLines.join("\n");
}

/** 移除「妆造要求：…」整块，其余用户原文（包括构图/表情/画风段）保持不变。 */
export function removeWardrobeFromPrompt(prompt: string): string {
    const current = prompt || "";
    if (!hasWardrobeBlock(current)) return current;
    const lines = current.split("\n");
    const result: string[] = [];
    for (let i = 0; i < lines.length; i++) {
        if (!WARDROBE_HEADING.test(lines[i])) {
            result.push(lines[i]);
            continue;
        }
        // 跳过该块到下一个段标题或文末。
        let endLine = lines.length;
        for (let j = i + 1; j < lines.length; j++) {
            if (SECTION_HEADING.test(lines[j])) {
                endLine = j;
                break;
            }
        }
        while (endLine - 1 > i && lines[endLine - 1].trim() === "") endLine -= 1;
        i = endLine - 1;
    }
    return result
        .join("\n")
        .replace(/\n{3,}/g, "\n\n")
        .trim();
}
