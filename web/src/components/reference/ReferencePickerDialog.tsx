import { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Undo2 } from "lucide-react";
import { AppDrawer } from "@/components/ui/product/app-drawer";
import { applyCompositionToPrompt } from "@/components/composition/prompt-composition";
import { applyExpressionToPrompt } from "@/components/composition/prompt-expression";
import { applyStyleToPrompt } from "@/components/composition/prompt-style";
import { applyWardrobeToPrompt } from "@/components/composition/prompt-wardrobe";
import { applyAppearanceRefinement, applyAppearanceToPrompt } from "@/components/composition/prompt-appearance";
import { applyVfxToPrompt, buildVfxLine } from "@/components/composition/prompt-vfx";
import { ReferenceSheetDialog } from "./ReferenceSheetDialog";
import { parseReferenceSheetMessage, type ReferenceSheetRequest } from "./reference-sheet";
import "./reference-picker.css";

/**
 * 统一「画面参考」抽屉：内嵌同源独立参考图墙（/composition/、/expression/、/style/、/wardrobe/、/appearance/），
 * 用页签切换参考库；以后新增参考项目（配色、光线、材质…）只需在这里加一个 tab + 独立静态页。
 *
 * 选卡后由 iframe 通过 postMessage 回传原版文本，本组件负责：
 *  - 校验 event.origin / contentWindow 与消息类型；
 *  - 写入当前提示词（「构图要求：…」「表情要求：…」「画风要求：…」段，互不覆盖）；
 *  - toast 撤销（挂 body 底部居中，避免被顶栏/面板容器遮挡）。
 *
 * 协议：
 *  - 构图：{ type: "composition:apply", core, cardId, name, mode }
 *  - 表情：{ type: "expression:apply", text, cardId, name, mode, lang, strength }
 *  - 画风：{ type: "style:apply", core, cardId, name, family, familyId, familyName, group, variant }
 *  - 妆造：{ type: "wardrobe:apply", kind: "setting", text, lookId, name, themeName, beautyName, lang }
 *    variant="appearance"（短剧角色/造型外观）时写入纯造型设定；其余入口写入「妆造要求：」多行块。
 *  - 外观：{ type: "appearance:apply", kind: "role" | "refine" | "prompt", text, entryIds, cardName, lang }
 *    variant="appearance"（短剧角色本体外貌描述）写纯外观文本；variant="refine"（短剧造型外观细化）追加/替换
 *    「外观细化：」块；其余入口写入「外观要求：」多行块。
 *  - 特效：{ type: "vfx:apply", id, code, title, camera, beats, prompt, poster, withReference }
 *    三拍写成「特效要求：开场，…；推进，…；收束，…。」（去掉 4 秒与秒点、不带机位）；
 *    withReference=true 且入口提供 onReferenceImage 时，把该条示意图（同源 /vfx/ 下 assets/<id>.webp）
 *    交给入口填入参考图槽位（不自动提交生成）。仅视频/小影入口显示该页签。
 *  - 独立生成参考表（不写入提示词/外观/造型、不触发 apply、不关闭抽屉）：
 *    { type: "appearance:requestReferenceSheet", kind: "single" | "board", title, sourceName, prompt }
 *    { type: "wardrobe:requestReferenceSheet", kind: "portrait", title, sourceName, prompt }
 *    收到后只弹独立确认弹窗，由用户选择复制提示词或去图片工作台（?refsheet=1）单独生成。
 */

export type ReferenceKind = "composition" | "expression" | "style" | "wardrobe" | "appearance" | "vfx";
export type ReferenceVariant = "prompt" | "agent" | "appearance" | "refine";

export type ReferenceApplied =
    | { kind: "composition"; cardId: string; name: string; core: string }
    | { kind: "expression"; cardId: string; name: string; text: string }
    | { kind: "style"; cardId: string; name: string; core: string }
    | { kind: "wardrobe"; lookId: string; name: string; text: string }
    | { kind: "appearance"; entryIds: string[]; name: string; text: string }
    | { kind: "vfx"; id: string; name: string; text: string };

export const REFERENCE_LIBRARIES: Array<{ kind: ReferenceKind; label: string; title: string }> = [
    { kind: "composition", label: "构图", title: "构图参考" },
    { kind: "expression", label: "表情", title: "表情参考" },
    { kind: "style", label: "画风", title: "画风参考" },
    { kind: "wardrobe", label: "妆造", title: "妆造参考" },
    { kind: "appearance", label: "外观", title: "外观参考" },
    { kind: "vfx", label: "特效", title: "特效参考" },
];

const LAST_KIND_KEY = "huabu.reference-picker.lastKind";
const DEFAULT_COMPOSITION_BASE = "/composition/";
const DEFAULT_EXPRESSION_BASE = "/expression/";
const DEFAULT_STYLE_BASE = "/style/";
const DEFAULT_WARDROBE_BASE = "/wardrobe/";
const DEFAULT_APPEARANCE_BASE = "/appearance/";
const DEFAULT_VFX_BASE = "/vfx/";
/** 特效图鉴嵌入页在 /vfx/ 下的固定子路径（原站图鉴，可离线嵌入）。 */
const VFX_ATLAS_ENTRY = "toy/miorning-vfx-atlas/index.html";

function readLastKind(): ReferenceKind {
    try {
        const value = window.localStorage.getItem(LAST_KIND_KEY);
        return value === "expression" || value === "composition" || value === "style" || value === "wardrobe" || value === "appearance" || value === "vfx" ? value : "composition";
    } catch {
        return "composition";
    }
}

function rememberKind(kind: ReferenceKind) {
    try {
        window.localStorage.setItem(LAST_KIND_KEY, kind);
    } catch {
        /* localStorage 不可用时只影响记忆，不影响使用 */
    }
}

function baseFor(kind: ReferenceKind) {
    if (kind === "composition") {
        const configured = (import.meta.env.VITE_COMPOSITION_BASE as string | undefined)?.trim();
        return configured || DEFAULT_COMPOSITION_BASE;
    }
    if (kind === "expression") {
        const configured = (import.meta.env.VITE_EXPRESSION_BASE as string | undefined)?.trim();
        return configured || DEFAULT_EXPRESSION_BASE;
    }
    if (kind === "wardrobe") {
        const configured = (import.meta.env.VITE_WARDROBE_BASE as string | undefined)?.trim();
        return configured || DEFAULT_WARDROBE_BASE;
    }
    if (kind === "appearance") {
        const configured = (import.meta.env.VITE_APPEARANCE_BASE as string | undefined)?.trim();
        return configured || DEFAULT_APPEARANCE_BASE;
    }
    if (kind === "vfx") {
        const configured = (import.meta.env.VITE_VFX_BASE as string | undefined)?.trim();
        return configured || DEFAULT_VFX_BASE;
    }
    const configured = (import.meta.env.VITE_STYLE_BASE as string | undefined)?.trim();
    return configured || DEFAULT_STYLE_BASE;
}

export type ReferenceEmbedOptions = {
    variant: ReferenceVariant;
    mode?: "image" | "video";
    /** 仅特效页签：详情里是否显示「带示意图」按钮（父级入口提供 onReferenceImage 时才为 true） */
    withReference?: boolean;
};

/** 跨库快捷联动提示：由另一参考库的「去…」按钮触发，随 iframe URL 传给目标页做预筛。 */
export type ReferenceLinkHint = { from?: "wardrobe" | "appearance"; scene?: string; gender?: string };

export function referenceEmbedUrl(kind: ReferenceKind, { variant, mode = "image", withReference = false }: ReferenceEmbedOptions, hint?: ReferenceLinkHint, origin: string = typeof window !== "undefined" ? window.location.origin : "") {
    const base = baseFor(kind);
    const url = new URL(base.endsWith("/") ? base : `${base}/`, origin);
    url.searchParams.set("embed", "1");
    url.searchParams.set("target", variant);
    if (kind === "vfx") {
        url.pathname = `${url.pathname}${VFX_ATLAS_ENTRY}`;
        url.searchParams.set("mode", "video");
        url.searchParams.set("ref", withReference ? "1" : "0");
        return url.toString();
    }
    if (kind === "expression") {
        url.searchParams.set("mode", mode === "video" ? "video" : "image");
        url.searchParams.set("lang", "zh");
    }
    if (kind === "style") {
        url.searchParams.set("mode", mode === "video" ? "video" : "image");
    }
    if (kind === "wardrobe") {
        url.searchParams.set("lang", "zh");
        if (hint?.from === "appearance") {
            url.searchParams.set("from", "appearance");
            if (hint.scene) url.searchParams.set("scene", hint.scene);
            if (hint.gender) url.searchParams.set("gender", hint.gender);
        }
    }
    if (kind === "appearance") {
        // 外观助手只认 target=prompt|role|refine；短剧角色本体（appearance）→ role，造型外观细化（refine）→ refine。
        // 从妆造间「去外观助手补人物外观」跨库过来（from=wardrobe）时，外观文本作为造型细化追加，
        // 角色本体/造型字段入口（variant=appearance/refine）用 refine；通用提示词入口仍用 prompt。
        const crossFromWardrobe = hint?.from === "wardrobe";
        const target = crossFromWardrobe && (variant === "appearance" || variant === "refine") ? "refine" : variant === "appearance" ? "role" : variant === "refine" ? "refine" : "prompt";
        url.searchParams.set("target", target);
        url.searchParams.set("lang", "zh");
        if (crossFromWardrobe) {
            url.searchParams.set("from", "wardrobe");
            if (hint.scene) url.searchParams.set("scene", hint.scene);
            if (hint.gender) url.searchParams.set("gender", hint.gender);
        }
    }
    return url.toString();
}

export type ReferencePickerDialogProps = {
    open: boolean;
    onClose: () => void;
    /** 当前提示词原文（写入时保留它，只追加/替换对应的「…要求：…」段） */
    prompt: string;
    /** 选卡后回写完整的新提示词；撤销时回写原文 */
    onChange: (nextPrompt: string) => void;
    /** agent：「让 Agent 按此构图/表情」；prompt：『加入提示词』；appearance：短剧角色本体外貌描述（写纯文本）；refine：短剧造型外观细化（追加/替换「外观细化：」块） */
    variant?: ReferenceVariant;
    /** 打开时默认选中的参考库；不传则沿用上次使用（首次为构图） */
    initialKind?: ReferenceKind;
    /** 表情参考默认的提示词类型（图片入口传 image，视频入口传 video）；在抽屉内仍可切换 */
    mode?: "image" | "video";
    /** 写入成功后的回调（供 Agent 输入框等显示可移除的参考 chip） */
    onApplied?: (selection: ReferenceApplied) => void;
    /** 仅特效页签：把「带示意图」选中的同源特效示意图交给入口填入参考图槽位（不自动提交生成） */
    onReferenceImage?: (image: { id: string; code: string; name: string; url: string }) => void | Promise<void>;
};

type UndoState = { previousPrompt: string; name: string; kind: ReferenceKind };

const UNDO_VISIBLE_MS = 8000;

function kindLabel(kind: ReferenceKind) {
    if (kind === "composition") return "构图";
    if (kind === "expression") return "表情";
    if (kind === "style") return "画风";
    if (kind === "wardrobe") return "妆造";
    if (kind === "vfx") return "特效";
    return "外观";
}

export function ReferencePickerDialog({ open, onClose, prompt, onChange, variant = "prompt", initialKind, mode = "image", onApplied, onReferenceImage }: ReferencePickerDialogProps) {
    const iframeRef = useRef<HTMLIFrameElement | null>(null);
    const promptRef = useRef(prompt);
    const onChangeRef = useRef(onChange);
    const onCloseRef = useRef(onClose);
    const onAppliedRef = useRef(onApplied);
    const onReferenceImageRef = useRef(onReferenceImage);
    const wasOpenRef = useRef(false);
    const timerRef = useRef<number | null>(null);
    const [undoState, setUndoState] = useState<UndoState | null>(null);
    const [activeKind, setActiveKind] = useState<ReferenceKind>(() => initialKind ?? "composition");
    // 跨库快捷联动（外观助手 ⇄ 妆造助手）带来的一次性预筛提示；重新打开抽屉或手动切页签时清空。
    const [wardrobeHint, setWardrobeHint] = useState<ReferenceLinkHint | null>(null);
    const [appearanceHint, setAppearanceHint] = useState<ReferenceLinkHint | null>(null);
    // 角色设定参考表独立生成请求：只弹确认弹窗，不改当前提示词/外观/造型，也不关闭抽屉。
    const [sheetRequest, setSheetRequest] = useState<ReferenceSheetRequest | null>(null);
    promptRef.current = prompt;
    onChangeRef.current = onChange;
    onCloseRef.current = onClose;
    onAppliedRef.current = onApplied;
    onReferenceImageRef.current = onReferenceImage;
    // 特效是动态时间轴，只给视频类入口（mode=video）与小影 Agent（variant=agent）显示；图片上下文不显示。
    const vfxAllowed = mode === "video" || variant === "agent";
    const visibleLibraries = useMemo(() => REFERENCE_LIBRARIES.filter((item) => item.kind !== "vfx" || vfxAllowed), [vfxAllowed]);

    // 每次打开抽屉时决定初始页签：显式入口用 initialKind；通用入口沿用上次使用（首次构图）。
    useEffect(() => {
        if (!open) setSheetRequest(null);
        if (open && !wasOpenRef.current) {
            const remembered = initialKind ?? readLastKind();
            const start = remembered === "vfx" && !vfxAllowed ? "composition" : remembered;
            setActiveKind(start);
            rememberKind(start);
            setWardrobeHint(null);
            setAppearanceHint(null);
            setSheetRequest(null);
        }
        wasOpenRef.current = open;
    }, [open, initialKind, vfxAllowed]);

    const embedSrc = useMemo(() => {
        if (typeof window === "undefined") return "";
        const hint = activeKind === "wardrobe" ? (wardrobeHint ?? undefined) : activeKind === "appearance" ? (appearanceHint ?? undefined) : undefined;
        return referenceEmbedUrl(activeKind, { variant, mode, withReference: Boolean(onReferenceImage) }, hint);
    }, [activeKind, variant, mode, wardrobeHint, appearanceHint, onReferenceImage]);

    const selectKind = (kind: ReferenceKind) => {
        setWardrobeHint(null);
        setAppearanceHint(null);
        if (kind === activeKind) return;
        setActiveKind(kind);
        rememberKind(kind);
    };

    useEffect(() => {
        if (!open) return;
        const expectedOrigin = new URL(embedSrc).origin;
        const handleMessage = (event: MessageEvent) => {
            if (event.origin !== expectedOrigin) return;
            const frame = iframeRef.current;
            if (!frame || event.source !== frame.contentWindow) return;
            const data = event.data as {
                type?: unknown;
                id?: unknown;
                core?: unknown;
                text?: unknown;
                cardId?: unknown;
                name?: unknown;
                lookId?: unknown;
                kind?: unknown;
                entryIds?: unknown;
                cardName?: unknown;
                scene?: unknown;
                scenes?: unknown;
                gender?: unknown;
                title?: unknown;
                camera?: unknown;
                beats?: unknown;
                prompt?: unknown;
                poster?: unknown;
                withReference?: unknown;
                code?: unknown;
            } | null;
            if (!data) return;
            // 角色设定参考表独立生成：只记录请求并弹确认弹窗，绝不写入提示词/外观/造型、不触发 apply、不关闭抽屉。
            if (data.type === "appearance:requestReferenceSheet" || data.type === "wardrobe:requestReferenceSheet") {
                const request = parseReferenceSheetMessage(data);
                if (request) setSheetRequest(request);
                return;
            }
            // 跨库快捷联动：妆造间 →「去外观助手补人物外观」/ 外观助手 →「去妆造间配整套服装」。
            // 只切换参考库并带一次性预筛提示，不修改当前提示词/外观字段。
            if (data.type === "wardrobe:openAppearance") {
                const scene = typeof data.scene === "string" ? data.scene.trim() : "";
                const gender = data.gender === "女装" || data.gender === "男装" ? data.gender : "";
                setWardrobeHint(null);
                setAppearanceHint({ from: "wardrobe", scene, gender });
                setActiveKind("appearance");
                rememberKind("appearance");
                return;
            }
            if (data.type === "appearance:openWardrobe") {
                const scenes = Array.isArray(data.scenes) ? data.scenes.filter((item): item is string => typeof item === "string" && item.trim() !== "") : [];
                const gender = data.gender === "女装" || data.gender === "男装" ? data.gender : "";
                setAppearanceHint(null);
                setWardrobeHint({ from: "appearance", scene: (scenes[0] ?? "").trim(), gender });
                setActiveKind("wardrobe");
                rememberKind("wardrobe");
                return;
            }
            const previousPrompt = promptRef.current;
            const cardId = typeof data.cardId === "string" ? data.cardId : "";
            const displayName = typeof data.name === "string" && data.name.trim() ? data.name.trim() : cardId;

            if (data.type === "composition:apply") {
                const core = typeof data.core === "string" ? data.core.trim() : "";
                if (!core) return;
                const next = applyCompositionToPrompt(previousPrompt, core);
                if (next === previousPrompt) {
                    onCloseRef.current();
                    return;
                }
                onChangeRef.current(next);
                const name = displayName || "构图参考";
                onAppliedRef.current?.({ kind: "composition", cardId, name, core });
                setUndoState({ previousPrompt, name, kind: "composition" });
            } else if (data.type === "expression:apply") {
                const text = typeof data.text === "string" ? data.text.trim() : "";
                if (!text) return;
                const next = applyExpressionToPrompt(previousPrompt, text);
                if (next === previousPrompt) {
                    onCloseRef.current();
                    return;
                }
                onChangeRef.current(next);
                const name = displayName || "表情参考";
                onAppliedRef.current?.({ kind: "expression", cardId, name, text });
                setUndoState({ previousPrompt, name, kind: "expression" });
            } else if (data.type === "style:apply") {
                const core = typeof data.core === "string" ? data.core.trim() : "";
                if (!core) return;
                const next = applyStyleToPrompt(previousPrompt, core);
                if (next === previousPrompt) {
                    onCloseRef.current();
                    return;
                }
                onChangeRef.current(next);
                const name = displayName || "画风参考";
                onAppliedRef.current?.({ kind: "style", cardId, name, core });
                setUndoState({ previousPrompt, name, kind: "style" });
            } else if (data.type === "wardrobe:apply") {
                // 只接受「造型设定」；完整定妆照提示词（kind=portrait）由静态页自行复制，不写入任何提示词框。
                if (data.kind !== "setting") return;
                const text = typeof data.text === "string" ? data.text.trim() : "";
                if (!text) return;
                // 短剧角色/造型外观（appearance）是设定描述字段：直接写入纯造型设定，不加「妆造要求：」前缀。
                // 其余提示词框写入「妆造要求：」多行块（已有则整段替换）。
                const next = variant === "appearance" ? text : applyWardrobeToPrompt(previousPrompt, text);
                if (next === previousPrompt) {
                    onCloseRef.current();
                    return;
                }
                onChangeRef.current(next);
                const name = displayName || "妆造参考";
                onAppliedRef.current?.({ kind: "wardrobe", lookId: typeof data.lookId === "string" ? data.lookId : "", name, text });
                setUndoState({ previousPrompt, name, kind: "wardrobe" });
            } else if (data.type === "appearance:apply") {
                if (data.kind !== "role" && data.kind !== "refine" && data.kind !== "prompt") return;
                const text = typeof data.text === "string" ? data.text.trim() : "";
                if (!text) return;
                // 角色本体外貌描述（variant=appearance）直接写纯外观文本；造型细化（variant=refine）
                // 追加/替换「外观细化：」块（妆造间整套主体保留）；其余提示词框写入「外观要求：」多行块。
                const next = variant === "appearance" ? text : variant === "refine" ? applyAppearanceRefinement(previousPrompt, text) : applyAppearanceToPrompt(previousPrompt, text);
                if (next === previousPrompt) {
                    onCloseRef.current();
                    return;
                }
                onChangeRef.current(next);
                const name = typeof data.cardName === "string" && data.cardName.trim() ? data.cardName.trim() : displayName || "外观参考";
                const entryIds = Array.isArray(data.entryIds) ? data.entryIds.filter((item): item is string => typeof item === "string") : [];
                onAppliedRef.current?.({ kind: "appearance", entryIds, name, text });
                setUndoState({ previousPrompt, name, kind: "appearance" });
            } else if (data.type === "vfx:apply") {
                const beats = Array.isArray(data.beats) ? data.beats.filter((item): item is string => typeof item === "string" && item.trim() !== "") : [];
                if (!beats.length) return;
                const next = applyVfxToPrompt(previousPrompt, beats);
                if (next === previousPrompt) {
                    onCloseRef.current();
                    return;
                }
                onChangeRef.current(next);
                const code = typeof data.code === "string" ? data.code.trim() : "";
                const name = (typeof data.title === "string" && data.title.trim()) || displayName || "特效参考";
                const text = buildVfxLine(beats);
                const vfxId = typeof data.id === "string" ? data.id : "";
                onAppliedRef.current?.({ kind: "vfx", id: vfxId, name, text });
                // 参考图联动：只接受同源、位于特效静态站下的示意图地址；失败时不影响提示词写入。
                if (data.withReference === true && onReferenceImageRef.current) {
                    try {
                        const poster = new URL(typeof data.poster === "string" ? data.poster : "", window.location.origin);
                        const basePath = new URL(baseFor("vfx"), window.location.origin).pathname;
                        if (poster.origin === window.location.origin && poster.pathname.startsWith(basePath) && poster.pathname.includes("/assets/") && poster.pathname.endsWith(".webp")) {
                            void onReferenceImageRef.current({ id: vfxId, code, name, url: poster.toString() });
                        }
                    } catch {
                        /* 忽略非法示意图地址，提示词照常写入 */
                    }
                }
                setUndoState({ previousPrompt, name, kind: "vfx" });
            } else {
                return;
            }
            if (timerRef.current) window.clearTimeout(timerRef.current);
            timerRef.current = window.setTimeout(() => setUndoState(null), UNDO_VISIBLE_MS);
            onCloseRef.current();
        };
        window.addEventListener("message", handleMessage);
        return () => window.removeEventListener("message", handleMessage);
    }, [open, embedSrc, variant]);

    useEffect(
        () => () => {
            if (timerRef.current) window.clearTimeout(timerRef.current);
        },
        [],
    );

    const undo = () => {
        if (!undoState) return;
        if (timerRef.current) window.clearTimeout(timerRef.current);
        onChangeRef.current(undoState.previousPrompt);
        setUndoState(null);
    };

    const activeLibrary = REFERENCE_LIBRARIES.find((item) => item.kind === activeKind) ?? REFERENCE_LIBRARIES[0];

    return (
        <>
            <AppDrawer
                open={open}
                onClose={onClose}
                placement="right"
                width="min(640px, 100vw)"
                title={
                    <div className="reference-picker-head">
                        <div className="reference-picker-tabs" role="tablist" aria-label="参考库">
                            {visibleLibraries.map((item) => (
                                <button key={item.kind} type="button" role="tab" aria-selected={activeKind === item.kind} className={`reference-picker-tab${activeKind === item.kind ? " is-active" : ""}`} onClick={() => selectKind(item.kind)}>
                                    {item.label}
                                </button>
                            ))}
                        </div>
                        <span className="reference-picker-hint">
                            {activeKind === "vfx"
                                ? "挑一条特效，把三拍写进当前提示词"
                                : variant === "refine" && activeKind === "appearance"
                                  ? "挑外观细化，加入这套造型"
                                  : activeKind === "appearance"
                                    ? variant === "appearance"
                                        ? "挑外观词条，写进角色外貌描述"
                                        : "挑外观词条，把要求加进当前提示词"
                                    : variant === "appearance"
                                      ? "挑一套妆造，写进角色造型外观"
                                      : variant === "refine"
                                        ? "看图找参考，选一张把要求加进这套造型"
                                        : "看图找参考，选一张把要求加进当前提示词"}
                        </span>
                    </div>
                }
                rootClassName="reference-picker-drawer"
                flush
                styles={{
                    header: { padding: "10px 16px" },
                    body: { overflow: "hidden" },
                }}
            >
                {open ? <iframe key={activeKind} ref={iframeRef} className="reference-picker-frame" src={embedSrc} title={`${activeLibrary.title}图墙`} allow="clipboard-read; clipboard-write" /> : null}
            </AppDrawer>
            {undoState
                ? createPortal(
                      // 挂到 body：避免被页面顶部栏或带 transform 的面板容器裁住/挡住；位置与层级对全站一致。
                      <div className="reference-apply-toast" role="status" aria-live="polite">
                          <span className="reference-apply-toast-text">
                              已加入{kindLabel(undoState.kind)}：{undoState.name}
                          </span>
                          <button type="button" className="reference-apply-toast-undo" onClick={undo}>
                              <Undo2 className="size-3.5" aria-hidden="true" />
                              撤销
                          </button>
                      </div>,
                      document.body,
                  )
                : null}
            <ReferenceSheetDialog request={sheetRequest} onClose={() => setSheetRequest(null)} />
        </>
    );
}
