import { Button } from "antd";
import { Copy, ImageOff, Sparkles } from "lucide-react";
import { useState, type ReactNode } from "react";

import { AppModal } from "@/components/ui/product/app-modal";
import { useCopyText } from "@/hooks/use-copy-text";
import type { CharacterRole } from "@/services/api/character-studio";

import { buildRoleDetail, formatRoleTime, roleImageUrl, type RoleReferenceSummary } from "./role-format";
import { RoleImage } from "./role-image";

function RoleFact({ label, value, mono = false }: { label: string; value: ReactNode; mono?: boolean }) {
    return (
        <div className="cr-fact">
            <dt>{label}</dt>
            <dd className={mono ? "is-mono" : undefined}>{value}</dd>
        </div>
    );
}

function RefThumb({ reference, alt }: { reference: RoleReferenceSummary; alt: string }) {
    const [failed, setFailed] = useState(false);
    if (!reference.thumbUrl || failed) {
        return (
            <span className="cr-ref-thumb cr-ref-thumb-empty" aria-hidden="true">
                <ImageOff className="size-3.5" />
            </span>
        );
    }
    return <img className="cr-ref-thumb" src={reference.thumbUrl} alt={alt} loading="lazy" decoding="async" onError={() => setFailed(true)} />;
}

export function RoleDetailModal({ role, onClose, onLoad, onPreview }: { role: CharacterRole | null; onClose: () => void; onLoad: (role: CharacterRole) => void; onPreview: (src: string, title: string) => void }) {
    const copyText = useCopyText();
    const detail = role ? buildRoleDetail(role) : null;
    const snapshot = detail?.modelSnapshot;
    const hasSnapshot = Boolean(snapshot && (snapshot.model || snapshot.modelLabel || snapshot.logicalModelId || snapshot.channelId || snapshot.generatedAt || snapshot.taskId || (detail?.parameters.length ?? 0) > 0));

    return (
        <AppModal
            open={Boolean(role && detail)}
            title="人物角色详情"
            width="min(1040px, calc(100vw - 32px))"
            centered
            destroyOnHidden
            onCancel={onClose}
            className="cr-detail-modal"
            footer={
                role ? (
                    <>
                        <Button onClick={onClose}>关闭</Button>
                        <Button type="primary" icon={<Sparkles className="size-4" />} onClick={() => onLoad(role)}>
                            载入创作
                        </Button>
                    </>
                ) : null
            }
        >
            {detail ? (
                <div className="cr-detail">
                    <header className="cr-detail-head">
                        <div className="cr-detail-headline">
                            <span className="cr-detail-eyebrow">人物角色</span>
                            <h2>{detail.name}</h2>
                        </div>
                        <div className="cr-detail-summary">
                            <span className="cr-tag">{detail.imageCount} 张输出图片</span>
                            <span className="cr-tag">{detail.modelName}</span>
                            <span className="cr-tag">创建于 {formatRoleTime(role?.createdAt)}</span>
                        </div>
                    </header>

                    <section className="cr-detail-section" aria-labelledby="cr-detail-images-title">
                        <div className="cr-section-head">
                            <h3 id="cr-detail-images-title">输出图片</h3>
                            <span className="cr-section-hint">{detail.images.length ? `${detail.images.length} 张 · 点击图片放大预览` : "暂无图片"}</span>
                        </div>
                        {detail.images.length ? (
                            <div className="cr-detail-images">
                                {detail.images.map((imageId, index) => {
                                    const isCover = imageId === detail.coverId;
                                    const title = `${detail.name} · 图片 ${index + 1}${isCover ? "（主图）" : ""}`;
                                    return (
                                        <button key={imageId} type="button" className="cr-detail-image" onClick={() => onPreview(roleImageUrl(imageId), title)} aria-label={`放大预览：${title}`} title="点击放大预览">
                                            <RoleImage resourceId={imageId} variant="thumbnail" alt={title} className="cr-detail-image-el" fallbackClassName="cr-detail-image-fallback" fallbackLabel="图片暂不可用" />
                                            {isCover ? <span className="cr-main-badge">主图</span> : <span className="cr-index-badge">{index + 1}</span>}
                                        </button>
                                    );
                                })}
                            </div>
                        ) : (
                            <p className="cr-empty-line">没有记录输出图片资源。</p>
                        )}
                    </section>

                    <section className="cr-detail-section" aria-labelledby="cr-detail-prompt-title">
                        <div className="cr-section-head">
                            <h3 id="cr-detail-prompt-title">提示词</h3>
                            <Button size="small" icon={<Copy className="size-3.5" />} disabled={!detail.prompt} onClick={() => copyText(detail.prompt, "提示词已复制")}>
                                复制提示词
                            </Button>
                        </div>
                        {detail.recipeError ? (
                            <p className="cr-warning" role="alert">
                                配方内容无法解析：{detail.recipeError}
                            </p>
                        ) : null}
                        {detail.prompt ? <pre className="cr-prompt">{detail.prompt}</pre> : <p className="cr-empty-line">{detail.recipeError ? "无法从配方中读取提示词。" : "未保存提示词。"}</p>}
                        {detail.finalPrompt && detail.customPrompt && detail.finalPrompt !== detail.customPrompt ? (
                            <details className="cr-custom-prompt">
                                <summary>查看自定义描述原文</summary>
                                <pre className="cr-prompt">{detail.customPrompt}</pre>
                            </details>
                        ) : null}
                    </section>

                    <section className="cr-detail-section" aria-labelledby="cr-detail-settings-title">
                        <div className="cr-section-head">
                            <h3 id="cr-detail-settings-title">生成设置</h3>
                        </div>
                        <dl className="cr-facts">
                            <RoleFact label="风格" value={detail.styleLabel} />
                            <RoleFact label="镜头" value={detail.shotLabel} />
                            <RoleFact label="画幅" value={detail.ratioLabel} />
                            <RoleFact label="数量" value={detail.countLabel} />
                            <RoleFact label="语言" value={detail.languageLabel} />
                            {detail.recipe?.quality ? <RoleFact label="质量" value={detail.recipe.quality} /> : null}
                            {detail.recipe?.imageResolution ? <RoleFact label="分辨率" value={detail.recipe.imageResolution} /> : null}
                        </dl>
                    </section>

                    <section className="cr-detail-section" aria-labelledby="cr-detail-refs-title">
                        <div className="cr-section-head">
                            <h3 id="cr-detail-refs-title">参考槽位</h3>
                            <span className="cr-section-hint">{detail.references.length ? `${detail.references.length} 项参考` : "暂无参考"}</span>
                        </div>
                        {detail.references.length ? (
                            <ul className="cr-ref-list">
                                {detail.references.map((reference, index) => (
                                    <li key={reference.uid} className="cr-ref-item">
                                        <RefThumb reference={reference} alt={`${reference.name} 参考图`} />
                                        <span className="cr-ref-info">
                                            <span className="cr-ref-name" title={reference.name}>
                                                {reference.name}
                                            </span>
                                            <span className="cr-ref-meta">
                                                <span className="cr-tag">{reference.slotLabel}</span>
                                                <span className="cr-ref-index">#{index + 1}</span>
                                            </span>
                                        </span>
                                    </li>
                                ))}
                            </ul>
                        ) : (
                            <p className="cr-empty-line">{detail.recipe ? "该配方未记录参考素材。" : detail.recipeError ? "配方无法解析，暂无参考摘要。" : "未保存参考素材。"}</p>
                        )}
                        {detail.skippedReferences > 0 ? <p className="cr-note">另有 {detail.skippedReferences} 条无效或重复的参考已忽略。</p> : null}
                    </section>

                    <section className="cr-detail-section" aria-labelledby="cr-detail-model-title">
                        <div className="cr-section-head">
                            <h3 id="cr-detail-model-title">模型快照</h3>
                        </div>
                        {snapshot && hasSnapshot ? (
                            <>
                                <dl className="cr-facts">
                                    <RoleFact label="模型" value={snapshot.model || "未记录"} mono />
                                    <RoleFact label="模型名称" value={snapshot.modelLabel || "未记录"} />
                                    <RoleFact label="生成时间" value={formatRoleTime(snapshot.generatedAt)} />
                                    <RoleFact label="任务 ID" value={snapshot.taskId || "未记录"} mono />
                                    {snapshot.logicalModelId ? <RoleFact label="逻辑模型 ID" value={snapshot.logicalModelId} mono /> : null}
                                    {snapshot.channelId ? <RoleFact label="渠道 ID" value={snapshot.channelId} mono /> : null}
                                </dl>
                                <div className="cr-params">
                                    <span className="cr-params-label">生成参数</span>
                                    {detail.parameters.length ? (
                                        <ul className="cr-param-list">
                                            {detail.parameters.map((parameter) => (
                                                <li key={parameter.key} className="cr-param">
                                                    <strong>{parameter.key}</strong>
                                                    <span>{parameter.value}</span>
                                                </li>
                                            ))}
                                        </ul>
                                    ) : (
                                        <span className="cr-empty-line">无参数记录。</span>
                                    )}
                                </div>
                            </>
                        ) : (
                            <p className="cr-empty-line">未保存模型快照。</p>
                        )}
                    </section>
                </div>
            ) : null}
        </AppModal>
    );
}
