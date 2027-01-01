/**
 * 人物角色创作 · 从方案/角色 recipe 重建参考槽位。
 *
 * 目录素材按 lib + assetId 查库重建；external（画布带入）参考不依赖目录，直接用 recipe 字段恢复。
 */

import { createSelectedReference, type SelectedReference, type StudioAsset } from "./catalog";
import { restoreExternalReference } from "./external-reference";

export type RecipeAssetLookup = (lib: string, assetId: string) => StudioAsset | undefined;

export type RestoredRecipeReferences = {
    references: SelectedReference[];
    missing: number;
};

export function restoreRecipeReferences(slots: readonly SelectedReference[], lookup: RecipeAssetLookup, skipped = 0): RestoredRecipeReferences {
    const rebuilt: SelectedReference[] = [];
    const usedUids = new Set<string>();
    let missing = skipped;
    for (const ref of slots) {
        if (ref.lib === "external") {
            const external = restoreExternalReference(ref);
            if (!external) {
                missing += 1;
                continue;
            }
            const uid = usedUids.has(external.uid) ? `${external.uid}:${rebuilt.length}` : external.uid;
            usedUids.add(uid);
            rebuilt.push({ ...external, uid });
            continue;
        }
        const asset = lookup(ref.lib, ref.assetId);
        const poseLine = ref.slot === "pose" ? lookup("poses", ref.assetId) : undefined;
        const poseDepth = ref.slot === "pose" ? lookup("depths", ref.assetId) : undefined;
        const displayAsset = ref.slot === "pose" ? (ref.variant === "depth" ? poseDepth : poseLine) : asset;
        if (!displayAsset) {
            missing += 1;
            continue;
        }
        const paired = ref.slot === "pose" ? (displayAsset === poseLine ? poseDepth : poseLine) : undefined;
        const uid = usedUids.has(ref.uid) ? `${ref.uid}:${rebuilt.length}` : ref.uid;
        usedUids.add(uid);
        rebuilt.push(createSelectedReference(displayAsset, ref.angle, paired && paired.id === displayAsset.id ? paired : undefined, uid));
    }
    return { references: rebuilt, missing };
}
