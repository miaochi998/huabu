/**
 * 人物角色创作 · 提示词组装纯函数。
 *
 * 参考图编号固定：人物 → 服饰 → 姿态 → 人物造型补充 → 环境与物件（图1..N）。
 * 只描述实际已选的参考图，不提到不存在的图号。
 */

import { SLOT_LABELS, SLOT_ORDER, orderReferences, type CharacterSlotKind, type SelectedReference } from "./catalog";
import { defaultCharacterDescription, findShotPreset, findStylePreset, isDefaultCharacterDescription, type CharacterLanguage } from "./presets";

export type CharacterPromptReference = Pick<SelectedReference, "slot" | "variant"> & Partial<Pick<SelectedReference, "lib" | "angleLabel" | "angleLabelEn" | "name" | "angle">>;

export type ComposeCharacterPromptInput = {
    customPrompt?: string;
    /** 已选槽位（可乱序传入，内部按固定槽位顺序稳定排序）。 */
    slots: readonly CharacterPromptReference[];
    styleId?: string | null;
    shotId?: string | null;
    negative?: string;
    language?: CharacterLanguage;
};

export type CharacterPromptPartKind = "references" | "description" | "style" | "shot" | "negative";

export type CharacterPromptPart = {
    kind: CharacterPromptPartKind;
    text: string;
};

export type ComposeCharacterPromptResult = {
    finalPrompt: string;
    parts: CharacterPromptPart[];
    language: CharacterLanguage;
    referenceCount: number;
};

type RoleCopy = {
    zh: string;
    en: string;
    enPlural: string;
    keepZh: string;
    keepEn: string;
};

const ROLE_COPY: Record<CharacterSlotKind, RoleCopy> = {
    person: {
        zh: "人物形象参考",
        en: "character appearance reference",
        enPlural: "character appearance references",
        keepZh: "人物参考的五官、发型与身份一致",
        keepEn: "the facial features, hairstyle, and identity consistent with the character references",
    },
    outfit: {
        zh: "服饰参考",
        en: "outfit reference",
        enPlural: "outfit references",
        keepZh: "服装参考的款式颜色一致",
        keepEn: "the style and colors consistent with the outfit references",
    },
    pose: {
        zh: "姿势参考",
        en: "pose reference",
        enPlural: "pose references",
        keepZh: "姿势参考的动作与机位一致",
        keepEn: "the pose and camera angle consistent with the pose references",
    },
    detail: {
        zh: "发型/表情细节参考",
        en: "hair/expression detail reference",
        enPlural: "hair/expression detail references",
        keepZh: "发型与表情细节参考的造型特征一致",
        keepEn: "the hairstyle and expression details consistent with the detail references",
    },
    scene: {
        zh: "环境与物件参考",
        en: "environment and prop reference",
        enPlural: "environment and prop references",
        keepZh: "场景、背景与陈设和环境参考一致",
        keepEn: "the scene, background and props consistent with the environment references",
    },
};

const LIGHT_ROLE: RoleCopy = {
    zh: "光影参考",
    en: "lighting reference",
    enPlural: "lighting references",
    keepZh: "光影参考的光线方向、明暗与色温氛围一致",
    keepEn: "the lighting direction, contrast and color temperature consistent with the lighting references",
};

function isLightReference(ref: CharacterPromptReference): boolean {
    return ref.slot === "scene" && ref.lib === "lights";
}

/** 环境与物件槽里的光影库单独作为「光影参考」，其余库仍归「环境与物件参考」。 */
function roleFor(slot: CharacterSlotKind, run: readonly CharacterPromptReference[]): RoleCopy {
    if (slot === "scene" && run.length && run.every(isLightReference)) return LIGHT_ROLE;
    return ROLE_COPY[slot];
}

/**
 * 解析最终使用的人物描述：自定义文本（非自动默认）优先；否则按是否选了环境/光影参考给出动态默认描述。
 * 这样选了环境或光影参考时，不会再有「干净浅色背景，自然柔和光」与参考图打架。
 */
export function resolveCharacterDescription(customPrompt: string | undefined | null, slots: readonly CharacterPromptReference[], language: CharacterLanguage): string {
    const custom = clean(customPrompt);
    if (custom && !isDefaultCharacterDescription(custom)) return custom;
    const refs = Array.isArray(slots) ? slots : [];
    const hasLight = refs.some(isLightReference);
    const hasEnvironment = refs.some((ref) => ref.slot === "scene" && !isLightReference(ref));
    return defaultCharacterDescription(language, { hasEnvironment, hasLight });
}

function clean(value: string | undefined | null): string {
    return String(value || "").trim();
}

function joinZh(items: readonly string[]): string {
    return items.join("，");
}

function keepSentenceEn(items: readonly string[]): string {
    if (!items.length) return "";
    return `${items.map((item, index) => `${index === 0 ? "Keep" : "keep"} ${item}`).join("; ")}.`;
}

function poseLabel(ref: CharacterPromptReference, language: CharacterLanguage): string {
    const angle = language === "en" ? clean(ref.angleLabelEn) || clean(ref.angleLabel) : clean(ref.angleLabel);
    const depth = ref.variant === "depth";
    if (language === "en") {
        if (angle && depth) return `${angle}, depth map`;
        if (angle) return angle;
        return depth ? "depth map" : "";
    }
    if (angle && depth) return `${angle}，深度图`;
    if (angle) return angle;
    return depth ? "深度图" : "";
}

function referencePart(refs: readonly CharacterPromptReference[], language: CharacterLanguage): string {
    const sorted = orderReferences(refs);
    if (!sorted.length) return "";
    const groups: Array<{ slot: CharacterSlotKind; role: RoleCopy; start: number; end: number; items: CharacterPromptReference[] }> = [];
    for (const slot of SLOT_ORDER) {
        const numbered = sorted.map((ref, index) => ({ ref, number: index + 1 })).filter((item) => item.ref.slot === slot);
        if (!numbered.length) continue;
        if (slot === "scene") {
            // 环境与光影可能同时被选，按连续区段拆分，各自给出准确图号与角色说明。
            let run: Array<{ ref: CharacterPromptReference; number: number }> = [];
            const flush = () => {
                if (!run.length) return;
                const items = run.map((item) => item.ref);
                groups.push({ slot, role: roleFor(slot, items), start: run[0].number, end: run[run.length - 1].number, items });
                run = [];
            };
            for (const item of numbered) {
                if (run.length && isLightReference(run[0].ref) !== isLightReference(item.ref)) flush();
                run.push(item);
            }
            flush();
            continue;
        }
        const items = numbered.map((item) => item.ref);
        groups.push({ slot, role: ROLE_COPY[slot], start: numbered[0].number, end: numbered[numbered.length - 1].number, items });
    }
    const clauses: string[] = [];
    const keeps: string[] = [];
    for (const group of groups) {
        const role = group.role;
        const hasKeep = group.slot === "person" || group.slot === "outfit" || group.slot === "pose" || group.slot === "detail" || group.slot === "scene";
        const multiple = group.start !== group.end;
        let suffix = "";
        if (group.slot === "pose") {
            const labels: string[] = [];
            for (const ref of group.items) {
                const label = poseLabel(ref, language);
                if (label && !labels.includes(label)) labels.push(label);
            }
            if (labels.length) {
                suffix = language === "en" ? ` (${labels.join(", ")})` : `（${labels.join("、")}）`;
            }
        }
        if (group.slot === "scene" && language === "zh") {
            // 环境/光影参考带上素材名称（如「现代客厅（白天）」「黄金时刻逆光（标准）」），帮助模型识别该参考的用途。
            const labels: string[] = [];
            for (const ref of group.items) {
                const label = clean(ref.name);
                if (label && !labels.includes(label)) labels.push(label);
            }
            if (labels.length) suffix = `（${labels.join("、")}）`;
        }
        if (language === "en") {
            const figure = multiple ? `Images ${group.start}-${group.end}` : `Image ${group.start}`;
            const verb = multiple ? "are" : "is";
            clauses.push(`${figure} ${verb} ${multiple ? role.enPlural : `the ${role.en}`}${suffix}`);
            if (hasKeep && !keeps.includes(role.keepEn)) keeps.push(role.keepEn);
        } else {
            const figure = multiple ? `图${group.start}-图${group.end}` : `图${group.start}`;
            clauses.push(`${figure}为${role.zh}${suffix}`);
            if (hasKeep && !keeps.includes(role.keepZh)) keeps.push(role.keepZh);
        }
    }
    if (language === "en") {
        return `Reference guide: ${clauses.join("; ")}.${keeps.length ? ` ${keepSentenceEn(keeps)}` : ""}`;
    }
    return `参考图说明：${clauses.join("；")}。${keeps.length ? `请保持${joinZh(keeps)}。` : ""}`;
}

/** 把已选参考、描述、风格、镜头、负向词组装为最终提示词（同时返回分块，便于预览/测试）。 */
export function composeCharacterPrompt(input: ComposeCharacterPromptInput): ComposeCharacterPromptResult {
    const language: CharacterLanguage = input.language === "en" ? "en" : "zh";
    const refs = Array.isArray(input.slots) ? input.slots : [];
    const parts: CharacterPromptPart[] = [];

    const referenceText = referencePart(refs, language);
    if (referenceText) parts.push({ kind: "references", text: referenceText });

    const description = resolveCharacterDescription(input.customPrompt, refs, language);
    parts.push({ kind: "description", text: description });

    const style = findStylePreset(input.styleId);
    if (style) {
        parts.push({ kind: "style", text: language === "en" ? `Style: ${style.en}.` : `风格：${style.zh}。` });
    }

    const shot = findShotPreset(input.shotId);
    if (shot) {
        const shotText = language === "en" ? shot.en : shot.zh;
        if (shotText) parts.push({ kind: "shot", text: language === "en" ? `Camera: ${shotText}.` : `镜头：${shotText}。` });
    }

    const negative = clean(input.negative);
    if (negative) {
        parts.push({ kind: "negative", text: language === "en" ? `Avoid: ${negative}` : `避免：${negative}` });
    }

    return {
        finalPrompt: parts.map((part) => part.text).join("\n"),
        parts,
        language,
        referenceCount: refs.length,
    };
}

/** 供 UI 提示/调试使用的槽位名称。 */
export function slotPromptLabel(slot: CharacterSlotKind, language: CharacterLanguage): string {
    return language === "en" ? SLOT_LABELS[slot].en : SLOT_LABELS[slot].zh;
}
