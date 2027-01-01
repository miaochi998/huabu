import { App, Button, Dropdown, Input, type MenuProps } from "antd";
import { ImageOff, Images, MoreHorizontal, PencilLine, Sparkles, Trash2, UserRoundPen } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router";

import { CollectionToolbar } from "@/components/layout/collection-toolbar";
import { PageHeader, WorkspacePage } from "@/components/layout/workspace-page";
import { WorkspaceErrorState, WorkspaceLoadingState, WorkspaceNoResultsState, WorkspaceState } from "@/components/layout/workspace-state";
import { AppModal } from "@/components/ui/product/app-modal";
import { ListSearchInput } from "@/components/ui/base/list-search-input";
import { deleteCharacterRole, listCharacterRoles, updateCharacterRole, type CharacterRole } from "@/services/api/character-studio";

import { filterRolesByName, formatRoleTime, roleCardCoverId, roleImageCount, roleModelName } from "./role-format";
import { RoleDetailModal } from "./role-detail-modal";
import { RoleImage } from "./role-image";
import "./character-roles.css";

function errorMessage(error: unknown, fallback: string): string {
    return error instanceof Error && error.message ? error.message : fallback;
}

function RoleCard({ role, onOpen, onLoad, onRename, onDelete }: { role: CharacterRole; onOpen: () => void; onLoad: () => void; onRename: () => void; onDelete: () => void }) {
    const name = typeof role.name === "string" && role.name.trim() ? role.name.trim() : "未命名人物角色";
    const coverId = roleCardCoverId(role);
    const imageCount = roleImageCount(role);
    const modelName = roleModelName(role);
    const createdAt = formatRoleTime(role.createdAt);
    const menuItems: MenuProps["items"] = [
        { key: "rename", icon: <PencilLine className="size-3.5" />, label: "重命名", onClick: onRename },
        { type: "divider" },
        { key: "delete", icon: <Trash2 className="size-3.5" />, label: "删除", danger: true, onClick: onDelete },
    ];
    return (
        <article className="cr-card" data-role-id={role.id}>
            <button type="button" className="cr-card-cover" onClick={onOpen} aria-label={`查看人物角色「${name}」详情`}>
                {coverId ? (
                    <RoleImage resourceId={coverId} variant="thumbnail" alt={`${name} 封面`} className="cr-card-cover-image" fallbackClassName="cr-card-cover-fallback" fallbackLabel="封面暂不可用" />
                ) : (
                    <span className="cr-card-cover-empty" role="img" aria-label={`${name} 暂无封面`}>
                        <ImageOff aria-hidden className="size-6" />
                        <span>暂无封面</span>
                    </span>
                )}
            </button>
            <div className="cr-card-body">
                <h2 className="cr-card-name" title={name}>
                    {name}
                </h2>
                <dl className="cr-card-meta">
                    <div className="cr-card-meta-row">
                        <dt>
                            <Images aria-hidden className="cr-meta-icon" />
                            图片
                        </dt>
                        <dd>{imageCount} 张</dd>
                    </div>
                    <div className="cr-card-meta-row">
                        <dt>模型</dt>
                        <dd title={modelName}>{modelName}</dd>
                    </div>
                    <div className="cr-card-meta-row">
                        <dt>创建时间</dt>
                        <dd title={createdAt}>{createdAt}</dd>
                    </div>
                </dl>
                <div className="cr-card-actions">
                    <Button size="small" onClick={onOpen}>
                        查看详情
                    </Button>
                    <Button size="small" type="primary" onClick={onLoad}>
                        载入创作
                    </Button>
                    <Dropdown trigger={["click"]} menu={{ items: menuItems }}>
                        <Button size="small" type="text" className="cr-card-more" icon={<MoreHorizontal className="size-4" />} aria-label={`更多操作：${name}`} title="更多操作" />
                    </Dropdown>
                </div>
            </div>
        </article>
    );
}

export default function CharacterRolesPage() {
    const navigate = useNavigate();
    const { message, modal } = App.useApp();
    const [roles, setRoles] = useState<CharacterRole[]>([]);
    const [loading, setLoading] = useState(true);
    const [loadError, setLoadError] = useState("");
    const [search, setSearch] = useState("");
    const [detailRoleId, setDetailRoleId] = useState<string | null>(null);
    const [preview, setPreview] = useState<{ src: string; title: string } | null>(null);
    const [renameTarget, setRenameTarget] = useState<CharacterRole | null>(null);
    const [renameValue, setRenameValue] = useState("");
    const [renameError, setRenameError] = useState("");
    const [renaming, setRenaming] = useState(false);
    const aliveRef = useRef(true);

    useEffect(() => {
        aliveRef.current = true;
        return () => {
            aliveRef.current = false;
        };
    }, []);

    const loadRoles = useCallback(async () => {
        setLoading(true);
        setLoadError("");
        try {
            const list = await listCharacterRoles();
            if (!aliveRef.current) return;
            setRoles(Array.isArray(list) ? list : []);
        } catch (error) {
            if (!aliveRef.current) return;
            setLoadError(errorMessage(error, "人物角色加载失败"));
        } finally {
            if (aliveRef.current) setLoading(false);
        }
    }, []);

    useEffect(() => {
        void loadRoles();
    }, [loadRoles]);

    const filteredRoles = useMemo(() => filterRolesByName(roles, search), [roles, search]);
    const detailRole = detailRoleId ? (roles.find((role) => role.id === detailRoleId) ?? null) : null;
    const total = roles.length;
    const hasSearch = search.trim().length > 0;
    const trimmedRename = renameValue.trim();
    const renameInvalid = trimmedRename.length < 1 || trimmedRename.length > 120;

    const openDetail = (role: CharacterRole) => setDetailRoleId(role.id);
    const loadIntoStudio = (role: CharacterRole) => {
        navigate(`/character-studio?role=${encodeURIComponent(role.id)}`);
    };
    const openRename = (role: CharacterRole) => {
        setRenameTarget(role);
        setRenameValue(typeof role.name === "string" ? role.name : "");
        setRenameError("");
    };
    const closeRename = () => {
        if (renaming) return;
        setRenameTarget(null);
        setRenameError("");
    };

    const submitRename = async () => {
        if (!renameTarget || renaming) return;
        if (renameInvalid) {
            setRenameError("请输入 1–120 个字符的人物角色名称");
            return;
        }
        const target = renameTarget;
        setRenaming(true);
        setRenameError("");
        try {
            const updated = await updateCharacterRole(target.id, { name: trimmedRename });
            setRoles((current) =>
                current.map((role) => {
                    if (role.id !== target.id) return role;
                    if (!updated || typeof updated !== "object") return { ...role, name: trimmedRename };
                    return {
                        ...role,
                        ...updated,
                        id: role.id,
                        name: typeof updated.name === "string" && updated.name.trim() ? updated.name : trimmedRename,
                    };
                }),
            );
            setRenameTarget(null);
            message.success("人物角色已重命名");
        } catch (error) {
            const text = errorMessage(error, "重命名失败");
            setRenameError(text);
            message.error(text);
        } finally {
            setRenaming(false);
        }
    };

    const confirmDelete = (role: CharacterRole) => {
        const name = typeof role.name === "string" && role.name.trim() ? role.name.trim() : "未命名人物角色";
        modal.confirm({
            title: `删除人物角色「${name}」？`,
            content: "删除后不可恢复。只会删除这条人物角色记录，不会删除已生成的图片资源。",
            okText: "删除",
            okButtonProps: { danger: true },
            cancelText: "取消",
            centered: true,
            onOk: async () => {
                try {
                    await deleteCharacterRole(role.id);
                    setRoles((current) => current.filter((item) => item.id !== role.id));
                    setDetailRoleId((current) => (current === role.id ? null : current));
                    setRenameTarget((current) => (current?.id === role.id ? null : current));
                    message.success("人物角色已删除");
                } catch (error) {
                    message.error(errorMessage(error, "删除人物角色失败"));
                    throw error;
                }
            },
        });
    };

    const renderContent = () => {
        if (loading && !roles.length) {
            return <WorkspaceLoadingState label="正在加载人物角色" detail="正在读取已保存的人物角色资产…" rows={6} />;
        }
        if (loadError) {
            return <WorkspaceErrorState description={loadError} onRetry={() => void loadRoles()} actionLabel="重试" />;
        }
        if (!roles.length) {
            return (
                <WorkspaceState
                    icon="assets"
                    title="还没有保存的人物角色"
                    description="去「人物角色创作」选择参考、写好提示词并生成图片，在结果图上点击「保存为人物角色」，保存后就会出现在这里，方便随时查看配方或一键载入继续创作。"
                    action={
                        <Button type="primary" icon={<UserRoundPen className="size-4" />} onClick={() => navigate("/character-studio")}>
                            去人物角色创作
                        </Button>
                    }
                />
            );
        }
        if (!filteredRoles.length) {
            return <WorkspaceNoResultsState query={search} onClear={() => setSearch("")} clearLabel="清除搜索" title={`没有找到与“${search.trim()}”相关的人物角色`} description="换一个关键词，或清除搜索查看全部人物角色。" />;
        }
        return (
            <section className="cr-grid" aria-label="人物角色列表" aria-busy={loading}>
                {filteredRoles.map((role) => (
                    <RoleCard key={role.id} role={role} onOpen={() => openDetail(role)} onLoad={() => loadIntoStudio(role)} onRename={() => openRename(role)} onDelete={() => confirmDelete(role)} />
                ))}
            </section>
        );
    };

    return (
        <>
            <WorkspacePage className="library-page character-roles-page" grid>
                <div className="studio-band character-roles-band">
                    <PageHeader
                        title="人物角色"
                        description="保存下来的人物角色资产：查看生成配方与全部图片，或一键载入继续创作。"
                        meta={
                            <span className="cr-count" aria-label={`共 ${total} 个人物角色`}>
                                {loading && !roles.length ? "…" : `${total} 个`}
                            </span>
                        }
                        actions={
                            <Button type="primary" icon={<Sparkles className="size-4" />} onClick={() => navigate("/character-studio")}>
                                继续创作
                            </Button>
                        }
                    />
                    <CollectionToolbar label="搜索人物角色" active={hasSearch} onReset={() => setSearch("")}>
                        <ListSearchInput value={search} placeholder="按名称搜索人物角色" aria-label="按名称搜索人物角色" onValueChange={setSearch} />
                    </CollectionToolbar>
                </div>
                {renderContent()}
            </WorkspacePage>

            <RoleDetailModal role={detailRole} onClose={() => setDetailRoleId(null)} onLoad={loadIntoStudio} onPreview={(src, title) => setPreview({ src, title })} />

            <AppModal open={Boolean(preview)} title={preview?.title || "图片预览"} footer={null} onCancel={() => setPreview(null)} width="min(880px, calc(100vw - 32px))" centered destroyOnHidden className="cr-preview-modal">
                {preview ? (
                    <div className="cr-preview-single">
                        <img src={preview.src} alt={preview.title} />
                    </div>
                ) : null}
            </AppModal>

            <AppModal
                open={Boolean(renameTarget)}
                title="重命名人物角色"
                okText="保存"
                cancelText="取消"
                confirmLoading={renaming}
                okButtonProps={{ disabled: renameInvalid }}
                onOk={() => void submitRename()}
                onCancel={closeRename}
                destroyOnHidden
                centered
                width="min(460px, calc(100vw - 32px))"
                className="cr-rename-modal"
            >
                <div className="cr-rename-form">
                    <label htmlFor="cr-rename-name">人物角色名称</label>
                    <Input
                        id="cr-rename-name"
                        autoFocus
                        value={renameValue}
                        maxLength={120}
                        showCount
                        disabled={renaming}
                        placeholder="请输入人物角色名称"
                        onChange={(event) => {
                            setRenameValue(event.target.value);
                            if (renameError) setRenameError("");
                        }}
                        onPressEnter={() => {
                            if (!renameInvalid && !renaming) void submitRename();
                        }}
                    />
                    <p className="cr-rename-hint">名称长度为 1–120 个字符；重命名不会修改人物角色的配方与图片。</p>
                    {renameError ? (
                        <p className="cr-inline-error" role="alert">
                            {renameError}
                        </p>
                    ) : null}
                </div>
            </AppModal>
        </>
    );
}
