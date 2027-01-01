/**
 * 人物角色创作 · URL 带入参数解析纯函数。
 *
 * - /character-studio?from=canvas&canvasId=<id>&resourceId=<rid>&name=<encoded>
 * - /character-studio?from=drama&projectId=<id>&castName=<encoded>&castId=<可选>
 * - /character-studio?role=<roleId>
 * - /character-studio?recipeId=<recipeId>
 */

import { EXTERNAL_REFERENCE_NAME, isValidCharacterResourceId } from "./external-reference";

/** 方案 ID 由后端 newID 生成（32 位小写十六进制）；放宽到 URL 安全字符并限长，拒绝空白、路径分隔与控制字符。 */
export const CHARACTER_RECIPE_ID_PATTERN = /^[A-Za-z0-9_-]{1,64}$/;

export function isValidCharacterRecipeId(value: unknown): value is string {
    return typeof value === "string" && CHARACTER_RECIPE_ID_PATTERN.test(value);
}

export type CanvasStudioDeepLink = {
    canvasId: string;
    resourceIds: string[];
    name: string;
};

export type DramaStudioDeepLink = {
    projectId: string;
    castId: string;
    castName: string;
};

export type CharacterStudioDeepLink = {
    canvas: CanvasStudioDeepLink | null;
    drama: DramaStudioDeepLink | null;
    roleId: string;
    recipeId: string;
};

/** URLSearchParams 已经解过一次码；为兼容外部直接传编码串，这里再安全解一次并吞掉非法转义。 */
function decodeLinkName(raw: string | null): string {
    const value = (raw || "").trim();
    if (!value) return "";
    try {
        return decodeURIComponent(value).trim();
    } catch {
        return value;
    }
}

export function parseCharacterStudioSearchParams(searchParams: URLSearchParams): CharacterStudioDeepLink {
    const from = (searchParams.get("from") || "").trim();

    let canvas: CanvasStudioDeepLink | null = null;
    if (from === "canvas") {
        const resourceIds: string[] = [];
        for (const raw of searchParams.getAll("resourceId")) {
            for (const part of raw.split(",")) {
                const id = part.trim();
                if (isValidCharacterResourceId(id) && !resourceIds.includes(id)) resourceIds.push(id);
            }
        }
        if (resourceIds.length) {
            canvas = {
                canvasId: (searchParams.get("canvasId") || "").trim(),
                resourceIds,
                name: decodeLinkName(searchParams.get("name")) || EXTERNAL_REFERENCE_NAME,
            };
        }
    }

    let drama: DramaStudioDeepLink | null = null;
    if (from === "drama") {
        const projectId = (searchParams.get("projectId") || "").trim();
        if (projectId) {
            drama = {
                projectId,
                castId: (searchParams.get("castId") || "").trim(),
                castName: decodeLinkName(searchParams.get("castName")) || "未命名角色",
            };
        }
    }

    const roleId = (searchParams.get("role") || "").trim();
    const recipeId = (searchParams.get("recipeId") || "").trim();
    return { canvas, drama, roleId, recipeId: isValidCharacterRecipeId(recipeId) ? recipeId : "" };
}

export function withoutSearchParam(searchParams: URLSearchParams, key: string): URLSearchParams {
    const next = new URLSearchParams(searchParams);
    next.delete(key);
    return next;
}
