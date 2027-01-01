import { Switch } from "antd";
import { Plus, RefreshCw, Trash2, X } from "lucide-react";

import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import { cn } from "@/lib/utils";

import { countBySlot, numberReferences, SLOT_ADD_LABELS, SLOT_LIMITS, SLOT_ORDER, slotLabel, variantLabel, type CharacterSlotKind, type SelectedReference } from "../catalog";
import { addReferenceBlockReason, referenceCountIssue, type CharacterModelSupport } from "../model-support";
import { AssetThumb } from "./AssetThumb";

export type SlotBoardProps = {
    references: SelectedReference[];
    support: CharacterModelSupport;
    showAdult: boolean;
    onToggleAdult: (next: boolean) => void;
    onOpenPicker: (slot: CharacterSlotKind) => void;
    onRemove: (uid: string) => void;
    onSwitchVariant: (uid: string) => void;
    onClear: () => void;
    onPreview: (src: string, title: string) => void;
    catalogStatus: "loading" | "ready" | "error";
    catalogError: string;
    catalogVersion?: string;
    onReloadCatalog: () => void;
};

function ReferenceCard({
    reference,
    number,
    onRemove,
    onSwitchVariant,
    onPreview,
}: {
    reference: SelectedReference;
    number: number;
    onRemove: (uid: string) => void;
    onSwitchVariant: (uid: string) => void;
    onPreview: (src: string, title: string) => void;
}) {
    const variant = variantLabel(reference.variant);
    const tags = [reference.angleLabel, variant].filter(Boolean).join(" · ");
    const canSwitch = Boolean(reference.alternative) && (reference.variant === "line" || reference.variant === "depth");
    return (
        <div className="cs-ref-card" data-slot={reference.slot}>
            <button type="button" className="cs-ref-thumb" onClick={() => onPreview(reference.imageUrl, reference.name)} aria-label={`放大预览 ${reference.name}（图${number}）`}>
                <AssetThumb src={reference.thumbUrl || reference.imageUrl} alt={reference.name} className="cs-ref-img" />
                <span className="cs-ref-number">图{number}</span>
                {reference.adult ? <span className="cs-ref-adult">18+</span> : null}
            </button>
            <div className="cs-ref-info">
                <strong className="cs-ref-name" title={reference.name}>
                    {reference.name}
                </strong>
                {reference.lib === "external" ? <span className="cs-ref-source">来自画布</span> : null}
                <span className="cs-ref-meta" title={reference.subtitle || ""}>
                    {tags || reference.subtitle || reference.assetId}
                </span>
                {reference.subtitle && tags ? <span className="cs-ref-sub">{reference.subtitle}</span> : null}
                {canSwitch ? (
                    <div className="cs-ref-variant" role="group" aria-label="切换线稿或深度图">
                        <button type="button" aria-pressed={reference.variant === "line"} onClick={() => reference.variant !== "line" && onSwitchVariant(reference.uid)}>
                            线稿
                        </button>
                        <button type="button" aria-pressed={reference.variant === "depth"} onClick={() => reference.variant !== "depth" && onSwitchVariant(reference.uid)}>
                            深度图
                        </button>
                    </div>
                ) : null}
            </div>
            <button type="button" className="cs-ref-remove" aria-label={`移除 ${reference.name}`} title="移除" onClick={() => onRemove(reference.uid)}>
                <X aria-hidden />
            </button>
        </div>
    );
}

export function SlotBoard({ references, support, showAdult, onToggleAdult, onOpenPicker, onRemove, onSwitchVariant, onClear, onPreview, catalogStatus, catalogError, catalogVersion, onReloadCatalog }: SlotBoardProps) {
    const numbered = numberReferences(references);
    const total = references.length;
    const countIssue = referenceCountIssue(total, support);
    const limitLabel = support.hasModel ? `模型上限 ${support.maxReferences} 张` : "尚未选择可用模型";

    return (
        <section className="cs-board" aria-label="参考组合">
            <header className="cs-board-head">
                <div className="cs-board-title">
                    <h2>参考组合</h2>
                    <span className="cs-count" aria-live="polite">
                        已选 <strong>{total}</strong> 张 · {limitLabel}
                    </span>
                </div>
                <div className="cs-board-tools">
                    <label className="cs-adult-toggle" title="默认隐藏标记为 18+ 的素材；开启后可查看全部内容">
                        <Switch size="small" checked={showAdult} onChange={(checked) => onToggleAdult(checked)} aria-label="18+ 查看全部内容" />
                        <span>18+ 查看全部</span>
                    </label>
                    <button type="button" className="cs-text-button" onClick={onClear} disabled={!total}>
                        <Trash2 aria-hidden />
                        清空
                    </button>
                </div>
            </header>

            {catalogStatus === "error" ? (
                <div className="cs-banner is-error" role="alert">
                    <span>资源目录加载失败：{catalogError || "请稍后重试"}</span>
                    <button type="button" className="cs-text-button" onClick={onReloadCatalog}>
                        <RefreshCw aria-hidden />
                        重试
                    </button>
                </div>
            ) : null}
            {catalogStatus === "loading" ? (
                <div className="cs-banner" role="status">
                    正在读取资源目录…
                </div>
            ) : null}

            {countIssue ? (
                <div className="cs-banner is-warning" role="alert">
                    {countIssue}
                </div>
            ) : null}
            {support.hasModel && !support.supportsReferences ? <div className="cs-banner is-info">当前模型不支持参考图，仅可用文字/风格/镜头生成；可更换支持参考图的模型后再选材。</div> : null}
            {!support.hasModel && catalogStatus === "ready" ? <div className="cs-banner is-info">暂无可用的图片模型，请先在模型设置中启用图片模型。</div> : null}

            <div className="cs-board-scroll">
                {SLOT_ORDER.map((slot) => {
                    const slotRefs = numbered.filter((item) => item.ref.slot === slot);
                    const count = countBySlot(references, slot);
                    const limit = SLOT_LIMITS[slot];
                    const blockReason = addReferenceBlockReason(total, slot, count, support);
                    const emptySlots = Math.max(0, limit - count);
                    return (
                        <div className="cs-slot-group" key={slot} data-slot={slot}>
                            <div className="cs-slot-head">
                                <h3>
                                    {slotLabel(slot)}
                                    <span className="cs-slot-count">
                                        {count}/{limit}
                                    </span>
                                </h3>
                                <span className="cs-slot-hint">{slot === "pose" ? "线稿或深度图二选一 · 可切角度" : slot === "detail" ? "发型 / 表情等细节参考" : slot === "scene" ? "场景 / 光影 / 道具 / 家具" : ""}</span>
                            </div>
                            <div className="cs-slot-grid">
                                {slotRefs.map(({ ref, number }) => (
                                    <ReferenceCard key={ref.uid} reference={ref} number={number} onRemove={onRemove} onSwitchVariant={onSwitchVariant} onPreview={onPreview} />
                                ))}
                                {Array.from({ length: emptySlots }, (_, index) => {
                                    const button = (
                                        <button
                                            type="button"
                                            className={cn("cs-slot-add", blockReason && "is-disabled")}
                                            disabled={Boolean(blockReason)}
                                            onClick={() => onOpenPicker(slot)}
                                            aria-label={`${SLOT_ADD_LABELS[slot]}（${slotLabel(slot)} ${count}/${limit}）`}
                                        >
                                            <Plus aria-hidden />
                                            <span>{SLOT_ADD_LABELS[slot]}</span>
                                        </button>
                                    );
                                    return blockReason ? (
                                        <Tooltip key={`${slot}-empty-${index}`} title={blockReason}>
                                            <span className="cs-slot-add-wrap">{button}</span>
                                        </Tooltip>
                                    ) : (
                                        <span key={`${slot}-empty-${index}`} className="cs-slot-add-wrap">
                                            {button}
                                        </span>
                                    );
                                })}
                            </div>
                        </div>
                    );
                })}
            </div>

            <footer className="cs-board-foot">
                <span>参考图顺序固定：人物 → 服饰 → 姿态 → 人物造型补充 → 环境与物件（图1..N）</span>
                {catalogVersion ? <span className="cs-catalog-version">资源目录 {catalogVersion}</span> : null}
            </footer>
        </section>
    );
}
