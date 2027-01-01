import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { Window } from "happy-dom";

// DOM 全局在 beforeAll 里装、afterAll 里拆；依赖 DOM 的模块在装好之后再动态加载，
// 避免污染同进程里的其它测试文件。
let dom: Window;
let originals: Map<string, PropertyDescriptor | undefined>;
let act: typeof import("react").act;
let createRoot: typeof import("react-dom/client").createRoot;
let ReferencePickerDialog: typeof import("../src/components/reference/ReferencePickerDialog").ReferencePickerDialog;
let REFERENCE_SHEET_PENDING_KEY = "";

beforeAll(async () => {
    dom = new Window({ url: "http://localhost/toolbox/image" });
    originals = new Map();
    for (const [key, value] of Object.entries({
        window: dom,
        document: dom.document,
        navigator: dom.navigator,
        HTMLElement: dom.HTMLElement,
        HTMLIFrameElement: dom.HTMLIFrameElement,
        HTMLButtonElement: dom.HTMLButtonElement,
        Element: dom.Element,
        Node: dom.Node,
        SVGElement: dom.SVGElement,
        Event: dom.Event,
        MessageEvent: dom.MessageEvent,
        KeyboardEvent: dom.KeyboardEvent,
        MouseEvent: dom.MouseEvent,
        getComputedStyle: dom.getComputedStyle.bind(dom),
        localStorage: dom.localStorage,
        IS_REACT_ACT_ENVIRONMENT: true,
    })) {
        originals.set(key, Object.getOwnPropertyDescriptor(globalThis, key));
        Object.defineProperty(globalThis, key, { configurable: true, writable: true, value });
    }
    ({ act } = await import("react"));
    ({ createRoot } = await import("react-dom/client"));
    ({ ReferencePickerDialog } = await import("../src/components/reference/ReferencePickerDialog"));
    ({ REFERENCE_SHEET_PENDING_KEY } = await import("../src/components/reference/reference-sheet"));
});

afterAll(() => {
    dom.happyDOM.abort();
    for (const [key, value] of originals) {
        if (value) Object.defineProperty(globalThis, key, value);
        else Reflect.deleteProperty(globalThis, key);
    }
});

type Calls = { onChange: string[]; onApplied: unknown[]; onClose: number };

async function mountDialog(props: { prompt?: string; onApplied?: (value: unknown) => void } = {}) {
    const calls: Calls = { onChange: [], onApplied: [], onClose: 0 };
    const container = dom.document.createElement("div");
    dom.document.body.appendChild(container);
    const root = createRoot(container);
    await act(async () => {
        root.render(
            <ReferencePickerDialog
                open
                onClose={() => {
                    calls.onClose += 1;
                }}
                prompt={props.prompt ?? "当前提示词：一只白瓷马克杯"}
                onChange={(next) => {
                    calls.onChange.push(next);
                }}
                onApplied={(value) => {
                    calls.onApplied.push(value);
                    props.onApplied?.(value);
                }}
            />,
        );
    });
    // 抽屉打开后找到参考页 iframe（可能在 Drawer portal 内）。
    let frame = dom.document.querySelector("iframe.reference-picker-frame") as HTMLIFrameElement | null;
    for (let i = 0; !frame && i < 20; i += 1) {
        await act(async () => {
            await new Promise((resolve) => setTimeout(resolve, 10));
        });
        frame = dom.document.querySelector("iframe.reference-picker-frame") as HTMLIFrameElement | null;
    }
    if (!frame) throw new Error("参考抽屉 iframe 未渲染");
    return {
        root,
        container,
        frame,
        calls,
        cleanup: async () => {
            await act(async () => {
                root.unmount();
            });
            container.remove();
        },
    };
}

async function postFromFrame(frame: HTMLIFrameElement, data: unknown, origin = "http://localhost") {
    let source: unknown = frame.contentWindow;
    if (!source) {
        source = { name: "fake-frame-window" };
        Object.defineProperty(frame, "contentWindow", { value: source, configurable: true });
    }
    const event = new dom.MessageEvent("message", { data, origin });
    Object.defineProperty(event, "source", { value: source, configurable: true });
    await act(async () => {
        dom.dispatchEvent(event as unknown as Event);
    });
}

function dialog(): HTMLElement | null {
    return dom.document.querySelector(".reference-sheet-dialog") as HTMLElement | null;
}

function buttonByText(root: ParentNode, text: string): HTMLButtonElement {
    const button = Array.from(root.querySelectorAll("button")).find((item) => (item.textContent || "").includes(text));
    if (!button) throw new Error(`找不到按钮：${text}`);
    return button as HTMLButtonElement;
}

describe("画面参考抽屉处理角色设定参考表请求", () => {
    test("外观参考表消息只弹独立确认弹窗，不改提示词/不 apply/不关闭抽屉", async () => {
        const view = await mountDialog();
        try {
            const prompt = "一位女士身穿黑色晚宴礼服，正面全身，暖光走廊，柔和光影。".repeat(200);
            await postFromFrame(view.frame, {
                type: "appearance:requestReferenceSheet",
                kind: "board",
                title: "黑色晚宴 · 女士 · 整图参考表",
                sourceName: "外观助手整图",
                prompt,
                entryId: "E1",
                boardId: "B1",
            });
            const panel = dialog();
            expect(panel).not.toBeNull();
            expect(panel!.getAttribute("role")).toBe("dialog");
            expect(panel!.getAttribute("aria-modal")).toBe("true");
            expect(panel!.querySelector("#reference-sheet-title")!.textContent).toBe("角色设定参考表 · 独立生成");
            expect(panel!.textContent).toContain("外观（女美）");
            expect(panel!.textContent).toContain("整图参考表");
            expect(panel!.textContent).toContain("黑色晚宴 · 女士 · 整图参考表");
            expect(panel!.textContent).toContain("外观助手整图");
            expect(panel!.textContent).toContain("仅用于在图片工作台独立生成参考图/参考表；不会写入角色外观、造型或当前提示词，也不会改变已选参考。");
            expect(panel!.querySelector(".reference-sheet-prompt")!.textContent).toBe(prompt);
            expect(view.calls.onChange).toHaveLength(0);
            expect(view.calls.onApplied).toHaveLength(0);
            expect(view.calls.onClose).toBe(0);
            // 抽屉仍保持打开（iframe 仍在）。
            expect(dom.document.querySelector("iframe.reference-picker-frame")).not.toBeNull();
        } finally {
            await view.cleanup();
        }
    });

    test("妆造间定妆照消息显示来源与定妆照徽标；非法消息不弹窗也不改提示词", async () => {
        const view = await mountDialog();
        try {
            await postFromFrame(view.frame, { type: "wardrobe:requestReferenceSheet", kind: "portrait", title: "黑色晚宴 · 女士 · 中文", sourceName: "黑色晚宴 · 女士", prompt: "定妆照原始提示词", lookId: "t61-f", framing: "character", lang: "zh" });
            const panel = dialog();
            expect(panel).not.toBeNull();
            expect(panel!.textContent).toContain("妆造间");
            expect(panel!.textContent).toContain("定妆照");
            expect(panel!.textContent).toContain("黑色晚宴 · 女士 · 中文");
            expect(panel!.querySelector(".reference-sheet-prompt")!.textContent).toBe("定妆照原始提示词");
            expect(view.calls.onChange).toHaveLength(0);
            expect(view.calls.onClose).toBe(0);
        } finally {
            await view.cleanup();
        }

        const invalidView = await mountDialog();
        try {
            await postFromFrame(invalidView.frame, { type: "wardrobe:requestReferenceSheet", kind: "single", title: "坏 kind", sourceName: "x", prompt: "p" });
            expect(dialog()).toBeNull();
            await postFromFrame(invalidView.frame, { type: "appearance:requestReferenceSheet", kind: "single", title: "空 prompt", sourceName: "x", prompt: "   " });
            expect(dialog()).toBeNull();
            await postFromFrame(invalidView.frame, { type: "appearance:requestReferenceSheet", kind: "single", title: "超长", sourceName: "x", prompt: "字".repeat(20001) });
            expect(dialog()).toBeNull();
            expect(invalidView.calls.onChange).toHaveLength(0);
            expect(invalidView.calls.onApplied).toHaveLength(0);
            expect(invalidView.calls.onClose).toBe(0);
        } finally {
            await invalidView.cleanup();
        }
    });

    test("Esc 只关闭确认弹窗，不关闭参考抽屉；关闭后普通构图参考仍可正常写入", async () => {
        const view = await mountDialog();
        try {
            await postFromFrame(view.frame, { type: "appearance:requestReferenceSheet", kind: "single", title: "标题", sourceName: "来源", prompt: "提示词" });
            expect(dialog()).not.toBeNull();
            await act(async () => {
                dom.dispatchEvent(new dom.KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }) as unknown as Event);
            });
            expect(dialog()).toBeNull();
            expect(view.calls.onClose).toBe(0);
            expect(view.calls.onChange).toHaveLength(0);
            expect(dom.document.querySelector("iframe.reference-picker-frame")).not.toBeNull();

            await postFromFrame(view.frame, { type: "composition:apply", cardId: "C1", name: "居中构图", core: "主体居中" });
            expect(view.calls.onChange).toHaveLength(1);
            expect(view.calls.onChange[0]).toContain("主体居中");
            expect(view.calls.onApplied).toHaveLength(1);
            expect(view.calls.onClose).toBe(1);
        } finally {
            await view.cleanup();
        }
    });

    test("复制提示词失败/成功只更新弹窗内反馈；去图片工作台写入 pending 并打开新标签页", async () => {
        const clipboard = { writeText: async (_text: string) => undefined };
        Object.defineProperty(dom.navigator, "clipboard", { value: clipboard, configurable: true });
        const opened = { opener: {} as unknown } as unknown as Window;
        const openedCalls: Array<{ url: string; target: string | undefined }> = [];
        const originalOpen = dom.open.bind(dom);
        (dom as unknown as { open: (url: string, target?: string) => Window | null }).open = (url: string, target?: string) => {
            openedCalls.push({ url, target });
            return opened;
        };
        dom.localStorage.clear();
        const written: string[] = [];
        clipboard.writeText = async (text: string) => {
            written.push(text);
        };
        const view = await mountDialog();
        try {
            const prompt = "完整原始提示词，" + "内容".repeat(5000);
            await postFromFrame(view.frame, { type: "appearance:requestReferenceSheet", kind: "single", title: "标题 A", sourceName: "来源 A", prompt });
            const panel = dialog()!;

            await act(async () => {
                buttonByText(panel, "复制提示词").click();
                await Promise.resolve();
            });
            expect(written).toEqual([prompt]);
            expect(panel.querySelector(".reference-sheet-feedback")!.textContent).toContain("已复制提示词");
            expect(dialog()).not.toBeNull();

            // 复制失败时给出错误提示，不关闭弹窗。
            clipboard.writeText = async () => {
                throw new Error("denied");
            };
            await act(async () => {
                buttonByText(panel, "复制提示词").click();
                await Promise.resolve();
            });
            expect(panel.querySelector(".reference-sheet-feedback")!.textContent).toContain("复制失败");
            expect(panel.querySelector(".reference-sheet-feedback")!.getAttribute("data-tone")).toBe("error");
            expect(dialog()).not.toBeNull();

            await act(async () => {
                buttonByText(panel, "去图片工作台生成").click();
                await Promise.resolve();
            });
            expect(openedCalls).toEqual([{ url: "/toolbox/image?refsheet=1", target: "_blank" }]);
            expect(opened.opener).toBeNull();
            const stored = JSON.parse(dom.localStorage.getItem(REFERENCE_SHEET_PENDING_KEY)!);
            expect(stored).toMatchObject({ source: "appearance", kind: "single", title: "标题 A", sourceName: "来源 A", prompt });
            expect(typeof stored.id).toBe("string");
            expect(typeof stored.createdAt).toBe("number");
            expect(panel.querySelector(".reference-sheet-feedback")!.textContent).toContain("已在新标签页打开图片工作台");
            // 弹窗保持打开，不触发 apply/关闭抽屉。
            expect(view.calls.onChange).toHaveLength(0);
            expect(view.calls.onClose).toBe(0);
        } finally {
            await view.cleanup();
            (dom as unknown as { open: typeof originalOpen }).open = originalOpen;
            dom.localStorage.clear();
        }
    });

    test("新标签页被拦截时提示先复制提示词，且保留已写入的 pending 不误删", async () => {
        const originalOpen = dom.open.bind(dom);
        (dom as unknown as { open: () => Window | null }).open = () => null;
        dom.localStorage.clear();
        const view = await mountDialog();
        try {
            await postFromFrame(view.frame, { type: "appearance:requestReferenceSheet", kind: "single", title: "标题 B", sourceName: "来源 B", prompt: "提示词 B" });
            const panel = dialog()!;
            await act(async () => {
                buttonByText(panel, "去图片工作台生成").click();
                await Promise.resolve();
            });
            const stored = JSON.parse(dom.localStorage.getItem(REFERENCE_SHEET_PENDING_KEY)!);
            expect(stored).toMatchObject({ source: "appearance", kind: "single", title: "标题 B", sourceName: "来源 B", prompt: "提示词 B" });
            const feedback = panel.querySelector(".reference-sheet-feedback")!;
            expect(feedback.getAttribute("data-tone")).toBe("error");
            expect(feedback.textContent).toContain("请先复制提示词");
            expect(dialog()).not.toBeNull();
            expect(view.calls.onChange).toHaveLength(0);
        } finally {
            await view.cleanup();
            (dom as unknown as { open: typeof originalOpen }).open = originalOpen;
            dom.localStorage.clear();
        }
    });
});
