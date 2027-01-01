/**
 * 人物角色创作 · 资源目录加载 Hook。
 *
 * manifest 每次进入页面以 `cache: "no-store"` 读取；各库 JSON 首次按需加载后缓存到内存，
 * 同一页面会话内重复切换库不再请求。加载失败保留可重试状态，不影响页面其它区域。
 */

import { useCallback, useEffect, useRef, useState } from "react";

import { buildStudioAssets, CATALOG_BASE_URL, MANIFEST_URL, normalizeManifest, type CatalogManifest, type StudioAsset } from "./catalog";

export type CatalogLibraryState = {
    status: "loading" | "ready" | "error";
    assets: StudioAsset[];
    error?: string;
};

export type CharacterCatalogState = {
    manifest: CatalogManifest | null;
    status: "loading" | "ready" | "error";
    error: string;
    libraries: Record<string, CatalogLibraryState>;
    reload: () => void;
    ensureLibrary: (libId: string) => Promise<StudioAsset[]>;
};

const rawPayloadCache = new Map<string, Promise<unknown>>();
const assetsCache = new Map<string, Promise<StudioAsset[]>>();

function errorMessage(error: unknown, fallback: string): string {
    return error instanceof Error && error.message ? error.message : fallback;
}

async function fetchJSON(url: string): Promise<unknown> {
    let response: Response;
    try {
        response = await fetch(url, { cache: "no-store", credentials: "same-origin" });
    } catch (error) {
        throw new Error(`无法连接资源目录服务：${errorMessage(error, "网络错误")}`);
    }
    if (!response.ok) throw new Error(`资源目录请求失败（HTTP ${response.status}）`);
    try {
        return await response.json();
    } catch {
        throw new Error("资源目录返回的不是有效 JSON");
    }
}

function libraryCacheKey(version: string, libId: string) {
    return `${version}::${libId}`;
}

export function useCharacterCatalog(): CharacterCatalogState {
    const [manifest, setManifest] = useState<CatalogManifest | null>(null);
    const [status, setStatus] = useState<"loading" | "ready" | "error">("loading");
    const [error, setError] = useState("");
    const [libraries, setLibraries] = useState<Record<string, CatalogLibraryState>>({});
    const manifestRef = useRef<CatalogManifest | null>(null);
    const requestRef = useRef(0);
    const mountedRef = useRef(true);

    useEffect(() => {
        mountedRef.current = true;
        return () => {
            mountedRef.current = false;
        };
    }, []);

    const loadManifest = useCallback(async () => {
        const requestId = ++requestRef.current;
        setStatus("loading");
        setError("");
        try {
            const payload = await fetchJSON(MANIFEST_URL);
            const next = normalizeManifest(payload);
            if (requestId !== requestRef.current || !mountedRef.current) return;
            manifestRef.current = next;
            setManifest(next);
            setLibraries({});
            setStatus("ready");
        } catch (cause) {
            if (requestId !== requestRef.current || !mountedRef.current) return;
            manifestRef.current = null;
            setManifest(null);
            setError(errorMessage(cause, "资源目录加载失败"));
            setStatus("error");
        }
    }, []);

    useEffect(() => {
        void loadManifest();
    }, [loadManifest]);

    const ensureLibrary = useCallback(async (libId: string): Promise<StudioAsset[]> => {
        const current = manifestRef.current;
        if (!current) throw new Error("资源目录尚未加载完成");
        const version = current.version;
        const key = libraryCacheKey(version, libId);
        let pending = assetsCache.get(key);
        if (!pending) {
            pending = (async () => {
                const sourceLib = libId.startsWith("ghil:") ? "ghil" : libId;
                const lib = current.libraries[sourceLib];
                if (!lib?.file) throw new Error(`资源目录缺少 ${libId} 对应的库`);
                const url = `${CATALOG_BASE_URL}/${lib.file}?v=${encodeURIComponent(version)}`;
                const rawKey = `${version}::${url}`;
                let rawPromise = rawPayloadCache.get(rawKey);
                if (!rawPromise) {
                    rawPromise = fetchJSON(url);
                    rawPayloadCache.set(rawKey, rawPromise);
                    void rawPromise.catch(() => {
                        if (rawPayloadCache.get(rawKey) === rawPromise) rawPayloadCache.delete(rawKey);
                    });
                }
                const payload = await rawPromise;
                return buildStudioAssets(libId, payload, current);
            })();
            assetsCache.set(key, pending);
            void pending.catch(() => {
                if (assetsCache.get(key) === pending) assetsCache.delete(key);
            });
        }
        const promise = pending;
        if (mountedRef.current) {
            setLibraries((previous) => {
                const existing = previous[libId];
                if (existing?.status === "ready" && existing.assets.length) return previous;
                if (existing?.status === "loading") return previous;
                return { ...previous, [libId]: { status: "loading", assets: existing?.assets || [] } };
            });
        }
        try {
            const assets = await promise;
            if (mountedRef.current) {
                setLibraries((previous) => ({ ...previous, [libId]: { status: "ready", assets } }));
            }
            return assets;
        } catch (cause) {
            const message = errorMessage(cause, "资源库加载失败");
            if (mountedRef.current) {
                setLibraries((previous) => ({ ...previous, [libId]: { status: "error", assets: [], error: message } }));
            }
            throw cause instanceof Error ? cause : new Error(message);
        }
    }, []);

    return { manifest, status, error, libraries, reload: () => void loadManifest(), ensureLibrary };
}

/** 仅测试使用：清空模块级内存缓存。 */
export function resetCharacterCatalogCache() {
    rawPayloadCache.clear();
    assetsCache.clear();
}
