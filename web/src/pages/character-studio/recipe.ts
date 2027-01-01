/**
 * 人物角色创作 · 方案（Recipes）序列化纯函数。
 * `recipeJson` 保存当前四类/五组槽位、风格、镜头、语言、提示词、规格与模型快照。
 */

import { SLOT_LIMITS, SLOT_ORDER, orderReferences, type CharacterSlotKind, type PoseAlternative, type SelectedReference, type SelectedVariant } from "./catalog";
import type { CharacterLanguage } from "./presets";

export const CHARACTER_RECIPE_SCHEMA = "huabu.character-studio-recipe/1";

export type CharacterRecipeSnapshot = {
    schema: typeof CHARACTER_RECIPE_SCHEMA;
    slots: SelectedReference[];
    styleId: string | null;
    shotId: string | null;
    language: CharacterLanguage;
    customPrompt: string;
    negative: string;
    ratio: string;
    quality?: string;
    imageResolution?: string;
    count: number;
    model?: string;
    modelLabel?: string;
    /** 最终提示词文本；promptEdited 为真表示用户手动改过，载入后沿用。 */
    finalPrompt?: string;
    promptEdited?: boolean;
    savedAt?: string;
};

export type RecipeParseResult = { ok: true; recipe: CharacterRecipeSnapshot; skipped: number } | { ok: false; error: string };

const SLOT_SET = new Set<string>(SLOT_ORDER);
const VARIANT_SET = new Set<string>(["line", "depth", "single", "ghil"]);

function asString(value: unknown): string {
    return typeof value === "string" ? value : "";
}

function optionalString(value: unknown): string | undefined {
    return typeof value === "string" && value.trim() ? value : undefined;
}

function parseAlternative(value: unknown): PoseAlternative | undefined {
    if (!value || typeof value !== "object" || Array.isArray(value)) return undefined;
    const record = value as Record<string, unknown>;
    const variant = record.variant === "line" || record.variant === "depth" ? record.variant : null;
    const lib = asString(record.lib);
    const thumbUrl = asString(record.thumbUrl);
    const detailUrl = asString(record.detailUrl);
    if (!variant || !lib || (!thumbUrl && !detailUrl)) return undefined;
    return {
        variant,
        lib,
        angle: Math.max(0, Math.floor(Number(record.angle) || 0)),
        ...(optionalString(record.angleLabel) ? { angleLabel: asString(record.angleLabel) } : {}),
        ...(optionalString(record.angleLabelEn) ? { angleLabelEn: asString(record.angleLabelEn) } : {}),
        thumbUrl: thumbUrl || detailUrl,
        detailUrl: detailUrl || thumbUrl,
    };
}

function parseReference(value: unknown): SelectedReference | null {
    if (!value || typeof value !== "object" || Array.isArray(value)) return null;
    const record = value as Record<string, unknown>;
    const slot = asString(record.slot) as CharacterSlotKind;
    if (!SLOT_SET.has(slot)) return null;
    const lib = asString(record.lib).trim();
    const assetId = asString(record.assetId).trim();
    if (!lib || !assetId) return null;
    const variant = VARIANT_SET.has(asString(record.variant)) ? (record.variant as SelectedVariant) : slot === "pose" ? (lib === "depths" ? "depth" : "line") : lib.startsWith("ghil:") ? "ghil" : "single";
    const thumbUrl = asString(record.thumbUrl);
    const detailUrl = asString(record.detailUrl) || asString(record.imageUrl);
    const imageUrl = asString(record.imageUrl) || detailUrl;
    if (!imageUrl) return null;
    const angle = Math.max(0, Math.floor(Number(record.angle) || 0));
    const uid = asString(record.uid).trim() || (slot === "pose" ? `pose:${assetId}` : `${slot}:${lib}:${assetId}:${angle}`);
    const alternative = parseAlternative(record.alternative);
    return {
        uid,
        slot,
        lib,
        assetId,
        variant,
        angle,
        ...(optionalString(record.angleLabel) ? { angleLabel: asString(record.angleLabel) } : {}),
        ...(optionalString(record.angleLabelEn) ? { angleLabelEn: asString(record.angleLabelEn) } : {}),
        name: asString(record.name) || assetId,
        ...(optionalString(record.nameEn) ? { nameEn: asString(record.nameEn) } : {}),
        ...(optionalString(record.subtitle) ? { subtitle: asString(record.subtitle) } : {}),
        ...(optionalString(record.category) ? { category: asString(record.category) } : {}),
        thumbUrl: thumbUrl || imageUrl,
        detailUrl: detailUrl || imageUrl,
        imageUrl,
        adult: Boolean(record.adult),
        ...(alternative ? { alternative } : {}),
    };
}

export function createRecipeSnapshot(input: Omit<CharacterRecipeSnapshot, "schema">): CharacterRecipeSnapshot {
    return { schema: CHARACTER_RECIPE_SCHEMA, ...input, slots: orderReferences(input.slots) };
}

export function serializeRecipe(snapshot: CharacterRecipeSnapshot): string {
    return JSON.stringify(snapshot);
}

/** 解析并校验 recipeJson；非法参考项会被忽略并计入 skipped，不抛异常。 */
export function parseRecipe(json: string): RecipeParseResult {
    let parsed: unknown;
    try {
        parsed = JSON.parse(json);
    } catch {
        return { ok: false, error: "方案内容不是有效的 JSON" };
    }
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return { ok: false, error: "方案内容格式不正确" };
    const record = parsed as Record<string, unknown>;
    if (!Array.isArray(record.slots)) return { ok: false, error: "方案缺少参考槽位信息" };
    const rawSlots = record.slots;
    const accepted: SelectedReference[] = [];
    const seenUid = new Set<string>();
    let skipped = 0;
    for (const raw of rawSlots) {
        const ref = parseReference(raw);
        if (!ref || seenUid.has(ref.uid)) {
            skipped += 1;
            continue;
        }
        seenUid.add(ref.uid);
        accepted.push(ref);
    }
    const ordered = orderReferences(accepted);
    const perSlot: Partial<Record<CharacterSlotKind, number>> = {};
    const bounded: SelectedReference[] = [];
    for (const ref of ordered) {
        const used = perSlot[ref.slot] || 0;
        if (used >= SLOT_LIMITS[ref.slot]) {
            skipped += 1;
            continue;
        }
        perSlot[ref.slot] = used + 1;
        bounded.push(ref);
    }
    const language: CharacterLanguage = record.language === "en" ? "en" : "zh";
    const styleId = optionalString(record.styleId) ?? null;
    const shotId = optionalString(record.shotId) ?? null;
    const rawCount = Math.floor(Number(record.count));
    const count = Number.isFinite(rawCount) ? Math.min(4, Math.max(1, rawCount)) : 1;
    const recipe: CharacterRecipeSnapshot = {
        schema: CHARACTER_RECIPE_SCHEMA,
        slots: bounded,
        styleId,
        shotId,
        language,
        customPrompt: asString(record.customPrompt),
        negative: asString(record.negative),
        ratio: asString(record.ratio).trim() || "1:1",
        ...(optionalString(record.quality) ? { quality: asString(record.quality) } : {}),
        ...(optionalString(record.imageResolution) ? { imageResolution: asString(record.imageResolution) } : {}),
        count,
        ...(optionalString(record.model) ? { model: asString(record.model) } : {}),
        ...(optionalString(record.modelLabel) ? { modelLabel: asString(record.modelLabel) } : {}),
        ...(optionalString(record.finalPrompt) ? { finalPrompt: asString(record.finalPrompt) } : {}),
        ...(typeof record.promptEdited === "boolean" ? { promptEdited: record.promptEdited } : {}),
        ...(optionalString(record.savedAt) ? { savedAt: asString(record.savedAt) } : {}),
    };
    return { ok: true, recipe, skipped };
}
