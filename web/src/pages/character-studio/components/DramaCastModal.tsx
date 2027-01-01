import { App, Button } from "antd";
import { ExternalLink } from "lucide-react";
import { useEffect, useState } from "react";
import { useNavigate } from "react-router";

import { AppModal } from "@/components/ui/product/app-modal/app-modal";
import { listDramaCast, listDramas, setDramaCastImage, type DramaCast, type DramaListItem } from "@/services/api/drama";

export type DramaCastTarget = {
    resourceId: string;
    title: string;
    resultLabel: string;
};

export type DramaCastContext = {
    projectId?: string;
    castId?: string;
    castName?: string;
};

export type DramaCastModalProps = {
    open: boolean;
    target: DramaCastTarget | null;
    context?: DramaCastContext | null;
    onCancel: () => void;
    onDone?: (info: DramaCastDoneInfo) => void;
};

export type DramaCastDoneInfo = {
    projectId: string;
    projectName: string;
    castName: string;
    affectedSegments: number;
};

function errorMessage(error: unknown, fallback: string): string {
    return error instanceof Error && error.message ? error.message : fallback;
}

function castLabel(cast: DramaCast): string {
    if (cast.lookName && cast.lookName.trim()) return `${cast.name}（${cast.lookName}）`;
    return cast.name;
}

export function DramaCastModal({ open, target, context, onCancel, onDone }: DramaCastModalProps) {
    const { message } = App.useApp();
    const navigate = useNavigate();
    const [projects, setProjects] = useState<DramaListItem[]>([]);
    const [projectsLoading, setProjectsLoading] = useState(false);
    const [projectsError, setProjectsError] = useState("");
    const [projectsReload, setProjectsReload] = useState(0);
    const [projectId, setProjectId] = useState("");
    const [casts, setCasts] = useState<DramaCast[]>([]);
    const [castsLoading, setCastsLoading] = useState(false);
    const [castsError, setCastsError] = useState("");
    const [castsReload, setCastsReload] = useState(0);
    const [castId, setCastId] = useState("");
    const [submitting, setSubmitting] = useState(false);
    const [submitError, setSubmitError] = useState("");
    const [success, setSuccess] = useState<DramaCastDoneInfo | null>(null);

    const contextProjectId = context?.projectId || "";
    const contextCastId = context?.castId || "";
    const contextCastName = context?.castName || "";

    useEffect(() => {
        if (!open) return;
        setProjectId(contextProjectId);
        setCastId("");
        setSubmitError("");
        setSuccess(null);
    }, [open, target?.resourceId, contextProjectId]);

    useEffect(() => {
        if (!open) return;
        const controller = new AbortController();
        setProjectsLoading(true);
        setProjectsError("");
        listDramas({ page: 1, pageSize: 100 }, controller.signal)
            .then((page) => {
                if (controller.signal.aborted) return;
                setProjects(Array.isArray(page?.items) ? page.items : []);
            })
            .catch((cause) => {
                if (controller.signal.aborted) return;
                setProjectsError(errorMessage(cause, "短剧项目加载失败"));
                setProjects([]);
            })
            .finally(() => {
                if (!controller.signal.aborted) setProjectsLoading(false);
            });
        return () => controller.abort();
    }, [open, projectsReload]);

    useEffect(() => {
        if (!open || !projectId) {
            setCasts([]);
            setCastsLoading(false);
            setCastsError("");
            return;
        }
        const controller = new AbortController();
        setCastsLoading(true);
        setCastsError("");
        listDramaCast(projectId, controller.signal)
            .then((result) => {
                if (controller.signal.aborted) return;
                const characters = (Array.isArray(result?.cast) ? result.cast : []).filter((item) => item.kind === "character").sort((left, right) => (left.position || 0) - (right.position || 0));
                setCasts(characters);
                setCastId((current) => {
                    if (current && characters.some((item) => item.id === current)) return current;
                    if (projectId === contextProjectId) {
                        if (contextCastId && characters.some((item) => item.id === contextCastId)) return contextCastId;
                        const wanted = contextCastName.trim();
                        if (wanted) {
                            const matched = characters.find((item) => item.name === wanted || item.lookName === wanted);
                            if (matched) return matched.id;
                        }
                    }
                    return "";
                });
            })
            .catch((cause) => {
                if (controller.signal.aborted) return;
                setCastsError(errorMessage(cause, "角色列表加载失败"));
                setCasts([]);
            })
            .finally(() => {
                if (!controller.signal.aborted) setCastsLoading(false);
            });
        return () => controller.abort();
    }, [open, projectId, castsReload, contextCastId, contextCastName, contextProjectId]);

    const selectedProject = projects.find((item) => item.project.id === projectId);
    const selectedCast = casts.find((item) => item.id === castId);
    const canSubmit = Boolean(target && projectId && castId) && !submitting && !castsLoading;

    const submit = async () => {
        if (!target || !projectId || !castId || submitting) return;
        setSubmitting(true);
        setSubmitError("");
        try {
            const result = await setDramaCastImage(projectId, castId, target.resourceId, false);
            const projectName = selectedProject?.project.name || projects.find((item) => item.project.id === projectId)?.project.name || "短剧";
            const castName = result?.cast?.name || selectedCast?.name || "角色";
            const info: DramaCastDoneInfo = {
                projectId,
                projectName,
                castName,
                affectedSegments: Number(result?.affectedSegments) || 0,
            };
            setSuccess(info);
            onDone?.(info);
            message.success(`已回填到短剧「${projectName}」的角色「${castName}」`);
        } catch (error) {
            const text = errorMessage(error, "回填短剧角色失败");
            setSubmitError(text);
            message.error(text);
        } finally {
            setSubmitting(false);
        }
    };

    const openProject = (id: string) => {
        onCancel();
        navigate(`/projects/${encodeURIComponent(id)}`);
    };

    return (
        <AppModal
            open={open}
            onCancel={submitting ? undefined : onCancel}
            onOk={() => void submit()}
            okText="回填角色参考图"
            cancelText="取消"
            confirmLoading={submitting}
            okButtonProps={{ disabled: !canSubmit }}
            cancelButtonProps={{ disabled: submitting }}
            closable={!submitting}
            maskClosable={!submitting}
            destroyOnHidden
            title="用于短剧角色"
            width={540}
            footer={
                success
                    ? [
                          <Button key="close" onClick={onCancel} disabled={submitting}>
                              关闭
                          </Button>,
                          <Button key="open" type="primary" icon={<ExternalLink className="cs-icon" />} onClick={() => openProject(success.projectId)}>
                              打开短剧
                          </Button>,
                      ]
                    : undefined
            }
        >
            <div className="cs-dialog-body">
                {success ? (
                    <div className="cs-modal-form">
                        <div className="cs-banner is-info" role="status">
                            <span>
                                已将结果图设置为短剧「{success.projectName}」角色「{success.castName}」的参考图；不会重算分镜。
                            </span>
                        </div>
                        <p className="cs-hint">可点击「打开短剧」到短剧制作台继续查看或调整。</p>
                    </div>
                ) : target ? (
                    <div className="cs-modal-form">
                        <div className="cs-banner is-info">
                            <span>
                                将结果图「{target.title}」（{target.resultLabel}）设置为短剧角色的参考图；不会重算分镜。
                            </span>
                        </div>
                        {contextProjectId ? <p className="cs-hint">从短剧带入：角色 {contextCastName || "未命名角色"}，已尝试默认选中所属项目与角色。</p> : null}
                        <label htmlFor="cs-drama-project">短剧项目</label>
                        {projectsLoading ? (
                            <div className="cs-dialog-state" role="status">
                                正在加载短剧项目…
                            </div>
                        ) : projectsError ? (
                            <div className="cs-banner is-error" role="alert">
                                <span>短剧项目加载失败：{projectsError}</span>
                                <button type="button" className="cs-text-button" onClick={() => setProjectsReload((value) => value + 1)}>
                                    重试
                                </button>
                            </div>
                        ) : !projects.length && !contextProjectId ? (
                            <div className="cs-banner is-warning" role="status">
                                <span>还没有短剧项目，请先创建短剧项目后再回填角色参考图。</span>
                                <button
                                    type="button"
                                    className="cs-text-button"
                                    onClick={() => {
                                        onCancel();
                                        navigate("/projects");
                                    }}
                                >
                                    去短剧项目
                                </button>
                            </div>
                        ) : (
                            <select
                                id="cs-drama-project"
                                className="cs-field-select"
                                value={projectId}
                                disabled={submitting}
                                onChange={(event) => {
                                    setProjectId(event.target.value);
                                    setCastId("");
                                    setSubmitError("");
                                }}
                            >
                                <option value="">请选择短剧项目</option>
                                {contextProjectId && !projects.some((item) => item.project.id === contextProjectId) ? <option value={contextProjectId}>当前带入的短剧项目</option> : null}
                                {projects.map((item) => (
                                    <option key={item.project.id} value={item.project.id}>
                                        {item.project.name}
                                    </option>
                                ))}
                            </select>
                        )}

                        <label htmlFor="cs-drama-cast">短剧角色（仅角色类）</label>
                        {!projectId ? (
                            <div className="cs-dialog-state" role="status">
                                请先选择短剧项目
                            </div>
                        ) : castsLoading ? (
                            <div className="cs-dialog-state" role="status">
                                正在加载角色…
                            </div>
                        ) : castsError ? (
                            <div className="cs-banner is-error" role="alert">
                                <span>角色列表加载失败：{castsError}</span>
                                <button type="button" className="cs-text-button" onClick={() => setCastsReload((value) => value + 1)}>
                                    重试
                                </button>
                            </div>
                        ) : !casts.length ? (
                            <div className="cs-banner is-warning" role="status">
                                该项目还没有角色类（character）角色，请先在短剧制作台添加角色。
                            </div>
                        ) : (
                            <select
                                id="cs-drama-cast"
                                className="cs-field-select"
                                value={castId}
                                disabled={submitting}
                                onChange={(event) => {
                                    setCastId(event.target.value);
                                    setSubmitError("");
                                }}
                            >
                                <option value="">请选择角色</option>
                                {casts.map((cast) => (
                                    <option key={cast.id} value={cast.id}>
                                        {castLabel(cast)}
                                    </option>
                                ))}
                            </select>
                        )}
                        {submitError ? (
                            <div className="cs-banner is-error" role="alert">
                                {submitError}
                            </div>
                        ) : null}
                        <p className="cs-hint">只列出角色类（character）角色；回填后默认不重算已有分镜。</p>
                    </div>
                ) : null}
            </div>
        </AppModal>
    );
}
