import { expect, spyOn, test } from "bun:test";
import { Window } from "happy-dom";
import type { EcommerceExportItem } from "../src/pages/ecommerce/export";

function interceptIframeNavigation(dom: Window): { requested: string[]; restore: () => void } {
    const requested: string[] = [];
    const descriptor = Object.getOwnPropertyDescriptor(dom.HTMLIFrameElement.prototype, "src")!;
    Object.defineProperty(dom.HTMLIFrameElement.prototype, "src", {
        configurable: true,
        get() {
            return descriptor.get?.call(this) ?? "";
        },
        set(value: string) {
            // Record the navigation without loading it; happy-dom would otherwise schedule its own frame load.
            requested.push(String(value));
        },
    });
    return {
        requested,
        restore: () => Object.defineProperty(dom.HTMLIFrameElement.prototype, "src", descriptor),
    };
}

test("ZIP download navigates a same-origin GET iframe synchronously and preserves selection order", async () => {
    const dom = new Window({ url: "http://localhost/ecommerce" });
    const previous = Object.getOwnPropertyDescriptor(globalThis, "document");
    Object.defineProperty(globalThis, "document", { value: dom.document, configurable: true });
    const navigation = interceptIframeNavigation(dom);
    const submit = spyOn(dom.HTMLFormElement.prototype, "submit").mockImplementation(() => {});
    try {
        const { startEcommerceDownload } = await import("../src/pages/ecommerce/export");
        const items = Array.from({ length: 9 }, (_, i) => ({ resourceId: `image-${i}`, assetId: `asset-${i}`, index: i, image: {} })) as EcommerceExportItem[];
        expect(startEcommerceDownload(items)).toBe(true);
        expect(submit).not.toHaveBeenCalled();
        expect(dom.document.querySelector("form")).toBeNull();
        expect(dom.document.querySelectorAll("iframe")).toHaveLength(1);
        expect(navigation.requested).toHaveLength(1);
        const url = new URL(navigation.requested[0], "http://localhost");
        expect(url.pathname).toBe("/api/ecommerce/download");
        expect(url.searchParams.getAll("resourceId")).toEqual(items.map((item) => item.resourceId!));
    } finally {
        submit.mockRestore();
        navigation.restore();
        if (previous) Object.defineProperty(globalThis, "document", previous);
        else Reflect.deleteProperty(globalThis, "document");
    }
});

test("ZIP download preserves slow in-flight iframes and reclaims them on load or after proxy timeout", async () => {
    const dom = new Window({ url: "http://localhost/ecommerce" });
    const prevDoc = Object.getOwnPropertyDescriptor(globalThis, "document");
    const prevSetTimeout = globalThis.setTimeout;
    const prevClearTimeout = globalThis.clearTimeout;
    const scheduled: Array<{ fn: () => void; delay: number }> = [];
    Object.defineProperty(globalThis, "document", { value: dom.document, configurable: true });
    globalThis.setTimeout = ((fn: () => void, delay?: number) => {
        scheduled.push({ fn, delay: Number(delay) });
        return scheduled.length as unknown as ReturnType<typeof setTimeout>;
    }) as typeof setTimeout;
    globalThis.clearTimeout = (() => {}) as typeof clearTimeout;
    const navigation = interceptIframeNavigation(dom);
    try {
        const { startEcommerceDownload } = await import("../src/pages/ecommerce/export");
        const items = [
            { resourceId: "image-1", assetId: "asset-1", index: 0, image: {} },
            { resourceId: "image-2", assetId: "asset-2", index: 1, image: {} },
        ] as EcommerceExportItem[];
        expect(startEcommerceDownload(items)).toBe(true);
        expect(startEcommerceDownload(items)).toBe(true);
        expect(dom.document.querySelectorAll("iframe")).toHaveLength(2);
        expect(navigation.requested).toEqual(["/api/ecommerce/download?resourceId=image-1&resourceId=image-2", "/api/ecommerce/download?resourceId=image-1&resourceId=image-2"]);
        expect(scheduled).toHaveLength(2);
        // Must not abort slow (>30s) ZIP header responses; matches nginx proxy_read_timeout (3600s).
        expect(scheduled[0].delay).toBeGreaterThanOrEqual(3_600_000);
        scheduled[0].fn();
        expect(dom.document.querySelectorAll("iframe")).toHaveLength(1);
        // Cross-origin or error load reclaims the iframe immediately.
        const secondFrame = dom.document.querySelector("iframe")!;
        Object.defineProperty(secondFrame, "contentDocument", {
            get() {
                throw new Error("cross-origin");
            },
        });
        secondFrame.onload?.(new dom.Event("load") as unknown as Event);
        expect(dom.document.querySelectorAll("iframe")).toHaveLength(0);
    } finally {
        navigation.restore();
        globalThis.setTimeout = prevSetTimeout;
        globalThis.clearTimeout = prevClearTimeout;
        if (prevDoc) Object.defineProperty(globalThis, "document", prevDoc);
        else Reflect.deleteProperty(globalThis, "document");
    }
});
