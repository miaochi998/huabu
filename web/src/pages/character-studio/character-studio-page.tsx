import { App, Button, Input } from "antd";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useSearchParams } from "react-router";

import { WorkspacePage } from "@/components/layout/workspace-page";
import { AntTooltip as Tooltip } from "@/components/ui/base/tooltip/ant-tooltip";
import { AppModal } from "@/components/ui/product/app-modal/app-modal";
import { createClientUUID } from "@/lib/client-id";
import { modelCapabilityConfigFor } from "@/lib/model-capabilities";
import { mediaSettingIssues, preserveImageSettings as normalizeImageValue } from "@/lib/media-settings";
import { modelQuoteRequest, requestCreditCost } from "@/lib/model-pricing";
import type { ModelRequirements } from "@/lib/model-selection";
import { downloadBrowserMedia, startBrowserDownload } from "@/services/browser-download";
import { createCharacterRecipe, createCharacterRole, deleteCharacterRecipe, deleteCharacterRole, listCharacterRecipes, listCharacterRoles, updateCharacterRecipe, type CharacterRecipe, type CharacterRole } from "@/services/api/character-studio";
import { quoteModel } from "@/services/api/logical-models";
import { resourceStorageKey } from "@/services/api/resources";
import { isGenerationTaskTerminalError, queryGenerationTask, waitForGenerationTask } from "@/services/api/task-center";
import { useConfigStore, useEffectiveConfig, logicalModelIDForConfig, modelDisplayName, modelOptionName, resolveModelChannel, resolveModelRequestConfig, selectableModelsByCapability, type AiConfig } from "@/stores/use-config-store";
import { flushAssetStorePersistence, useAssetStore } from "@/stores/use-asset-store";
import { useModelCatalogStore } from "@/stores/use-model-catalog-store";
import { useUserStore } from "@/stores/use-user-store";
import { saveRemoteUserDataNow } from "@/services/user-data-sync";

import { countBySlot, orderReferences, SLOT_LABELS, switchPoseVariant, type CharacterSlotKind, type SelectedReference, type StudioAsset } from "./catalog";
import { CanvasHandoffModal, type CanvasHandoffTarget } from "./components/CanvasHandoffModal";
import { DramaCastModal, type DramaCastTarget } from "./components/DramaCastModal";
import { ResourcePickerDrawer, type AddReferenceResult } from "./components/ResourcePickerDrawer";
import { ResultGallery } from "./components/ResultGallery";
import { RecipeMenu, RoleMenu } from "./components/LibraryMenus";
import { SettingsPanel } from "./components/SettingsPanel";
import { SlotBoard } from "./components/SlotBoard";
import { parseCharacterStudioSearchParams, withoutSearchParam } from "./deep-link";
import { createExternalReference } from "./external-reference";
import { buildCharacterTaskRequest, characterOutputsFromTask, resourceIdFromOutput, resourceIdsFromOutputs, submitCharacterTask, uploadCharacterReferences, type CharacterOutput } from "./generation";
import { addReferenceBlockReason, getCharacterModelSupport, referenceCountIssue } from "./model-support";
import { composeCharacterPrompt, resolveCharacterDescription } from "./prompt-compose";
import { DEFAULT_CUSTOM_PROMPT, isDefaultCharacterDescription, type CharacterLanguage } from "./presets";
import { createRecipeSnapshot, parseRecipe, serializeRecipe } from "./recipe";
import { restoreRecipeReferences } from "./recipe-restore";
import { buildCharacterResultImageAsset, characterCanvasHandoffPath, characterResultAssetTitle, resolveCharacterResultImageMeta } from "./result-handoff";
import type { CharacterGenerationResult } from "./types";
import { useCharacterCatalog } from "./use-character-catalog";
import "./character-studio.css";

type EstimateTone = "quote" | "local" | "usage" | "loading" | "unavailable";

function errorMessage(error: unknown, fallback: string): string {
    return error instanceof Error && error.message ? error.message : fallback;
}

function pad2(value: number): string {
    return String(value).padStart(2, "0");
}

function timestampLabel(date = new Date()): string {
    return `${pad2(date.getMonth() + 1)}-${pad2(date.getDate())} ${pad2(date.getHours())}:${pad2(date.getMinutes())}`;
}

function fileStamp(date = new Date()): string {
    return `${date.getFullYear()}${pad2(date.getMonth() + 1)}${pad2(date.getDate())}-${pad2(date.getHours())}${pad2(date.getMinutes())}${pad2(date.getSeconds())}`;
}

function copyText(text: string): Promise<void> {
    if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) return navigator.clipboard.writeText(text);
    return Promise.reject(new Error("当前环境不支持剪贴板"));
}

type ResultNextTarget = {
    resourceId: string;
    title: string;
    resultLabel: string;
    result: CharacterGenerationResult;
    output: CharacterOutput;
};

export default function CharacterStudioPage() {
    const { message } = App.useApp();
    const navigate = useNavigate();
    const [searchParams, setSearchParams] = useSearchParams();
    const modelCatalogStatus = useModelCatalogStore((state) => state.status);
    const config = useEffectiveConfig();
    const updateConfig = useConfigStore((state) => state.updateConfig);
    const isAiConfigReady = useConfigStore((state) => state.isAiConfigReady);
    const creditsEnabled = useUserStore((state) => state.features.creditsEnabled);
    const catalog = useCharacterCatalog();
    const deepLink = useMemo(() => parseCharacterStudioSearchParams(searchParams), [searchParams]);
    const handledCanvasLinkRef = useRef("");
    const handledRoleLinkRef = useRef("");
    const handledRecipeLinkRef = useRef("");

    const models = useMemo(() => selectableModelsByCapability(config, "image"), [config]);
    const configuredModel = config.imageModel || config.model;
    const selectedModel = models.includes(configuredModel) ? configuredModel : models[0] || "";
    const profile = useMemo(() => (selectedModel ? modelCapabilityConfigFor(config, selectedModel) : null), [config, selectedModel]);
    const imageProfile = profile?.image ?? null;
    const support = useMemo(() => getCharacterModelSupport(imageProfile), [imageProfile]);

    // ---------- 参考槽位 ----------
    const [references, setReferences] = useState<SelectedReference[]>([]);
    const referencesRef = useRef<SelectedReference[]>([]);
    const [showAdult, setShowAdult] = useState(false);
    const [pickerSlot, setPickerSlot] = useState<CharacterSlotKind | null>(null);
    const [pickerOpen, setPickerOpen] = useState(false);
    const [preview, setPreview] = useState<{ src: string; title: string } | null>(null);

    const openPicker = (slot: CharacterSlotKind) => {
        setPickerSlot(slot);
        setPickerOpen(true);
    };

    const handleToggleAdult = (next: boolean) => {
        if (!next) {
            setShowAdult(false);
            return;
        }
        if (typeof window !== "undefined" && window.confirm("已满 18 岁，查看全部内容")) {
            setShowAdult(true);
        }
    };

    const handleAddReference = useCallback(
        (ref: SelectedReference): AddReferenceResult => {
            const current = referencesRef.current;
            if (ref.slot === "pose") {
                const existingIndex = current.findIndex((item) => item.slot === "pose" && item.assetId === ref.assetId);
                if (existingIndex >= 0) {
                    const existing = current[existingIndex];
                    const next = current.slice();
                    next[existingIndex] = { ...ref, uid: existing.uid };
                    referencesRef.current = next;
                    setReferences(next);
                    return { ok: true, status: existing.variant === ref.variant ? "added" : "updated", ref: next[existingIndex] };
                }
            }
            if (current.some((item) => item.slot === ref.slot && item.lib === ref.lib && item.assetId === ref.assetId)) {
                return { ok: false, reason: "该素材已在参考组合中，可在参考组合移除后重选" };
            }
            const block = addReferenceBlockReason(current.length, ref.slot, countBySlot(current, ref.slot), support);
            if (block) return { ok: false, reason: block };
            const next = [...current, ref];
            referencesRef.current = next;
            setReferences(next);
            return { ok: true, status: "added", ref };
        },
        [support],
    );

    const handleRemoveReference = useCallback((uid: string) => {
        const next = referencesRef.current.filter((item) => item.uid !== uid);
        referencesRef.current = next;
        setReferences(next);
    }, []);

    const handleClearReferences = useCallback(() => {
        referencesRef.current = [];
        setReferences([]);
    }, []);

    const handleSwitchVariant = useCallback((uid: string) => {
        const next = referencesRef.current.map((item) => (item.uid === uid ? switchPoseVariant(item) : item));
        referencesRef.current = next;
        setReferences(next);
    }, []);

    // ---------- URL 带入（画布外部参考 / 短剧上下文 / 人物角色方案） ----------
    const catalogResolved = models.length > 0 || modelCatalogStatus === "ready" || modelCatalogStatus === "error";
    useEffect(() => {
        const canvasLink = deepLink.canvas;
        if (!canvasLink || !catalogResolved) return;
        const key = `${canvasLink.canvasId}|${canvasLink.resourceIds.join(",")}|${canvasLink.name}`;
        if (handledCanvasLinkRef.current === key) return;
        handledCanvasLinkRef.current = key;
        let added = 0;
        const failures: string[] = [];
        for (const resourceId of canvasLink.resourceIds) {
            const ref = createExternalReference(resourceId, canvasLink.name);
            if (!ref) continue;
            const result = handleAddReference(ref);
            if (result.ok) added += 1;
            else failures.push(`${ref.name}：${result.reason}`);
        }
        if (added) message.success(`已从画布带入 ${added} 张参考图，可在「人物」槽位查看`);
        if (failures.length) message.warning(`部分画布参考图未加入：${failures.join("；")}`);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [deepLink.canvas, catalogResolved, handleAddReference, message]);

    // ---------- 提示词与设置 ----------
    const [language, setLanguage] = useState<CharacterLanguage>("zh");
    const [customPrompt, setCustomPrompt] = useState(DEFAULT_CUSTOM_PROMPT.zh);
    // 默认描述随参考槽位变化（选了环境/光影参考时不再写死浅色背景与柔和光）；用户手写后不再自动覆盖。
    const [customPromptEdited, setCustomPromptEdited] = useState(false);
    const defaultDescription = useMemo(() => resolveCharacterDescription("", references, language), [language, references]);
    useEffect(() => {
        if (!customPromptEdited) setCustomPrompt(defaultDescription);
    }, [customPromptEdited, defaultDescription]);
    const handleCustomPromptChange = (value: string) => {
        setCustomPrompt(value);
        setCustomPromptEdited(true);
    };
    const [styleId, setStyleId] = useState<string | null>(null);
    const [shotId, setShotId] = useState<string | null>(null);
    const [negative, setNegative] = useState("");
    const autoPrompt = useMemo(
        () =>
            composeCharacterPrompt({
                customPrompt,
                slots: references,
                styleId,
                shotId,
                negative,
                language,
            }).finalPrompt,
        [customPrompt, language, negative, references, shotId, styleId],
    );
    const [finalPrompt, setFinalPrompt] = useState(() => composeCharacterPrompt({ customPrompt: DEFAULT_CUSTOM_PROMPT.zh, slots: [], language: "zh" }).finalPrompt);
    const [promptEdited, setPromptEdited] = useState(false);
    useEffect(() => {
        if (!promptEdited) setFinalPrompt(autoPrompt);
    }, [autoPrompt, promptEdited]);
    const handleFinalPromptChange = (value: string) => {
        setFinalPrompt(value);
        setPromptEdited(true);
    };
    const handleResetPrompt = () => {
        setPromptEdited(false);
        setFinalPrompt(autoPrompt);
    };
    const handleLanguageChange = (next: CharacterLanguage) => {
        setLanguage(next);
        // 未手改时由 defaultDescription 自动切到对应语言；手改过的内容保持原样。
    };

    const [ratio, setRatio] = useState("");
    const [quality, setQuality] = useState("auto");
    const [imageResolution, setImageResolution] = useState("auto");
    const [count, setCount] = useState(1);
    useEffect(() => {
        if (!support.hasModel || !imageProfile) return;
        // 与生图工作台一致：用 preserveImageSettings 把当前画幅对齐到新模型支持的值（保留比例并换算到对应预设尺寸）。
        const interfaceType = selectedModel ? resolveModelRequestConfig(config, selectedModel).interfaceType : undefined;
        setRatio((current) => {
            if (!current) return support.defaultSize;
            return normalizeImageValue(imageProfile, { size: current, quality, imageResolution, count: "1" }, interfaceType).size || support.defaultSize;
        });
        setQuality((current) => (support.qualitySupported ? (support.qualities.includes(current) ? current : support.defaultQuality) : "auto"));
        setImageResolution((current) => {
            if (!support.resolutionSupported) return "auto";
            const matched = support.resolutions.find((value) => value.toLowerCase() === String(current || "").toLowerCase());
            return matched || support.defaultResolution;
        });
        setCount((current) => Math.max(1, Math.min(support.maxCount, Math.floor(current) || 1)));
    }, [config, imageProfile, imageResolution, quality, selectedModel, support]);

    const effectiveRatio = ratio || support.defaultSize || "1:1";
    const matchedQuality = support.qualities.find((value) => value === quality);
    const effectiveQuality = support.qualitySupported ? matchedQuality || support.defaultQuality : "auto";
    const matchedResolution = support.resolutions.find((value) => value.toLowerCase() === String(imageResolution || "").toLowerCase());
    const effectiveResolution = support.resolutionSupported ? matchedResolution || support.defaultResolution : "auto";
    const effectiveCount = Math.max(1, Math.min(support.maxCount, Math.floor(count) || 1));

    const composerConfig = useMemo<AiConfig>(
        () => ({
            ...config,
            model: selectedModel,
            imageModel: selectedModel,
            size: effectiveRatio,
            quality: effectiveQuality,
            imageResolution: effectiveResolution,
            count: String(effectiveCount),
        }),
        [config, effectiveCount, effectiveQuality, effectiveRatio, effectiveResolution, selectedModel],
    );

    const orderedRefs = useMemo(() => orderReferences(references), [references]);
    const totalRefs = orderedRefs.length;
    const refIssue = referenceCountIssue(totalRefs, support);
    const settingsIssues = useMemo(() => (selectedModel && imageProfile ? mediaSettingIssues(composerConfig, "image", selectedModel).map((issue) => issue.message) : []), [composerConfig, imageProfile, selectedModel]);
    const promptIssue = !finalPrompt.trim() ? "最终提示词不能为空" : finalPrompt.trim().length > support.promptMaxChars ? `最终提示词超过当前模型上限（${support.promptMaxChars} 字符）` : "";

    const modelRequirements = useMemo<ModelRequirements>(
        () => ({
            capability: "image",
            input: { textCount: finalPrompt.trim() ? 1 : 0, imageCount: totalRefs, referenceImageCount: totalRefs, videoCount: 0, audioCount: 0, characterCount: 0 },
            imageSize: effectiveRatio,
            options: { size: effectiveRatio, quality: effectiveQuality, ...(imageProfile?.resolution.supported ? { imageResolution: effectiveResolution } : {}), count: effectiveCount },
        }),
        [effectiveCount, effectiveQuality, effectiveRatio, effectiveResolution, finalPrompt, imageProfile, totalRefs],
    );

    // ---------- 报价（与生图工作台同一套本地估价 + 服务端报价） ----------
    const [estimateState, setEstimateState] = useState<{ key?: string; credits: number | null; estimated: boolean; tone: EstimateTone }>({ credits: null, estimated: false, tone: "unavailable" });
    const estimateKey = JSON.stringify([composerConfig.model, selectedModel, effectiveCount, modelRequirements, config.channels]);
    const estimate = estimateState.key === estimateKey ? estimateState : { credits: null, estimated: false, tone: "loading" as const };
    useEffect(() => {
        const setEstimate = (value: Omit<typeof estimateState, "key">) => setEstimateState({ ...value, key: estimateKey });
        if (!creditsEnabled || !selectedModel || !imageProfile || settingsIssues.length) {
            setEstimate({ credits: null, estimated: false, tone: "unavailable" });
            return;
        }
        const priceChannel = resolveModelChannel(config, selectedModel);
        const local = requestCreditCost({
            channelMode: priceChannel.scope === "system" ? "remote" : "local",
            modelCosts: priceChannel.modelCosts,
            model: modelOptionName(selectedModel),
            count: effectiveCount,
            seconds: 1,
            capability: "image",
            config: composerConfig,
            requirements: modelRequirements,
        });
        const request = modelQuoteRequest({ ...composerConfig, count: String(effectiveCount) }, selectedModel, "image", modelRequirements);
        if (!request) {
            setEstimate({ credits: local, estimated: false, tone: local === null ? "usage" : "local" });
            return;
        }
        const controller = new AbortController();
        setEstimate(local === null ? { credits: null, estimated: false, tone: "loading" } : { credits: local, estimated: false, tone: "local" });
        quoteModel(request, controller.signal)
            .then((result) => {
                if (controller.signal.aborted) return;
                setEstimate({ credits: (result.quote.amountMicrocredits || 0) / 1_000_000, estimated: result.quote.estimated === true, tone: "quote" });
            })
            .catch(() => {
                if (controller.signal.aborted) return;
                setEstimate({ credits: local, estimated: false, tone: local === null ? "unavailable" : "local" });
            });
        return () => controller.abort();
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [composerConfig, config, creditsEnabled, effectiveCount, estimateKey, imageProfile, modelRequirements, selectedModel, settingsIssues]);

    const estimateLabel = !creditsEnabled
        ? ""
        : estimate.credits !== null
          ? `${estimate.estimated || estimate.tone !== "quote" ? "预估" : "预计"} ${estimate.credits.toLocaleString("zh-CN", { maximumFractionDigits: 6 })} 积分`
          : estimate.tone === "loading"
            ? "正在计算积分"
            : estimate.tone === "usage"
              ? "按实际用量结算"
              : "报价暂不可用";

    // ---------- 生成任务 ----------
    const [busy, setBusy] = useState(false);
    const [busyLabel, setBusyLabel] = useState("");
    const busyRef = useRef(false);
    const abortRef = useRef<AbortController | null>(null);
    const resultsRef = useRef<CharacterGenerationResult[]>([]);
    const [results, setResults] = useState<CharacterGenerationResult[]>([]);
    const setResultsBoth = useCallback((updater: (current: CharacterGenerationResult[]) => CharacterGenerationResult[]) => {
        resultsRef.current = updater(resultsRef.current);
        setResults(resultsRef.current);
    }, []);
    const updateResult = useCallback(
        (id: string, patch: Partial<CharacterGenerationResult> | ((current: CharacterGenerationResult) => CharacterGenerationResult)) => {
            setResultsBoth((current) => current.map((item) => (item.id === id ? (typeof patch === "function" ? patch(item) : { ...item, ...patch }) : item)));
        },
        [setResultsBoth],
    );
    useEffect(
        () => () => {
            abortRef.current?.abort();
        },
        [],
    );

    const disabledReason = busy
        ? ""
        : !models.length
          ? "暂无已启用的图片模型，请先在模型设置中启用"
          : !selectedModel
            ? "请先选择图片模型"
            : !imageProfile
              ? "当前模型不支持图片生成"
              : !isAiConfigReady(config, selectedModel)
                ? "当前模型配置不完整，请先完成模型设置"
                : settingsIssues.length
                  ? settingsIssues.join("；")
                  : refIssue
                    ? refIssue
                    : promptIssue;

    const buildSnapshot = useCallback(() => {
        return createRecipeSnapshot({
            slots: orderReferences(referencesRef.current),
            styleId,
            shotId,
            language,
            customPrompt,
            negative,
            ratio: effectiveRatio,
            ...(support.qualitySupported ? { quality: effectiveQuality } : {}),
            ...(support.resolutionSupported ? { imageResolution: effectiveResolution } : {}),
            count: effectiveCount,
            ...(selectedModel ? { model: modelOptionName(selectedModel), modelLabel: modelDisplayName(config, selectedModel) } : {}),
            finalPrompt,
            promptEdited,
            savedAt: new Date().toISOString(),
        });
    }, [config, customPrompt, effectiveCount, effectiveQuality, effectiveRatio, effectiveResolution, finalPrompt, language, negative, promptEdited, selectedModel, shotId, styleId, support.qualitySupported, support.resolutionSupported]);

    const handleGenerate = async () => {
        if (busyRef.current) return;
        if (disabledReason) {
            message.warning(disabledReason);
            return;
        }
        if (!selectedModel || !imageProfile) return;
        const snapshotRefs = orderReferences(referencesRef.current);
        const prompt = finalPrompt.trim();
        const logicalModelId = logicalModelIDForConfig({ ...composerConfig, model: selectedModel, imageModel: selectedModel });
        const channel = resolveModelChannel(config, selectedModel);
        const batchId = createClientUUID();
        const resultId = createClientUUID();
        const createdAt = new Date().toISOString();
        const modelLabel = modelDisplayName(config, selectedModel);
        const baseResult: CharacterGenerationResult = {
            id: resultId,
            status: "submitting",
            stage: snapshotRefs.length ? "上传参考图" : "提交任务",
            prompt,
            model: modelOptionName(selectedModel),
            modelLabel,
            parameters: { ...(composerConfig.size ? { size: composerConfig.size } : {}), quality: effectiveQuality, ...(support.resolutionSupported ? { imageResolution: effectiveResolution } : {}), count: effectiveCount },
            count: effectiveCount,
            slots: snapshotRefs,
            styleId,
            shotId,
            language,
            ratio: effectiveRatio,
            createdAt,
            outputs: [],
            ...(logicalModelId ? { logicalModelId } : channel?.id ? { channelId: channel.id } : {}),
        };
        busyRef.current = true;
        setBusy(true);
        setBusyLabel(snapshotRefs.length ? `上传参考图 0/${snapshotRefs.length}` : "提交任务");
        setResultsBoth((current) => [baseResult, ...current]);
        try {
            const upload = await uploadCharacterReferences(snapshotRefs, (done, total) => setBusyLabel(`上传参考图 ${done}/${total}`));
            if (!upload.ok) throw new Error(upload.error);
            setBusyLabel("提交任务");
            updateResult(resultId, { stage: "提交任务" });
            const metadata = {
                version: 1,
                source: "character-studio",
                slots: upload.uploaded.map(({ ref, resourceId }, index) => ({
                    image: index + 1,
                    slot: ref.slot,
                    slotLabel: SLOT_LABELS[ref.slot].zh,
                    lib: ref.lib,
                    assetId: ref.assetId,
                    name: ref.name,
                    angle: ref.angle,
                    angleLabel: ref.angleLabel,
                    variant: ref.variant,
                    imageUrl: ref.imageUrl,
                    resourceId,
                })),
                styleId,
                shotId,
                language,
                negative,
                customPrompt,
                naturalLanguagePrompt: resolveCharacterDescription(customPrompt, snapshotRefs, language),
                finalPrompt: prompt,
                ratio: effectiveRatio,
                quality: effectiveQuality,
                imageResolution: effectiveResolution,
                count: effectiveCount,
                model: modelOptionName(selectedModel),
                modelLabel,
                ...(logicalModelId ? { logicalModelId } : {}),
                ...(channel?.id ? { channelId: channel.id } : {}),
                generatedAt: createdAt,
            };
            const request = buildCharacterTaskRequest({
                config,
                selectedModel,
                prompt,
                ratio: effectiveRatio,
                quality: effectiveQuality,
                imageResolution: effectiveResolution,
                count: effectiveCount,
                references: upload.uploaded.map(({ ref, resourceId }) => ({ resourceId, slot: ref.slot, name: ref.name })),
                metadata,
                batchId,
            });
            if (typeof request === "string") throw new Error(request);
            const task = await submitCharacterTask(request);
            updateResult(resultId, {
                taskId: task.id,
                status: task.status === "succeeded" ? "running" : task.status,
                stage: task.stage || (task.status === "succeeded" ? "解析结果" : "排队中"),
                model: task.model || request.model,
                parameters: { ...request.parameters, ...(request.parameters.size ? { size: request.parameters.size } : {}) },
            });
            const controller = new AbortController();
            abortRef.current = controller;
            const completed = await waitForGenerationTask(task.id, {
                signal: controller.signal,
                initialTask: task,
                intervalMs: 2000,
                onTaskUpdate: (update) => {
                    updateResult(resultId, (current) => ({
                        ...current,
                        status: update.status === "succeeded" ? "running" : update.status,
                        stage: update.status === "succeeded" ? "解析结果" : update.status === "running" ? update.stage || update.mediaStage || "生成中" : update.status === "queued" ? "排队中" : current.stage,
                    }));
                },
            });
            let detail = completed;
            try {
                detail = await queryGenerationTask(task.id);
            } catch {
                /* 保守使用轮询返回值 */
            }
            let outputs = characterOutputsFromTask(detail);
            if (!outputs.length) {
                // 任务已成功但结果图尚在物化：稍等片刻再取一次详情，避免误报“没有结果图片”。
                await new Promise((resolve) => window.setTimeout(resolve, 1500));
                try {
                    const refreshed = await queryGenerationTask(task.id);
                    const refreshedOutputs = characterOutputsFromTask(refreshed);
                    if (refreshedOutputs.length) {
                        detail = refreshed;
                        outputs = refreshedOutputs;
                    }
                } catch {
                    /* 保留首次解析结果 */
                }
            }
            updateResult(resultId, { status: "succeeded", stage: undefined, outputs, completedAt: detail.completedAt || new Date().toISOString(), ...(detail.model ? { model: detail.model } : {}) });
            message.success("人物角色生成完成");
        } catch (error) {
            if (error instanceof DOMException && error.name === "AbortError") {
                // 页面关闭或轮询被中止：任务仍在影策任务中心执行，本页不再更新状态。
            } else if (isGenerationTaskTerminalError(error)) {
                const task = error.task;
                const text = error.message || (task.status === "cancelled" ? "任务已取消" : "生成失败");
                updateResult(resultId, { status: task.status === "cancelled" ? "cancelled" : "failed", error: text, stage: undefined, completedAt: task.completedAt || new Date().toISOString() });
                message.error(text);
            } else {
                const text = errorMessage(error, "生成失败");
                updateResult(resultId, (current) => ({ ...current, status: "failed", error: text, stage: undefined, completedAt: new Date().toISOString() }));
                message.error(text);
            }
        } finally {
            busyRef.current = false;
            setBusy(false);
            setBusyLabel("");
            abortRef.current = null;
        }
    };

    // ---------- 方案（Recipes） ----------
    const [recipes, setRecipes] = useState<CharacterRecipe[]>([]);
    const [recipesLoading, setRecipesLoading] = useState(true);
    const [recipesError, setRecipesError] = useState("");
    const [activeRecipe, setActiveRecipe] = useState<{ id: string; name: string } | null>(null);
    const [recipeModalOpen, setRecipeModalOpen] = useState(false);
    const [recipeName, setRecipeName] = useState("");
    const [savingRecipe, setSavingRecipe] = useState(false);

    const loadRecipes = useCallback(async () => {
        setRecipesLoading(true);
        setRecipesError("");
        try {
            setRecipes(await listCharacterRecipes());
        } catch (error) {
            setRecipesError(errorMessage(error, "方案列表加载失败"));
        } finally {
            setRecipesLoading(false);
        }
    }, []);

    const openRecipeModal = () => {
        const name = activeRecipe?.name || `人物角色方案-${timestampLabel()}`;
        setRecipeName(name);
        setRecipeModalOpen(true);
    };

    const handleSaveRecipe = async () => {
        const name = recipeName.trim();
        if (!name) {
            message.warning("请输入方案名称");
            return;
        }
        if (name.length > 120) {
            message.warning("方案名称不能超过 120 个字符");
            return;
        }
        setSavingRecipe(true);
        try {
            const recipeJson = serializeRecipe(buildSnapshot());
            if (activeRecipe) {
                const saved = await updateCharacterRecipe(activeRecipe.id, { name, recipeJson });
                setRecipes((current) => current.map((item) => (item.id === saved.id ? saved : item)));
                setActiveRecipe({ id: saved.id, name: saved.name });
                message.success("方案已更新");
            } else {
                const saved = await createCharacterRecipe({ name, recipeJson });
                setRecipes((current) => [saved, ...current.filter((item) => item.id !== saved.id)]);
                setActiveRecipe({ id: saved.id, name: saved.name });
                message.success("方案已保存");
            }
            setRecipeModalOpen(false);
        } catch (error) {
            message.error(errorMessage(error, "保存方案失败"));
        } finally {
            setSavingRecipe(false);
        }
    };

    /** 方案与人物角色共用的 recipe 恢复流程；title 用于提示，例如「方案「黑金晚宴」」。 */
    const applyRecipeJson = async (recipeJson: string, options: { title: string; recipe?: CharacterRecipe }): Promise<boolean> => {
        const parsed = parseRecipe(recipeJson);
        if (!parsed.ok) {
            message.error(`${options.title}无法载入：${parsed.error}`);
            return false;
        }
        const snapshot = parsed.recipe;
        const libIds = new Set<string>();
        for (const ref of snapshot.slots) {
            // external（画布带入）不依赖资源目录，直接用 recipe 保存的字段重建，不能去 ensureLibrary。
            if (ref.lib === "external") continue;
            libIds.add(ref.lib);
            if (ref.slot === "pose") {
                libIds.add("poses");
                libIds.add("depths");
            }
        }
        const assetMaps = new Map<string, Map<string, StudioAsset>>();
        await Promise.all(
            [...libIds].map(async (libId) => {
                try {
                    const assets = await catalog.ensureLibrary(libId);
                    assetMaps.set(libId, new Map(assets.map((asset) => [asset.id, asset])));
                } catch {
                    assetMaps.set(libId, new Map());
                }
            }),
        );
        const restored = restoreRecipeReferences(snapshot.slots, (lib, assetId) => assetMaps.get(lib)?.get(assetId), parsed.skipped);
        const rebuilt = restored.references;
        const missing = restored.missing;
        referencesRef.current = rebuilt;
        setReferences(rebuilt);
        setStyleId(snapshot.styleId);
        setShotId(snapshot.shotId);
        setLanguage(snapshot.language);
        setCustomPrompt(snapshot.customPrompt);
        // 旧方案里保存的「干净浅色背景，自然柔和光」默认文案视为自动默认，载入后按当前槽位重新生成，不当作手写描述。
        setCustomPromptEdited(!isDefaultCharacterDescription(snapshot.customPrompt));
        setNegative(snapshot.negative);
        setRatio(snapshot.ratio);
        if (snapshot.quality) setQuality(snapshot.quality);
        if (snapshot.imageResolution) setImageResolution(snapshot.imageResolution);
        setCount(snapshot.count);
        if (snapshot.model) {
            const matched = models.find((item) => item === snapshot.model || modelOptionName(item) === snapshot.model);
            if (matched) {
                updateConfig("imageModel", matched);
                updateConfig("model", matched);
            } else {
                message.info("方案中的模型当前不可用，已沿用当前选择的模型");
            }
        }
        if (snapshot.promptEdited && typeof snapshot.finalPrompt === "string" && snapshot.finalPrompt.trim()) {
            setFinalPrompt(snapshot.finalPrompt);
            setPromptEdited(true);
        } else {
            setPromptEdited(false);
        }
        setActiveRecipe(options.recipe ? { id: options.recipe.id, name: options.recipe.name } : null);
        if (missing > 0) message.warning(`已载入${options.title}，其中 ${missing} 个参考素材在当前资源目录中不存在，已忽略`);
        else message.success(`已载入${options.title}`);
        return true;
    };

    const handleLoadRecipe = async (recipe: CharacterRecipe) => {
        await applyRecipeJson(recipe.recipeJson, { title: `方案「${recipe.name}」`, recipe });
    };

    const handleDeleteRecipe = async (recipe: CharacterRecipe) => {
        if (typeof window !== "undefined" && !window.confirm(`删除方案「${recipe.name}」？删除后不可恢复。`)) return;
        try {
            await deleteCharacterRecipe(recipe.id);
            setRecipes((current) => current.filter((item) => item.id !== recipe.id));
            setActiveRecipe((current) => (current?.id === recipe.id ? null : current));
            message.success("方案已删除");
        } catch (error) {
            message.error(errorMessage(error, "删除方案失败"));
        }
    };

    // ---------- 人物角色 ----------
    const [roles, setRoles] = useState<CharacterRole[]>([]);
    const [rolesLoading, setRolesLoading] = useState(true);
    const [rolesError, setRolesError] = useState("");
    const [roleModal, setRoleModal] = useState<{ result: CharacterGenerationResult } | null>(null);
    const [roleName, setRoleName] = useState("");
    const [roleCoverIndex, setRoleCoverIndex] = useState(0);
    const [savingRole, setSavingRole] = useState(false);

    const loadRoles = useCallback(async () => {
        setRolesLoading(true);
        setRolesError("");
        try {
            setRoles(await listCharacterRoles());
        } catch (error) {
            setRolesError(errorMessage(error, "角色列表加载失败"));
        } finally {
            setRolesLoading(false);
        }
    }, []);

    useEffect(() => {
        void loadRecipes();
        void loadRoles();
    }, [loadRecipes, loadRoles]);

    // ?role=<roleId>：角色列表加载完成后按与「载入方案」相同的流程恢复 recipe，并清掉 role 参数避免刷新反复载入。
    useEffect(() => {
        const roleId = deepLink.roleId;
        if (!roleId || rolesLoading) return;
        if (handledRoleLinkRef.current === roleId) return;
        // 角色列表可能早于 /yizi manifest 返回；等资源目录就绪再查库重建参考，否则全部参考会被当成目录中不存在而丢弃。
        if (catalog.status === "loading") return;
        handledRoleLinkRef.current = roleId;
        const clearRoleParam = () => {
            const next = withoutSearchParam(searchParams, "role");
            if (next.toString() !== searchParams.toString()) setSearchParams(next, { replace: true });
        };
        if (rolesError) {
            message.error(`人物角色载入失败：${rolesError}`);
            clearRoleParam();
            return;
        }
        const role = roles.find((item) => item.id === roleId);
        if (!role) {
            message.error("未找到该人物角色，可能已被删除");
            clearRoleParam();
            return;
        }
        void (async () => {
            try {
                await applyRecipeJson(role.recipeJson, { title: `人物角色「${role.name}」` });
            } catch (error) {
                message.error(errorMessage(error, "人物角色载入失败"));
            } finally {
                clearRoleParam();
            }
        })();
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [catalog.status, deepLink.roleId, roles, rolesError, rolesLoading, searchParams, setSearchParams]);

    // ?recipeId=<recipeId>：方案列表加载完成且资源目录就绪后，按与「载入方案」相同的流程恢复 recipe，并清掉 recipeId 参数避免刷新反复载入。
    // 与 ?role= 同时出现时 role 优先：丢弃 recipeId 参数、不载入方案，避免两个 effect 相互覆盖。
    useEffect(() => {
        const recipeId = deepLink.recipeId;
        if (!recipeId) return;
        const clearRecipeParam = () => {
            const next = withoutSearchParam(searchParams, "recipeId");
            if (next.toString() !== searchParams.toString()) setSearchParams(next, { replace: true });
        };
        if (deepLink.roleId) {
            handledRecipeLinkRef.current = recipeId;
            clearRecipeParam();
            return;
        }
        if (recipesLoading) return;
        if (handledRecipeLinkRef.current === recipeId) return;
        // 方案列表可能早于 /yizi manifest 返回；等资源目录就绪再查库重建参考，否则全部参考会被当成目录中不存在而丢弃。
        if (catalog.status === "loading") return;
        handledRecipeLinkRef.current = recipeId;
        if (recipesError) {
            message.error(`方案载入失败：${recipesError}`);
            clearRecipeParam();
            return;
        }
        const recipe = recipes.find((item) => item.id === recipeId);
        if (!recipe) {
            message.error("未找到该方案，可能已被删除");
            clearRecipeParam();
            return;
        }
        void (async () => {
            try {
                await applyRecipeJson(recipe.recipeJson, { title: `方案「${recipe.name}」`, recipe });
            } catch (error) {
                message.error(errorMessage(error, "方案载入失败"));
            } finally {
                clearRecipeParam();
            }
        })();
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [catalog.status, deepLink.recipeId, deepLink.roleId, recipes, recipesError, recipesLoading, searchParams, setSearchParams]);

    const openRoleModal = (result: CharacterGenerationResult) => {
        const ids = resourceIdsFromOutputs(result.outputs);
        if (!ids.length) {
            message.warning("未解析到结果图的资源编号，暂时无法保存为人物角色");
            return;
        }
        setRoleModal({ result });
        setRoleName(result.modelLabel ? `人物角色-${timestampLabel()}` : `人物角色-${timestampLabel()}`);
        setRoleCoverIndex(0);
    };

    const handleSaveRole = async () => {
        if (!roleModal) return;
        const name = roleName.trim();
        if (!name) {
            message.warning("请输入人物角色名称");
            return;
        }
        if (name.length > 120) {
            message.warning("人物角色名称不能超过 120 个字符");
            return;
        }
        const result = roleModal.result;
        const ids = resourceIdsFromOutputs(result.outputs);
        if (!ids.length) {
            message.error("未解析到结果图的资源编号，无法保存");
            return;
        }
        const cover = ids[Math.min(Math.max(0, roleCoverIndex), ids.length - 1)];
        setSavingRole(true);
        try {
            const current = buildSnapshot();
            const recipeJson = serializeRecipe({
                ...current,
                slots: orderReferences(result.slots),
                styleId: result.styleId,
                shotId: result.shotId,
                language: result.language,
                ratio: result.ratio || current.ratio,
                count: result.count,
                model: result.model,
                modelLabel: result.modelLabel,
                finalPrompt: result.prompt,
                savedAt: new Date().toISOString(),
            });
            const modelSnapshotJson = JSON.stringify({
                model: result.model,
                modelLabel: result.modelLabel,
                ...(result.logicalModelId ? { logicalModelId: result.logicalModelId } : {}),
                ...(result.channelId ? { channelId: result.channelId } : {}),
                parameters: result.parameters,
                generatedAt: result.completedAt || result.createdAt,
                taskId: result.taskId,
            });
            const role = await createCharacterRole({
                name,
                coverResourceId: cover,
                imageResourceIdsJson: JSON.stringify(ids),
                recipeJson,
                modelSnapshotJson,
            });
            setRoles((currentRoles) => [role, ...currentRoles.filter((item) => item.id !== role.id)]);
            setRoleModal(null);
            message.success(`已保存人物角色「${role.name}」`);
        } catch (error) {
            message.error(errorMessage(error, "保存人物角色失败"));
        } finally {
            setSavingRole(false);
        }
    };

    const handleDeleteRole = async (role: CharacterRole) => {
        if (typeof window !== "undefined" && !window.confirm(`删除人物角色「${role.name}」？删除后不可恢复。`)) return;
        try {
            await deleteCharacterRole(role.id);
            setRoles((current) => current.filter((item) => item.id !== role.id));
            message.success("人物角色已删除");
        } catch (error) {
            message.error(errorMessage(error, "删除人物角色失败"));
        }
    };

    // ---------- 结果操作 ----------
    const handleDownload = async (result: CharacterGenerationResult, output: CharacterOutput, index: number) => {
        const fileName = `人物角色_${fileStamp(new Date(result.createdAt))}_${pad2(index + 1)}.png`;
        try {
            const resourceId = resourceIdFromOutput(output);
            if (resourceId) await downloadBrowserMedia({ fileName, storageKey: resourceStorageKey(resourceId), variant: "original" });
            else startBrowserDownload(output.url, fileName);
        } catch (error) {
            message.error(errorMessage(error, "下载失败"));
        }
    };

    const handleCopyPrompt = (text: string) => {
        copyText(text)
            .then(() => message.success("已复制提示词"))
            .catch(() => message.warning("复制失败，请手动选中提示词复制"));
    };

    // ---------- 结果卡「下一步」 ----------
    const [canvasTarget, setCanvasTarget] = useState<ResultNextTarget | null>(null);
    const [canvasSending, setCanvasSending] = useState(false);
    const [canvasError, setCanvasError] = useState("");
    const [dramaTarget, setDramaTarget] = useState<ResultNextTarget | null>(null);

    const resultOutputLabel = (result: CharacterGenerationResult, output: CharacterOutput): string => {
        const index = result.outputs.indexOf(output);
        return `结果 ${index >= 0 ? index + 1 : 1}`;
    };

    const handleMakeVideo = (_result: CharacterGenerationResult, output: CharacterOutput) => {
        const resourceId = resourceIdFromOutput(output);
        if (!resourceId) {
            message.warning("未解析到结果图的资源编号，暂时无法做成视频");
            return;
        }
        navigate(`/toolbox/video?ref=${encodeURIComponent(resourceId)}`);
    };

    const openCanvasSend = (result: CharacterGenerationResult, output: CharacterOutput) => {
        const resourceId = resourceIdFromOutput(output);
        if (!resourceId) {
            message.warning("未解析到结果图的资源编号，暂时无法发送到画布");
            return;
        }
        setCanvasError("");
        setCanvasTarget({
            resourceId,
            title: characterResultAssetTitle(new Date(result.createdAt)),
            resultLabel: resultOutputLabel(result, output),
            result,
            output,
        });
    };

    const openDramaSend = (result: CharacterGenerationResult, output: CharacterOutput) => {
        const resourceId = resourceIdFromOutput(output);
        if (!resourceId) {
            message.warning("未解析到结果图的资源编号，暂时无法用于短剧角色");
            return;
        }
        setDramaTarget({
            resourceId,
            title: characterResultAssetTitle(new Date(result.createdAt)),
            resultLabel: resultOutputLabel(result, output),
            result,
            output,
        });
    };

    /** 保证结果图已登记为本机素材并持久化（登录时同时同步到云端）后才允许跳转画布。 */
    const ensureResultAssetForHandoff = async (target: ResultNextTarget): Promise<string> => {
        const storageKey = `resource:${target.resourceId}`;
        const existing = useAssetStore.getState().assets.find((asset) => asset.kind === "image" && asset.data.storageKey === storageKey);
        let assetId: string;
        if (existing) {
            assetId = existing.id;
        } else {
            const meta = await resolveCharacterResultImageMeta(target.resourceId, target.output.mimeType);
            const input = buildCharacterResultImageAsset({
                resourceId: target.resourceId,
                title: target.title,
                width: meta.width,
                height: meta.height,
                bytes: meta.bytes,
                mimeType: meta.mimeType,
                resultId: target.result.id,
                ...(target.result.taskId ? { taskId: target.result.taskId } : {}),
            });
            assetId = useAssetStore.getState().addAsset(input);
        }
        await flushAssetStorePersistence();
        if (useUserStore.getState().user?.id) {
            try {
                await saveRemoteUserDataNow([]);
            } catch (error) {
                throw new Error(`结果图已写入本机素材库，但同步到云端失败：${errorMessage(error, "请检查网络后重试")}`);
            }
        }
        return assetId;
    };

    const handleCanvasSend = async (canvasId: string | null) => {
        if (!canvasTarget || canvasSending) return;
        setCanvasSending(true);
        setCanvasError("");
        try {
            const assetId = await ensureResultAssetForHandoff(canvasTarget);
            const path = characterCanvasHandoffPath(assetId, canvasId);
            setCanvasTarget(null);
            navigate(path);
        } catch (error) {
            const text = errorMessage(error, "发送到画布失败");
            setCanvasError(text);
            message.error(text);
        } finally {
            setCanvasSending(false);
        }
    };

    const activeClassSummary = useMemo(() => orderedRefs.map((ref) => `${SLOT_LABELS[ref.slot].zh}·${ref.name}`).join(" / "), [orderedRefs]);

    return (
        <WorkspacePage fluid scroll={false} className="cs-page">
            <div className="cs-shell">
                <header className="cs-page-head">
                    <div className="cs-page-title">
                        <h1>人物角色创作</h1>
                        <p>选四类参考，组合生成完整人物角色；生成的图可保存为角色资产，后续再去画布或短剧继续创作。</p>
                    </div>
                    <div className="cs-page-actions">
                        <RecipeMenu
                            recipes={recipes}
                            loading={recipesLoading}
                            error={recipesError}
                            activeRecipeId={activeRecipe?.id || null}
                            busy={busy || savingRecipe}
                            onReload={() => void loadRecipes()}
                            onSave={openRecipeModal}
                            onLoad={(recipe) => void handleLoadRecipe(recipe)}
                            onDelete={(recipe) => void handleDeleteRecipe(recipe)}
                        />
                        <RoleMenu roles={roles} loading={rolesLoading} error={rolesError} onReload={() => void loadRoles()} onDelete={(role) => void handleDeleteRole(role)} onPreview={(src, title) => setPreview({ src, title })} />
                    </div>
                </header>

                {deepLink.drama ? (
                    <div className="cs-banner is-info cs-context-banner" role="status">
                        <span>从短剧带入：角色 {deepLink.drama.castName}；生成完成后可在结果卡点击「用于短剧角色」回填。</span>
                    </div>
                ) : null}

                <div className="cs-body">
                    <div className="cs-left">
                        <SlotBoard
                            references={references}
                            support={support}
                            showAdult={showAdult}
                            onToggleAdult={handleToggleAdult}
                            onOpenPicker={openPicker}
                            onRemove={handleRemoveReference}
                            onSwitchVariant={handleSwitchVariant}
                            onClear={handleClearReferences}
                            onPreview={(src, title) => setPreview({ src, title })}
                            catalogStatus={catalog.status}
                            catalogError={catalog.error}
                            catalogVersion={catalog.manifest?.version}
                            onReloadCatalog={catalog.reload}
                        />
                        <ResultGallery
                            results={results}
                            onPreview={(src, title) => setPreview({ src, title })}
                            onDownload={(result, output, index) => void handleDownload(result, output, index)}
                            onCopyPrompt={handleCopyPrompt}
                            onSaveRole={openRoleModal}
                            onMakeVideo={handleMakeVideo}
                            onSendToCanvas={openCanvasSend}
                            onUseForDrama={openDramaSend}
                        />
                    </div>

                    <aside className="cs-right" aria-label="生成设置">
                        <div className="cs-right-head">
                            <h2>生成设置</h2>
                            <span className="cs-hint" title={activeClassSummary || undefined}>
                                {totalRefs ? `已选 ${totalRefs} 张参考` : "未选参考，可纯文字生成"}
                            </span>
                        </div>
                        <div className="cs-right-scroll">
                            <SettingsPanel
                                config={config}
                                models={models}
                                selectedModel={selectedModel}
                                onSelectModel={(model) => {
                                    updateConfig("imageModel", model);
                                    updateConfig("model", model);
                                }}
                                imageProfile={imageProfile}
                                support={support}
                                modelRequirements={modelRequirements}
                                language={language}
                                onLanguageChange={handleLanguageChange}
                                customPrompt={customPrompt}
                                onCustomPromptChange={handleCustomPromptChange}
                                defaultDescription={defaultDescription}
                                styleId={styleId}
                                onStyleIdChange={setStyleId}
                                shotId={shotId}
                                onShotIdChange={setShotId}
                                negative={negative}
                                onNegativeChange={setNegative}
                                finalPrompt={finalPrompt}
                                onFinalPromptChange={handleFinalPromptChange}
                                promptEdited={promptEdited}
                                onResetPrompt={handleResetPrompt}
                                onCopyPrompt={() => handleCopyPrompt(finalPrompt)}
                                ratio={effectiveRatio}
                                quality={effectiveQuality}
                                imageResolution={effectiveResolution}
                                onImageSettingsChange={(size, nextQuality, resolution) => {
                                    setRatio(size);
                                    if (nextQuality !== undefined) setQuality(nextQuality);
                                    if (resolution !== undefined) setImageResolution(resolution);
                                }}
                                onQualityChange={setQuality}
                                count={effectiveCount}
                                onCountChange={setCount}
                            />
                        </div>
                        <footer className="cs-footer">
                            <div className="cs-estimate" aria-live="polite">
                                <strong>{estimateLabel || `${effectiveCount} 张`}</strong>
                                <span>
                                    {busy
                                        ? busyLabel || "生成中…"
                                        : disabledReason
                                          ? disabledReason
                                          : `${effectiveCount} 张 · ${totalRefs} 张参考${support.resolutionSupported && effectiveResolution !== "auto" ? ` · ${effectiveResolution.toUpperCase()}` : ""}`}
                                </span>
                            </div>
                            <Tooltip title={disabledReason || ""}>
                                <span className="cs-submit-wrap">
                                    <Button type="primary" size="large" className="cs-submit" loading={busy} disabled={Boolean(disabledReason) || busy} onClick={() => void handleGenerate()}>
                                        {busy ? busyLabel || "生成中…" : effectiveCount > 1 ? `生成 ${effectiveCount} 张` : "生成人物角色"}
                                    </Button>
                                </span>
                            </Tooltip>
                        </footer>
                    </aside>
                </div>
            </div>

            <ResourcePickerDrawer open={pickerOpen} targetSlot={pickerSlot} catalog={catalog} references={references} support={support} showAdult={showAdult} onAddReference={handleAddReference} onClose={() => setPickerOpen(false)} />

            <AppModal open={Boolean(preview)} onCancel={() => setPreview(null)} footer={null} width={820} centered destroyOnHidden className="cs-preview-modal" title={preview?.title || "预览"}>
                {preview ? (
                    <div className="cs-preview-single">
                        <img src={preview.src} alt={preview.title} loading="lazy" decoding="async" />
                    </div>
                ) : null}
            </AppModal>

            <AppModal
                open={recipeModalOpen}
                onCancel={() => setRecipeModalOpen(false)}
                onOk={() => void handleSaveRecipe()}
                confirmLoading={savingRecipe}
                okText="保存"
                cancelText="取消"
                destroyOnHidden
                title={activeRecipe ? "保存方案（更新）" : "保存方案"}
                width={460}
            >
                <div className="cs-modal-form">
                    <label htmlFor="cs-recipe-name">方案名称</label>
                    <Input id="cs-recipe-name" value={recipeName} onChange={(event) => setRecipeName(event.target.value)} maxLength={120} showCount placeholder="例如：黑金晚宴" onPressEnter={() => void handleSaveRecipe()} autoFocus />
                    <p className="cs-hint">保存当前参考槽位、风格、镜头、提示词、画幅与模型；之后可在「我的方案」中一键载入并重新生成。</p>
                </div>
            </AppModal>

            <AppModal open={Boolean(roleModal)} onCancel={() => setRoleModal(null)} onOk={() => void handleSaveRole()} confirmLoading={savingRole} okText="保存人物角色" cancelText="取消" destroyOnHidden title="保存为人物角色" width={520}>
                {roleModal ? (
                    <div className="cs-modal-form">
                        <label htmlFor="cs-role-name">人物角色名称</label>
                        <Input id="cs-role-name" value={roleName} onChange={(event) => setRoleName(event.target.value)} maxLength={120} showCount placeholder="例如：黑金晚宴·歌姬" onPressEnter={() => void handleSaveRole()} autoFocus />
                        <span className="cs-field-label">选择主图（封面）</span>
                        <div className="cs-role-covers" role="radiogroup" aria-label="选择主图">
                            {roleModal.result.outputs.map((output, index) => (
                                <button
                                    key={`${output.url}-${index}`}
                                    type="button"
                                    role="radio"
                                    aria-checked={roleCoverIndex === index}
                                    aria-pressed={roleCoverIndex === index}
                                    className={roleCoverIndex === index ? "cs-role-cover-option is-active" : "cs-role-cover-option"}
                                    onClick={() => setRoleCoverIndex(index)}
                                >
                                    <img src={output.thumbUrl || output.url} alt={`结果 ${index + 1}`} loading="lazy" decoding="async" />
                                    <span>{roleCoverIndex === index ? "主图" : `结果 ${index + 1}`}</span>
                                </button>
                            ))}
                        </div>
                        <p className="cs-hint">将保存当前生成结果的资源编号、提示词配方与模型参数快照；同一结果的全部图片都会记录到角色中。</p>
                    </div>
                ) : null}
            </AppModal>

            <CanvasHandoffModal
                open={Boolean(canvasTarget)}
                target={canvasTarget}
                busy={canvasSending}
                error={canvasError}
                onCancel={() => {
                    if (canvasSending) return;
                    setCanvasTarget(null);
                    setCanvasError("");
                }}
                onSend={(canvasId) => void handleCanvasSend(canvasId)}
            />

            <DramaCastModal open={Boolean(dramaTarget)} target={dramaTarget} context={deepLink.drama} onCancel={() => setDramaTarget(null)} />
        </WorkspacePage>
    );
}
