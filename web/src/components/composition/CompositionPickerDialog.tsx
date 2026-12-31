import { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Undo2 } from "lucide-react";
import { AppDrawer } from "@/components/ui/product/app-drawer";
import { applyCompositionToPrompt, type CompositionSelection } from "./prompt-composition";
import "./composition-picker.css";

/**
 * 构图参考抽屉：内嵌同源独立构图图墙（/composition/?embed=1），
 * 选卡后由 iframe 通过 postMessage 回传原版 core，本组件负责写入当前提示词与撤销。
 *
 * 构图页与图墙数据独立于影策镜像托管，改图墙不必重建镜像；
 * 协议：{ type: "composition:apply", core, cardId, name, mode }。
 */

const DEFAULT_COMPOSITION_BASE = "/composition/";

function compositionBase() {
    const configured = (import.meta.env.VITE_COMPOSITION_BASE as string | undefined)?.trim();
    return configured || DEFAULT_COMPOSITION_BASE;
}

export function compositionEmbedUrl(variant: "prompt" | "agent") {
    const base = compositionBase();
    const url = new URL(base.endsWith("/") ? base : `${base}/`, window.location.origin);
    url.searchParams.set("embed", "1");
    url.searchParams.set("target", variant);
    return url.toString();
}

export type CompositionPickerDialogProps = {
    open: boolean;
    onClose: () => void;
    /** 当前提示词原文（写入时保留它，只追加/替换「构图要求：…」段） */
    prompt: string;
    /** 选卡后回写完整的新提示词（已包含构图要求）；撤销时回写原文 */
    onChange: (nextPrompt: string) => void;
    /** agent：主按钮文案为「让 Agent 按此构图」；prompt：『加入提示词』 */
    variant?: "prompt" | "agent";
    /** 写入成功后的回调（供 Agent 输入框等显示可移除的构图 chip） */
    onApplied?: (selection: CompositionSelection) => void;
};

type UndoState = { previousPrompt: string; name: string };

const UNDO_VISIBLE_MS = 8000;

export function CompositionPickerDialog({ open, onClose, prompt, onChange, variant = "prompt", onApplied }: CompositionPickerDialogProps) {
    const iframeRef = useRef<HTMLIFrameElement | null>(null);
    const promptRef = useRef(prompt);
    const onChangeRef = useRef(onChange);
    const onCloseRef = useRef(onClose);
    const onAppliedRef = useRef(onApplied);
    const timerRef = useRef<number | null>(null);
    const [undoState, setUndoState] = useState<UndoState | null>(null);
    promptRef.current = prompt;
    onChangeRef.current = onChange;
    onCloseRef.current = onClose;
    onAppliedRef.current = onApplied;

    const embedSrc = useMemo(() => (typeof window === "undefined" ? "" : compositionEmbedUrl(variant)), [variant]);

    useEffect(() => {
        if (!open) return;
        const expectedOrigin = new URL(embedSrc).origin;
        const handleMessage = (event: MessageEvent) => {
            if (event.origin !== expectedOrigin) return;
            const frame = iframeRef.current;
            if (!frame || event.source !== frame.contentWindow) return;
            const data = event.data as { type?: unknown; core?: unknown; cardId?: unknown; name?: unknown } | null;
            if (!data || data.type !== "composition:apply") return;
            const core = typeof data.core === "string" ? data.core.trim() : "";
            if (!core) return;
            const previousPrompt = promptRef.current;
            const next = applyCompositionToPrompt(previousPrompt, core);
            if (next === previousPrompt) {
                onCloseRef.current();
                return;
            }
            onChangeRef.current(next);
            const name = typeof data.name === "string" && data.name.trim() ? data.name.trim() : typeof data.cardId === "string" ? data.cardId : "构图参考";
            onAppliedRef.current?.({ cardId: typeof data.cardId === "string" ? data.cardId : "", name, core });
            setUndoState({ previousPrompt, name });
            if (timerRef.current) window.clearTimeout(timerRef.current);
            timerRef.current = window.setTimeout(() => setUndoState(null), UNDO_VISIBLE_MS);
            onCloseRef.current();
        };
        window.addEventListener("message", handleMessage);
        return () => window.removeEventListener("message", handleMessage);
    }, [open, embedSrc]);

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

    return (
        <>
            <AppDrawer
                open={open}
                onClose={onClose}
                placement="right"
                width="min(640px, 100vw)"
                title={
                    <div className="composition-picker-title">
                        <span className="composition-picker-title-main">构图参考</span>
                        <span className="composition-picker-title-sub">看图找构图，选一张把构图要求加进当前提示词</span>
                    </div>
                }
                rootClassName="composition-picker-drawer"
                flush
                styles={{
                    header: { padding: "10px 16px" },
                    body: { overflow: "hidden" },
                }}
            >
                {open ? <iframe ref={iframeRef} className="composition-picker-frame" src={embedSrc} title="构图参考图墙" allow="clipboard-read; clipboard-write" /> : null}
            </AppDrawer>
            {undoState
                ? createPortal(
                      // 挂到 body：避免被页面顶部栏或带 transform 的面板容器裁住/挡住；位置与层级对全站一致。
                      <div className="composition-apply-toast" role="status" aria-live="polite">
                          <span className="composition-apply-toast-text">已加入构图：{undoState.name}</span>
                          <button type="button" className="composition-apply-toast-undo" onClick={undo}>
                              <Undo2 className="size-3.5" aria-hidden="true" />
                              撤销
                          </button>
                      </div>,
                      document.body,
                  )
                : null}
        </>
    );
}
