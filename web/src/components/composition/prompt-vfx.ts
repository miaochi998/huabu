/**
 * 特效参考与提示词的拼接规则（与构图/表情/画风/妆造/外观要求段互不干扰）。
 *
 * 约定：写入「特效要求：开场，<第一拍>；推进，<第二拍>；收束，<第三拍>。」
 * - 数据来自「喵咛特效图鉴 VFX ATLAS」的 464 条动态特效三拍原文；
 * - 原版「4秒，机位。0–1秒，…。1–3秒，…。3–4秒，…。」在写入时去掉“4秒”与绝对秒点，
 *   时间关系改写成开场/推进/收束；默认不带机位（用户自己可能写了运镜）；
 * - withCamera=true 时另起一行写「机位建议：<机位>。」，与标题行同属一块；
 * - 用户原文全部保留；已有「特效要求：」块时整块替换，不重复叠加，不碰其他「…要求：」段；
 * - 空提示词直接写入该段；编号（FX-001）不写进提示词。
 */

export const VFX_BLOCK_PREFIX = "特效要求：";

const VFX_HEADING = /^[ \t]*特效要求[：:]/;
const CAMERA_LINE = /^[ \t]*机位建议[：:]/;
const BEAT_LABELS = ["开场", "推进", "收束"] as const;

function cleanText(value: unknown): string {
    return String(value ?? "")
        .replace(/\s+/g, " ")
        .trim();
}

/** 三拍 → 「开场，第一拍；推进，第二拍；收束，第三拍。」（不含「特效要求：」前缀）。 */
export function buildVfxLine(beats: readonly unknown[]): string {
    const items = (Array.isArray(beats) ? beats : []).map(cleanText).filter(Boolean).slice(0, BEAT_LABELS.length);
    if (!items.length) return "";
    return items.map((beat, index) => `${BEAT_LABELS[index]}，${beat}`).join("；") + "。";
}

/** 组装完整块：标题行 + 可选机位建议行。 */
export function buildVfxRequirement(beats: readonly unknown[], camera = "", withCamera = false): string {
    const line = buildVfxLine(beats);
    if (!line) return "";
    let block = `${VFX_BLOCK_PREFIX}${line}`;
    const cam = cleanText(camera);
    if (withCamera && cam) block += `\n机位建议：${cam}。`;
    return block;
}

export function hasVfxBlock(prompt: string): boolean {
    return /^[ \t]*特效要求[：:]/m.test(prompt || "");
}

/** 块范围：标题行 + 紧跟的一行「机位建议：…」（如有）。 */
function vfxBlockEnd(lines: string[], start: number): number {
    let end = start + 1;
    if (end < lines.length && CAMERA_LINE.test(lines[end])) end += 1;
    return end;
}

/** 返回提示词里的「特效要求」整块（标题行与紧随的机位建议行），没有则返回空字符串。 */
export function extractVfxBlock(prompt: string): string {
    const current = prompt || "";
    if (!hasVfxBlock(current)) return "";
    const lines = current.split("\n");
    const start = lines.findIndex((line) => VFX_HEADING.test(line));
    if (start < 0) return "";
    return lines.slice(start, vfxBlockEnd(lines, start)).join("\n");
}

/**
 * 把选中的特效三拍写入当前提示词。
 * 已有「特效要求：…」块则整块替换为新的块（重复块只保留第一处），否则在末尾空两行后追加。
 * 拍文只做空白清理与换行折叠，正文逐字保留。
 */
export function applyVfxToPrompt(prompt: string, beats: readonly unknown[], camera = "", withCamera = false): string {
    const block = buildVfxRequirement(beats, camera, withCamera);
    if (!block) return prompt || "";
    const blockLines = block.split("\n");
    const current = prompt || "";
    const lines = current.split("\n");
    const start = lines.findIndex((line) => VFX_HEADING.test(line));
    if (start < 0) {
        const base = current.replace(/\s+$/, "");
        return base ? `${base}\n\n${block}` : block;
    }
    const result: string[] = [];
    let replaced = false;
    for (let i = 0; i < lines.length; i++) {
        if (VFX_HEADING.test(lines[i])) {
            const end = vfxBlockEnd(lines, i);
            if (!replaced) {
                result.push(...blockLines);
                replaced = true;
            }
            i = end - 1;
            continue;
        }
        result.push(lines[i]);
    }
    return result.join("\n").replace(/\n{3,}/g, "\n\n");
}

/** 移除「特效要求：…」整块，其余用户原文（包括构图/表情/画风/妆造/外观段）保持不变。 */
export function removeVfxFromPrompt(prompt: string): string {
    const current = prompt || "";
    if (!hasVfxBlock(current)) return current;
    const lines = current.split("\n");
    const result: string[] = [];
    for (let i = 0; i < lines.length; i++) {
        if (!VFX_HEADING.test(lines[i])) {
            result.push(lines[i]);
            continue;
        }
        i = vfxBlockEnd(lines, i) - 1;
    }
    return result
        .join("\n")
        .replace(/\n{3,}/g, "\n\n")
        .trim();
}
