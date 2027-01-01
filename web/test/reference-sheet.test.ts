import { describe, expect, test } from "bun:test";
import {
    REFERENCE_SHEET_LABEL_MAX_CHARS,
    REFERENCE_SHEET_PENDING_KEY,
    REFERENCE_SHEET_PENDING_MAX_AGE_MS,
    REFERENCE_SHEET_PROMPT_MAX_CHARS,
    buildPendingReferenceSheet,
    parsePendingReferenceSheet,
    parseReferenceSheetMessage,
    readPendingReferenceSheet,
    referenceSheetKindLabel,
    referenceSheetSourceLabel,
    referenceSheetWorkbenchUrl,
    writePendingReferenceSheet,
    type PendingReferenceSheet,
    type ReferenceSheetRequest,
    type ReferenceSheetStorage,
} from "../src/components/reference/reference-sheet";

const NOW = 1_800_000_000_000;

function memoryStorage(initial: Record<string, string> = {}) {
    const data = new Map<string, string>(Object.entries(initial));
    const storage: ReferenceSheetStorage = {
        getItem: (key) => (data.has(key) ? data.get(key)! : null),
        setItem: (key, value) => {
            data.set(key, String(value));
        },
        removeItem: (key) => {
            data.delete(key);
        },
    };
    return { storage, data };
}

function request(overrides: Partial<ReferenceSheetRequest> = {}): ReferenceSheetRequest {
    return {
        source: "appearance",
        kind: "single",
        title: "黑色晚宴 · 女士",
        sourceName: "外观参考单图",
        prompt: "一位女士身穿黑色晚宴礼服，站在暖光走廊中，正面全身，柔和光影。",
        ...overrides,
    };
}

describe("parseReferenceSheetMessage", () => {
    test("识别外观单图/整图与妆造定妆照请求，忽略额外字段", () => {
        expect(parseReferenceSheetMessage({ type: "appearance:requestReferenceSheet", kind: "single", title: "  黑色晚宴 · 女士  ", sourceName: " 外观参考单图 ", prompt: " 原始提示词 ", entryId: "E1", boardId: "B1" })).toEqual({
            source: "appearance",
            kind: "single",
            title: "黑色晚宴 · 女士",
            sourceName: "外观参考单图",
            prompt: " 原始提示词 ",
        });
        expect(parseReferenceSheetMessage({ type: "appearance:requestReferenceSheet", kind: "board", title: "整图参考表", sourceName: "外观助手", prompt: "整图提示词" })).toEqual({
            source: "appearance",
            kind: "board",
            title: "整图参考表",
            sourceName: "外观助手",
            prompt: "整图提示词",
        });
        expect(parseReferenceSheetMessage({ type: "wardrobe:requestReferenceSheet", kind: "portrait", title: "黑色晚宴 · 女士 · 中文", sourceName: "黑色晚宴 · 女士", prompt: "定妆照提示词", lookId: "t61-f", framing: "character", lang: "zh" })).toEqual({
            source: "wardrobe",
            kind: "portrait",
            title: "黑色晚宴 · 女士 · 中文",
            sourceName: "黑色晚宴 · 女士",
            prompt: "定妆照提示词",
        });
    });

    test("空/非字符串/超长 prompt 返回 null；trim 后 20000 字符合法", () => {
        const base = { type: "appearance:requestReferenceSheet", kind: "single", title: "x", sourceName: "y" };
        expect(parseReferenceSheetMessage({ ...base, prompt: "" })).toBeNull();
        expect(parseReferenceSheetMessage({ ...base, prompt: "   \n\t " })).toBeNull();
        expect(parseReferenceSheetMessage({ ...base, prompt: 123 })).toBeNull();
        expect(parseReferenceSheetMessage({ ...base, prompt: null })).toBeNull();
        expect(parseReferenceSheetMessage({ ...base })).toBeNull();
        const max = "字".repeat(REFERENCE_SHEET_PROMPT_MAX_CHARS);
        const parsed = parseReferenceSheetMessage({ ...base, prompt: ` ${max} ` });
        expect(parsed).not.toBeNull();
        expect(parsed!.prompt).toBe(` ${max} `);
        expect(parseReferenceSheetMessage({ ...base, prompt: `${max}多` })).toBeNull();
        expect(parseReferenceSheetMessage({ ...base, prompt: "a".repeat(REFERENCE_SHEET_PROMPT_MAX_CHARS + 1) })).toBeNull();
    });

    test("kind 白名单与非法消息返回 null", () => {
        expect(parseReferenceSheetMessage({ type: "appearance:requestReferenceSheet", kind: "portrait", title: "x", sourceName: "y", prompt: "p" })).toBeNull();
        expect(parseReferenceSheetMessage({ type: "wardrobe:requestReferenceSheet", kind: "single", title: "x", sourceName: "y", prompt: "p" })).toBeNull();
        expect(parseReferenceSheetMessage({ type: "wardrobe:requestReferenceSheet", kind: "board", prompt: "p" })).toBeNull();
        expect(parseReferenceSheetMessage({ type: "appearance:requestReferenceSheet", kind: "single", prompt: "p" })).toEqual({ source: "appearance", kind: "single", title: "", sourceName: "", prompt: "p" });
        expect(parseReferenceSheetMessage({ type: "appearance:apply", kind: "role", prompt: "p" })).toBeNull();
        expect(parseReferenceSheetMessage({ type: "wardrobe:apply", kind: "portrait", prompt: "p" })).toBeNull();
        expect(parseReferenceSheetMessage({ kind: "single", prompt: "p" })).toBeNull();
        expect(parseReferenceSheetMessage(null)).toBeNull();
        expect(parseReferenceSheetMessage(undefined)).toBeNull();
        expect(parseReferenceSheetMessage("appearance:requestReferenceSheet")).toBeNull();
        expect(parseReferenceSheetMessage([])).toBeNull();
        expect(parseReferenceSheetMessage([{ type: "appearance:requestReferenceSheet", kind: "single", prompt: "p" }])).toBeNull();
    });

    test("title/sourceName 做 trim 并按码点截断 120 字符；缺失或非字符串为空串", () => {
        const long = "角".repeat(130);
        const parsed = parseReferenceSheetMessage({ type: "appearance:requestReferenceSheet", kind: "board", title: ` ${long} `, sourceName: 42, prompt: "p" });
        expect(parsed).not.toBeNull();
        expect(Array.from(parsed!.title)).toHaveLength(REFERENCE_SHEET_LABEL_MAX_CHARS);
        expect(parsed!.title).toBe("角".repeat(120));
        expect(parsed!.sourceName).toBe("");
        const emoji = parseReferenceSheetMessage({ type: "appearance:requestReferenceSheet", kind: "single", title: "🎭".repeat(130), sourceName: "来源", prompt: "p" });
        expect(Array.from(emoji!.title)).toHaveLength(120);
        expect(emoji!.title).toBe("🎭".repeat(120));
    });
});

describe("pending 载荷构建与读写", () => {
    test("buildPendingReferenceSheet 生成 id/createdAt 并规范化标题", () => {
        const pending = buildPendingReferenceSheet(request({ title: "  标题  ", sourceName: "来".repeat(130) }), NOW);
        expect(pending.id).toMatch(/^rs-1800000000000-[a-z0-9]{6}$/);
        expect(pending.createdAt).toBe(NOW);
        expect(pending.title).toBe("标题");
        expect(pending.sourceName).toBe("来".repeat(120));
        expect(pending.source).toBe("appearance");
        expect(pending.kind).toBe("single");
        expect(pending.prompt).toBe(request().prompt);
        expect(buildPendingReferenceSheet(request(), NOW, "rs-fixed").id).toBe("rs-fixed");
        const first = buildPendingReferenceSheet(request(), NOW);
        const second = buildPendingReferenceSheet(request(), NOW);
        expect(first.id).not.toBe(second.id);
    });

    test("write 后用 read 原样取回并一次性消费；键名固定", () => {
        const { storage, data } = memoryStorage();
        const written = writePendingReferenceSheet(storage, request(), NOW);
        expect(written).not.toBeNull();
        expect(data.has(REFERENCE_SHEET_PENDING_KEY)).toBe(true);
        expect(JSON.parse(data.get(REFERENCE_SHEET_PENDING_KEY)!)).toEqual(written as PendingReferenceSheet);
        const read = readPendingReferenceSheet(storage, NOW + 1000);
        expect(read).toEqual(written as PendingReferenceSheet);
        expect(data.has(REFERENCE_SHEET_PENDING_KEY)).toBe(false);
        expect(readPendingReferenceSheet(storage, NOW + 1000)).toBeNull();
    });

    test("兼容独立页写入的带 lookId/framing/lang 载荷与数字 createdAt", () => {
        const raw = {
            id: "rs-1800000000000-abc123",
            source: "wardrobe",
            kind: "portrait",
            title: "黑色晚宴 · 女士 · 中文",
            sourceName: "黑色晚宴 · 女士",
            prompt: "定妆照提示词",
            lookId: "t61-f",
            framing: "character",
            lang: "zh",
            createdAt: NOW,
        };
        const { storage } = memoryStorage({ [REFERENCE_SHEET_PENDING_KEY]: JSON.stringify(raw) });
        expect(readPendingReferenceSheet(storage, NOW + 1)).toEqual({
            id: raw.id,
            source: "wardrobe",
            kind: "portrait",
            title: raw.title,
            sourceName: raw.sourceName,
            prompt: raw.prompt,
            createdAt: NOW,
        });
    });

    test("过期/边界过期返回 null 并清除；30 分钟内有效", () => {
        const { storage, data } = memoryStorage();
        writePendingReferenceSheet(storage, request(), NOW);
        expect(readPendingReferenceSheet(storage, NOW + REFERENCE_SHEET_PENDING_MAX_AGE_MS)).not.toBeNull();
        expect(data.has(REFERENCE_SHEET_PENDING_KEY)).toBe(false);
        writePendingReferenceSheet(storage, request(), NOW);
        expect(readPendingReferenceSheet(storage, NOW + REFERENCE_SHEET_PENDING_MAX_AGE_MS + 1)).toBeNull();
        expect(data.has(REFERENCE_SHEET_PENDING_KEY)).toBe(false);
        writePendingReferenceSheet(storage, request(), NOW);
        expect(readPendingReferenceSheet(storage, NOW + 500, 499)).toBeNull();
        writePendingReferenceSheet(storage, request(), NOW);
        expect(readPendingReferenceSheet(storage, NOW + 499, 499)).not.toBeNull();
    });

    test("损坏 JSON / 无效载荷返回 null 并清除", () => {
        const corrupted = ["not-json", "[]", "null", JSON.stringify({})];
        for (const raw of corrupted) {
            const { storage, data } = memoryStorage({ [REFERENCE_SHEET_PENDING_KEY]: raw });
            expect(readPendingReferenceSheet(storage, NOW)).toBeNull();
            expect(data.has(REFERENCE_SHEET_PENDING_KEY)).toBe(false);
        }
        const valid = buildPendingReferenceSheet(request(), NOW);
        const invalidPayloads: unknown[] = [
            { ...valid, source: "style" },
            { ...valid, kind: "portrait" },
            { ...valid, kind: "board", source: "wardrobe" },
            { ...valid, prompt: "   " },
            { ...valid, prompt: "x".repeat(REFERENCE_SHEET_PROMPT_MAX_CHARS + 1) },
            { ...valid, id: "" },
            { ...valid, id: 12 },
            { ...valid, createdAt: String(NOW) },
            { ...valid, createdAt: 0 },
            { ...valid, createdAt: -1 },
            { ...valid, createdAt: null },
        ];
        for (const payload of invalidPayloads) {
            const { storage, data } = memoryStorage({ [REFERENCE_SHEET_PENDING_KEY]: JSON.stringify(payload) });
            expect(parsePendingReferenceSheet(payload)).toBeNull();
            expect(readPendingReferenceSheet(storage, NOW)).toBeNull();
            expect(data.has(REFERENCE_SHEET_PENDING_KEY)).toBe(false);
        }
        expect(parsePendingReferenceSheet(valid)).toEqual(valid);
    });

    test("键不存在返回 null 且不写入", () => {
        const { storage, data } = memoryStorage();
        expect(readPendingReferenceSheet(storage, NOW)).toBeNull();
        expect(data.size).toBe(0);
    });

    test("Storage 抛错或不可用时不崩溃", () => {
        const throwing: ReferenceSheetStorage = {
            getItem: () => {
                throw new Error("blocked");
            },
            setItem: () => {
                throw new Error("quota");
            },
            removeItem: () => {
                throw new Error("blocked");
            },
        };
        expect(writePendingReferenceSheet(throwing, request(), NOW)).toBeNull();
        expect(readPendingReferenceSheet(throwing, NOW)).toBeNull();
        expect(writePendingReferenceSheet(null, request(), NOW)).toBeNull();
        expect(writePendingReferenceSheet(undefined, request(), NOW)).toBeNull();
        expect(readPendingReferenceSheet(null, NOW)).toBeNull();
        expect(readPendingReferenceSheet(undefined, NOW)).toBeNull();

        // removeItem 抛错不影响读取结果，也不让页面崩溃。
        const { storage } = memoryStorage();
        writePendingReferenceSheet(storage, request(), NOW);
        const failingRemove: ReferenceSheetStorage = {
            getItem: storage.getItem,
            setItem: storage.setItem,
            removeItem: () => {
                throw new Error("blocked");
            },
        };
        expect(readPendingReferenceSheet(failingRemove, NOW)).toMatchObject({ source: "appearance", prompt: request().prompt });
        // setItem 抛错返回 null。
        const failingWrite: ReferenceSheetStorage = { ...storage, setItem: throwing.setItem };
        expect(writePendingReferenceSheet(failingWrite, request(), NOW)).toBeNull();
    });
});

describe("工作台入口与文案", () => {
    test("referenceSheetWorkbenchUrl 指向图片工作台并带 refsheet=1", () => {
        expect(referenceSheetWorkbenchUrl()).toBe("/toolbox/image?refsheet=1");
    });

    test("来源与类型徽标文案", () => {
        expect(referenceSheetSourceLabel("appearance")).toBe("外观（女美）");
        expect(referenceSheetSourceLabel("wardrobe")).toBe("妆造间");
        expect(referenceSheetKindLabel({ source: "appearance", kind: "single" })).toBe("单图参考表");
        expect(referenceSheetKindLabel({ source: "appearance", kind: "board" })).toBe("整图参考表");
        expect(referenceSheetKindLabel({ source: "wardrobe", kind: "portrait" })).toBe("定妆照");
    });
});
