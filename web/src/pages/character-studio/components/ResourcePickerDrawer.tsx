import { App, Input } from "antd";
import { Check, ChevronLeft, ChevronRight, Plus, RefreshCw, Search } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";

import { AppDrawer } from "@/components/ui/product/app-drawer/app-drawer";
import { AppModal } from "@/components/ui/product/app-modal/app-modal";
import { cn } from "@/lib/utils";

import {
    assetFacets,
    createSelectedReference,
    filterStudioAssets,
    findPairedAngleIndex,
    listStudioClasses,
    variantLabel,
    type CatalogManifest,
    type CharacterSlotKind,
    type SelectedReference,
    type SelectedVariant,
    type StudioAsset,
    type StudioLibrary,
} from "../catalog";
import type { CharacterModelSupport } from "../model-support";
import type { CharacterCatalogState } from "../use-character-catalog";
import { AssetThumb } from "./AssetThumb";

export type AddReferenceResult = { ok: true; status: "added" | "updated"; ref: SelectedReference } | { ok: false; reason: string };

export type ResourcePickerDrawerProps = {
    open: boolean;
    targetSlot: CharacterSlotKind | null;
    catalog: Pick<CharacterCatalogState, "manifest" | "status" | "error" | "libraries" | "ensureLibrary" | "reload">;
    references: SelectedReference[];
    support: CharacterModelSupport;
    showAdult: boolean;
    onAddReference: (ref: SelectedReference) => AddReferenceResult;
    onClose: () => void;
};

const PAGE_SIZE = 36;
const EMPTY_ASSETS: StudioAsset[] = [];

function defaultLibraryForSlot(slot: CharacterSlotKind | null, classes: ReturnType<typeof listStudioClasses>): string {
    const all: StudioLibrary[] = classes.flatMap((item) => item.libraries);
    if (slot) {
        const candidates = all.filter((lib) => lib.slot === slot);
        if (slot === "pose") {
            const line = candidates.find((lib) => lib.id === "poses");
            if (line) return line.id;
        }
        const firstWithData = candidates.find((lib) => lib.total > 0) || candidates[0];
        if (firstWithData) return firstWithData.id;
    }
    return all[0]?.id || "";
}

function baseVariantOf(asset: StudioAsset): SelectedVariant {
    if (asset.lib === "depths") return "depth";
    if (asset.lib === "poses") return "line";
    if (asset.kind === "ghil") return "ghil";
    return "single";
}

function variantToggleLabel(variant: SelectedVariant): string {
    return variant === "depth" ? "深度" : "线稿";
}

type PickerCardProps = {
    asset: StudioAsset;
    lineAsset?: StudioAsset;
    depthAsset?: StudioAsset;
    selectedVariant?: SelectedVariant;
    selected: boolean;
    onAdd: (asset: StudioAsset, angleIndex: number, variant: SelectedVariant, paired?: StudioAsset) => void;
    onPreview: (asset: StudioAsset, angleIndex: number, variant: SelectedVariant) => void;
};

function PickerCard({ asset, lineAsset, depthAsset, selectedVariant, selected, onAdd, onPreview }: PickerCardProps) {
    const [variant, setVariant] = useState<SelectedVariant>(() => baseVariantOf(asset));
    const [angleIndex, setAngleIndex] = useState(0);
    const displayAsset = variant === "depth" ? depthAsset || asset : variant === "line" ? lineAsset || asset : asset;
    const angles = displayAsset.angles;
    const currentIndex = angles.length ? Math.min(angleIndex, angles.length - 1) : 0;
    const angle = angles[currentIndex];
    const hasPair = Boolean(asset.slot === "pose" && lineAsset && depthAsset && lineAsset.id === depthAsset.id);
    const paired = asset.slot === "pose" ? (displayAsset.lib === "poses" ? depthAsset : displayAsset.lib === "depths" ? lineAsset : undefined) : undefined;
    const thumbUrl = angle?.thumbUrl || displayAsset.thumbUrl;
    const addLabel = selected ? (asset.slot === "pose" ? (selectedVariant === variant ? "已加入" : `切换为${variantToggleLabel(variant)}`) : "已加入") : "加入";

    const toggleVariant = (next: "line" | "depth") => {
        if (next === variant) return;
        const nextAsset = next === "depth" ? depthAsset : lineAsset;
        if (!nextAsset) return;
        const currentAngle = angles[currentIndex];
        const nextIndex = currentAngle ? findPairedAngleIndex(nextAsset, currentAngle) : 0;
        setVariant(next);
        setAngleIndex(Math.min(nextIndex, Math.max(0, nextAsset.angles.length - 1)));
    };

    return (
        <article className={cn("cs-card", selected && "is-selected")} data-slot={asset.slot}>
            <div className="cs-card-media">
                <button type="button" className="cs-card-thumb-button" onClick={() => onPreview(displayAsset, currentIndex, variant)} aria-label={`放大预览 ${displayAsset.name}`}>
                    <AssetThumb src={thumbUrl} alt={displayAsset.name} className="cs-card-img" />
                </button>
                {displayAsset.no && !displayAsset.lib.startsWith("ghil:") ? (
                    <span className="cs-card-no" title={displayAsset.no}>
                        {displayAsset.no}
                    </span>
                ) : null}
                {displayAsset.adult ? <span className="cs-card-adult">18+</span> : null}
                {selected ? (
                    <span className="cs-card-check" aria-label="已加入参考组合">
                        <Check aria-hidden />
                    </span>
                ) : null}
            </div>
            <div className="cs-card-body">
                <strong className="cs-card-name" title={displayAsset.name}>
                    {displayAsset.name}
                </strong>
                <span className="cs-card-sub" title={displayAsset.subtitle || displayAsset.nameEn || ""}>
                    {displayAsset.subtitle || displayAsset.nameEn || displayAsset.id}
                </span>
                {hasPair ? (
                    <div className="cs-card-variants" role="group" aria-label="线稿或深度图切换">
                        <button type="button" aria-pressed={variant === "line"} onClick={() => toggleVariant("line")}>
                            线稿
                        </button>
                        <button type="button" aria-pressed={variant === "depth"} onClick={() => toggleVariant("depth")}>
                            深度
                        </button>
                    </div>
                ) : null}
                {angles.length > 1 ? (
                    <div className="cs-card-angles" role="group" aria-label="切换角度">
                        {angles.map((item, index) => (
                            <button key={`${item.label}-${index}`} type="button" aria-pressed={index === currentIndex} title={item.label} onClick={() => setAngleIndex(index)}>
                                {item.label}
                            </button>
                        ))}
                    </div>
                ) : null}
                <button type="button" className={cn("cs-card-add", selected && "is-selected")} onClick={() => onAdd(displayAsset, currentIndex, variant, paired && paired.id === displayAsset.id ? paired : undefined)}>
                    {selected ? <Check aria-hidden /> : <Plus aria-hidden />}
                    <span>{addLabel}</span>
                </button>
            </div>
        </article>
    );
}

export function ResourcePickerDrawer({ open, targetSlot, catalog, references, support, showAdult, onAddReference, onClose }: ResourcePickerDrawerProps) {
    const { message } = App.useApp();
    const { manifest, status: catalogStatus, error: catalogError, libraries, ensureLibrary, reload } = catalog;
    const [activeLib, setActiveLib] = useState("");
    const [queryInput, setQueryInput] = useState("");
    const [debouncedQuery, setDebouncedQuery] = useState("");
    const [facet, setFacet] = useState("");
    const [page, setPage] = useState(0);
    const [preview, setPreview] = useState<{ asset: StudioAsset; angleIndex: number; variant: SelectedVariant } | null>(null);

    const classes = useMemo(() => (manifest ? listStudioClasses(manifest) : []), [manifest]);
    const allLibraries = useMemo(() => classes.flatMap((item) => item.libraries), [classes]);
    const activeClass = classes.find((item) => item.libraries.some((lib) => lib.id === activeLib)) || classes[0] || null;
    const activeLibrary = allLibraries.find((lib) => lib.id === activeLib) || null;

    // 每次打开按 targetSlot 定位到对应库；切换资源目录版本后重新定位。
    useEffect(() => {
        if (!open) {
            setPreview(null);
            return;
        }
        setQueryInput("");
        setDebouncedQuery("");
        setFacet("");
        setPage(0);
        setPreview(null);
        setActiveLib(defaultLibraryForSlot(targetSlot, classes));
    }, [open, targetSlot, classes]);

    useEffect(() => {
        if (!open || !manifest || !activeLib) return;
        void ensureLibrary(activeLib).catch(() => undefined);
        if (activeLib === "poses" || activeLib === "depths") {
            void ensureLibrary("poses").catch(() => undefined);
            void ensureLibrary("depths").catch(() => undefined);
        }
    }, [open, manifest, activeLib, ensureLibrary]);

    useEffect(() => {
        const timer = window.setTimeout(() => setDebouncedQuery(queryInput.trim()), 220);
        return () => window.clearTimeout(timer);
    }, [queryInput]);

    useEffect(() => {
        setPage(0);
    }, [debouncedQuery, facet, activeLib]);

    const chooseLibrary = useCallback((libId: string) => {
        setActiveLib(libId);
        setFacet("");
        setPage(0);
        setQueryInput("");
        setDebouncedQuery("");
        setPreview(null);
    }, []);

    const lineMap = useMemo(() => {
        const map = new Map<string, StudioAsset>();
        for (const asset of libraries.poses?.assets || []) map.set(asset.id, asset);
        return map;
    }, [libraries.poses?.assets]);
    const depthMap = useMemo(() => {
        const map = new Map<string, StudioAsset>();
        for (const asset of libraries.depths?.assets || []) map.set(asset.id, asset);
        return map;
    }, [libraries.depths?.assets]);

    const libState = activeLib ? libraries[activeLib] : undefined;
    const assets = libState?.assets || EMPTY_ASSETS;
    const libStatus = libState?.status || "loading";
    const libError = libState?.error || "";
    const filtered = useMemo(() => filterStudioAssets(assets, { showAdult, query: debouncedQuery, facet }), [assets, showAdult, debouncedQuery, facet]);
    const facets = useMemo(() => assetFacets(assets, showAdult), [assets, showAdult]);
    const hiddenAdult = useMemo(() => {
        let count = 0;
        for (const asset of assets) if (asset.adult) count += 1;
        return count;
    }, [assets]);
    const totalPages = Math.max(1, Math.ceil(filtered.length / PAGE_SIZE));
    const safePage = Math.min(page, totalPages - 1);
    const pageItems = filtered.slice(safePage * PAGE_SIZE, safePage * PAGE_SIZE + PAGE_SIZE);

    const selectedPoseVariant = useCallback(
        (asset: StudioAsset): SelectedVariant | undefined => {
            if (asset.slot !== "pose") return undefined;
            return references.find((ref) => ref.slot === "pose" && ref.assetId === asset.id)?.variant;
        },
        [references],
    );
    const isSelected = useCallback(
        (asset: StudioAsset): boolean => {
            if (asset.slot === "pose") return references.some((ref) => ref.slot === "pose" && ref.assetId === asset.id);
            return references.some((ref) => ref.slot === asset.slot && ref.lib === asset.lib && ref.assetId === asset.id);
        },
        [references],
    );

    const handleAdd = useCallback(
        (displayAsset: StudioAsset, angleIndex: number, variant: SelectedVariant, paired?: StudioAsset) => {
            if (!support.supportsReferences) {
                message.warning("当前模型不支持参考图，仅可用文字/风格/镜头生成");
                return;
            }
            const ref = createSelectedReference(displayAsset, angleIndex, paired);
            const result = onAddReference(ref);
            if (result.ok) {
                const tag = variantLabel(ref.variant);
                message.success(result.status === "updated" ? `已更新参考：${ref.name}${tag ? `（${tag}）` : ""}` : `已加入参考：${ref.name}`);
            } else {
                message.warning(result.reason);
            }
        },
        [message, onAddReference, support.supportsReferences],
    );

    const pairedFor = useCallback(
        (asset: StudioAsset): StudioAsset | undefined => {
            if (asset.slot !== "pose") return undefined;
            if (asset.lib === "poses") return depthMap.get(asset.id);
            if (asset.lib === "depths") return lineMap.get(asset.id);
            return undefined;
        },
        [depthMap, lineMap],
    );

    const previewAngles = preview?.asset.angles || [];
    const previewIndex = preview ? Math.min(preview.angleIndex, Math.max(0, previewAngles.length - 1)) : 0;
    const previewAngle = previewAngles[previewIndex];
    const previewSelected = preview ? isSelected(preview.asset) : false;
    const previewSelectedVariant = preview ? selectedPoseVariant(preview.asset) : undefined;
    const previewDescription = preview ? [preview.asset.raw.zh, preview.asset.raw.en].filter((value): value is string => typeof value === "string" && Boolean(value.trim())).join("\n") : "";

    return (
        <>
            <AppDrawer open={open} onClose={onClose} width="min(1080px, 96vw)" placement="right" title="选择素材" rootClassName="cs-picker-root" className="cs-picker-drawer" flush>
                <div className="cs-picker">
                    {!manifest ? (
                        <div className="cs-picker-state">
                            {catalogStatus === "error" ? (
                                <>
                                    <strong>资源目录加载失败</strong>
                                    <span>{catalogError || "请稍后重试"}</span>
                                    <button type="button" className="cs-button" onClick={reload}>
                                        <RefreshCw aria-hidden />
                                        重试
                                    </button>
                                </>
                            ) : (
                                <span>正在加载资源目录…</span>
                            )}
                        </div>
                    ) : (
                        <>
                            <div className="cs-picker-head">
                                <div className="cs-picker-classes" role="tablist" aria-label="资源大类">
                                    {classes.map((item) => (
                                        <button
                                            key={item.id}
                                            type="button"
                                            role="tab"
                                            aria-selected={activeClass?.id === item.id}
                                            className={cn("cs-picker-class", activeClass?.id === item.id && "is-active")}
                                            onClick={() => chooseLibrary(item.libraries[0]?.id || "")}
                                        >
                                            {item.label}
                                        </button>
                                    ))}
                                </div>
                                <div className="cs-picker-libs" role="group" aria-label="子库">
                                    {(activeClass?.libraries || []).map((lib) => (
                                        <button key={lib.id} type="button" className="cs-chip" aria-pressed={activeLib === lib.id} onClick={() => chooseLibrary(lib.id)} title={`${lib.label} · 共 ${lib.total} 条`}>
                                            {lib.label}
                                            <span className="cs-chip-count">{lib.total}</span>
                                        </button>
                                    ))}
                                </div>
                                <div className="cs-picker-toolbar">
                                    <Input
                                        allowClear
                                        aria-label="搜索素材"
                                        prefix={<Search aria-hidden />}
                                        placeholder="搜索名称 / 编号 / 英文 / 标签"
                                        value={queryInput}
                                        onChange={(event) => setQueryInput(event.target.value)}
                                        className="cs-picker-search"
                                    />
                                    <span className="cs-picker-summary" aria-live="polite">
                                        共 {filtered.length} 条{!showAdult && hiddenAdult > 0 ? ` · 已隐藏 ${hiddenAdult} 条 18+ 内容（可在左侧开启）` : ""}
                                    </span>
                                </div>
                                <div className="cs-picker-facets" role="group" aria-label="分类筛选">
                                    <button type="button" className="cs-chip is-soft" aria-pressed={!facet} onClick={() => setFacet("")}>
                                        全部
                                    </button>
                                    {facets.map((item) => (
                                        <button key={item.value} type="button" className="cs-chip is-soft" aria-pressed={facet === item.value} onClick={() => setFacet(facet === item.value ? "" : item.value)}>
                                            {item.value}
                                            <span className="cs-chip-count">{item.count}</span>
                                        </button>
                                    ))}
                                </div>
                            </div>

                            <div className="cs-picker-body">
                                {libStatus === "error" ? (
                                    <div className="cs-picker-state is-error" role="alert">
                                        <strong>资源库加载失败</strong>
                                        <span>{libError || "请稍后重试"}</span>
                                        <button type="button" className="cs-button" onClick={() => activeLib && void ensureLibrary(activeLib).catch(() => undefined)}>
                                            <RefreshCw aria-hidden />
                                            重试
                                        </button>
                                    </div>
                                ) : libStatus === "loading" && !assets.length ? (
                                    <div className="cs-picker-state" role="status">
                                        <span>正在加载 {activeLibrary?.label || "资源库"}…</span>
                                    </div>
                                ) : !filtered.length ? (
                                    <div className="cs-picker-state">
                                        <strong>没有匹配的素材</strong>
                                        <span>换个关键词或分类试试；也可以切换子库查看其它素材。</span>
                                        {debouncedQuery || facet ? (
                                            <button
                                                type="button"
                                                className="cs-button"
                                                onClick={() => {
                                                    setQueryInput("");
                                                    setDebouncedQuery("");
                                                    setFacet("");
                                                }}
                                            >
                                                清除搜索与筛选
                                            </button>
                                        ) : null}
                                    </div>
                                ) : (
                                    <div className="cs-card-grid">
                                        {pageItems.map((asset) => (
                                            <PickerCard
                                                key={asset.key}
                                                asset={asset}
                                                lineAsset={lineMap.get(asset.id)}
                                                depthAsset={depthMap.get(asset.id)}
                                                selected={isSelected(asset)}
                                                selectedVariant={selectedPoseVariant(asset)}
                                                onAdd={handleAdd}
                                                onPreview={(displayAsset, angleIndex, variant) => setPreview({ asset: displayAsset, angleIndex, variant })}
                                            />
                                        ))}
                                    </div>
                                )}
                            </div>

                            <footer className="cs-picker-foot">
                                <span className="cs-picker-foot-info">
                                    {activeLibrary?.label || "素材"} · 第 {safePage + 1} / {totalPages} 页 · 每页 {PAGE_SIZE} 条
                                </span>
                                <div className="cs-picker-pager">
                                    <button type="button" className="cs-button" disabled={safePage <= 0} onClick={() => setPage(Math.max(0, safePage - 1))}>
                                        <ChevronLeft aria-hidden />
                                        上一页
                                    </button>
                                    <button type="button" className="cs-button" disabled={safePage >= totalPages - 1} onClick={() => setPage(Math.min(totalPages - 1, safePage + 1))}>
                                        下一页
                                        <ChevronRight aria-hidden />
                                    </button>
                                </div>
                            </footer>
                        </>
                    )}
                </div>
            </AppDrawer>

            <AppModal open={Boolean(preview)} onCancel={() => setPreview(null)} footer={null} width={760} centered destroyOnHidden className="cs-preview-modal" title={preview ? preview.asset.name : "素材预览"}>
                {preview ? (
                    <div className="cs-preview">
                        <div className="cs-preview-media">
                            <img src={previewAngle?.detailUrl || preview.asset.detailUrl} alt={preview.asset.name} loading="lazy" decoding="async" />
                        </div>
                        <div className="cs-preview-info">
                            <div className="cs-preview-tags">
                                {preview.asset.no ? <span className="cs-tag">{preview.asset.no}</span> : null}
                                <span className="cs-tag">{preview.asset.facet}</span>
                                {previewAngle && previewAngles.length > 1 ? <span className="cs-tag">{previewAngle.label}</span> : null}
                                {preview.variant === "depth" ? <span className="cs-tag">深度图</span> : null}
                                {preview.asset.adult ? <span className="cs-tag is-adult">18+</span> : null}
                            </div>
                            {preview.asset.subtitle ? <p className="cs-preview-sub">{preview.asset.subtitle}</p> : null}
                            {previewDescription ? <p className="cs-preview-desc">{previewDescription}</p> : null}
                            {previewAngles.length > 1 ? (
                                <div className="cs-preview-angles" role="group" aria-label="切换角度">
                                    {previewAngles.map((item, index) => (
                                        <button key={`${item.label}-${index}`} type="button" className="cs-chip" aria-pressed={index === previewIndex} onClick={() => setPreview((current) => (current ? { ...current, angleIndex: index } : current))}>
                                            {item.label}
                                        </button>
                                    ))}
                                </div>
                            ) : null}
                            <button
                                type="button"
                                className="cs-button is-primary"
                                onClick={() => {
                                    if (!preview) return;
                                    const paired = pairedFor(preview.asset);
                                    handleAdd(preview.asset, previewIndex, preview.variant, paired && paired.id === preview.asset.id ? paired : undefined);
                                }}
                            >
                                {previewSelected ? (preview.asset.slot === "pose" ? (previewSelectedVariant === preview.variant ? "已加入参考组合" : `切换为${variantToggleLabel(preview.variant)}`) : "已在参考组合中") : "加入参考组合"}
                            </button>
                        </div>
                    </div>
                ) : null}
            </AppModal>
        </>
    );
}
