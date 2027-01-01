import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { referenceSheetKindLabel, referenceSheetSourceLabel, referenceSheetWorkbenchUrl, writePendingReferenceSheet, type PendingReferenceSheet, type ReferenceSheetRequest } from "./reference-sheet";

/**
 * 「角色设定参考表」独立生成确认弹窗：挂到 body 并压过画面参考抽屉。
 * 这里只负责复制提示词或把提示词写入一次性 pending 后打开图片工作台，
 * 不触碰当前提示词/角色外观/造型，也不触发 apply。
 */

type Feedback = { tone: "success" | "error" | "info"; text: string };

export type ReferenceSheetDialogProps = {
    request: ReferenceSheetRequest | null;
    onClose: () => void;
};

function safeLocalStorage(): Storage | null {
    try {
        return window.localStorage;
    } catch {
        return null;
    }
}

export function ReferenceSheetDialog({ request, onClose }: ReferenceSheetDialogProps) {
    const [feedback, setFeedback] = useState<Feedback | null>(null);
    const primaryRef = useRef<HTMLButtonElement | null>(null);
    const onCloseRef = useRef(onClose);
    onCloseRef.current = onClose;

    useEffect(() => {
        setFeedback(null);
        if (!request) return;
        const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null;
        // 打开后把焦点放进弹窗主按钮，键盘用户可直接 Tab 切换复制/关闭。
        const focusTimer = window.setTimeout(() => primaryRef.current?.focus(), 0);
        const handleKeyDown = (event: KeyboardEvent) => {
            if (event.key !== "Escape") return;
            event.preventDefault();
            event.stopPropagation();
            onCloseRef.current();
        };
        window.addEventListener("keydown", handleKeyDown, true);
        return () => {
            window.clearTimeout(focusTimer);
            window.removeEventListener("keydown", handleKeyDown, true);
            if (previous && previous.isConnected) previous.focus();
        };
    }, [request]);

    if (!request || typeof document === "undefined") return null;

    const sourceLabel = referenceSheetSourceLabel(request.source);
    const kindLabel = referenceSheetKindLabel(request);
    const displayTitle = request.title || "未命名参考表";
    const displaySourceName = request.sourceName || (request.source === "appearance" ? "外观助手" : "妆造间");
    const promptChars = Array.from(request.prompt).length;

    const copyPrompt = async () => {
        try {
            if (!navigator.clipboard || typeof navigator.clipboard.writeText !== "function") throw new Error("clipboard unavailable");
            await navigator.clipboard.writeText(request.prompt);
            setFeedback({ tone: "success", text: "已复制提示词，可粘贴到图片工作台或其他工具中使用。" });
        } catch {
            setFeedback({ tone: "error", text: "复制失败，请手动选中上方提示词复制。" });
        }
    };

    const openWorkbench = () => {
        let pending: PendingReferenceSheet | null = null;
        try {
            pending = writePendingReferenceSheet(safeLocalStorage(), request);
        } catch {
            pending = null;
        }
        if (!pending) {
            setFeedback({ tone: "error", text: "无法保存参考表提示词（本地存储不可用或已满）。请先复制提示词，再到图片工作台粘贴生成。" });
            return;
        }
        let opened: Window | null = null;
        try {
            // 不用 window.open 的 "noopener" 特性：Chromium 下它恒返回 null，无法与「被拦截」区分。
            // 先拿到新标签页句柄，同步切断 opener，再用返回值判断是否被浏览器拦截。
            opened = window.open(referenceSheetWorkbenchUrl(), "_blank");
            if (opened) {
                try {
                    opened.opener = null;
                } catch {
                    /* 少数环境不允许改写 opener；新标签页仍已打开 */
                }
            }
        } catch {
            opened = null;
        }
        if (!opened) {
            // 不能删除刚写入的 pending：部分浏览器即使拦截/隐式 noopener 也可能已经打开标签页，
            // 删掉会让新标签页读不到提示词；保留到被下一次写入覆盖或过期即可。
            setFeedback({ tone: "error", text: "未能打开新标签页（可能被浏览器拦截）。请先复制提示词，再到图片工作台粘贴生成。" });
            return;
        }
        setFeedback({ tone: "success", text: "已在新标签页打开图片工作台：确认模型与参数后点击生成即可。" });
    };

    return createPortal(
        <div
            className="reference-sheet-overlay"
            onKeyDown={(event) => {
                if (event.key === "Escape") {
                    event.stopPropagation();
                    onClose();
                }
            }}
        >
            <div className="reference-sheet-dialog" role="dialog" aria-modal="true" aria-labelledby="reference-sheet-title" aria-describedby="reference-sheet-note">
                <header className="reference-sheet-head">
                    <div className="reference-sheet-badges">
                        <span className={`reference-sheet-badge reference-sheet-badge-source is-${request.source}`}>{sourceLabel}</span>
                        <span className="reference-sheet-badge">{kindLabel}</span>
                    </div>
                    <h2 id="reference-sheet-title" className="reference-sheet-title">
                        角色设定参考表 · 独立生成
                    </h2>
                    <p className="reference-sheet-subtitle">独立出图，不影响当前创作内容</p>
                </header>
                <p id="reference-sheet-note" className="reference-sheet-note">
                    仅用于在图片工作台独立生成参考图/参考表；不会写入角色外观、造型或当前提示词，也不会改变已选参考。
                </p>
                <dl className="reference-sheet-meta">
                    <div className="reference-sheet-meta-row">
                        <dt>标题</dt>
                        <dd title={displayTitle}>{displayTitle}</dd>
                    </div>
                    <div className="reference-sheet-meta-row">
                        <dt>来源</dt>
                        <dd title={displaySourceName}>
                            {sourceLabel} · {displaySourceName}
                        </dd>
                    </div>
                </dl>
                <div className="reference-sheet-prompt-wrap">
                    <div className="reference-sheet-prompt-head">
                        <span>原始提示词（只读）</span>
                        <span>{promptChars.toLocaleString("zh-CN")} 字符</span>
                    </div>
                    <pre className="reference-sheet-prompt" tabIndex={0} aria-label="原始提示词（只读预览）">
                        {request.prompt}
                    </pre>
                </div>
                <div className="reference-sheet-feedback" role="status" aria-live="polite" data-tone={feedback?.tone || "idle"}>
                    {feedback ? feedback.text : ""}
                </div>
                <footer className="reference-sheet-actions">
                    <button type="button" className="reference-sheet-button" onClick={onClose}>
                        关闭
                    </button>
                    <button type="button" className="reference-sheet-button" onClick={() => void copyPrompt()}>
                        复制提示词
                    </button>
                    <button type="button" ref={primaryRef} className="reference-sheet-button is-primary" onClick={openWorkbench}>
                        去图片工作台生成 →
                    </button>
                </footer>
            </div>
        </div>,
        document.body,
    );
}
