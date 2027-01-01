/**
 * 「外观参考」（女性之美词条）与提示词/短剧外观字段的拼接规则。
 *
 * 两种形态：
 *  - 「外观要求：<外观文本>」：用于普通画面提示词框（与构图/表情/画风/妆造要求段并存，互不覆盖）。
 *  - 「外观细化：<外观文本>」：用于短剧造型的「造型外观」——妆造间整套造型设定为主体，
 *    女性之美的局部细化单独成块追加在末尾；已有该块则整块替换，不影响妆造间主体文字。
 * 角色本体「外貌描述」不走本模块：由调用方（variant="appearance"）直接写入纯外观文本，不加前缀。
 *
 * 约定：外观文本由「外观助手」静态页用 appearance_core（已剥离参考图壳的原始描述）拼接，可编辑。
 * - 多行块：标题行起，到下一个「…要求：」/「…细化：」段标题行或文末；
 * - 已有块整块替换，重复段只保留第一段（保留第一个位置）；
 * - 空文本忽略；用户原文全部保留；词条编号不进提示词。
 */

export const APPEARANCE_BLOCK_PREFIX = "外观要求：";
export const APPEARANCE_REFINE_PREFIX = "外观细化：";

const APPEARANCE_HEADING = /^[ \t]*外观要求[：:]/;
const REFINE_HEADING = /^[ \t]*外观细化[：:]/;
/** 下一个段标题：二到十字中文/英文 + 「要求：」或「细化：」。 */
const SECTION_HEADING = /^[ \t]*[A-Za-z\u4e00-\u9fa5]{2,10}(?:要求|细化)[：:]/;

type BlockRange = { startLine: number; endLine: number };

function findRange(lines: string[], heading: RegExp): BlockRange | null {
    let startLine = -1;
    for (let i = 0; i < lines.length; i++) {
        if (heading.test(lines[i])) {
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
    // 段尾的空行不属于该块，留给后续内容/文末。
    while (endLine - 1 > startLine && lines[endLine - 1].trim() === "") endLine -= 1;
    return { startLine, endLine };
}

export function hasAppearanceBlock(prompt: string): boolean {
    return /^[ \t]*外观要求[：:]/m.test(prompt || "");
}

export function extractAppearanceBlock(prompt: string): string {
    const current = prompt || "";
    const lines = current.split("\n");
    const range = findRange(lines, APPEARANCE_HEADING);
    return range ? lines.slice(range.startLine, range.endLine).join("\n") : "";
}

/** 把外观文本写入（或整块替换）普通提示词里的「外观要求：」块；重复段只保留第一段。 */
export function applyAppearanceToPrompt(prompt: string, text: string): string {
    const content = String(text || "").trim();
    if (!content) return prompt || "";
    const blockLines = `${APPEARANCE_BLOCK_PREFIX}${content}`.split("\n");
    const current = prompt || "";
    const lines = current.split("\n");
    const range = findRange(lines, APPEARANCE_HEADING);
    if (!range) {
        const base = current.replace(/\s+$/, "");
        return base ? `${base}\n\n${blockLines.join("\n")}` : blockLines.join("\n");
    }
    const out: string[] = [];
    let seen = false;
    for (let i = 0; i < lines.length; i++) {
        if (i === range.startLine) {
            seen = true;
            out.push(...blockLines);
            i = range.endLine - 1;
            continue;
        }
        if (seen && APPEARANCE_HEADING.test(lines[i])) {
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
        out.push(lines[i]);
    }
    return out.join("\n").replace(/\n{3,}/g, "\n\n");
}

export function removeAppearanceFromPrompt(prompt: string): string {
    const current = prompt || "";
    if (!hasAppearanceBlock(current)) return current;
    const lines = current.split("\n");
    const out: string[] = [];
    let i = 0;
    while (i < lines.length) {
        if (!APPEARANCE_HEADING.test(lines[i])) {
            out.push(lines[i]);
            i += 1;
            continue;
        }
        let endLine = lines.length;
        for (let j = i + 1; j < lines.length; j++) {
            if (SECTION_HEADING.test(lines[j])) {
                endLine = j;
                break;
            }
        }
        while (endLine - 1 > i && lines[endLine - 1].trim() === "") endLine -= 1;
        i = endLine;
    }
    return out
        .join("\n")
        .replace(/\n{3,}/g, "\n\n")
        .trim();
}

export function hasAppearanceRefinement(appearanceText: string): boolean {
    return /^[ \t]*外观细化[：:]/m.test(appearanceText || "");
}

export function extractAppearanceRefinement(appearanceText: string): string {
    const lines = (appearanceText || "").split("\n");
    const range = findRange(lines, REFINE_HEADING);
    return range ? lines.slice(range.startLine, range.endLine).join("\n") : "";
}

/**
 * 在短剧造型「造型外观」末尾追加（或整块替换）「外观细化：」块；妆造间主体及其它文字全部保留。
 * 重复的细化块只保留第一段位置（后续重复段删除）。
 */
export function applyAppearanceRefinement(appearanceText: string, text: string): string {
    const content = String(text || "").trim();
    if (!content) return appearanceText || "";
    const blockLines = `${APPEARANCE_REFINE_PREFIX}${content}`.split("\n");
    const current = appearanceText || "";
    const lines = current.split("\n");
    const range = findRange(lines, REFINE_HEADING);
    if (!range) {
        const base = current.replace(/\s+$/, "");
        return base ? `${base}\n\n${blockLines.join("\n")}` : blockLines.join("\n");
    }
    const out: string[] = [];
    let seen = false;
    for (let i = 0; i < lines.length; i++) {
        if (i === range.startLine) {
            seen = true;
            out.push(...blockLines);
            i = range.endLine - 1;
            continue;
        }
        if (seen && REFINE_HEADING.test(lines[i])) {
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
        out.push(lines[i]);
    }
    return out.join("\n").replace(/\n{3,}/g, "\n\n");
}

export function removeAppearanceRefinement(appearanceText: string): string {
    const current = appearanceText || "";
    if (!hasAppearanceRefinement(current)) return current;
    const lines = current.split("\n");
    const out: string[] = [];
    let i = 0;
    while (i < lines.length) {
        if (!REFINE_HEADING.test(lines[i])) {
            out.push(lines[i]);
            i += 1;
            continue;
        }
        let endLine = lines.length;
        for (let j = i + 1; j < lines.length; j++) {
            if (SECTION_HEADING.test(lines[j])) {
                endLine = j;
                break;
            }
        }
        while (endLine - 1 > i && lines[endLine - 1].trim() === "") endLine -= 1;
        i = endLine;
    }
    return out
        .join("\n")
        .replace(/\n{3,}/g, "\n\n")
        .trim();
}
