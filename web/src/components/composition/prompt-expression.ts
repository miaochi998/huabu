/**
 * 表情参考与提示词的拼接规则（与构图要求段互不干扰）。
 *
 * 约定：原样写入「表情要求：<原版表情提示词>」这一段；表情提示词是多行块
 * （动作描述 + 动作幅度 + 可选的视频动作过程），因此按「表情要求：」标题行起、
 * 到下一个已知「…要求：」段标题行或提示词末尾为止作为一块。
 * - 用户原文全部保留；
 * - 已有「表情要求：…」块时整块替换，不重复叠加，也不碰「构图要求：」等其他段；
 * - 空提示词直接写入该段；
 * - 卡号不写进提示词。
 */

export const EXPRESSION_BLOCK_PREFIX = "表情要求：";

const EXPRESSION_HEADING = /^[ \t]*表情要求[：:]/;
/** 下一个段标题：短的「二到十字中文/英文 + 要求：」段（构图要求、表情要求、以后新增的参考段）。 */
const SECTION_HEADING = /^[ \t]*[A-Za-z\u4e00-\u9fa5]{2,10}要求[：:]/;

export function hasExpressionBlock(prompt: string): boolean {
    return /^[ \t]*表情要求[：:]/m.test(prompt || "");
}

type BlockRange = { startLine: number; endLine: number };

function findExpressionRange(lines: string[]): BlockRange | null {
    let startLine = -1;
    for (let i = 0; i < lines.length; i++) {
        if (EXPRESSION_HEADING.test(lines[i])) {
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
    // 段尾的空行不属于表情段，留给后续内容/文末。
    while (endLine - 1 > startLine && lines[endLine - 1].trim() === "") endLine -= 1;
    return { startLine, endLine };
}

/**
 * 把当前选中的原版表情提示词写入当前提示词。
 * 已有「表情要求：…」块则整块替换为新的多行块，否则在末尾空两行后追加。
 */
export function applyExpressionToPrompt(prompt: string, text: string): string {
    const content = String(text || "").trim();
    if (!content) return prompt || "";
    const blockLines = `${EXPRESSION_BLOCK_PREFIX}${content}`.split("\n");
    const current = prompt || "";
    const lines = current.split("\n");
    const range = findExpressionRange(lines);
    if (range) {
        const next = [...lines.slice(0, range.startLine), ...blockLines, ...lines.slice(range.endLine)].join("\n");
        return next.replace(/\n{3,}/g, "\n\n");
    }
    const base = current.replace(/\s+$/, "");
    return base ? `${base}\n\n${blockLines.join("\n")}` : blockLines.join("\n");
}

/** 移除「表情要求：…」整块，其余用户原文（包括「构图要求：」段）保持不变。 */
export function removeExpressionFromPrompt(prompt: string): string {
    const current = prompt || "";
    if (!hasExpressionBlock(current)) return current;
    const lines = current.split("\n");
    const range = findExpressionRange(lines);
    if (!range) return current;
    return [...lines.slice(0, range.startLine), ...lines.slice(range.endLine)]
        .join("\n")
        .replace(/\n{3,}/g, "\n\n")
        .trim();
}
