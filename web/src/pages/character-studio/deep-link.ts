/**
 * 人物角色创作 · URL 带入参数解析纯函数。
 *
 * - /character-studio?from=canvas&canvasId=<id>&resourceId=<rid>&name=<encoded>
 * - /character-studio?from=drama&projectId=<id>&castName=<encoded>&castId=<可选>
 * - /character-studio?role=<roleId>
 */

import { EXTERNAL_REFERENCE_NAME, isValidCharacterResourceId } from "./external-reference";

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
    return { canvas, drama, roleId };
}

export function withoutSearchParam(searchParams: URLSearchParams, key: string): URLSearchParams {
    const next = new URLSearchParams(searchParams);
    next.delete(key);
    return next;
}
