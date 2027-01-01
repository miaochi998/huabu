import type { SelectedReference } from "./catalog";

export type CharacterResultOutput = {
    resourceId?: string;
    url: string;
    thumbUrl?: string;
    mimeType?: string;
};

export type CharacterResultStatus = "submitting" | "queued" | "running" | "succeeded" | "failed" | "cancelled";

/** 当前页面会话内的一次生成（含槽位快照、最终提示词、模型与任务编号）。 */
export type CharacterGenerationResult = {
    id: string;
    taskId?: string;
    status: CharacterResultStatus;
    stage?: string;
    error?: string;
    prompt: string;
    model: string;
    modelLabel: string;
    parameters: Record<string, unknown>;
    count: number;
    /** 提交时冻结的参考图（按固定顺序）与参数快照。 */
    slots: SelectedReference[];
    styleId: string | null;
    shotId: string | null;
    language: "zh" | "en";
    ratio?: string;
    createdAt: string;
    completedAt?: string;
    outputs: CharacterResultOutput[];
    logicalModelId?: string;
    channelId?: string;
};
