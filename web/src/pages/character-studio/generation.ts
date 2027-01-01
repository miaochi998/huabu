/**
 * 人物角色创作 · 生成任务边界。
 *
 * - 参考图：静态目录图 → fetch → blob → uploadResourceFile 转为当前用户资源；同一 URL 在同一用户下复用 resourceId。
 *   外部带入（lib=external）已是用户资源，直接复用 assetId/resourceId，不重复上传。
 * - 路由：与生图工作台一致（逻辑模型/系统渠道 → createWorkbenchTask；自定义渠道 → prepareBackendGenerationTask + createGenerationTask）。
 * - 结果：复用生图工作台的 workbenchTaskOutputs 解析 resultJson / previewUrl。
 * 不硬编码任何模型名、渠道或价格。
 */

import { createClientUUID } from "@/lib/client-id";
import { modelCapabilityConfigFor } from "@/lib/model-capabilities";
import { mediaSettingIssues } from "@/lib/media-settings";
import { getActiveUserScope } from "@/lib/user-scope";
import { workbenchTaskOutputs } from "@/pages/workbench/workbench-batches";
import { prepareBackendGenerationTask } from "@/services/api/generation-task";
import { resourceStorageKey, uploadResourceFile } from "@/services/api/resources";
import { createGenerationTask, type GenerationTask } from "@/services/api/task-center";
import { createWorkbenchTask } from "@/services/api/workbench";
import { logicalModelIDForConfig, modelOptionName, resolveModelChannel, resolveModelRequestConfig, type AiConfig } from "@/stores/use-config-store";

import type { CharacterSlotKind, SelectedReference } from "./catalog";
import { isExternalReference } from "./external-reference";
import { buildCharacterImageParameters, getCharacterModelSupport, referenceCountIssue } from "./model-support";

const referenceUploadCache = new Map<string, string>();
const RESOURCE_FILE_URL = /\/resources\/([A-Za-z0-9_-]{1,80})\/file(?:[?#]|$)/;

function errorMessage(error: unknown, fallback: string): string {
    return error instanceof Error && error.message ? error.message : fallback;
}

function uploadCacheKey(imageUrl: string): string {
    let scope = "";
    try {
        scope = getActiveUserScope();
    } catch {
        scope = "anonymous";
    }
    return `${scope}|${imageUrl}`;
}

/** 仅测试/退出登录清理使用。 */
export function clearCharacterReferenceUploadCache() {
    referenceUploadCache.clear();
}

export function cachedReferenceResourceId(imageUrl: string): string | undefined {
    return referenceUploadCache.get(uploadCacheKey(imageUrl));
}

export function characterReferenceFileName(imageUrl: string, slot: CharacterSlotKind, index: number): string {
    const path = imageUrl.split(/[?#]/, 1)[0];
    const rawBase = path.substring(path.lastIndexOf("/") + 1);
    let decoded = rawBase;
    try {
        decoded = decodeURIComponent(rawBase);
    } catch {
        decoded = rawBase;
    }
    const safe = decoded.replace(/[^A-Za-z0-9._-]+/g, "_").replace(/^_+|_+$/g, "");
    const suffix = safe && /\.[A-Za-z0-9]{2,5}$/.test(safe) ? safe : `${safe || "ref"}.webp`;
    return `character-studio-${slot}-${index + 1}-${suffix}`.slice(0, 120);
}

/** 读取静态参考图并上传为当前用户资源；相同图片 URL 复用缓存的 resourceId。 */
export async function uploadCharacterReference(imageUrl: string, slot: CharacterSlotKind, index: number, signal?: AbortSignal): Promise<string> {
    const key = uploadCacheKey(imageUrl);
    const cached = referenceUploadCache.get(key);
    if (cached) return cached;
    let response: Response;
    try {
        response = await fetch(imageUrl, { credentials: "same-origin", signal });
    } catch (error) {
        if (signal?.aborted) throw new DOMException("Aborted", "AbortError");
        throw new Error(`读取参考图失败：${errorMessage(error, "网络错误")}`);
    }
    if (!response.ok) throw new Error(`读取参考图失败（HTTP ${response.status}）`);
    const blob = await response.blob();
    if (!blob.size) throw new Error("参考图内容为空");
    const resource = await uploadResourceFile(blob, "image", { fileName: characterReferenceFileName(imageUrl, slot, index) });
    if (!resource?.id) throw new Error("参考图上传后未返回资源编号");
    referenceUploadCache.set(key, resource.id);
    return resource.id;
}

export type UploadedReference = {
    ref: SelectedReference;
    resourceId: string;
};

export type ReferenceUploadResult = { ok: true; uploaded: UploadedReference[] } | { ok: false; error: string };

/**
 * 并行上传全部参考图；外部带入（lib=external 且 assetId 合法）已经是资源，直接复用 resourceId。
 * 任一失败即整体失败（调用方不得提交生成）。
 * 返回失败详情而不是抛出，便于页面展示明确错误。
 */
export async function uploadCharacterReferences(refs: readonly SelectedReference[], onProgress?: (done: number, total: number) => void, signal?: AbortSignal): Promise<ReferenceUploadResult> {
    const total = refs.length;
    if (!total) return { ok: true, uploaded: [] };
    const uploaded: Array<UploadedReference | undefined> = new Array(total);
    const failures: string[] = [];
    let done = 0;
    await Promise.all(
        refs.map(async (ref, index) => {
            try {
                if (signal?.aborted) throw new DOMException("Aborted", "AbortError");
                const resourceId = isExternalReference(ref) ? ref.assetId : await uploadCharacterReference(ref.imageUrl, ref.slot, index, signal);
                uploaded[index] = { ref, resourceId };
            } catch (error) {
                if (signal?.aborted) {
                    failures.push(`${ref.name || ref.assetId}：已取消`);
                } else {
                    failures.push(`${ref.name || ref.assetId}：${errorMessage(error, "上传失败")}`);
                }
            } finally {
                done += 1;
                onProgress?.(done, total);
            }
        }),
    );
    if (failures.length) {
        return { ok: false, error: `参考图上传失败，未提交生成：${failures.join("；")}` };
    }
    return { ok: true, uploaded: uploaded.filter((item): item is UploadedReference => Boolean(item)) };
}

export type CharacterTaskReferenceInput = {
    resourceId: string;
    slot: CharacterSlotKind;
    name: string;
};

export type CharacterTaskRequest = {
    route: "workbench" | "tasks";
    prompt: string;
    model: string;
    logicalModelId?: string;
    channelId?: string;
    parameters: Record<string, unknown>;
    references: Array<{ resourceId: string; kind: "image"; role: "reference" }>;
    referenceNames: string[];
    count: number;
    batch: { id: string; index: number; count: number };
    generationConfig: AiConfig;
    metadata: Record<string, unknown>;
};

export type CharacterTaskRequestInput = {
    config: AiConfig;
    selectedModel: string;
    prompt: string;
    ratio: string;
    quality: string;
    imageResolution: string;
    count: number;
    references: readonly CharacterTaskReferenceInput[];
    metadata?: Record<string, unknown>;
    batchId?: string;
};

/** 校验并组装与生图工作台同口径的任务请求；返回字符串表示不可提交的原因。 */
export function buildCharacterTaskRequest(input: CharacterTaskRequestInput): CharacterTaskRequest | string {
    const selectedModel = input.selectedModel;
    if (!selectedModel) return "请先选择可用的图片模型";
    const imageProfile = modelCapabilityConfigFor(input.config, selectedModel).image;
    if (!imageProfile) return "当前模型不支持图片生成";
    const support = getCharacterModelSupport(imageProfile);
    const refIssue = referenceCountIssue(input.references.length, support);
    if (refIssue) return refIssue;
    if (input.references.some((reference) => !reference.resourceId)) return "存在未上传成功的参考图，请重试";
    const prompt = input.prompt.trim();
    if (!prompt) return "最终提示词不能为空";
    if (prompt.length > support.promptMaxChars) return `最终提示词超过当前模型上限（${support.promptMaxChars} 字符）`;
    const count = Math.max(1, Math.min(support.maxCount, Math.floor(Number(input.count)) || 1));
    const baseConfig: AiConfig = { ...input.config, model: selectedModel, imageModel: selectedModel };
    const interfaceType = resolveModelRequestConfig(baseConfig, selectedModel).interfaceType;
    const { parameters, normalized } = buildCharacterImageParameters(
        imageProfile,
        {
            ratio: input.ratio,
            quality: input.quality,
            imageResolution: input.imageResolution,
            count,
            imageParameters: input.config.imageParameters,
            transparentBackground: input.config.transparentBackground,
        },
        interfaceType,
    );
    const generationConfig: AiConfig = {
        ...baseConfig,
        size: normalized.size || input.ratio,
        quality: normalized.quality || "auto",
        imageResolution: normalized.imageResolution || "auto",
        ...(normalized.imageParameters ? { imageParameters: normalized.imageParameters } : {}),
        count: String(count),
    };
    const issues = mediaSettingIssues(generationConfig, "image", selectedModel);
    if (issues.length) return issues.map((issue) => issue.message).join("；");
    const logicalModelId = logicalModelIDForConfig(generationConfig);
    const channel = resolveModelChannel(generationConfig, selectedModel);
    const route: "workbench" | "tasks" = logicalModelId || channel?.scope === "system" ? "workbench" : "tasks";
    const batch = { id: input.batchId || createClientUUID(), index: 0, count: 1 };
    return {
        route,
        prompt,
        model: modelOptionName(selectedModel),
        ...(logicalModelId ? { logicalModelId } : channel?.id ? { channelId: channel.id } : {}),
        parameters: { ...parameters, count },
        references: input.references.map((reference) => ({ resourceId: reference.resourceId, kind: "image" as const, role: "reference" as const })),
        referenceNames: input.references.map((reference) => reference.name || "参考图"),
        count,
        batch,
        generationConfig,
        metadata: input.metadata || {},
    };
}

/** 提交影策生成任务（路由与生图工作台一致）。 */
export async function submitCharacterTask(request: CharacterTaskRequest): Promise<GenerationTask> {
    if (request.route === "workbench") {
        const created = await createWorkbenchTask({
            kind: "image",
            prompt: request.prompt,
            model: request.model,
            ...(request.logicalModelId ? { logicalModelId: request.logicalModelId } : { channelId: request.channelId }),
            parameters: { ...request.parameters, count: request.count },
            references: request.references,
            batch: request.batch,
        });
        return created;
    }
    const taskInput = await prepareBackendGenerationTask({
        mode: "image",
        prompt: request.prompt,
        config: request.generationConfig,
        referenceImages: request.references.map((reference, index) => ({
            id: createClientUUID(),
            name: request.referenceNames[index] || `参考图 ${index + 1}`,
            type: "image/*",
            dataUrl: "",
            storageKey: resourceStorageKey(reference.resourceId),
            role: "reference" as const,
        })),
        referenceVideos: [],
        referenceAudios: [],
        metadata: {
            source: "character-studio",
            ...request.metadata,
        },
    });
    return createGenerationTask(taskInput);
}

export type CharacterOutput = {
    resourceId?: string;
    url: string;
    thumbUrl?: string;
    mimeType?: string;
};

/** 从任务详情解析生成图（优先 resultJson.images，其次 previewUrl）。 */
export function characterOutputsFromTask(task: GenerationTask): CharacterOutput[] {
    return workbenchTaskOutputs(task, "image", task).map((output) => ({
        ...(output.resourceId ? { resourceId: output.resourceId } : {}),
        url: output.url,
        thumbUrl: output.thumbUrl,
        ...(output.mimeType ? { mimeType: output.mimeType } : {}),
    }));
}

export function resourceIdFromOutput(output: Pick<CharacterOutput, "resourceId" | "url">): string {
    if (output.resourceId) return output.resourceId;
    return RESOURCE_FILE_URL.exec(output.url || "")?.[1] || "";
}

/** 结果图片的资源 ID 列表（去重，保持顺序）。 */
export function resourceIdsFromOutputs(outputs: readonly CharacterOutput[]): string[] {
    const ids: string[] = [];
    for (const output of outputs) {
        const id = resourceIdFromOutput(output);
        if (id && !ids.includes(id)) ids.push(id);
    }
    return ids;
}
