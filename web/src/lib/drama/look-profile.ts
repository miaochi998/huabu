/**
 * 结构化「角色造型档案」（Look Profile）——短剧角色/造型的跨库来源记录。
 *
 * 由前端在用户应用「妆造间整套」/「女性之美外观」时自动累积来源（妆造间 lookId、
 * 女性之美词条 entryIds），在保存角色/造型时生成 JSON 随 lookProfileJson 持久化。
 * 仅作结构化来源/追溯，不参与定妆提示词拼装（appearance 文本仍是唯一生成输入）。
 * 对应 schema：docs/女性之美集成调研-20270101/look-profile.schema.json（huabu.look-profile/1）。
 */

export const LOOK_PROFILE_SCHEMA = "huabu.look-profile/1";

export type LookProfileSources = {
    wardrobe?: { lookId: string; name: string };
    role?: { entryIds: string[]; cardName?: string };
    refine?: { entryIds: string[]; sourceName?: string };
};

export type LookProfile = {
    schema: typeof LOOK_PROFILE_SCHEMA;
    name: string;
    gender?: string;
    lookBase?: { source: "wardrobe"; version: string; lookId?: string; name?: string };
    roleBase?: { source: "female-atlas"; version: string; entryIds: string[]; cardName?: string };
    refinements?: { entryIds: string[]; sourceName?: string };
    resolved: { appearanceText: string; chars: number; buildAt: string };
};

const STRING_ID_MAX = 120;

function cleanId(value: unknown): string {
    return typeof value === "string" ? value.trim().slice(0, STRING_ID_MAX) : "";
}

function cleanEntryIds(value: unknown): string[] {
    if (!Array.isArray(value)) return [];
    const out: string[] = [];
    for (const item of value) {
        const id = cleanId(item);
        if (id && !out.includes(id)) out.push(id);
        if (out.length >= 48) break;
    }
    return out;
}

/** 把一次应用（妆造间整套 / 女性之美外观词条）累积进造型档案来源；不覆盖已有来源类型。 */
export function applyLookProfileSource(current: LookProfileSources | null | undefined, patch: LookProfileSources): LookProfileSources {
    const next: LookProfileSources = { ...(current ?? {}) };
    if (patch.wardrobe) {
        const lookId = cleanId(patch.wardrobe.lookId);
        const name = cleanId(patch.wardrobe.name);
        // 空的 lookId 不覆盖已有整套来源（例如跨库跳转/未选造型时）。
        if (lookId) next.wardrobe = { lookId, name: name || lookId };
    }
    if (patch.role) {
        next.role = { entryIds: cleanEntryIds(patch.role.entryIds), ...(patch.role.cardName ? { cardName: cleanId(patch.role.cardName) } : {}) };
    }
    if (patch.refine) {
        next.refine = { entryIds: cleanEntryIds(patch.refine.entryIds), ...(patch.refine.sourceName ? { sourceName: cleanId(patch.refine.sourceName) } : {}) };
    }
    return next;
}

export function hasLookProfileSources(sources?: LookProfileSources | null): boolean {
    return Boolean(sources?.wardrobe || sources?.role || sources?.refine);
}

/** 由来源 + 当前造型名/外观文本生成可持久化的 Look Profile；无任何来源时返回 null。 */
export function buildLookProfile(sources: LookProfileSources | null | undefined, input: { name: string; appearance: string; gender?: string; now?: string }): LookProfile | null {
    if (!sources || !hasLookProfileSources(sources)) return null;
    const appearanceText = (input.appearance || "").trim();
    const profile: LookProfile = {
        schema: LOOK_PROFILE_SCHEMA,
        name: (input.name || "").trim() || sources.wardrobe?.name || sources.role?.cardName || "未命名造型",
        resolved: { appearanceText, chars: [...appearanceText].length, buildAt: input.now || new Date().toISOString() },
    };
    if (input.gender) profile.gender = input.gender;
    if (sources.wardrobe) profile.lookBase = { source: "wardrobe", version: "local", lookId: sources.wardrobe.lookId, name: sources.wardrobe.name };
    if (sources.role) profile.roleBase = { source: "female-atlas", version: "81.2", entryIds: [...sources.role.entryIds], ...(sources.role.cardName ? { cardName: sources.role.cardName } : {}) };
    if (sources.refine) profile.refinements = { entryIds: [...(sources.refine.entryIds ?? [])], ...(sources.refine.sourceName ? { sourceName: sources.refine.sourceName } : {}) };
    return profile;
}

/** 宽松解析之前保存的 lookProfileJson；非法/空/结构不符返回 null（不抛错，保存时再重建）。 */
export function parseLookProfile(raw?: string | null): LookProfile | null {
    if (!raw || typeof raw !== "string") return null;
    try {
        const value = JSON.parse(raw) as Partial<LookProfile> | null;
        if (!value || typeof value !== "object" || Array.isArray(value)) return null;
        if (value.schema !== LOOK_PROFILE_SCHEMA) return null;
        if (!value.resolved || typeof value.resolved.appearanceText !== "string") return null;
        return value as LookProfile;
    } catch {
        return null;
    }
}

/** 从已保存档案还原来源（供编辑角色/造型时继续累积）。 */
export function sourcesFromLookProfile(profile: LookProfile | null | undefined): LookProfileSources {
    if (!profile) return {};
    const sources: LookProfileSources = {};
    if (profile.lookBase?.lookId) sources.wardrobe = { lookId: cleanId(profile.lookBase.lookId), name: cleanId(profile.lookBase.name) || cleanId(profile.lookBase.lookId) };
    if (profile.roleBase) sources.role = { entryIds: cleanEntryIds(profile.roleBase.entryIds), cardName: cleanId(profile.roleBase.cardName) || undefined };
    if (profile.refinements) sources.refine = { entryIds: cleanEntryIds(profile.refinements.entryIds), sourceName: cleanId(profile.refinements.sourceName) || undefined };
    return sources;
}

/** 给界面用的一行摘要，如「造型档案：妆造间 陶土午后 · 女性之美细化 1 条词条」。 */
export function describeLookProfileSources(sources?: LookProfileSources | null): string {
    if (!sources) return "";
    const parts: string[] = [];
    if (sources.wardrobe) parts.push(`妆造间整套 ${sources.wardrobe.name || sources.wardrobe.lookId}`);
    if (sources.role?.entryIds?.length) parts.push(`女性之美本体 ${sources.role.entryIds.length} 条词条`);
    if (sources.refine?.entryIds?.length) parts.push(`女性之美细化 ${sources.refine.entryIds.length} 条词条`);
    return parts.length ? `造型档案：${parts.join(" · ")}` : "";
}

/** 序列化为 PATCH/POST 用的 lookProfileJson 字符串；无来源时返回空串（清空档案）。 */
export function stringifyLookProfile(profile: LookProfile | null): string {
    return profile ? JSON.stringify(profile) : "";
}

export type LookProfilePreview = { state: "empty" } | { state: "valid"; summary: string; name: string; chars: number } | { state: "object" } | { state: "invalid"; message: string };

/**
 * 画布角色卡「角色造型档案」文本域的即时校验/摘要（不抛错）。
 * - empty：留空（保存时清除档案）；
 * - valid：符合 huabu.look-profile/1 且带 resolved，给出摘要与解析外观字数；
 * - object：合法 JSON 对象但不是本 schema（保存时仍按原样存储，仅作来源绑定）；
 * - invalid：非 JSON 或非对象（保存时应拒绝）。
 */
export function previewLookProfileJson(raw?: string | null): LookProfilePreview {
    const text = (raw ?? "").trim();
    if (!text) return { state: "empty" };
    let value: unknown;
    try {
        value = JSON.parse(text);
    } catch {
        return { state: "invalid", message: "造型档案 JSON 格式有误" };
    }
    if (!value || typeof value !== "object" || Array.isArray(value)) {
        return { state: "invalid", message: "造型档案必须是 JSON 对象" };
    }
    const profile = parseLookProfile(JSON.stringify(value));
    if (!profile) return { state: "object" };
    return { state: "valid", summary: describeLookProfileSources(sourcesFromLookProfile(profile)), name: profile.name, chars: profile.resolved.chars };
}
