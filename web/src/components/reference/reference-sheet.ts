/**
 * 「角色设定参考表」独立生成协议（外观助手 / 妆造间 → 画面参考抽屉 → 图片工作台）。
 *
 * 静态参考页通过 postMessage 请求独立生成参考表/定妆照；提示词只用于图片工作台单独出图，
 * 不写入当前提示词、角色外观、造型、分镜，也不触发 apply。跨页传递走 localStorage 的一次性
 * pending 载荷（同一浏览器同源），不把长提示词放进 URL。
 */

export const REFERENCE_SHEET_PENDING_KEY = "huabu.reference-sheet.pending.v1";
export const REFERENCE_SHEET_PROMPT_MAX_CHARS = 20000;
export const REFERENCE_SHEET_LABEL_MAX_CHARS = 120;
export const REFERENCE_SHEET_PENDING_MAX_AGE_MS = 30 * 60 * 1000;
export const REFERENCE_SHEET_WORKBENCH_URL = "/toolbox/image?refsheet=1";

export type ReferenceSheetSource = "appearance" | "wardrobe";
export type ReferenceSheetKind = "single" | "board" | "portrait";

export type ReferenceSheetRequest = {
    source: ReferenceSheetSource;
    kind: string;
    title: string;
    sourceName: string;
    prompt: string;
};

export type PendingReferenceSheet = ReferenceSheetRequest & {
    id: string;
    createdAt: number;
};

/** 只需要 localStorage 的这三个方法，便于单测传入假存储。 */
export type ReferenceSheetStorage = Pick<Storage, "getItem" | "setItem" | "removeItem">;

const ALLOWED_KINDS: Record<ReferenceSheetSource, readonly string[]> = {
    appearance: ["single", "board"],
    wardrobe: ["portrait"],
};

const MESSAGE_TYPES: Record<string, ReferenceSheetSource> = {
    "appearance:requestReferenceSheet": "appearance",
    "wardrobe:requestReferenceSheet": "wardrobe",
};

function isRecord(value: unknown): value is Record<string, unknown> {
    return typeof value === "object" && value !== null && !Array.isArray(value);
}

/** 按 Unicode 码点截断，避免把表情等代理对切成半个字符。 */
function truncateLabel(value: unknown): string {
    if (typeof value !== "string") return "";
    const trimmed = value.trim();
    const chars = Array.from(trimmed);
    return chars.length > REFERENCE_SHEET_LABEL_MAX_CHARS ? chars.slice(0, REFERENCE_SHEET_LABEL_MAX_CHARS).join("") : trimmed;
}

function normalizePrompt(value: unknown): string | null {
    if (typeof value !== "string") return null;
    const trimmed = value.trim();
    if (!trimmed || trimmed.length > REFERENCE_SHEET_PROMPT_MAX_CHARS) return null;
    // 校验看 trim 后长度，返回值保留原文，复制/带入时与静态页给出的提示词一致。
    return value;
}

function sourceAllowsKind(source: ReferenceSheetSource, kind: unknown): kind is string {
    return typeof kind === "string" && ALLOWED_KINDS[source].includes(kind);
}

/**
 * 识别参考页发来的独立生成请求：
 * - `{ type: "appearance:requestReferenceSheet", kind: "single" | "board", title, sourceName, prompt }`
 * - `{ type: "wardrobe:requestReferenceSheet", kind: "portrait", title, sourceName, prompt }`
 * 额外字段（entryId/boardId/lookId/framing/lang 等）忽略；不合法返回 null。
 */
export function parseReferenceSheetMessage(data: unknown): ReferenceSheetRequest | null {
    if (!isRecord(data)) return null;
    const type = data.type;
    if (typeof type !== "string" || !Object.prototype.hasOwnProperty.call(MESSAGE_TYPES, type)) return null;
    const source = MESSAGE_TYPES[type];
    if (!sourceAllowsKind(source, data.kind)) return null;
    const prompt = normalizePrompt(data.prompt);
    if (prompt === null) return null;
    return {
        source,
        kind: data.kind as string,
        title: truncateLabel(data.title),
        sourceName: truncateLabel(data.sourceName),
        prompt,
    };
}

export function referenceSheetSourceLabel(source: ReferenceSheetSource): string {
    return source === "appearance" ? "外观（女美）" : "妆造间";
}

export function referenceSheetKindLabel(request: Pick<ReferenceSheetRequest, "source" | "kind">): string {
    if (request.source === "appearance") return request.kind === "board" ? "整图参考表" : "单图参考表";
    return "定妆照";
}

function createPendingId(now: number): string {
    const random = Math.random().toString(36).slice(2, 8).padEnd(6, "0");
    return `rs-${now}-${random}`;
}

export function buildPendingReferenceSheet(request: ReferenceSheetRequest, now: number = Date.now(), id?: string): PendingReferenceSheet {
    return {
        id: typeof id === "string" && id.trim() ? id.trim() : createPendingId(now),
        source: request.source,
        kind: request.kind,
        title: truncateLabel(request.title),
        sourceName: truncateLabel(request.sourceName),
        prompt: request.prompt,
        createdAt: now,
    };
}

/** 解析持久化载荷；`lookId`/`framing`/`lang` 等独立页附加字段允许存在但忽略。 */
export function parsePendingReferenceSheet(value: unknown): PendingReferenceSheet | null {
    if (!isRecord(value)) return null;
    const source = value.source;
    if (source !== "appearance" && source !== "wardrobe") return null;
    if (!sourceAllowsKind(source, value.kind)) return null;
    const prompt = normalizePrompt(value.prompt);
    if (prompt === null) return null;
    const id = typeof value.id === "string" && value.id.trim() ? value.id.trim() : null;
    if (!id) return null;
    const createdAt = value.createdAt;
    if (typeof createdAt !== "number" || !Number.isFinite(createdAt) || createdAt <= 0) return null;
    return {
        id,
        source,
        kind: value.kind as string,
        title: truncateLabel(value.title),
        sourceName: truncateLabel(value.sourceName),
        prompt,
        createdAt,
    };
}

function removePendingQuietly(storage: ReferenceSheetStorage): void {
    try {
        storage.removeItem(REFERENCE_SHEET_PENDING_KEY);
    } catch {
        /* 存储不可用或清理失败只影响一次性消费，不影响页面提示 */
    }
}

/** 写入待带入载荷；存储不可用/写入失败返回 null（调用方据此提示先复制提示词）。 */
export function writePendingReferenceSheet(storage: ReferenceSheetStorage | null | undefined, request: ReferenceSheetRequest, now: number = Date.now(), id?: string): PendingReferenceSheet | null {
    if (!storage || typeof storage.setItem !== "function") return null;
    const pending = buildPendingReferenceSheet(request, now, id);
    try {
        storage.setItem(REFERENCE_SHEET_PENDING_KEY, JSON.stringify(pending));
        return pending;
    } catch {
        return null;
    }
}

/**
 * 读取并一次性消费待带入载荷：成功读取后移除键；过期、损坏或无效同样清除并返回 null。
 * 存储不可用时返回 null 且不抛错。
 */
export function readPendingReferenceSheet(storage: ReferenceSheetStorage | null | undefined, now: number = Date.now(), maxAgeMs: number = REFERENCE_SHEET_PENDING_MAX_AGE_MS): PendingReferenceSheet | null {
    if (!storage || typeof storage.getItem !== "function") return null;
    let raw: string | null;
    try {
        raw = storage.getItem(REFERENCE_SHEET_PENDING_KEY);
    } catch {
        return null;
    }
    if (raw === null || raw === undefined) return null;
    if (typeof storage.removeItem === "function") removePendingQuietly(storage);
    let parsed: unknown;
    try {
        parsed = JSON.parse(raw);
    } catch {
        return null;
    }
    const pending = parsePendingReferenceSheet(parsed);
    if (!pending) return null;
    const age = now - pending.createdAt;
    if (!Number.isFinite(age) || age > maxAgeMs) return null;
    return pending;
}

/** 图片工作台独立生成入口；`?refsheet=1` 触发工作台读取一次性 pending 载荷。 */
export function referenceSheetWorkbenchUrl(): string {
    return REFERENCE_SHEET_WORKBENCH_URL;
}
