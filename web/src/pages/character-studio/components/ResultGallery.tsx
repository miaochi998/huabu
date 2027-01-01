import { Button } from "antd";
import { Check, Clapperboard, Clock3, Copy, Download, ImageOff, Loader2, Save, Send, TriangleAlert, UsersRound } from "lucide-react";
import { useState } from "react";

import { cn } from "@/lib/utils";
import { workbenchParameterSummary } from "@/pages/workbench/workbench-batches";

import { resourceIdFromOutput } from "../generation";
import type { CharacterGenerationResult, CharacterResultOutput, CharacterResultStatus } from "../types";
import { AssetThumb } from "./AssetThumb";

export type ResultGalleryProps = {
    results: CharacterGenerationResult[];
    onPreview: (url: string, title: string) => void;
    onDownload: (result: CharacterGenerationResult, output: CharacterResultOutput, index: number) => void;
    onCopyPrompt: (prompt: string) => void;
    onSaveRole: (result: CharacterGenerationResult) => void;
    onMakeVideo?: (result: CharacterGenerationResult, output: CharacterResultOutput) => void;
    onSendToCanvas?: (result: CharacterGenerationResult, output: CharacterResultOutput) => void;
    onUseForDrama?: (result: CharacterGenerationResult, output: CharacterResultOutput) => void;
};

function statusLabel(status: CharacterResultStatus, stage?: string): string {
    if (status === "submitting") return "提交中";
    if (status === "queued") return "排队中";
    if (status === "running") return stage || "生成中";
    if (status === "succeeded") return "已完成";
    if (status === "cancelled") return "已取消";
    return "生成失败";
}

function formatTime(value: string | undefined): string {
    if (!value) return "";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;
    try {
        return new Intl.DateTimeFormat("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false }).format(date);
    } catch {
        return date.toLocaleString();
    }
}

function isActive(status: CharacterResultStatus) {
    return status === "submitting" || status === "queued" || status === "running";
}

function ResultCard({
    result,
    onPreview,
    onDownload,
    onCopyPrompt,
    onSaveRole,
    onMakeVideo,
    onSendToCanvas,
    onUseForDrama,
}: {
    result: CharacterGenerationResult;
    onPreview: ResultGalleryProps["onPreview"];
    onDownload: ResultGalleryProps["onDownload"];
    onCopyPrompt: ResultGalleryProps["onCopyPrompt"];
    onSaveRole: ResultGalleryProps["onSaveRole"];
    onMakeVideo: ResultGalleryProps["onMakeVideo"];
    onSendToCanvas: ResultGalleryProps["onSendToCanvas"];
    onUseForDrama: ResultGalleryProps["onUseForDrama"];
}) {
    const active = isActive(result.status);
    const succeeded = result.status === "succeeded";
    const chips = workbenchParameterSummary("image", result.parameters, result.count);
    const outputs = result.outputs;
    const [targetIndex, setTargetIndex] = useState<number | null>(null);
    const placeholderCount = active ? Math.max(1, outputs.length || result.count) : 0;
    const hasResource = outputs.some((output) => Boolean(output.resourceId || /\/resources\//.test(output.url)));
    const usableOutputs = outputs.map((output, index) => ({ output, index })).filter(({ output }) => Boolean(output.resourceId || output.url));
    const activeOutput = usableOutputs.find((entry) => entry.index === targetIndex) || usableOutputs[0];
    const activeResourceId = activeOutput ? resourceIdFromOutput(activeOutput.output) : "";
    const nextStepDisabled = !activeOutput || !activeResourceId;
    const nextStepTitle = !activeOutput ? "没有可用的结果图片" : !activeResourceId ? "未解析到结果图的资源编号，暂时不可用" : "";
    const slotSummary = result.slots.map((ref, index) => `图${index + 1} ${ref.name}${ref.angleLabel ? `（${ref.angleLabel}${ref.variant === "depth" ? "·深度图" : ""}）` : ""}`);
    return (
        <article className={cn("cs-result-card", `is-${result.status}`)} data-status={result.status}>
            <header className="cs-result-head">
                <div className="cs-result-status">
                    <span className={cn("cs-status-badge", `is-${result.status}`)}>
                        {succeeded ? <Check aria-hidden /> : null}
                        {active ? <Loader2 className="cs-spin" aria-hidden /> : null}
                        {result.status === "failed" || result.status === "cancelled" ? <TriangleAlert aria-hidden /> : null}
                        {statusLabel(result.status, result.stage)}
                    </span>
                    <strong className="cs-result-model" title={result.modelLabel}>
                        {result.modelLabel || result.model || "影策图片模型"}
                    </strong>
                    <span className="cs-result-time">
                        <Clock3 aria-hidden />
                        {formatTime(result.createdAt)}
                    </span>
                </div>
                <div className="cs-result-chips">
                    {chips.map((chip) => (
                        <span key={chip} className="cs-tag">
                            {chip}
                        </span>
                    ))}
                    {result.taskId ? <span className="cs-tag cs-result-taskid">任务 {result.taskId}</span> : null}
                </div>
            </header>

            {succeeded && outputs.length ? (
                <div className={cn("cs-result-outputs", outputs.length > 1 && "is-multi")}>
                    {outputs.map((output, index) => (
                        <figure key={`${output.url}-${index}`} className="cs-result-output">
                            <button type="button" className="cs-result-media" onClick={() => onPreview(output.url, `生成结果 ${index + 1}`)} aria-label={`放大预览生成结果 ${index + 1}`}>
                                <AssetThumb src={output.thumbUrl || output.url} alt={`生成结果 ${index + 1}`} className="cs-result-img" />
                            </button>
                            <figcaption className="cs-result-output-actions">
                                <span className="cs-result-output-label">结果 {index + 1}</span>
                                <Button size="small" type="text" icon={<Download className="cs-icon" />} onClick={() => onDownload(result, output, index)}>
                                    下载
                                </Button>
                            </figcaption>
                        </figure>
                    ))}
                </div>
            ) : null}

            {succeeded && !outputs.length ? (
                <div className="cs-result-placeholder is-error" role="alert">
                    <ImageOff aria-hidden />
                    <span>任务已完成，但暂时没有解析到结果图片。请稍后在任务中心查看任务 {result.taskId || ""}。</span>
                </div>
            ) : null}

            {active ? (
                <div className={cn("cs-result-outputs", placeholderCount > 1 && "is-multi")}>
                    {Array.from({ length: placeholderCount }, (_, index) => (
                        <div key={index} className="cs-result-pending" role="status" aria-label="正在生成中">
                            <span className="cs-result-shimmer" />
                            <span className="cs-result-pending-text">
                                <Loader2 className="cs-spin" aria-hidden />
                                {statusLabel(result.status, result.stage)}
                            </span>
                        </div>
                    ))}
                </div>
            ) : null}

            {result.status === "failed" || result.status === "cancelled" ? (
                <div className="cs-result-placeholder is-error" role="alert">
                    <TriangleAlert aria-hidden />
                    <span>{result.error || statusLabel(result.status)}</span>
                </div>
            ) : null}

            {result.error && (active || succeeded) ? <div className="cs-result-placeholder is-error">{result.error}</div> : null}

            {slotSummary.length ? (
                <div className="cs-result-slots">
                    <span className="cs-result-label">参考图</span>
                    <ul>
                        {slotSummary.map((item) => (
                            <li key={item} title={item}>
                                {item}
                            </li>
                        ))}
                    </ul>
                </div>
            ) : null}

            <details className="cs-result-prompt">
                <summary>最终提示词</summary>
                <pre>{result.prompt}</pre>
            </details>

            <footer className="cs-result-actions">
                <button type="button" className="cs-text-button" onClick={() => onCopyPrompt(result.prompt)}>
                    <Copy aria-hidden />
                    复制提示词
                </button>
                <div className="cs-result-next">
                    {succeeded && usableOutputs.length > 1 ? (
                        <div className="cs-result-target" role="radiogroup" aria-label="选择下一步使用的图片">
                            {usableOutputs.map(({ index }) => (
                                <button
                                    key={index}
                                    type="button"
                                    role="radio"
                                    aria-checked={activeOutput?.index === index}
                                    aria-pressed={activeOutput?.index === index}
                                    className={cn("cs-result-target-chip", activeOutput?.index === index && "is-active")}
                                    onClick={() => setTargetIndex(index)}
                                >
                                    结果 {index + 1}
                                </button>
                            ))}
                        </div>
                    ) : null}
                    {succeeded && activeOutput ? (
                        <>
                            <Button
                                size="small"
                                icon={<Clapperboard className="cs-icon" />}
                                disabled={nextStepDisabled || !onMakeVideo}
                                title={nextStepTitle || "把这张结果图带到视频工作台作为首帧"}
                                onClick={() => onMakeVideo?.(result, activeOutput.output)}
                            >
                                做成视频
                            </Button>
                            <Button
                                size="small"
                                icon={<Send className="cs-icon" />}
                                disabled={nextStepDisabled || !onSendToCanvas}
                                title={nextStepTitle || "把这张结果图登记为素材并发送到画布"}
                                onClick={() => onSendToCanvas?.(result, activeOutput.output)}
                            >
                                发送到画布
                            </Button>
                            <Button
                                size="small"
                                icon={<UsersRound className="cs-icon" />}
                                disabled={nextStepDisabled || !onUseForDrama}
                                title={nextStepTitle || "把这张结果图回填为短剧角色参考图"}
                                onClick={() => onUseForDrama?.(result, activeOutput.output)}
                            >
                                用于短剧角色
                            </Button>
                        </>
                    ) : null}
                    <Button
                        type="primary"
                        size="small"
                        icon={<Save className="cs-icon" />}
                        disabled={!succeeded || !outputs.length}
                        onClick={() => onSaveRole(result)}
                        title={!succeeded ? "生成完成后可保存为人物角色" : !hasResource ? "未解析到结果资源，暂时无法保存为人物角色" : "用当前方案与结果图保存为人物角色资产"}
                    >
                        保存为人物角色
                    </Button>
                </div>
            </footer>
        </article>
    );
}

export function ResultGallery({ results, onPreview, onDownload, onCopyPrompt, onSaveRole, onMakeVideo, onSendToCanvas, onUseForDrama }: ResultGalleryProps) {
    const outputCount = results.reduce((sum, result) => sum + (result.status === "succeeded" ? result.outputs.length : 0), 0);
    return (
        <section className="cs-results" aria-label="生成结果">
            <header className="cs-results-head">
                <h2>生成结果</h2>
                <span className="cs-results-count">{results.length ? `${results.length} 个任务 · ${outputCount} 张图` : "仅保留当前页面会话的结果"}</span>
            </header>
            {results.length ? (
                <div className="cs-results-list">
                    {results.map((result) => (
                        <ResultCard
                            key={result.id}
                            result={result}
                            onPreview={onPreview}
                            onDownload={onDownload}
                            onCopyPrompt={onCopyPrompt}
                            onSaveRole={onSaveRole}
                            onMakeVideo={onMakeVideo}
                            onSendToCanvas={onSendToCanvas}
                            onUseForDrama={onUseForDrama}
                        />
                    ))}
                </div>
            ) : (
                <div className="cs-results-empty">
                    <ImageOff aria-hidden />
                    <strong>还没有生成结果</strong>
                    <span>在左侧选好参考图，右侧填写描述与设置，点击「生成人物角色」后结果会显示在这里。</span>
                </div>
            )}
        </section>
    );
}
