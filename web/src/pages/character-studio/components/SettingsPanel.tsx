import { Input } from "antd";
import { Copy, RotateCcw } from "lucide-react";
import type { ReactNode } from "react";

import { ImageSizePicker } from "@/components/image-size-picker";
import { ModelPicker } from "@/components/model-picker";
import { SegmentedControl } from "@/components/ui/base/segmented-control/segmented-control";
import { imageQualityLabel } from "@/lib/image-quality";
import { imageResolutionUsesQuality } from "@/lib/image-size-presets";
import type { ImageCapabilityConfig } from "@/lib/model-capabilities";
import type { ModelRequirements } from "@/lib/model-selection";
import { cn } from "@/lib/utils";
import type { AiConfig } from "@/stores/use-config-store";

import type { CharacterModelSupport } from "../model-support";
import { SHOT_PRESETS, STYLE_PRESETS, type CharacterLanguage } from "../presets";

export type SettingsPanelProps = {
    config: AiConfig;
    models: string[];
    selectedModel: string;
    onSelectModel: (model: string) => void;
    imageProfile: ImageCapabilityConfig | null;
    support: CharacterModelSupport;
    modelRequirements: ModelRequirements;
    language: CharacterLanguage;
    onLanguageChange: (next: CharacterLanguage) => void;
    customPrompt: string;
    onCustomPromptChange: (next: string) => void;
    /** 当前参考槽位/语言下的自动默认描述（选择环境或光影参考时不再包含浅色背景与柔和光）。 */
    defaultDescription: string;
    styleId: string | null;
    onStyleIdChange: (next: string | null) => void;
    shotId: string | null;
    onShotIdChange: (next: string | null) => void;
    negative: string;
    onNegativeChange: (next: string) => void;
    finalPrompt: string;
    onFinalPromptChange: (next: string) => void;
    promptEdited: boolean;
    onResetPrompt: () => void;
    onCopyPrompt: () => void;
    ratio: string;
    quality: string;
    imageResolution: string;
    onImageSettingsChange: (size: string, quality?: string, resolution?: string) => void;
    onQualityChange: (quality: string) => void;
    count: number;
    onCountChange: (count: number) => void;
};

function Section({ title, hint, children, className }: { title: string; hint?: ReactNode; children: ReactNode; className?: string }) {
    return (
        <section className={cn("cs-section", className)}>
            <header className="cs-section-head">
                <h3>{title}</h3>
                {hint ? <span className="cs-section-hint">{hint}</span> : null}
            </header>
            {children}
        </section>
    );
}

export function SettingsPanel(props: SettingsPanelProps) {
    const {
        config,
        models,
        selectedModel,
        onSelectModel,
        imageProfile,
        support,
        modelRequirements,
        language,
        onLanguageChange,
        customPrompt,
        onCustomPromptChange,
        defaultDescription,
        styleId,
        onStyleIdChange,
        shotId,
        onShotIdChange,
        negative,
        onNegativeChange,
        finalPrompt,
        onFinalPromptChange,
        promptEdited,
        onResetPrompt,
        onCopyPrompt,
        ratio,
        quality,
        imageResolution,
        onImageSettingsChange,
        onQualityChange,
        count,
        onCountChange,
    } = props;
    const promptLength = finalPrompt.trim().length;
    const promptOver = promptLength > support.promptMaxChars;
    const showQuality = Boolean(imageProfile?.quality.supported && !imageResolutionUsesQuality(imageProfile) && imageProfile.quality.values.length > 1);
    return (
        <div className="cs-settings">
            <Section title="模型与规格" hint="选项随影策模型能力自动变化">
                {models.length ? (
                    <ModelPicker
                        config={config}
                        value={selectedModel}
                        capability="image"
                        requirements={modelRequirements}
                        variant="creation"
                        fullWidth
                        className="creation-model-picker cs-model-picker"
                        showSelectedPrice={false}
                        showOptionPrices
                        onChange={onSelectModel}
                        placeholder="选择图片模型"
                    />
                ) : (
                    <div className="cs-inline-error">
                        <span>暂无已启用的图片模型</span>
                        <a href="/settings?section=models" target="_blank" rel="noreferrer">
                            去模型设置
                        </a>
                    </div>
                )}
                {selectedModel && imageProfile ? (
                    <>
                        {support.hasModel && !support.supportsReferences ? <div className="cs-banner is-info">当前模型不支持参考图，仅可用文字/风格/镜头生成。</div> : null}
                        {support.supportsReferences ? <p className="cs-hint">当前模型最多支持 {support.maxReferences} 张参考图；本页参考槽上限合计 15 张，超出模型上限时无法提交。</p> : null}
                        {imageProfile.size.parameter !== "none" || imageProfile.resolution.supported ? (
                            <ImageSizePicker profile={imageProfile} size={ratio} quality={quality} imageResolution={imageResolution} declaredSizeOptions onChange={(size, nextQuality, resolution) => onImageSettingsChange(size, nextQuality, resolution)} />
                        ) : (
                            <p className="cs-hint">当前模型不提供画幅/分辨率选项，将按默认规格生成。</p>
                        )}
                        {showQuality ? (
                            <div className="cs-field">
                                <span className="cs-field-label">画质</span>
                                <div className="cs-choice-row" role="radiogroup" aria-label="画质">
                                    {imageProfile.quality.values.map((value) => (
                                        <button key={value} type="button" role="radio" aria-checked={quality === value} className={cn("cs-chip", quality === value && "is-active")} onClick={() => onQualityChange(value)}>
                                            {imageQualityLabel(value)}
                                        </button>
                                    ))}
                                </div>
                            </div>
                        ) : null}
                        <div className="cs-field">
                            <span className="cs-field-label">
                                生成数量
                                <small>
                                    1–{support.maxCount} 张（模型单次最多 {support.maxOutputs} 张）
                                </small>
                            </span>
                            <div className="cs-choice-row" role="radiogroup" aria-label="生成数量">
                                {Array.from({ length: support.maxCount }, (_, index) => index + 1).map((value) => (
                                    <button key={value} type="button" role="radio" aria-checked={count === value} className={cn("cs-chip cs-count-chip", count === value && "is-active")} onClick={() => onCountChange(value)}>
                                        {value} 张
                                    </button>
                                ))}
                            </div>
                        </div>
                    </>
                ) : null}
            </Section>

            <Section
                title="人物描述"
                hint={
                    <span className="cs-language-switch">
                        提示词语言
                        <SegmentedControl<CharacterLanguage>
                            size="sm"
                            ariaLabel="提示词语言"
                            value={language}
                            onChange={onLanguageChange}
                            options={[
                                { value: "zh", label: "中文" },
                                { value: "en", label: "English" },
                            ]}
                        />
                    </span>
                }
            >
                <Input.TextArea
                    aria-label="自定义描述"
                    value={customPrompt}
                    onChange={(event) => onCustomPromptChange(event.target.value)}
                    placeholder={`可选：描述你想生成的人物角色（不填用默认人物设定文案：${defaultDescription}）`}
                    autoSize={{ minRows: 2, maxRows: 5 }}
                    maxLength={4000}
                    showCount
                />
                <p className="cs-hint">留空时将使用默认文案：{defaultDescription}</p>
            </Section>

            <Section title="风格" hint={`${STYLE_PRESETS.length} 种预置 · 单选，可不选`}>
                <div className="cs-choice-row" role="group" aria-label="风格">
                    <button type="button" className="cs-chip" aria-pressed={!styleId} onClick={() => onStyleIdChange(null)}>
                        自动（不选）
                    </button>
                    {STYLE_PRESETS.map((item) => (
                        <button key={item.id} type="button" className="cs-chip" aria-pressed={styleId === item.id} title={language === "en" ? item.en : item.zh} onClick={() => onStyleIdChange(styleId === item.id ? null : item.id)}>
                            {item.name}
                        </button>
                    ))}
                </div>
            </Section>

            <Section title="镜头" hint={`${SHOT_PRESETS.length} 档预置 · 单选，可不选`}>
                <div className="cs-choice-row" role="group" aria-label="镜头">
                    {SHOT_PRESETS.map((item) => {
                        const active = item.id === "auto" ? !shotId : shotId === item.id;
                        return (
                            <button
                                key={item.id}
                                type="button"
                                className="cs-chip"
                                aria-pressed={active}
                                title={item.id === "auto" ? "不追加镜头片段" : language === "en" ? item.en : item.zh}
                                onClick={() => {
                                    if (item.id === "auto") onShotIdChange(null);
                                    else onShotIdChange(shotId === item.id ? null : item.id);
                                }}
                            >
                                {item.id === "auto" ? "自动（不选）" : item.name}
                            </button>
                        );
                    })}
                </div>
            </Section>

            <Section title="负向提示词" hint="可选">
                <Input.TextArea aria-label="负向提示词" value={negative} onChange={(event) => onNegativeChange(event.target.value)} placeholder="可选：避免出现的元素，如 多余手指、水印、文字" autoSize={{ minRows: 2, maxRows: 4 }} />
                <p className="cs-hint">影策生图模型没有单独的负向参数时，会以「{language === "en" ? "Avoid:" : "避免："}…」拼入最终提示词文本。</p>
            </Section>

            <Section
                title="最终提示词"
                hint={
                    <span className="cs-final-tools">
                        <span className={cn("cs-prompt-state", promptEdited && "is-manual")}>{promptEdited ? "已手动修改" : "自动组装"}</span>
                        <button type="button" className="cs-text-button" onClick={onResetPrompt} title="按当前参考槽、描述、风格、镜头与负向词重新组装">
                            <RotateCcw aria-hidden />
                            重新自动组装
                        </button>
                        <button type="button" className="cs-text-button" onClick={onCopyPrompt} title="复制最终提示词">
                            <Copy aria-hidden />
                            复制
                        </button>
                    </span>
                }
            >
                <Input.TextArea aria-label="最终提示词" className="cs-final-prompt" value={finalPrompt} onChange={(event) => onFinalPromptChange(event.target.value)} autoSize={{ minRows: 8, maxRows: 16 }} spellCheck={false} />
                <div className="cs-final-foot">
                    <span className="cs-hint">默认随参数自动更新；手动编辑后保留，可点「重新自动组装」恢复。</span>
                    <span className={cn("cs-prompt-length", promptOver && "is-over")} aria-live="polite">
                        {promptLength} / {support.promptMaxChars}
                    </span>
                </div>
                {promptOver ? (
                    <p className="cs-inline-error" role="alert">
                        最终提示词超过当前模型上限（{support.promptMaxChars} 字符），请精简后再生成。
                    </p>
                ) : null}
            </Section>
        </div>
    );
}
