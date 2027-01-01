/**
 * 人物角色创作 · 模型能力适配纯函数。
 *
 * 所有上限/选项都从影策模型能力声明（`modelCapabilityConfigFor(...).image`）推导，
 * 不硬编码任何模型名、渠道或价格；新模型上线后工作台自动生效。
 */

import { imageRatioForSize, buildImageResolutionOptions } from "@/lib/image-resolution-tiers";
import type { ImageCapabilityConfig } from "@/lib/model-capabilities";
import { preserveImageSettings } from "@/lib/media-settings";

import { SLOT_LABELS, SLOT_LIMITS, type CharacterSlotKind } from "./catalog";

/** 能力声明既没有 presets 也没有可用比例时才会用到的兜底展示值。 */
export const FALLBACK_CHARACTER_RATIOS = ["1:1", "3:4", "4:5", "9:16"] as const;

export const MAX_CHARACTER_OUTPUTS = 4;

export type CharacterModelSupport = {
    hasModel: boolean;
    promptMaxChars: number;
    /** 模型参考图上限（references.maxImages），0 表示不支持参考图。 */
    maxReferences: number;
    supportsReferences: boolean;
    sizeEnabled: boolean;
    /** 当前模型支持的比例列表（只包含模型声明过的值）。 */
    ratios: string[];
    defaultRatio: string;
    /** 传给 ImageSizePicker/请求参数的实际默认画幅值（aspect_ratio 模型为比例，size 模型为像素值或 auto）。 */
    defaultSize: string;
    qualitySupported: boolean;
    qualities: string[];
    defaultQuality: string;
    resolutionSupported: boolean;
    resolutions: string[];
    defaultResolution: string;
    transparentBackgroundSupported: boolean;
    maxOutputs: number;
    /** 本页单次生成数量上限：1..min(4, maxOutputs)。 */
    maxCount: number;
};

function uniqueStrings(values: readonly unknown[]): string[] {
    const result: string[] = [];
    for (const value of values) {
        if (typeof value !== "string") continue;
        const trimmed = value.trim();
        if (trimmed && !result.includes(trimmed)) result.push(trimmed);
    }
    return result;
}

const RATIO_PATTERN = /^\d+(?:\.\d+)?\s*[:：]\s*\d+(?:\.\d+)?$/;

export function normalizeRatioLabel(value: unknown): string {
    const raw = String(value ?? "")
        .trim()
        .replace(/：/g, ":");
    return RATIO_PATTERN.test(raw) ? raw.replace(/\s+/g, "") : "";
}

function stripAuto(values: readonly string[]): string[] {
    return values.filter((value) => value.toLowerCase() !== "auto");
}

/** 从模型能力推导可用画幅比例：优先 size.presets 的 ratio，其次 values 的比例/像素值。 */
export function characterRatioOptions(image: ImageCapabilityConfig | null | undefined): string[] {
    if (!image?.size || image.size.parameter === "none") return [];
    const presetRatios = uniqueStrings((Array.isArray(image.size.presets) ? image.size.presets : []).map((preset) => normalizeRatioLabel(preset?.ratio)));
    if (presetRatios.length) return presetRatios;
    const values = Array.isArray(image.size.values) ? image.size.values.map((value) => String(value)) : [];
    const declared = uniqueStrings(stripAuto(values).map(normalizeRatioLabel));
    if (declared.length) return declared;
    const fromPixels = uniqueStrings(
        stripAuto(values)
            .map((value) => normalizeRatioLabel(imageRatioForSize(value)))
            .filter(Boolean),
    );
    if (fromPixels.length) return fromPixels;
    const built = uniqueStrings(
        buildImageResolutionOptions(values)
            .map((option) => normalizeRatioLabel(option.ratio))
            .filter(Boolean),
    );
    if (built.length) return built;
    return [...FALLBACK_CHARACTER_RATIOS];
}

function defaultRatioFor(image: ImageCapabilityConfig | null | undefined, ratios: readonly string[]): string {
    if (!ratios.length) return "1:1";
    const rawDefault = String(image?.size?.default ?? "").trim();
    const direct = normalizeRatioLabel(rawDefault);
    if (direct && ratios.includes(direct)) return direct;
    if (rawDefault) {
        const preset = (Array.isArray(image?.size?.presets) ? image.size.presets : []).find((item) => item?.size === rawDefault || `${item?.width}x${item?.height}` === rawDefault);
        const presetRatio = normalizeRatioLabel(preset?.ratio);
        if (presetRatio && ratios.includes(presetRatio)) return presetRatio;
        const pixelRatio = normalizeRatioLabel(imageRatioForSize(rawDefault));
        if (pixelRatio && ratios.includes(pixelRatio)) return pixelRatio;
    }
    return ratios.includes("1:1") ? "1:1" : ratios[0];
}

/** 模型能力 → 本页可用的上限、选项与默认值。 */
export function getCharacterModelSupport(image: ImageCapabilityConfig | null | undefined): CharacterModelSupport {
    const hasModel = Boolean(image);
    const maxReferences = Math.max(0, Math.floor(Number(image?.references?.maxImages) || 0));
    const promptMaxChars = Math.max(1, Math.floor(Number(image?.references?.promptMaxChars) || 32000));
    const sizeEnabled = Boolean(image?.size && image.size.parameter !== "none");
    const ratios = characterRatioOptions(image);
    const defaultRatio = defaultRatioFor(image, ratios);
    const defaultSize = (() => {
        if (!image?.size || image.size.parameter === "none") return "auto";
        const rawDefault = String(image.size.default ?? "").trim();
        const values = Array.isArray(image.size.values) ? image.size.values.map((value) => String(value)) : [];
        const presets = Array.isArray(image.size.presets) ? image.size.presets : [];
        const lowered = rawDefault.toLowerCase();
        if (lowered === "auto" && values.includes("auto")) return "auto";
        if (image.size.parameter === "aspect_ratio") {
            const label = normalizeRatioLabel(rawDefault);
            if (label && ratios.includes(label)) return label;
            return defaultRatio;
        }
        if (rawDefault && lowered !== "auto") {
            if (values.includes(rawDefault) || presets.some((preset) => preset?.size === rawDefault)) return rawDefault;
            if (image.size.allowCustom) return rawDefault;
            const ratioDefault = normalizeRatioLabel(rawDefault);
            const matchedPreset = ratioDefault ? presets.find((preset) => normalizeRatioLabel(preset?.ratio) === ratioDefault) : undefined;
            if (matchedPreset?.size) return matchedPreset.size;
            return values.find((value) => value.toLowerCase() !== "auto") || presets[0]?.size || rawDefault;
        }
        return presets[0]?.size || values.find((value) => value.toLowerCase() !== "auto") || defaultRatio;
    })();

    const qualityValues = uniqueStrings(Array.isArray(image?.quality?.values) ? image!.quality.values : []);
    const qualitySupported = Boolean(image?.quality?.supported && qualityValues.length);
    const qualities = qualitySupported ? qualityValues : [];
    const declaredQualityDefault = String(image?.quality?.default ?? "").trim();
    const defaultQuality = qualitySupported ? (qualities.includes(declaredQualityDefault) ? declaredQualityDefault : qualities.includes("auto") ? "auto" : qualities[0]) : "auto";

    const resolutionValues = uniqueStrings(Array.isArray(image?.resolution?.values) ? image!.resolution.values : []);
    const resolutionSupported = Boolean(image?.resolution?.supported && resolutionValues.length);
    const resolutions = resolutionSupported ? resolutionValues : [];
    const declaredResolutionDefault = String(image?.resolution?.default ?? "").trim();
    const defaultResolution = resolutionSupported ? resolutions.find((value) => value.toLowerCase() === declaredResolutionDefault.toLowerCase()) || resolutions[0] : "auto";

    const maxOutputs = Math.max(1, Math.floor(Number(image?.maxOutputs) || 1));
    return {
        hasModel,
        promptMaxChars,
        maxReferences,
        supportsReferences: maxReferences > 0,
        sizeEnabled,
        ratios,
        defaultRatio,
        defaultSize,
        qualitySupported,
        qualities,
        defaultQuality,
        resolutionSupported,
        resolutions,
        defaultResolution,
        transparentBackgroundSupported: Boolean(image?.transparentBackground?.supported),
        maxOutputs,
        maxCount: Math.max(1, Math.min(MAX_CHARACTER_OUTPUTS, maxOutputs)),
    };
}

/** 把用户当前选择的画幅对齐到模型支持的值；不在支持列表时回退默认值。 */
export function normalizeCharacterRatio(support: Pick<CharacterModelSupport, "ratios" | "defaultRatio">, requested: string | undefined | null): string {
    const normalized = normalizeRatioLabel(requested);
    if (!support.ratios.length) return "1:1";
    if (normalized && support.ratios.includes(normalized)) return normalized;
    return support.defaultRatio || support.ratios[0] || "1:1";
}

/** 当前参考数量是否超出模型能力；null 表示正常。 */
export function referenceCountIssue(selectedCount: number, support: Pick<CharacterModelSupport, "hasModel" | "maxReferences">): string | null {
    const count = Math.max(0, Math.floor(selectedCount) || 0);
    if (count <= 0) return null;
    if (!support.hasModel) return "请先选择可用的图片模型";
    if (support.maxReferences <= 0) return "当前模型不支持参考图，请移除已选参考或更换模型";
    if (count > support.maxReferences) {
        return `当前模型最多 ${support.maxReferences} 张参考图，请移除 ${count - support.maxReferences} 张参考或换模型`;
    }
    return null;
}

export type AddReferenceBlock = { reason: string };

/** 判断能否向某槽位继续加选；null 表示允许。 */
export function addReferenceBlockReason(selectedCount: number, slot: CharacterSlotKind, slotCount: number, support: Pick<CharacterModelSupport, "hasModel" | "maxReferences">): string | null {
    if (!support.hasModel) return "请先选择可用的图片模型";
    if (support.maxReferences <= 0) return "当前模型不支持参考图，仅可用文字/风格/镜头生成";
    if (slotCount >= SLOT_LIMITS[slot]) return `${SLOT_LABELS[slot].zh}最多选择 ${SLOT_LIMITS[slot]} 张`;
    if (selectedCount >= support.maxReferences) return `已达到当前模型参考图上限（${support.maxReferences} 张）`;
    return null;
}

export function canAddReference(selectedCount: number, slot: CharacterSlotKind, slotCount: number, support: Pick<CharacterModelSupport, "hasModel" | "maxReferences">): boolean {
    return addReferenceBlockReason(selectedCount, slot, slotCount, support) === null;
}

export type CharacterImageSelection = {
    ratio: string;
    quality?: string;
    imageResolution?: string;
    count: number;
    imageParameters?: string;
    transparentBackground?: string;
};

/**
 * 按影策能力把画幅/质量/分辨率/数量归一化为任务 parameters（与生图工作台同一口径）。
 * 影策生图模型不接受独立负向参数，负向词由提示词文本承担。
 */
export function buildCharacterImageParameters(
    image: ImageCapabilityConfig,
    selection: CharacterImageSelection,
    protocol?: Parameters<typeof preserveImageSettings>[2],
): { parameters: Record<string, unknown>; normalized: ReturnType<typeof preserveImageSettings>; count: number } {
    const maxOutputs = Math.max(1, Math.floor(Number(image.maxOutputs) || 1));
    const count = Math.max(1, Math.min(maxOutputs, Math.floor(selection.count) || 1));
    const normalized = preserveImageSettings(
        image,
        {
            size: selection.ratio,
            quality: selection.quality,
            imageResolution: selection.imageResolution,
            imageParameters: selection.imageParameters,
            count: String(count),
            transparentBackground: selection.transparentBackground,
        },
        protocol,
    );
    const parameters: Record<string, unknown> = {};
    if (image.size.parameter !== "none" && normalized.size) parameters.size = normalized.size;
    const quality = String(normalized.quality ?? "").trim();
    if (quality && !["auto", "any"].includes(quality.toLowerCase())) parameters.quality = quality;
    const resolution = String(normalized.imageResolution ?? "").trim();
    if (resolution && !["auto", "any"].includes(resolution.toLowerCase())) parameters.imageResolution = resolution;
    parameters.count = count;
    return { parameters, normalized, count };
}
