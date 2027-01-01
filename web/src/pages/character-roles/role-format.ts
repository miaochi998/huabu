/**
 * 人物角色资产库 · 纯解析与展示辅助。
 *
 * 后端返回的 recipeJson / imageResourceIdsJson / modelSnapshotJson 都是字符串列，
 * 历史数据或手工数据可能缺字段、类型不符或不是合法 JSON；这里统一降级为空值，
 * 不向页面抛异常。
 */

import { findShotPreset, findStylePreset } from "@/pages/character-studio/presets";
import { parseRecipe, type CharacterRecipeSnapshot } from "@/pages/character-studio/recipe";
import type { CharacterRole } from "@/services/api/character-studio";
import { resourceFileUrl } from "@/services/api/resources";

export const ROLE_SLOT_LABELS: Record<string, string> = {
    person: "人物",
    outfit: "服饰",
    pose: "姿态",
    detail: "人物造型补充",
    scene: "环境与物件",
    external: "画布图片",
};

export type RoleReferenceSummary = {
    uid: string;
    slot: string;
    slotLabel: string;
    name: string;
    imageUrl: string;
    thumbUrl: string;
    external: boolean;
};

export type RoleModelSnapshot = {
    model: string;
    modelLabel: string;
    logicalModelId: string;
    channelId: string;
    parameters: Record<string, unknown>;
    generatedAt: string;
    taskId: string;
};

export type RoleDetail = {
    id: string;
    name: string;
    /** 详情展示用图片：imageResourceIdsJson 中的全部图片；封面不在其中时补到最前。 */
    images: string[];
    /** imageResourceIdsJson 原始解析数量（卡片展示用）。 */
    imageCount: number;
    coverId: string;
    recipe: CharacterRecipeSnapshot | null;
    recipeError: string;
    references: RoleReferenceSummary[];
    skippedReferences: number;
    finalPrompt: string;
    customPrompt: string;
    prompt: string;
    styleLabel: string;
    shotLabel: string;
    ratioLabel: string;
    countLabel: string;
    languageLabel: string;
    modelSnapshot: RoleModelSnapshot;
    modelName: string;
    parameters: Array<{ key: string; value: string }>;
};

function asString(value: unknown): string {
    return typeof value === "string" ? value.trim() : "";
}

function firstNonEmpty(...values: unknown[]): string {
    for (const value of values) {
        const text = asString(value);
        if (text) return text;
    }
    return "";
}

function isRecord(value: unknown): value is Record<string, unknown> {
    return Boolean(value) && typeof value === "object" && !Array.isArray(value);
}

function parseJson(json: unknown): unknown {
    if (typeof json !== "string" || !json.trim()) return undefined;
    try {
        return JSON.parse(json);
    } catch {
        return undefined;
    }
}

/** 解析图片资源 ID 数组：只接受非空字符串，去重并保持原顺序。 */
export function parseRoleImages(json: unknown): string[] {
    const parsed = parseJson(json);
    if (!Array.isArray(parsed)) return [];
    const seen = new Set<string>();
    const ids: string[] = [];
    for (const item of parsed) {
        if (typeof item !== "string") continue;
        const id = item.trim();
        if (!id || seen.has(id)) continue;
        seen.add(id);
        ids.push(id);
    }
    return ids;
}

export function roleImageCount(role: Pick<CharacterRole, "imageResourceIdsJson"> | null | undefined): number {
    return parseRoleImages(role?.imageResourceIdsJson).length;
}

export function roleImageUrl(resourceId: unknown, variant?: "thumbnail"): string {
    const id = asString(resourceId);
    if (!id) return "";
    const base = resourceFileUrl(id);
    return variant === "thumbnail" ? `${base}?variant=thumbnail` : base;
}

export function emptyModelSnapshot(): RoleModelSnapshot {
    return { model: "", modelLabel: "", logicalModelId: "", channelId: "", parameters: {}, generatedAt: "", taskId: "" };
}

/** 解析模型参数快照；非法 JSON / 缺字段返回空快照。 */
export function parseModelSnapshot(json: unknown): RoleModelSnapshot {
    const record = parseJson(json);
    if (!isRecord(record)) return emptyModelSnapshot();
    return {
        model: firstNonEmpty(record.model),
        modelLabel: firstNonEmpty(record.modelLabel),
        logicalModelId: firstNonEmpty(record.logicalModelId),
        channelId: firstNonEmpty(record.channelId),
        parameters: isRecord(record.parameters) ? record.parameters : {},
        generatedAt: firstNonEmpty(record.generatedAt),
        taskId: firstNonEmpty(record.taskId),
    };
}

/** 解析 recipeJson；空值视为未保存配方（不算错误），非法内容返回错误文案。 */
export function parseRoleRecipe(json: unknown): { recipe: CharacterRecipeSnapshot | null; error: string } {
    if (typeof json !== "string" || !json.trim()) return { recipe: null, error: "" };
    const result = parseRecipe(json);
    if (result.ok) return { recipe: result.recipe, error: "" };
    return { recipe: null, error: result.error || "方案内容无法解析" };
}

/** 槽位中文名；external 参考（lib 或 slot 为 external）统一标为「画布图片」。 */
export function roleSlotLabel(slot: unknown, lib?: unknown): string {
    const slotId = asString(slot);
    const libId = asString(lib);
    if (slotId === "external" || libId === "external") return ROLE_SLOT_LABELS.external;
    return ROLE_SLOT_LABELS[slotId] || slotId || "参考素材";
}

/**
 * 从原始 recipeJson 中提取参考摘要，不经过 parseRecipe 的目录校验：
 * 这样画布图片等 external 参考以及不在当前目录的素材也能在详情中展示。
 */
export function extractRoleReferences(json: unknown): { references: RoleReferenceSummary[]; skipped: number } {
    const record = parseJson(json);
    if (!isRecord(record) || !Array.isArray(record.slots)) return { references: [], skipped: 0 };
    const references: RoleReferenceSummary[] = [];
    const seenUid = new Set<string>();
    let skipped = 0;
    record.slots.forEach((raw, index) => {
        if (!isRecord(raw)) {
            skipped += 1;
            return;
        }
        const slot = asString(raw.slot);
        const lib = asString(raw.lib);
        const assetId = asString(raw.assetId);
        const uid = firstNonEmpty(raw.uid) || `${slot || "ref"}:${assetId || index}`;
        const name = firstNonEmpty(raw.name, assetId);
        const imageUrl = firstNonEmpty(raw.imageUrl, raw.detailUrl, raw.thumbUrl);
        if ((!slot && !name && !imageUrl) || seenUid.has(uid)) {
            skipped += 1;
            return;
        }
        seenUid.add(uid);
        const external = lib === "external" || slot === "external";
        references.push({
            uid,
            slot: slot || "unknown",
            slotLabel: roleSlotLabel(slot, lib),
            name: name || `参考 ${index + 1}`,
            imageUrl,
            thumbUrl: firstNonEmpty(raw.thumbUrl, imageUrl),
            external,
        });
    });
    return { references, skipped };
}

export function roleStyleLabel(styleId: unknown): string {
    const id = asString(styleId);
    if (!id) return "未指定";
    return findStylePreset(id)?.name || id;
}

export function roleShotLabel(shotId: unknown): string {
    const id = asString(shotId);
    if (!id) return "未指定";
    return findShotPreset(id)?.name || id;
}

export function roleLanguageLabel(language: unknown): string {
    if (language === "zh") return "中文";
    if (language === "en") return "English";
    return "未指定";
}

/** 优先模型快照的展示名，其次模型 key，再退回配方里的模型字段。 */
export function roleModelName(role: Pick<CharacterRole, "modelSnapshotJson" | "recipeJson"> | null | undefined): string {
    const snapshot = parseModelSnapshot(role?.modelSnapshotJson);
    const fromSnapshot = firstNonEmpty(snapshot.modelLabel, snapshot.model);
    if (fromSnapshot) return fromSnapshot;
    const { recipe } = parseRoleRecipe(role?.recipeJson);
    return firstNonEmpty(recipe?.modelLabel, recipe?.model) || "未知模型";
}

export function roleCoverId(role: Pick<CharacterRole, "coverResourceId"> | null | undefined): string {
    return asString(role?.coverResourceId);
}

/** 卡片封面：优先主图，主图缺失或为空时退回第一张输出图片。 */
export function roleCardCoverId(role: Pick<CharacterRole, "coverResourceId" | "imageResourceIdsJson"> | null | undefined): string {
    return roleCoverId(role) || parseRoleImages(role?.imageResourceIdsJson)[0] || "";
}

export function formatRoleTime(value: unknown): string {
    const raw = asString(value);
    if (!raw) return "—";
    const date = new Date(raw);
    if (Number.isNaN(date.getTime())) return raw;
    const pad = (number: number) => String(number).padStart(2, "0");
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

export function formatParameterValue(value: unknown): string {
    if (value === null || value === undefined) return "—";
    if (typeof value === "string") return value.trim() || "—";
    if (typeof value === "number" || typeof value === "boolean") return String(value);
    try {
        return JSON.stringify(value) ?? String(value);
    } catch {
        return String(value);
    }
}

/** 按名称客户端过滤；清除空白后忽略英文大小写。 */
export function filterRolesByName(roles: readonly CharacterRole[] | null | undefined, query: string): CharacterRole[] {
    if (!Array.isArray(roles)) return [];
    const keyword = typeof query === "string" ? query.trim().toLowerCase() : "";
    if (!keyword) return [...roles];
    return roles.filter((role) => {
        const name = typeof role?.name === "string" ? role.name : "";
        return name.toLowerCase().includes(keyword);
    });
}

export function buildRoleDetail(role: CharacterRole): RoleDetail {
    const parsedImages = parseRoleImages(role.imageResourceIdsJson);
    const imageCount = parsedImages.length;
    const coverId = roleCoverId(role);
    const images = coverId && !parsedImages.includes(coverId) ? [coverId, ...parsedImages] : parsedImages;
    const { recipe, error: recipeError } = parseRoleRecipe(role.recipeJson);
    const { references, skipped } = extractRoleReferences(role.recipeJson);
    const finalPrompt = asString(recipe?.finalPrompt);
    const customPrompt = asString(recipe?.customPrompt);
    const modelSnapshot = parseModelSnapshot(role.modelSnapshotJson);
    const modelName = firstNonEmpty(modelSnapshot.modelLabel, modelSnapshot.model, recipe?.modelLabel, recipe?.model) || "未知模型";
    const parameters = Object.entries(modelSnapshot.parameters).map(([key, value]) => ({ key, value: formatParameterValue(value) }));
    return {
        id: asString(role.id),
        name: asString(role.name) || "未命名人物角色",
        images,
        imageCount,
        coverId,
        recipe,
        recipeError,
        references,
        skippedReferences: skipped,
        finalPrompt,
        customPrompt,
        prompt: finalPrompt || customPrompt,
        styleLabel: roleStyleLabel(recipe?.styleId),
        shotLabel: roleShotLabel(recipe?.shotId),
        ratioLabel: asString(recipe?.ratio) || "未指定",
        countLabel: recipe ? `${recipe.count} 张` : "未指定",
        languageLabel: roleLanguageLabel(recipe?.language),
        modelSnapshot,
        modelName,
        parameters,
    };
}
