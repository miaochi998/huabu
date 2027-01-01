/**
 * 人物角色创作预置文案。
 *
 * 12 种风格与 9 档镜头的原文取自衣姿工作台 studio.js（公司自有）：
 * `docs/Collect items/posewear/site/assets/studio.a055e91230.js` 中的 `STYLES` 与 `SHOTS`；
 * 原始行格式为 `[id, 中文名, 英文片段, 中文片段]`（STYLES）与 `[英文片段, 中文片段]`（SHOTS）。
 * 这里只作为可编辑/可清除的提示词片段，不锁定模型输出。
 */

export type CharacterLanguage = "zh" | "en";

export const DEFAULT_CUSTOM_PROMPT: Record<CharacterLanguage, string> = {
    zh: "写实人物角色设定图，干净浅色背景，自然柔和光，完整人物。",
    en: "Realistic character design sheet, clean light background, natural soft light, full figure.",
};

/**
 * 默认描述随参考槽位变化：
 * 未选环境/光影参考时沿用「干净浅色背景，自然柔和光」的人物设定图默认；
 * 选了环境或光影参考时，默认描述不再写死背景与光线，改为明确跟随对应参考图，避免文字压过参考图。
 */
export type CharacterDescriptionContext = { hasEnvironment?: boolean; hasLight?: boolean };

const ENVIRONMENT_DEFAULT_PROMPT: Record<CharacterLanguage, string> = {
    zh: "写实人物角色设定图，完整人物；场景、背景与陈设以环境参考图为准，人物自然置身于该环境中。",
    en: "Realistic character design sheet, full figure; follow the environment reference for the scene, background and props, with the character naturally placed in that environment.",
};

const LIGHT_DEFAULT_PROMPT: Record<CharacterLanguage, string> = {
    zh: "写实人物角色设定图，完整人物，干净简洁背景；光线方向、明暗与色温氛围以光影参考图为准。",
    en: "Realistic character design sheet, full figure on a clean simple backdrop; follow the lighting reference for light direction, contrast and color temperature.",
};

const ENVIRONMENT_LIGHT_DEFAULT_PROMPT: Record<CharacterLanguage, string> = {
    zh: "写实人物角色设定图，完整人物；场景、背景与陈设以环境参考图为准，光线方向、明暗与色温氛围以光影参考图为准，人物自然置身于该环境中。",
    en: "Realistic character design sheet, full figure; follow the environment reference for the scene, background and props, and the lighting reference for light direction, contrast and color temperature, with the character naturally placed in that environment.",
};

export function defaultCharacterDescription(language: CharacterLanguage, context: CharacterDescriptionContext = {}): string {
    const hasEnvironment = Boolean(context.hasEnvironment);
    const hasLight = Boolean(context.hasLight);
    if (hasEnvironment && hasLight) return ENVIRONMENT_LIGHT_DEFAULT_PROMPT[language];
    if (hasEnvironment) return ENVIRONMENT_DEFAULT_PROMPT[language];
    if (hasLight) return LIGHT_DEFAULT_PROMPT[language];
    return DEFAULT_CUSTOM_PROMPT[language];
}

const DEFAULT_DESCRIPTION_TEXTS: readonly string[] = [
    DEFAULT_CUSTOM_PROMPT.zh,
    DEFAULT_CUSTOM_PROMPT.en,
    ENVIRONMENT_DEFAULT_PROMPT.zh,
    ENVIRONMENT_DEFAULT_PROMPT.en,
    LIGHT_DEFAULT_PROMPT.zh,
    LIGHT_DEFAULT_PROMPT.en,
    ENVIRONMENT_LIGHT_DEFAULT_PROMPT.zh,
    ENVIRONMENT_LIGHT_DEFAULT_PROMPT.en,
];

/** 空文本或任一自动默认描述（含历史旧版默认）：用于让默认描述随参考自动切换，而不把它当成用户手写内容。 */
export function isDefaultCharacterDescription(value: string): boolean {
    const trimmed = value.trim();
    return !trimmed || DEFAULT_DESCRIPTION_TEXTS.includes(trimmed);
}

export type StudioPreset = {
    id: string;
    name: string;
    zh: string;
    en: string;
};

/** 12 种风格（STYLES 原文）。 */
export const STYLE_PRESETS: readonly StudioPreset[] = [
    { id: "keep", name: "照片质感", zh: "写实摄影质感，与原照片画质一致", en: "photorealistic, matching the original photo quality" },
    { id: "studio", name: "影棚大片", zh: "高端时尚影棚，柔和主光，浅灰无缝背景，杂志画册质感", en: "clean high-end fashion studio, soft key light, seamless light-grey backdrop, editorial lookbook photo" },
    { id: "street", name: "城市街拍", zh: "城市街拍抓拍，自然日光，浅景深", en: "candid city street-style photo, natural daylight, shallow depth of field" },
    { id: "ecom", name: "电商白底", zh: "电商模特图，纯白背景，均匀布光，全身构图", en: "e-commerce product-model photo, pure white background, even lighting, full body" },
    { id: "film", name: "胶片氛围", zh: "35mm 胶片摄影，暖色调，轻微颗粒，黄金时刻光线", en: "35mm film photograph, warm tones, subtle grain, golden hour light" },
    { id: "anime", name: "动漫插画", zh: "高质量动漫插画，干净线稿，柔和赛璐璐上色", en: "high-quality anime illustration, clean line art, soft cel shading" },
    { id: "magazine", name: "杂志画报", zh: "时尚杂志画报摄影，精致布光，高级调色质感", en: "high-fashion editorial magazine photography, crisp studio lighting, refined color grading" },
    { id: "concept", name: "游戏原画", zh: "2.5D 游戏原画立绘，厚涂笔触，戏剧性轮廓光，精致细节", en: "2.5D stylized game concept art illustration, painterly brushwork, dramatic rim light, rich detail" },
    {
        id: "sheet",
        name: "角色三视图",
        zh: "角色设定集三视图，纯色干净背景，同一角色的正面、侧面与背面展示，比例与服饰细节完全一致",
        en: "character reference turnaround sheet on clean neutral backdrop showing front, side, and back views with consistent proportions and outfit details",
    },
    { id: "manga", name: "黑白漫画", zh: "日式黑白漫画插画，利落墨线，经典网点纸质感，高反差光影", en: "Japanese monochrome manga illustration, crisp ink linework, halftone screentones, dramatic contrast" },
    { id: "figurine", name: "3D 手办", zh: "3D 潮玩手办渲染，柔和全局光照，细腻哑光质感", en: "collectible matte vinyl designer figurine render, soft studio global illumination, clean miniature scale" },
    { id: "cyber", name: "霓虹夜色", zh: "赛博霓虹夜景，湿润街道霓虹倒影，电影级冷暖反差氛围", en: "cinematic night street scene, cyan and magenta neon reflections on wet pavement, moody atmospheric depth" },
];

/** 9 档镜头（SHOTS 原文；auto 档无附加片段，对应界面上的「自动（不选）」）。 */
export const SHOT_PRESETS: readonly StudioPreset[] = [
    { id: "auto", name: "自动", zh: "", en: "" },
    { id: "closeup", name: "面部特写", zh: "面部特写构图，聚焦五官与神态", en: "tight close-up portrait framing focused on face and expression" },
    { id: "half", name: "半身肖像", zh: "半身肖像构图，腰部以上取景", en: "medium close-up waist-up portrait framing" },
    { id: "cowboy", name: "七分身", zh: "七分身构图，大腿中部以上取景", en: "cowboy shot framed from mid-thigh up" },
    { id: "full", name: "全身", zh: "全身构图，完整呈现头顶至鞋履", en: "full-body framing showing head to shoes with clean headroom" },
    { id: "lens85", name: "85mm 人像镜头", zh: "85mm 人像镜头透视，奶油般浅景深虚化", en: "85mm portrait lens perspective with creamy shallow depth of field" },
    { id: "lens35", name: "35mm 纪实广角", zh: "35mm 纪实广角镜头，兼顾人物与环境层次", en: "35mm wide documentary lens capturing subject and surrounding environment" },
    { id: "low", name: "低机位仰拍", zh: "低机位仰拍视角，增强人物气场与修长比例", en: "low-angle hero shot looking slightly upward for dynamic presence" },
    { id: "high", name: "高机位俯拍", zh: "高机位俯拍视角，强化画面空间纵深", en: "high-angle shot looking down from above with clear spatial depth" },
];

const styleById = new Map(STYLE_PRESETS.map((item) => [item.id, item]));
const shotById = new Map(SHOT_PRESETS.map((item) => [item.id, item]));

export function findStylePreset(id: string | null | undefined): StudioPreset | undefined {
    return id ? styleById.get(id) : undefined;
}

export function findShotPreset(id: string | null | undefined): StudioPreset | undefined {
    return id ? shotById.get(id) : undefined;
}
