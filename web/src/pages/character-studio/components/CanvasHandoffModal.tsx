import { useEffect, useMemo, useState } from "react";

import { AppModal } from "@/components/ui/product/app-modal/app-modal";
import { cn } from "@/lib/utils";
import { listRemoteCanvasProjectsPage } from "@/services/api/user-data";
import { useCanvasStore } from "@/stores/canvas/use-canvas-store";
import { useUserStore } from "@/stores/use-user-store";

export type CanvasHandoffTarget = {
    resourceId: string;
    title: string;
    resultLabel: string;
};

type CanvasOption = {
    id: string;
    title: string;
    updatedAt: string;
    nodeCount: number;
};

export type CanvasHandoffModalProps = {
    open: boolean;
    target: CanvasHandoffTarget | null;
    busy: boolean;
    error: string;
    onCancel: () => void;
    onSend: (canvasId: string | null) => void;
};

function errorMessage(error: unknown, fallback: string): string {
    return error instanceof Error && error.message ? error.message : fallback;
}

function formatTime(value: string | undefined): string {
    if (!value) return "";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;
    try {
        return new Intl.DateTimeFormat("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false }).format(date);
    } catch {
        return date.toLocaleString();
    }
}

export function CanvasHandoffModal({ open, target, busy, error, onCancel, onSend }: CanvasHandoffModalProps) {
    const userId = useUserStore((state) => state.user?.id);
    const localProjects = useCanvasStore((state) => state.projects);
    const [remoteCanvases, setRemoteCanvases] = useState<CanvasOption[]>([]);
    const [loading, setLoading] = useState(false);
    const [loadError, setLoadError] = useState("");
    const [reloadToken, setReloadToken] = useState(0);
    const [selectedId, setSelectedId] = useState<string | null>(null);

    useEffect(() => {
        if (!open) return;
        setSelectedId(null);
    }, [open, target?.resourceId]);

    useEffect(() => {
        if (!open || !userId) {
            setRemoteCanvases([]);
            setLoading(false);
            setLoadError("");
            return;
        }
        const controller = new AbortController();
        setLoading(true);
        setLoadError("");
        listRemoteCanvasProjectsPage({ page: 1, pageSize: 50, sort: "updated", signal: controller.signal })
            .then((page) => {
                if (controller.signal.aborted) return;
                setRemoteCanvases(
                    (Array.isArray(page?.projects) ? page.projects : []).map((project) => ({
                        id: project.id,
                        title: project.title || "未命名画布",
                        updatedAt: project.updatedAt || "",
                        nodeCount: Number(project.nodeCount) || 0,
                    })),
                );
            })
            .catch((cause) => {
                if (controller.signal.aborted) return;
                setLoadError(errorMessage(cause, "画布列表加载失败"));
                setRemoteCanvases([]);
            })
            .finally(() => {
                if (!controller.signal.aborted) setLoading(false);
            });
        return () => controller.abort();
    }, [open, reloadToken, userId]);

    const localCanvases = useMemo<CanvasOption[]>(() => {
        if (userId) return [];
        return localProjects
            .map((project) => ({
                id: project.id,
                title: project.title || "未命名画布",
                updatedAt: project.updatedAt || "",
                nodeCount: Array.isArray(project.nodes) ? project.nodes.length : 0,
            }))
            .sort((left, right) => new Date(right.updatedAt).getTime() - new Date(left.updatedAt).getTime());
    }, [localProjects, userId]);

    const canvases = userId ? remoteCanvases : localCanvases;

    return (
        <AppModal
            open={open}
            onCancel={busy ? undefined : onCancel}
            onOk={() => onSend(selectedId)}
            okText="发送到画布"
            cancelText="取消"
            confirmLoading={busy}
            okButtonProps={{ disabled: busy }}
            cancelButtonProps={{ disabled: busy }}
            closable={!busy}
            maskClosable={!busy}
            destroyOnHidden
            title="发送到画布"
            width={520}
        >
            <div className="cs-dialog-body">
                {target ? (
                    <div className="cs-modal-form">
                        <p className="cs-hint">
                            将结果图「{target.title}」（{target.resultLabel}）登记为素材库图片，并放入所选画布。
                        </p>
                        <span className="cs-field-label">选择画布</span>
                        {userId && loading ? (
                            <div className="cs-dialog-state" role="status">
                                正在加载我的画布…
                            </div>
                        ) : null}
                        {userId && loadError ? (
                            <div className="cs-banner is-error" role="alert">
                                <span>画布列表加载失败：{loadError}</span>
                                <button type="button" className="cs-text-button" onClick={() => setReloadToken((value) => value + 1)}>
                                    重试
                                </button>
                            </div>
                        ) : null}
                        <ul className="cs-choice-list" role="radiogroup" aria-label="选择画布">
                            <li>
                                <button
                                    type="button"
                                    role="radio"
                                    aria-checked={selectedId === null}
                                    aria-pressed={selectedId === null}
                                    className={cn("cs-choice-item", selectedId === null && "is-active")}
                                    disabled={busy}
                                    onClick={() => setSelectedId(null)}
                                >
                                    <strong>新建画布</strong>
                                    <span>创建一个新画布并放入这张结果图</span>
                                </button>
                            </li>
                            {canvases.map((canvas) => (
                                <li key={canvas.id}>
                                    <button
                                        type="button"
                                        role="radio"
                                        aria-checked={selectedId === canvas.id}
                                        aria-pressed={selectedId === canvas.id}
                                        className={cn("cs-choice-item", selectedId === canvas.id && "is-active")}
                                        disabled={busy}
                                        onClick={() => setSelectedId(canvas.id)}
                                    >
                                        <strong>{canvas.title}</strong>
                                        <span>
                                            {formatTime(canvas.updatedAt)}
                                            {canvas.nodeCount ? ` · ${canvas.nodeCount} 个节点` : ""}
                                        </span>
                                    </button>
                                </li>
                            ))}
                        </ul>
                        {!loading && !loadError && !canvases.length ? <p className="cs-hint">{userId ? "还没有保存的画布，将新建一个画布。" : "本机还没有画布，将新建一个画布。"}</p> : null}
                        {error ? (
                            <div className="cs-banner is-error" role="alert">
                                {error}
                            </div>
                        ) : null}
                        <p className="cs-hint">先把结果图写入本机素材库（已登录时同时同步到云端），成功后再打开画布完成转入。</p>
                    </div>
                ) : null}
            </div>
        </AppModal>
    );
}
