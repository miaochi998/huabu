import { Popover } from "antd";
import { FolderOpen, RefreshCw, Save, Trash2, UsersRound } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router";

import { resourceFileUrl } from "@/services/api/resources";
import type { CharacterRecipe, CharacterRole } from "@/services/api/character-studio";
import { cn } from "@/lib/utils";

import { AssetThumb } from "./AssetThumb";

function formatMenuTime(value: string | undefined): string {
    if (!value) return "";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;
    try {
        return new Intl.DateTimeFormat("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false }).format(date);
    } catch {
        return date.toLocaleString();
    }
}

export type RecipeMenuProps = {
    recipes: CharacterRecipe[];
    loading: boolean;
    error: string;
    activeRecipeId: string | null;
    busy: boolean;
    onReload: () => void;
    onSave: () => void;
    onLoad: (recipe: CharacterRecipe) => void;
    onDelete: (recipe: CharacterRecipe) => void;
};

export function RecipeMenu({ recipes, loading, error, activeRecipeId, busy, onReload, onSave, onLoad, onDelete }: RecipeMenuProps) {
    const [open, setOpen] = useState(false);
    const content = (
        <div className="cs-menu-panel" role="dialog" aria-label="我的方案">
            <header className="cs-menu-head">
                <strong>我的方案</strong>
                <button type="button" className="cs-text-button" onClick={onReload} disabled={loading} title="刷新方案列表">
                    <RefreshCw aria-hidden className={cn(loading && "cs-spin")} />
                    刷新
                </button>
            </header>
            {error ? (
                <div className="cs-menu-error" role="alert">
                    <span>方案列表加载失败：{error}</span>
                    <button type="button" className="cs-text-button" onClick={onReload}>
                        重试
                    </button>
                </div>
            ) : loading && !recipes.length ? (
                <div className="cs-menu-empty">正在加载方案…</div>
            ) : !recipes.length ? (
                <div className="cs-menu-empty">还没有保存的方案。配置好参考与参数后点击「保存方案」即可复用。</div>
            ) : (
                <ul className="cs-menu-list">
                    {recipes.map((recipe) => (
                        <li key={recipe.id} className={cn("cs-menu-item", activeRecipeId === recipe.id && "is-active")}>
                            <div className="cs-menu-item-main">
                                <strong title={recipe.name}>{recipe.name}</strong>
                                <span>{formatMenuTime(recipe.updatedAt || recipe.createdAt)}</span>
                            </div>
                            <div className="cs-menu-item-actions">
                                <button
                                    type="button"
                                    className="cs-button is-small"
                                    disabled={busy}
                                    onClick={() => {
                                        setOpen(false);
                                        onLoad(recipe);
                                    }}
                                >
                                    载入
                                </button>
                                <button type="button" className="cs-icon-button" aria-label={`删除方案 ${recipe.name}`} title="删除方案" disabled={busy} onClick={() => onDelete(recipe)}>
                                    <Trash2 aria-hidden />
                                </button>
                            </div>
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
    return (
        <>
            <button type="button" className="cs-header-button" onClick={onSave} title="把当前参考槽位、提示词与规格保存为命名方案">
                <Save aria-hidden />
                保存方案
            </button>
            <Popover content={content} trigger="click" placement="bottomRight" open={open} onOpenChange={setOpen} arrow={false} rootClassName="cs-menu-popover">
                <button type="button" className="cs-header-button" aria-label={`我的方案，共 ${recipes.length} 个`}>
                    <FolderOpen aria-hidden />
                    我的方案{recipes.length ? ` (${recipes.length})` : ""}
                </button>
            </Popover>
        </>
    );
}

export type RoleMenuProps = {
    roles: CharacterRole[];
    loading: boolean;
    error: string;
    onReload: () => void;
    onDelete: (role: CharacterRole) => void;
    onPreview: (url: string, title: string) => void;
    onSaved?: () => void;
};

export function RoleMenu({ roles, loading, error, onReload, onDelete, onPreview }: RoleMenuProps) {
    const [open, setOpen] = useState(false);
    const content = (
        <div className="cs-menu-panel" role="dialog" aria-label="我的人物角色">
            <header className="cs-menu-head">
                <strong>我的人物角色</strong>
                <button type="button" className="cs-text-button" onClick={onReload} disabled={loading} title="刷新角色列表">
                    <RefreshCw aria-hidden className={cn(loading && "cs-spin")} />
                    刷新
                </button>
            </header>
            {error ? (
                <div className="cs-menu-error" role="alert">
                    <span>角色列表加载失败：{error}</span>
                    <button type="button" className="cs-text-button" onClick={onReload}>
                        重试
                    </button>
                </div>
            ) : loading && !roles.length ? (
                <div className="cs-menu-empty">正在加载人物角色…</div>
            ) : !roles.length ? (
                <div className="cs-menu-empty">还没有保存的人物角色。生成结果后可点击「保存为人物角色」。</div>
            ) : (
                <ul className="cs-menu-list">
                    {roles.map((role) => {
                        const coverUrl = role.coverResourceId ? resourceFileUrl(role.coverResourceId) : "";
                        return (
                            <li key={role.id} className="cs-menu-item cs-role-item">
                                {coverUrl ? (
                                    <button type="button" className="cs-role-cover" onClick={() => onPreview(coverUrl, role.name)} aria-label={`放大预览 ${role.name} 的封面`}>
                                        <AssetThumb src={coverUrl} alt={role.name} className="cs-role-cover-img" fallbackLabel="无封面" />
                                    </button>
                                ) : (
                                    <span className="cs-role-cover cs-role-cover-empty" aria-hidden>
                                        <UsersRound />
                                    </span>
                                )}
                                <div className="cs-menu-item-main">
                                    <strong title={role.name}>{role.name}</strong>
                                    <span>{formatMenuTime(role.updatedAt || role.createdAt)}</span>
                                </div>
                                <div className="cs-menu-item-actions">
                                    <button type="button" className="cs-icon-button" aria-label={`删除人物角色 ${role.name}`} title="删除人物角色" onClick={() => onDelete(role)}>
                                        <Trash2 aria-hidden />
                                    </button>
                                </div>
                            </li>
                        );
                    })}
                </ul>
            )}
            <footer className="cs-menu-foot">
                <Link to="/character-roles" className="cs-text-button" onClick={() => setOpen(false)}>
                    管理全部人物角色
                </Link>
            </footer>
        </div>
    );
    return (
        <Popover content={content} trigger="click" placement="bottomRight" open={open} onOpenChange={setOpen} arrow={false} rootClassName="cs-menu-popover">
            <button type="button" className="cs-header-button" aria-label={`我的人物角色，共 ${roles.length} 个`}>
                <UsersRound aria-hidden />
                我的角色{roles.length ? ` (${roles.length})` : ""}
            </button>
        </Popover>
    );
}
