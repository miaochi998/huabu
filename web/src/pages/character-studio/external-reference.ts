/**
 * 人物角色创作 · 外部带入参考（来自画布等）。
 *
 * 外部图片已经作为资源存在于后端，生成时直接复用 resourceId，不再下载/上传。
 */

import { SLOT_ORDER, type SelectedReference } from "./catalog";

export const CHARACTER_RESOURCE_ID_PATTERN = /^[A-Za-z0-9_-]{1,80}$/;
export const EXTERNAL_LIBRARY = "external";
export const EXTERNAL_REFERENCE_NAME = "画布图片";

export function isValidCharacterResourceId(value: unknown): value is string {
    return typeof value === "string" && CHARACTER_RESOURCE_ID_PATTERN.test(value);
}

export function isExternalReference(value: Pick<SelectedReference, "lib" | "assetId"> | null | undefined): boolean {
    return Boolean(value && value.lib === EXTERNAL_LIBRARY && isValidCharacterResourceId(value.assetId));
}

export function externalReferenceUrls(resourceId: string): { thumbUrl: string; detailUrl: string; imageUrl: string } {
    const id = encodeURIComponent(resourceId);
    const detailUrl = `/api/resources/${id}/file`;
    return { thumbUrl: `${detailUrl}?variant=thumbnail`, detailUrl, imageUrl: detailUrl };
}

export function createExternalReference(resourceId: string, name?: string): SelectedReference | null {
    if (!isValidCharacterResourceId(resourceId)) return null;
    const urls = externalReferenceUrls(resourceId);
    const label = typeof name === "string" ? name.trim() : "";
    return {
        uid: `external:${resourceId}`,
        slot: "person",
        lib: EXTERNAL_LIBRARY,
        assetId: resourceId,
        variant: "single",
        angle: 0,
        name: label || EXTERNAL_REFERENCE_NAME,
        ...urls,
        adult: false,
    };
}

/** 从方案/角色 recipe 中恢复外部参考；保留已保存的槽位与 URL，非法 assetId 返回 null。 */
export function restoreExternalReference(ref: SelectedReference | null | undefined): SelectedReference | null {
    if (!ref || ref.lib !== EXTERNAL_LIBRARY || !isValidCharacterResourceId(ref.assetId)) return null;
    const urls = externalReferenceUrls(ref.assetId);
    const slot = (SLOT_ORDER as readonly string[]).includes(ref.slot) ? ref.slot : "person";
    const name = typeof ref.name === "string" && ref.name.trim() ? ref.name.trim() : EXTERNAL_REFERENCE_NAME;
    const detailUrl = ref.detailUrl || ref.imageUrl || urls.detailUrl;
    return {
        uid: `external:${ref.assetId}`,
        slot,
        lib: EXTERNAL_LIBRARY,
        assetId: ref.assetId,
        variant: "single",
        angle: 0,
        name,
        thumbUrl: ref.thumbUrl || urls.thumbUrl,
        detailUrl,
        imageUrl: ref.imageUrl || detailUrl,
        adult: false,
    };
}
