/**
 * 人物角色创作 · 结果图登记为用户素材 & 画布 handoff 辅助。
 */

import { readImageMeta } from "@/lib/image-utils";
import { getResource, resourceFileUrl } from "@/services/api/resources";
import type { NewAsset } from "@/stores/use-asset-store";

export const CHARACTER_RESULT_ASSET_SOURCE = "character-studio";
const RESULT_IMAGE_FALLBACK_WIDTH = 1024;
const RESULT_IMAGE_FALLBACK_HEIGHT = 1024;

function pad2(value: number): string {
    return String(value).padStart(2, "0");
}

/** 默认素材标题：人物角色-MM-DD HH:mm。 */
export function characterResultAssetTitle(date: Date = new Date()): string {
    const value = Number.isNaN(date.getTime()) ? new Date() : date;
    return `人物角色-${pad2(value.getMonth() + 1)}-${pad2(value.getDate())} ${pad2(value.getHours())}:${pad2(value.getMinutes())}`;
}

export function resultResourceStorageKey(resourceId: string): string {
    return `resource:${resourceId}`;
}

export function normalizeResultImageMime(value: unknown): string {
    if (typeof value === "string") {
        const normalized = value.trim().toLowerCase();
        if (/^image\/[a-z0-9!#$&^_.+-]+$/.test(normalized) && !normalized.endsWith("/*")) return normalized;
    }
    return "image/png";
}

function positiveDimension(value: unknown): number {
    return typeof value === "number" && Number.isFinite(value) && value > 0 ? Math.floor(value) : 0;
}

export type CharacterResultImageAssetInput = {
    resourceId: string;
    title: string;
    width?: number;
    height?: number;
    bytes?: number;
    mimeType?: string;
    resultId?: string;
    taskId?: string;
};

/** 构造可直接交给 useAssetStore.addAsset 的图片素材（会经过 parseAssetRecord 严格校验）。 */
export function buildCharacterResultImageAsset(input: CharacterResultImageAssetInput): NewAsset {
    const url = resourceFileUrl(input.resourceId);
    const width = positiveDimension(input.width) || RESULT_IMAGE_FALLBACK_WIDTH;
    const height = positiveDimension(input.height) || RESULT_IMAGE_FALLBACK_HEIGHT;
    const bytes = typeof input.bytes === "number" && Number.isFinite(input.bytes) && input.bytes > 0 ? Math.floor(input.bytes) : 0;
    const title = input.title.trim() || characterResultAssetTitle();
    return {
        kind: "image",
        title,
        coverUrl: url,
        tags: ["人物角色"],
        category: "material",
        status: "confirmed",
        source: "人物角色创作",
        data: {
            dataUrl: url,
            storageKey: resultResourceStorageKey(input.resourceId),
            width,
            height,
            bytes,
            mimeType: normalizeResultImageMime(input.mimeType),
        },
        metadata: {
            source: CHARACTER_RESULT_ASSET_SOURCE,
            resourceId: input.resourceId,
            ...(input.resultId ? { resultId: input.resultId } : {}),
            ...(input.taskId ? { taskId: input.taskId } : {}),
        },
    };
}

export type CharacterResultImageMeta = {
    width: number;
    height: number;
    bytes: number;
    mimeType: string;
};

/** 尽量从资源元数据/图片本身读取宽高与 MIME；失败时保留合法兜底值，保证素材记录可入库。 */
export async function resolveCharacterResultImageMeta(resourceId: string, fallbackMimeType?: string): Promise<CharacterResultImageMeta> {
    let width = 0;
    let height = 0;
    let bytes = 0;
    let mimeType = normalizeResultImageMime(fallbackMimeType);
    try {
        const resource = await getResource(resourceId);
        width = positiveDimension(resource.width);
        height = positiveDimension(resource.height);
        bytes = typeof resource.size === "number" && Number.isFinite(resource.size) && resource.size > 0 ? Math.floor(resource.size) : 0;
        if (typeof resource.mimeType === "string" && /^image\//i.test(resource.mimeType.trim())) mimeType = normalizeResultImageMime(resource.mimeType);
    } catch {
        /* 读取资源元数据失败时继续尝试探测图片 */
    }
    if (!width || !height) {
        try {
            const meta = await readImageMeta(resourceFileUrl(resourceId));
            if (meta.width > 0 && meta.height > 0) {
                width = meta.width;
                height = meta.height;
            }
        } catch {
            /* 保留兜底尺寸 */
        }
    }
    return {
        width: width || RESULT_IMAGE_FALLBACK_WIDTH,
        height: height || RESULT_IMAGE_FALLBACK_HEIGHT,
        bytes,
        mimeType,
    };
}

/** 画布 handoff 路径：新建画布 / 指定已有画布。 */
export function characterCanvasHandoffPath(assetId: string, canvasId?: string | null): string {
    const id = assetId.trim();
    if (!id) throw new Error("素材编号为空，无法发送到画布");
    const targetCanvas = typeof canvasId === "string" ? canvasId.trim() : "";
    const base = targetCanvas ? `/canvas/${encodeURIComponent(targetCanvas)}` : "/canvas";
    return `${base}?mode=handoff&asset=${encodeURIComponent(id)}`;
}
