/**
 * 人物角色创作 · 资源目录纯函数。
 *
 * 只做「读取与映射」：保留原始 JSON 的全部字段（raw），不筛选、不改写描述；
 * 18+ 仅在展示/加入时按 `adult` 标记隐藏，数据层始终完整保留。
 */

export const CATALOG_BASE_URL = "/yizi/catalogs/current";
export const MANIFEST_URL = `${CATALOG_BASE_URL}/manifest.json`;

export type ManifestLibrary = {
    label?: string;
    class?: string;
    file: string;
    total?: number;
    adult?: number;
    byCategory?: Record<string, number>;
    catClass?: Record<string, string>;
    imagesBase?: string;
    sourceFile?: string;
};

export type ManifestClass = {
    id: string;
    label: string;
    libraries: string[];
    count?: number;
};

export type CatalogManifest = {
    schema?: string;
    version: string;
    generatedAt?: string;
    assetsBase: string;
    ghilAssetsBase: string;
    classes: ManifestClass[];
    libraries: Record<string, ManifestLibrary>;
    totalEntries?: number;
    totalAdult?: number;
    note?: string;
};

export type CharacterSlotKind = "person" | "outfit" | "pose" | "detail" | "scene";

/** 参考图固定顺序：人物 → 服饰 → 姿态 → 人物造型补充 → 环境与物件。 */
export const SLOT_ORDER: readonly CharacterSlotKind[] = ["person", "outfit", "pose", "detail", "scene"];

export const SLOT_LIMITS: Record<CharacterSlotKind, number> = {
    person: 3,
    outfit: 2,
    pose: 6,
    detail: 2,
    scene: 2,
};

export const SLOT_LABELS: Record<CharacterSlotKind, { zh: string; en: string }> = {
    person: { zh: "人物", en: "Person" },
    outfit: { zh: "服饰", en: "Outfit" },
    pose: { zh: "姿态", en: "Pose" },
    detail: { zh: "人物造型补充", en: "Persona detail" },
    scene: { zh: "环境与物件", en: "Environment & props" },
};

export const SLOT_LIBRARIES: Record<CharacterSlotKind, readonly string[]> = {
    pose: ["poses", "depths"],
    outfit: ["costumes", "anime", "dynasties", "ghil:hanfu"],
    person: ["portraits", "ghil:portrait-photo", "ghil:personal"],
    detail: ["hair", "expressions", "ghil:hair"],
    scene: ["scenes", "lights", "props", "furniture", "ghil:marriage"],
};

export const SLOT_ADD_LABELS: Record<CharacterSlotKind, string> = {
    person: "选择人物",
    outfit: "选择服饰",
    pose: "选择姿态",
    detail: "选择发型/表情",
    scene: "选择环境与物件",
};

const GHIL_LIBRARY_LABELS: Record<string, string> = {
    hanfu: "GHIL 汉服",
    hair: "GHIL 发型",
    marriage: "GHIL 结婚登记",
    "portrait-photo": "GHIL 形象照",
    personal: "GHIL 人像·我的",
};

const GHIL_SUB_LABELS: Record<string, string> = {
    solo: "单人",
    "three-view": "三视图",
    gege: "格格",
    duo: "双人",
    all: "全部",
    mannequin: "假人发型",
    women: "女士/女性",
    men: "男士/男性",
};

const CLASS_FALLBACK_LABELS: Record<string, string> = {
    pose: "姿态",
    outfit: "服饰",
    persona: "人物造型",
    environment: "环境与物件",
};

const librarySlot = new Map<string, CharacterSlotKind>();
for (const slot of SLOT_ORDER) {
    for (const lib of SLOT_LIBRARIES[slot]) librarySlot.set(lib, slot);
}

/** 库（含 `ghil:<cat>` 伪库）→ 槽位。未知库返回 null。 */
export function slotForLibrary(libId: string): CharacterSlotKind | null {
    return librarySlot.get(libId) || null;
}

export type StudioLibrary = {
    id: string;
    sourceLib: string;
    label: string;
    slot: CharacterSlotKind;
    classId?: string;
    total: number;
    adult: number;
};

export type StudioClass = {
    id: string;
    label: string;
    libraries: StudioLibrary[];
};

function ghilCategoryOf(libId: string) {
    return libId.startsWith("ghil:") ? libId.slice("ghil:".length) : "";
}

function buildStudioLibrary(manifest: CatalogManifest, libId: string, classId?: string): StudioLibrary | null {
    const slot = slotForLibrary(libId);
    if (!slot) return null;
    const ghilCategory = ghilCategoryOf(libId);
    if (ghilCategory) {
        const ghil = manifest.libraries.ghil;
        if (!ghil) return null;
        const byCategory = ghil.byCategory || {};
        if (!(ghilCategory in byCategory)) return null;
        return {
            id: libId,
            sourceLib: "ghil",
            label: GHIL_LIBRARY_LABELS[ghilCategory] || `GHIL ${ghilCategory}`,
            slot,
            ...(classId ? { classId } : {}),
            total: Number(byCategory[ghilCategory]) || 0,
            adult: 0,
        };
    }
    const lib = manifest.libraries[libId];
    if (!lib) return null;
    return {
        id: libId,
        sourceLib: libId,
        label: lib.label || libId,
        slot,
        ...(classId ? { classId } : {}),
        total: Number(lib.total) || 0,
        adult: Number(lib.adult) || 0,
    };
}

/** 按 manifest.classes 生成顶部大类与子库列表；缺少 classes 时回退到固定的槽位库顺序。 */
export function listStudioClasses(manifest: CatalogManifest): StudioClass[] {
    const classes: StudioClass[] = [];
    const seen = new Set<string>();
    for (const item of Array.isArray(manifest.classes) ? manifest.classes : []) {
        const libraries: StudioLibrary[] = [];
        for (const libId of Array.isArray(item.libraries) ? item.libraries : []) {
            const lib = buildStudioLibrary(manifest, libId, item.id);
            if (lib && !seen.has(lib.id)) {
                seen.add(lib.id);
                libraries.push(lib);
            }
        }
        if (libraries.length) classes.push({ id: item.id, label: item.label || CLASS_FALLBACK_LABELS[item.id] || item.id, libraries });
    }
    for (const slot of SLOT_ORDER) {
        const libraries: StudioLibrary[] = [];
        for (const libId of SLOT_LIBRARIES[slot]) {
            const lib = buildStudioLibrary(manifest, libId);
            if (lib && !seen.has(libId)) {
                seen.add(libId);
                libraries.push(lib);
            }
        }
        if (libraries.length) classes.push({ id: `slot:${slot}`, label: SLOT_LABELS[slot].zh, libraries });
    }
    return classes;
}

/** manifest 校验与补齐；结构不合法时抛出可展示的错误。 */
export function normalizeManifest(input: unknown): CatalogManifest {
    if (!input || typeof input !== "object" || Array.isArray(input)) throw new Error("资源目录格式不正确（manifest 不是对象）");
    const record = input as Record<string, unknown>;
    const libraries = record.libraries;
    if (!libraries || typeof libraries !== "object" || Array.isArray(libraries)) throw new Error("资源目录格式不正确（缺少 libraries）");
    const normalizedLibraries: Record<string, ManifestLibrary> = {};
    for (const [key, value] of Object.entries(libraries as Record<string, unknown>)) {
        if (!value || typeof value !== "object" || Array.isArray(value)) continue;
        const lib = value as Record<string, unknown>;
        if (typeof lib.file !== "string" || !lib.file.trim()) continue;
        normalizedLibraries[key] = {
            ...(lib as ManifestLibrary),
            file: lib.file.trim(),
            total: Number(lib.total) || 0,
            adult: Number(lib.adult) || 0,
        };
    }
    if (!normalizedLibraries.poses && !normalizedLibraries.portraits && !Object.keys(normalizedLibraries).length) {
        throw new Error("资源目录格式不正确（没有可用资源库）");
    }
    const assetsBase = typeof record.assetsBase === "string" && record.assetsBase.trim() ? record.assetsBase.trim() : "/yizi/assets/";
    const ghilAssetsBase = typeof record.ghilAssetsBase === "string" && record.ghilAssetsBase.trim() ? record.ghilAssetsBase.trim() : "/yizi/assets/ghil/";
    return {
        ...(record as Partial<CatalogManifest>),
        version: typeof record.version === "string" && record.version.trim() ? record.version.trim() : "unknown",
        assetsBase,
        ghilAssetsBase,
        classes: Array.isArray(record.classes) ? (record.classes as ManifestClass[]).filter((item) => item && typeof item.id === "string") : [],
        libraries: normalizedLibraries,
    };
}

export type CatalogAssetKind = "pose-line" | "pose-depth" | "angles" | "single" | "ghil";

export type CatalogAngle = {
    label: string;
    en?: string;
    thumbUrl: string;
    detailUrl: string;
    originalUrl?: string;
};

export type CatalogItem = Record<string, unknown>;

export type StudioAsset = {
    /** `${lib}:${id}`，跨库唯一。 */
    key: string;
    lib: string;
    sourceLib: string;
    slot: CharacterSlotKind;
    kind: CatalogAssetKind;
    id: string;
    no?: string;
    name: string;
    nameEn?: string;
    subtitle?: string;
    category?: string;
    /** 筛选 chips 的取值（按库取 cat / line / sec / emo / sub）。 */
    facet: string;
    tags: string[];
    searchText: string;
    adult: boolean;
    angles: CatalogAngle[];
    thumbUrl: string;
    detailUrl: string;
    originalUrl?: string;
    raw: CatalogItem;
};

/** 拼接资源地址；base 可以是站点相对路径或绝对 URL。 */
export function joinAssetUrl(base: string, relative: string | undefined | null): string {
    const rel = String(relative || "").trim();
    if (!rel) return "";
    if (/^(?:[a-z][a-z\d+.-]*:|\/\/)/i.test(rel)) return rel;
    const normalizedBase = base.endsWith("/") ? base : `${base}/`;
    return `${normalizedBase}${rel.replace(/^\/+/, "")}`;
}

function textOf(...values: unknown[]): string {
    for (const value of values) {
        if (typeof value === "string" && value.trim()) return value.trim();
    }
    return "";
}

function textList(...values: unknown[]): string[] {
    const result: string[] = [];
    for (const value of values) {
        if (Array.isArray(value)) {
            for (const entry of value) {
                if (typeof entry === "string" && entry.trim()) result.push(entry.trim());
            }
        } else if (typeof value === "string" && value.trim()) {
            result.push(value.trim());
        } else if (typeof value === "number" && Number.isFinite(value)) {
            result.push(String(value));
        }
    }
    return result;
}

function normalizeAngleKey(value: string | undefined): string {
    return String(value || "")
        .trim()
        .toLowerCase()
        .replace(/\s+/g, " ");
}

function buildAngles(raw: CatalogItem, assetsBase: string): CatalogAngle[] {
    const list = Array.isArray(raw.angles) ? raw.angles : [];
    const angles: CatalogAngle[] = [];
    for (const entry of list) {
        if (!entry || typeof entry !== "object") continue;
        const angle = entry as Record<string, unknown>;
        const thumbRel = textOf(angle.t, angle.m, angle.i, angle.o);
        const detailRel = textOf(angle.i, angle.m, angle.o, angle.t);
        if (!thumbRel && !detailRel) continue;
        const label = textOf(angle.zh, angle.label, angle.ja, angle.en) || "默认";
        const en = textOf(angle.en);
        const originalRel = textOf(angle.o);
        angles.push({
            label,
            ...(en ? { en } : {}),
            thumbUrl: joinAssetUrl(assetsBase, thumbRel || detailRel),
            detailUrl: joinAssetUrl(assetsBase, detailRel || thumbRel),
            ...(originalRel ? { originalUrl: joinAssetUrl(assetsBase, originalRel) } : {}),
        });
    }
    return angles;
}

function facetFor(libId: string, raw: CatalogItem): string {
    if (libId.startsWith("ghil:")) {
        const sub = textOf(raw.sub);
        return GHIL_SUB_LABELS[sub] || sub || "全部";
    }
    switch (libId) {
        case "dynasties":
            return textOf(raw.line, raw.cat) || "历代服饰";
        case "portraits":
            return textOf(raw.sec, raw.len) || "人像";
        default:
            return textOf(raw.cat, raw.line) || "全部";
    }
}

function nameFor(libId: string, raw: CatalogItem): { name: string; nameEn?: string; subtitle?: string; no?: string; category?: string } {
    if (libId.startsWith("ghil:")) {
        const title = textOf(raw.title, raw.subtitle, raw.id);
        const subtitle = textOf(raw.subtitle, raw.length);
        const gid = textOf(raw.gid, raw.id);
        return {
            name: title,
            ...(subtitle ? { subtitle } : {}),
            ...(gid ? { no: gid } : {}),
            ...(textOf(raw.sub) ? { category: textOf(raw.sub) } : {}),
        };
    }
    const name = textOf(raw.ti, raw.zh, raw.en, raw.id);
    const nameEn = textOf(raw.en) || undefined;
    switch (libId) {
        case "poses":
        case "depths": {
            const no = textOf(raw.no, raw.id);
            const subtitle = [textOf(raw.no), textOf(raw.line), textOf(raw.cat)].filter(Boolean).join(" · ");
            return { name, nameEn, ...(subtitle ? { subtitle } : {}), ...(no ? { no } : {}), ...(textOf(raw.cat) ? { category: textOf(raw.cat) } : {}) };
        }
        case "costumes":
        case "anime": {
            const no = textOf(raw.id);
            return { name, nameEn, ...(textOf(raw.cat) ? { subtitle: textOf(raw.cat), category: textOf(raw.cat) } : {}), ...(no ? { no } : {}) };
        }
        case "dynasties": {
            const no = textOf(raw.no, raw.id);
            return { name, nameEn, ...(textOf(raw.line, raw.era) ? { subtitle: textOf(raw.line, raw.era), category: textOf(raw.line, raw.era) } : {}), ...(no ? { no } : {}) };
        }
        case "portraits": {
            const no = textOf(raw.no, raw.id);
            const subtitle = [textOf(raw.sec), textOf(raw.len)].filter(Boolean).join(" · ");
            return { name, nameEn, ...(subtitle ? { subtitle } : {}), ...(no ? { no } : {}), ...(textOf(raw.sec) ? { category: textOf(raw.sec) } : {}) };
        }
        case "expressions": {
            const no = textOf(raw.no, raw.id);
            const subtitle = [textOf(raw.emo, raw.cat), textOf(raw.zh) && textOf(raw.zh) !== name ? textOf(raw.zh) : ""].filter(Boolean).join(" · ");
            return { name, nameEn, ...(subtitle ? { subtitle } : {}), ...(no ? { no } : {}), ...(textOf(raw.emo, raw.cat) ? { category: textOf(raw.emo, raw.cat) } : {}) };
        }
        case "hair": {
            const no = textOf(raw.no, raw.id);
            const subtitle = [textOf(raw.cat), textOf(raw.len)].filter(Boolean).join(" · ");
            return { name, nameEn, ...(subtitle ? { subtitle } : {}), ...(no ? { no } : {}), ...(textOf(raw.cat) ? { category: textOf(raw.cat) } : {}) };
        }
        default: {
            const no = textOf(raw.no, raw.id);
            const subtitle = [textOf(raw.line), textOf(raw.cat)].filter(Boolean).join(" · ");
            return { name, nameEn, ...(subtitle ? { subtitle } : {}), ...(no ? { no } : {}), ...(textOf(raw.cat, raw.line) ? { category: textOf(raw.cat, raw.line) } : {}) };
        }
    }
}

function buildSearchText(asset: Omit<StudioAsset, "searchText">): string {
    return [asset.name, asset.nameEn, asset.subtitle, asset.category, asset.facet, asset.no, asset.id, asset.raw.id, ...asset.tags].filter(Boolean).join(" ").toLowerCase();
}

/** 把某个库（或 GHIL 某个分类）的原始条目映射为统一资产结构；保留 `raw`。 */
export function buildStudioAssets(libId: string, payload: unknown, manifest: CatalogManifest): StudioAsset[] {
    const sourceLib = libId.startsWith("ghil:") ? "ghil" : libId;
    const slot = slotForLibrary(libId);
    if (!slot) return [];
    const ghilCategory = ghilCategoryOf(libId);
    let items: unknown[] = [];
    if (Array.isArray(payload)) items = payload;
    else if (payload && typeof payload === "object") {
        const record = payload as Record<string, unknown>;
        if (Array.isArray(record.items)) items = record.items;
        else if (Array.isArray(record.data)) items = record.data;
    }
    const assets: StudioAsset[] = [];
    for (const entry of items) {
        if (!entry || typeof entry !== "object" || Array.isArray(entry)) continue;
        const raw = entry as CatalogItem;
        if (ghilCategory && textOf(raw.cat) !== ghilCategory) continue;
        const id = textOf(raw.id, raw.gid);
        if (!id) continue;
        if (ghilCategory) {
            const ghilBase = manifest.ghilAssetsBase || manifest.assetsBase;
            const thumbRel = textOf(raw.thumb, raw.full);
            const detailRel = textOf(raw.full, raw.thumb);
            const thumbUrl = joinAssetUrl(ghilBase, thumbRel);
            const detailUrl = joinAssetUrl(ghilBase, detailRel || thumbRel);
            const naming = nameFor(libId, raw);
            const tags = textList(raw.tags, raw.length, raw.lengthId, raw.subtitle, raw.nameJa, raw.sourceId, raw.file);
            const partial: Omit<StudioAsset, "searchText"> = {
                key: `${libId}:${id}`,
                lib: libId,
                sourceLib: "ghil",
                slot,
                kind: "ghil",
                id,
                name: naming.name,
                ...(naming.subtitle ? { subtitle: naming.subtitle } : {}),
                ...(naming.no ? { no: naming.no } : {}),
                ...(naming.category ? { category: naming.category } : {}),
                facet: facetFor(libId, raw),
                tags,
                adult: Boolean(raw.a),
                angles: [],
                thumbUrl,
                detailUrl,
                raw,
            };
            assets.push({ ...partial, searchText: buildSearchText(partial) });
            continue;
        }
        const assetsBase = manifest.assetsBase;
        const isPose = libId === "poses" || libId === "depths";
        const kind: CatalogAssetKind = libId === "poses" ? "pose-line" : libId === "depths" ? "pose-depth" : Array.isArray(raw.angles) && raw.angles.length ? "angles" : "single";
        const angles = buildAngles(raw, assetsBase);
        const singleThumbRel = textOf(raw.t, raw.m, raw.i, raw.o);
        const singleDetailRel = textOf(raw.i, raw.m, raw.o, raw.t);
        const thumbUrl = angles.length ? angles[0].thumbUrl : joinAssetUrl(assetsBase, singleThumbRel || singleDetailRel);
        const detailUrl = angles.length ? angles[0].detailUrl : joinAssetUrl(assetsBase, singleDetailRel || singleThumbRel);
        const originalRel = textOf(raw.o, raw.original);
        const naming = nameFor(libId, raw);
        const tags = textList(
            raw.id,
            raw.no,
            raw.zh,
            raw.en,
            raw.ja,
            raw.ti,
            raw.kw,
            raw.cat,
            raw.catEn,
            raw.line,
            raw.lineEn,
            raw.sec,
            raw.len,
            raw.st,
            raw.emo,
            raw.emoEn,
            raw.int,
            raw.intEn,
            raw.era,
            raw.eraEn,
            raw.gender,
            raw.light,
            raw.setting,
            raw.dims,
            raw.length,
        );
        const partial: Omit<StudioAsset, "searchText"> = {
            key: `${libId}:${id}`,
            lib: libId,
            sourceLib: libId,
            slot,
            kind,
            id,
            name: naming.name,
            ...(naming.nameEn ? { nameEn: naming.nameEn } : {}),
            ...(naming.subtitle ? { subtitle: naming.subtitle } : {}),
            ...(naming.no ? { no: naming.no } : {}),
            ...(naming.category ? { category: naming.category } : {}),
            facet: facetFor(libId, raw),
            tags,
            adult: Boolean(raw.a),
            angles,
            thumbUrl,
            detailUrl,
            ...(originalRel ? { originalUrl: joinAssetUrl(assetsBase, originalRel) } : {}),
            raw,
        };
        assets.push({ ...partial, searchText: buildSearchText(partial) });
    }
    return assets;
}

export function assetMatchesQuery(asset: Pick<StudioAsset, "searchText">, query: string): boolean {
    const tokens = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
    if (!tokens.length) return true;
    return tokens.every((token) => asset.searchText.includes(token));
}

/** 某库可见条目数（不含 18+ 或含 18+，按当前开关）。 */
export function countVisibleAssets(assets: readonly StudioAsset[], showAdult: boolean): number {
    if (showAdult) return assets.length;
    let count = 0;
    for (const asset of assets) if (!asset.adult) count += 1;
    return count;
}

export type AssetFilter = {
    showAdult: boolean;
    query?: string;
    /** 空串或 undefined 表示「全部」。 */
    facet?: string;
};

export function filterStudioAssets(assets: readonly StudioAsset[], filter: AssetFilter): StudioAsset[] {
    const query = (filter.query || "").trim();
    const facet = filter.facet || "";
    return assets.filter((asset) => {
        if (!filter.showAdult && asset.adult) return false;
        if (facet && asset.facet !== facet) return false;
        return assetMatchesQuery(asset, query);
    });
}

export type AssetFacet = { value: string; count: number };

/** 当前库在可见范围内动态生成的分类 chips（按数量倒序，同数量按名称排序）。 */
export function assetFacets(assets: readonly StudioAsset[], showAdult: boolean): AssetFacet[] {
    const counts = new Map<string, number>();
    for (const asset of assets) {
        if (!showAdult && asset.adult) continue;
        counts.set(asset.facet, (counts.get(asset.facet) || 0) + 1);
    }
    return [...counts.entries()].map(([value, count]) => ({ value, count })).sort((a, b) => b.count - a.count || a.value.localeCompare(b.value, "zh-CN"));
}

export const DEFAULT_ANGLE_INDEX = 0;

export type SelectedVariant = "line" | "depth" | "single" | "ghil";

export type PoseAlternative = {
    variant: "line" | "depth";
    lib: string;
    angle: number;
    angleLabel?: string;
    angleLabelEn?: string;
    thumbUrl: string;
    detailUrl: string;
};

export type SelectedReference = {
    /** 槽位内唯一标识；姿态按 assetId 去重（线稿/深度二选一）。 */
    uid: string;
    slot: CharacterSlotKind;
    lib: string;
    assetId: string;
    variant: SelectedVariant;
    angle: number;
    angleLabel?: string;
    angleLabelEn?: string;
    name: string;
    nameEn?: string;
    subtitle?: string;
    category?: string;
    thumbUrl: string;
    detailUrl: string;
    /** 实际提交生成的参考图地址（当前角度大图）。 */
    imageUrl: string;
    adult: boolean;
    /** 姿态线稿↔深度配对信息，可在参考组合内直接切换。 */
    alternative?: PoseAlternative;
};

export function variantOfAsset(asset: Pick<StudioAsset, "kind" | "lib">): SelectedVariant {
    if (asset.lib === "poses") return "line";
    if (asset.lib === "depths") return "depth";
    if (asset.kind === "ghil") return "ghil";
    return "single";
}

export function variantLabel(variant: SelectedVariant): string {
    if (variant === "line") return "线稿";
    if (variant === "depth") return "深度图";
    return "";
}

/** 在配对库中按角度名称（zh，其次 en）找到同角度；找不到时回退到第 0 个角度。 */
export function findPairedAngleIndex(counterpart: Pick<StudioAsset, "angles">, angle: CatalogAngle | undefined): number {
    const angles = counterpart.angles;
    if (!angles.length || !angle) return 0;
    const labelKey = normalizeAngleKey(angle.label);
    const labelIndex = labelKey ? angles.findIndex((item) => normalizeAngleKey(item.label) === labelKey) : -1;
    if (labelIndex >= 0) return labelIndex;
    const enKey = normalizeAngleKey(angle.en);
    if (enKey) {
        const enIndex = angles.findIndex((item) => normalizeAngleKey(item.en) === enKey);
        if (enIndex >= 0) return enIndex;
    }
    return 0;
}

/** 根据资产（或配对后的另一个资产）与角度生成可直接提交的参考项。 */
export function createSelectedReference(asset: StudioAsset, angleIndex = DEFAULT_ANGLE_INDEX, counterpart?: StudioAsset | null, existingUid?: string): SelectedReference {
    const angles = asset.angles;
    const index = angles.length ? Math.min(Math.max(0, Math.floor(angleIndex) || 0), angles.length - 1) : 0;
    const angle = angles[index];
    const variant = variantOfAsset(asset);
    const detailUrl = angle?.detailUrl || asset.detailUrl;
    const uid = existingUid || (asset.slot === "pose" ? `pose:${asset.id}` : `${asset.slot}:${asset.lib}:${asset.id}:${index}`);
    let alternative: PoseAlternative | undefined;
    if (counterpart && counterpart.angles.length) {
        const pairedIndex = angles.length ? findPairedAngleIndex(counterpart, angle) : 0;
        const pairedAngle = counterpart.angles[pairedIndex] || counterpart.angles[0];
        alternative = {
            variant: variantOfAsset(counterpart) === "depth" ? "depth" : "line",
            lib: counterpart.lib,
            angle: pairedIndex,
            ...(pairedAngle?.label ? { angleLabel: pairedAngle.label } : {}),
            ...(pairedAngle?.en ? { angleLabelEn: pairedAngle.en } : {}),
            thumbUrl: pairedAngle?.thumbUrl || counterpart.thumbUrl,
            detailUrl: pairedAngle?.detailUrl || counterpart.detailUrl,
        };
    }
    return {
        uid,
        slot: asset.slot,
        lib: asset.lib,
        assetId: asset.id,
        variant,
        angle: index,
        ...(angle?.label ? { angleLabel: angle.label } : {}),
        ...(angle?.en ? { angleLabelEn: angle.en } : {}),
        name: asset.name,
        ...(asset.nameEn ? { nameEn: asset.nameEn } : {}),
        ...(asset.subtitle ? { subtitle: asset.subtitle } : {}),
        ...(asset.category ? { category: asset.category } : {}),
        thumbUrl: angle?.thumbUrl || asset.thumbUrl,
        detailUrl,
        imageUrl: detailUrl,
        adult: asset.adult,
        ...(alternative ? { alternative } : {}),
    };
}

/** 切换已选姿态的线稿/深度（保持同一 uid 与槽位顺序）；无配对时返回原对象。 */
export function switchPoseVariant(ref: SelectedReference): SelectedReference {
    const alternative = ref.alternative;
    if (!alternative || (ref.variant !== "line" && ref.variant !== "depth")) return ref;
    const previous: PoseAlternative = {
        variant: ref.variant,
        lib: ref.lib,
        angle: ref.angle,
        ...(ref.angleLabel ? { angleLabel: ref.angleLabel } : {}),
        ...(ref.angleLabelEn ? { angleLabelEn: ref.angleLabelEn } : {}),
        thumbUrl: ref.thumbUrl,
        detailUrl: ref.detailUrl,
    };
    return {
        ...ref,
        lib: alternative.lib,
        variant: alternative.variant,
        angle: alternative.angle,
        ...(alternative.angleLabel ? { angleLabel: alternative.angleLabel } : {}),
        ...(alternative.angleLabelEn ? { angleLabelEn: alternative.angleLabelEn } : {}),
        thumbUrl: alternative.thumbUrl,
        detailUrl: alternative.detailUrl,
        imageUrl: alternative.detailUrl,
        alternative: previous,
    };
}

/** 参考图固定顺序：person → outfit → pose → detail → scene；同槽位保持加入顺序（稳定排序）。 */
export function orderReferences<T extends Pick<SelectedReference, "slot">>(refs: readonly T[]): T[] {
    return refs
        .map((ref, index) => ({ ref, index }))
        .sort((a, b) => SLOT_ORDER.indexOf(a.ref.slot) - SLOT_ORDER.indexOf(b.ref.slot) || a.index - b.index)
        .map((item) => item.ref);
}

export type NumberedReference = { ref: SelectedReference; number: number };

/** 带「图N」编号的有序参考列表（从 1 开始）。 */
export function numberReferences(refs: readonly SelectedReference[]): NumberedReference[] {
    return orderReferences(refs).map((ref, index) => ({ ref, number: index + 1 }));
}

/** 某个槽位已选数量。 */
export function countBySlot(refs: readonly Pick<SelectedReference, "slot">[], slot: CharacterSlotKind): number {
    let count = 0;
    for (const ref of refs) if (ref.slot === slot) count += 1;
    return count;
}

export function slotLabel(slot: CharacterSlotKind): string {
    return SLOT_LABELS[slot].zh;
}
