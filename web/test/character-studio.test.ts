import { describe, expect, test } from "bun:test";

import {
    assetFacets,
    buildStudioAssets,
    countBySlot,
    createSelectedReference,
    filterStudioAssets,
    findPairedAngleIndex,
    joinAssetUrl,
    listStudioClasses,
    normalizeManifest,
    numberReferences,
    orderReferences,
    slotForLibrary,
    SLOT_LIMITS,
    switchPoseVariant,
    type CatalogManifest,
    type SelectedReference,
    type StudioAsset,
} from "../src/pages/character-studio/catalog";
import {
    FALLBACK_CHARACTER_RATIOS,
    addReferenceBlockReason,
    buildCharacterImageParameters,
    canAddReference,
    characterRatioOptions,
    getCharacterModelSupport,
    normalizeCharacterRatio,
    referenceCountIssue,
} from "../src/pages/character-studio/model-support";
import { DEFAULT_CUSTOM_PROMPT, SHOT_PRESETS, STYLE_PRESETS, defaultCharacterDescription, isDefaultCharacterDescription } from "../src/pages/character-studio/presets";
import { composeCharacterPrompt, resolveCharacterDescription } from "../src/pages/character-studio/prompt-compose";
import { CHARACTER_RECIPE_SCHEMA, createRecipeSnapshot, parseRecipe, serializeRecipe } from "../src/pages/character-studio/recipe";
import type { ImageCapabilityConfig } from "../src/lib/model-capabilities";

// ---------- 测试夹具 ----------
const manifest: CatalogManifest = normalizeManifest({
    schema: "huabu.character-studio-catalog/1",
    version: "20270102-1",
    assetsBase: "/yizi/assets/",
    ghilAssetsBase: "/yizi/assets/ghil/",
    classes: [
        { id: "pose", label: "姿态", libraries: ["poses", "depths"] },
        { id: "outfit", label: "服饰", libraries: ["costumes", "anime", "dynasties", "ghil:hanfu"] },
        { id: "persona", label: "人物造型", libraries: ["portraits", "expressions", "hair", "ghil:hair", "ghil:portrait-photo", "ghil:personal"] },
        { id: "environment", label: "环境与物件", libraries: ["scenes", "lights", "props", "furniture", "ghil:marriage"] },
    ],
    libraries: {
        poses: { label: "姿势", file: "poses.json", total: 2, adult: 1 },
        depths: { label: "深度姿势", file: "depths.json", total: 2, adult: 1 },
        costumes: { label: "服装", file: "costumes.json", total: 2, adult: 1 },
        anime: { label: "动画服装", file: "anime.json", total: 1, adult: 0 },
        dynasties: { label: "历代服饰", file: "dynasties.json", total: 1, adult: 0 },
        portraits: { label: "人像", file: "portraits.json", total: 2, adult: 0 },
        expressions: { label: "表情", file: "expressions.json", total: 1, adult: 0 },
        hair: { label: "发型", file: "hair.json", total: 2, adult: 0 },
        scenes: { label: "场景", file: "scenes.json", total: 1, adult: 0 },
        lights: { label: "光影", file: "lights.json", total: 1, adult: 0 },
        props: { label: "道具", file: "props.json", total: 1, adult: 0 },
        furniture: { label: "家具", file: "furniture.json", total: 1, adult: 0 },
        ghil: { label: "GHIL 扩展", file: "ghil.json", total: 4, byCategory: { hanfu: 2, hair: 1, marriage: 1, "portrait-photo": 0, personal: 0 } },
    },
});

const posePayload = [
    {
        id: "P001",
        no: "P001",
        line: "全身·标准",
        cat: "站姿",
        zh: "自然站立",
        en: "standing naturally",
        angles: [
            { zh: "正面", en: "front view", t: "p/t/P001_front.webp", i: "p/i/P001_front.webp", o: "o/p/P001_front.png" },
            { zh: "俯拍", en: "high angle, from above", t: "p/t/P001_high.webp", i: "p/i/P001_high.webp" },
            { zh: "斜侧", en: "three-quarter view", t: "p/t/P001_diag.webp", i: "p/i/P001_diag.webp" },
        ],
    },
    {
        id: "P002",
        no: "P002",
        line: "上半身",
        cat: "坐姿",
        zh: "后仰坐",
        en: "sitting leaning back",
        a: 1,
        angles: [{ zh: "正面", en: "front view", t: "p/t/P002_front.webp", i: "p/i/P002_front.webp" }],
    },
];

// 深度图的角度顺序与线稿不同：必须按角度名称配对。
const depthPayload = {
    pack: { name: "gia-depth" },
    items: [
        {
            id: "P001",
            no: "P001",
            pack: "gia-depth",
            site: "https://example.invalid/",
            zh: "自然站立",
            en: "standing naturally",
            cat: "站姿",
            angles: [
                { zh: "正面", en: "front view", t: "d/thumbs/P001_front.jpg", i: "d/img/P001_front.png" },
                { zh: "斜侧", en: "three-quarter view", t: "d/thumbs/P001_diag.jpg", i: "d/img/P001_diag.png" },
                { zh: "俯拍", en: "high angle, from above", t: "d/thumbs/P001_high.jpg", i: "d/img/P001_high.png" },
            ],
        },
        {
            id: "P002",
            no: "P002",
            zh: "后仰坐",
            a: 1,
            angles: [{ zh: "正面", t: "d/thumbs/P002_front.jpg", i: "d/img/P002_front.png" }],
        },
    ],
};

const costumePayload = [
    { id: "SPR-0001", cat: "春季", ti: "大衣 + 短裙", zh: "象牙白大衣配短裙", en: "ivory coat with mini skirt", kw: "ivory coat denim", t: "c/t/SPR-0001.webp", m: "c/m/SPR-0001.webp", i: "c/i/SPR-0001.webp", o: "o/c/SPR-0001.png" },
    { id: "SPR-0002", cat: "冬季", ti: "羽绒服", zh: "黑色羽绒服", en: "black puffer", kw: "puffer winter", t: "c/t/SPR-0002.webp", m: "c/m/SPR-0002.webp", i: "c/i/SPR-0002.webp", o: "o/c/SPR-0002.png", a: 1 },
];

const portraitPayload = [
    { id: "f71f", no: "F001", sec: "正脸", len: "短发", ti: "短发 · 正脸", zh: "年轻女性正面肖像", en: "young woman portrait", t: "r/t/f71f.webp", m: "r/m/f71f.webp", i: "r/m/f71f.webp", o: "o/r/f71f.png" },
    { id: "f72a", no: "F002", sec: "生活照", len: "长发", ti: "长发 · 生活照", zh: "生活照", en: "casual photo", t: "r/t/f72a.webp", m: "r/m/f72a.webp", i: "r/m/f72a.webp", o: "o/r/f72a.png" },
];

const hairPayload = [
    { id: "H001", no: "H001", cat: "发型", ti: "长发", zh: "长发", en: "long hair", kw: "long hair", angles: [{ zh: "棕发", en: "brown hair", t: "ext/charadb/thumb/H001.webp", i: "ext/charadb/img/H001.jpg" }] },
    { id: "H002", no: "H002", cat: "发色", ti: "金发", zh: "金发", en: "blonde", kw: "blonde hair", t: "h/t/H002.webp", m: "h/m/H002.webp", i: "h/m/H002.webp", o: "o/h/H002.png" },
];

const scenePayload = [
    { id: "E001", no: "E001", cat: "室内", line: "居家", ti: "现代客厅", zh: "现代客厅（白天）", en: "modern living room", angles: [{ zh: "平视", en: "eye-level view", t: "s/t/E001_eye.webp", i: "s/i/E001_eye.webp", o: "o/s/E001_eye.webp" }] },
];

const ghilPayload = {
    items: [
        {
            id: "hanfu:solo:0001",
            gid: "hanfu/服装/汉服/单人/0001.jpg",
            cat: "hanfu",
            sub: "solo",
            title: "暗红刺绣汉服",
            subtitle: "汉服 · 单人",
            thumb: "custom/hanfu/solo/thumbs/0001.webp",
            full: "custom/hanfu/solo/img/0001.jpg",
            tags: ["汉服", "单人", "暗红刺绣汉服"],
        },
        {
            id: "hanfu:three-view:0002",
            gid: "hanfu/服装/汉服/三视图/0002.jpg",
            cat: "hanfu",
            sub: "three-view",
            title: "素白交领汉服",
            subtitle: "汉服 · 三视图",
            thumb: "custom/hanfu/three-view/thumbs/0002.webp",
            full: "custom/hanfu/three-view/img/0002.jpg",
            tags: ["汉服", "三视图"],
        },
        { id: "hair:mannequin:h-1", gid: "hair/mannequin/h-1.jpg", cat: "hair", sub: "mannequin", title: "短发发型", subtitle: "假人发型 · 短发", length: "短发", thumb: "hair/thumbs/h-1.webp", full: "hair/img/h-1.jpg", tags: ["假人发型", "短发"] },
        { id: "marriage:all:01", gid: "marriage/01.jpg", cat: "marriage", sub: "all", title: "结婚登记 01", subtitle: "结婚登记", thumb: "custom/marriage/all/thumbs/01.webp", full: "custom/marriage/all/img/01.jpg", tags: ["结婚登记", "01"] },
    ],
};

const poseAssets = buildStudioAssets("poses", posePayload, manifest);
const depthAssets = buildStudioAssets("depths", depthPayload, manifest);
const costumeAssets = buildStudioAssets("costumes", costumePayload, manifest);
const portraitAssets = buildStudioAssets("portraits", portraitPayload, manifest);
const hairAssets = buildStudioAssets("hair", hairPayload, manifest);
const sceneAssets = buildStudioAssets("scenes", scenePayload, manifest);
const poseLine = poseAssets.find((item) => item.id === "P001")!;
const poseDepth = depthAssets.find((item) => item.id === "P001")!;
const poseAdult = poseAssets.find((item) => item.id === "P002")!;
const portrait = portraitAssets[0];

function imageCapability(overrides: Partial<ImageCapabilityConfig> = {}): ImageCapabilityConfig {
    return {
        references: { promptMaxChars: 32000, maxImages: 20, maxImageBytes: 0, maskSupported: false },
        size: { parameter: "size", values: ["1:1", "16:9", "4:5"], default: "4:5", allowCustom: false },
        resolution: { supported: false, values: [], default: "auto" },
        quality: { supported: true, values: ["auto", "low", "medium", "high"], default: "auto" },
        transparentBackground: { supported: false, default: false },
        responseFormat: { supported: false },
        outputFormat: { supported: false },
        maxOutputs: 4,
        ...overrides,
    } as ImageCapabilityConfig;
}

// ---------- 目录映射 ----------
describe("character-studio · 资源目录映射", () => {
    test("槽位与库映射覆盖四类选材", () => {
        expect(slotForLibrary("poses")).toBe("pose");
        expect(slotForLibrary("depths")).toBe("pose");
        for (const lib of ["costumes", "anime", "dynasties", "ghil:hanfu"]) expect(slotForLibrary(lib)).toBe("outfit");
        for (const lib of ["portraits", "ghil:portrait-photo", "ghil:personal"]) expect(slotForLibrary(lib)).toBe("person");
        for (const lib of ["hair", "expressions", "ghil:hair"]) expect(slotForLibrary(lib)).toBe("detail");
        for (const lib of ["scenes", "lights", "props", "furniture", "ghil:marriage"]) expect(slotForLibrary(lib)).toBe("scene");
        expect(slotForLibrary("unknown")).toBeNull();
        expect(SLOT_LIMITS).toEqual({ person: 3, outfit: 2, pose: 6, detail: 2, scene: 2 });
    });

    test("manifest 校验与 classes 生成子库/计数", () => {
        expect(manifest.version).toBe("20270102-1");
        expect(() => normalizeManifest(null)).toThrow();
        expect(() => normalizeManifest({})).toThrow();
        const classes = listStudioClasses(manifest);
        expect(classes.map((item) => item.id)).toEqual(["pose", "outfit", "persona", "environment"]);
        const poseClass = classes.find((item) => item.id === "pose")!;
        expect(poseClass.libraries.map((lib) => [lib.id, lib.slot, lib.total])).toEqual([
            ["poses", "pose", 2],
            ["depths", "pose", 2],
        ]);
        const persona = classes.find((item) => item.id === "persona")!;
        expect(persona.libraries.find((lib) => lib.id === "ghil:hair")).toMatchObject({ label: "GHIL 发型", slot: "detail", total: 1, adult: 0 });
        expect(persona.libraries.find((lib) => lib.id === "ghil:personal")).toMatchObject({ label: "GHIL 人像·我的", slot: "person", total: 0 });
        const environment = classes.find((item) => item.id === "environment")!;
        expect(environment.libraries.find((lib) => lib.id === "ghil:marriage")).toMatchObject({ slot: "scene", total: 1 });
    });

    test("姿态线稿：角度取图 URL、编号/名称/副标题、搜索与 18+ 标记", () => {
        expect(poseLine.slot).toBe("pose");
        expect(poseLine.kind).toBe("pose-line");
        expect(poseLine.name).toBe("自然站立");
        expect(poseLine.nameEn).toBe("standing naturally");
        expect(poseLine.no).toBe("P001");
        expect(poseLine.facet).toBe("站姿");
        expect(poseLine.adult).toBe(false);
        expect(poseLine.angles.map((angle) => angle.label)).toEqual(["正面", "俯拍", "斜侧"]);
        expect(poseLine.angles[0]).toMatchObject({
            label: "正面",
            thumbUrl: "/yizi/assets/p/t/P001_front.webp",
            detailUrl: "/yizi/assets/p/i/P001_front.webp",
            originalUrl: "/yizi/assets/o/p/P001_front.png",
        });
        expect(poseLine.raw).toBe(posePayload[0] as unknown as Record<string, unknown>);
        expect(poseAdult.adult).toBe(true);
    });

    test("深度姿势走 d/ 路径，且与线稿按角度名称配对（不按索引）", () => {
        expect(poseDepth.slot).toBe("pose");
        expect(poseDepth.kind).toBe("pose-depth");
        expect(poseDepth.angles.map((angle) => angle.label)).toEqual(["正面", "斜侧", "俯拍"]);
        expect(poseDepth.angles[2].thumbUrl).toBe("/yizi/assets/d/thumbs/P001_high.jpg");
        expect(poseDepth.angles[2].detailUrl).toBe("/yizi/assets/d/img/P001_high.png");
        // 线稿索引 0=正面、1=俯拍、2=斜侧；深度索引 0=正面、1=斜侧、2=俯拍。
        expect(findPairedAngleIndex(poseDepth, poseLine.angles[0])).toBe(0);
        expect(findPairedAngleIndex(poseDepth, poseLine.angles[1])).toBe(2);
        expect(findPairedAngleIndex(poseDepth, poseLine.angles[2])).toBe(1);
        expect(findPairedAngleIndex(poseDepth, undefined)).toBe(0);
    });

    test("单图库 costumes/portraits 与带角度库 hair/scenes 的取图规则", () => {
        const costume = costumeAssets[0];
        expect(costume.slot).toBe("outfit");
        expect(costume.kind).toBe("single");
        expect(costume.name).toBe("大衣 + 短裙");
        expect(costume.no).toBe("SPR-0001");
        expect(costume.facet).toBe("春季");
        expect(costume.angles).toEqual([]);
        expect(costume.thumbUrl).toBe("/yizi/assets/c/t/SPR-0001.webp");
        expect(costume.detailUrl).toBe("/yizi/assets/c/i/SPR-0001.webp");
        expect(costume.originalUrl).toBe("/yizi/assets/o/c/SPR-0001.png");
        expect(costumeAssets[1].adult).toBe(true);
        expect(costume.searchText).toContain("ivory coat denim");

        expect(portrait.slot).toBe("person");
        expect(portrait.thumbUrl).toBe("/yizi/assets/r/t/f71f.webp");
        expect(portrait.detailUrl).toBe("/yizi/assets/r/m/f71f.webp");
        expect(portrait.facet).toBe("正脸");
        expect(portrait.subtitle).toContain("短发");

        const hairWithAngles = hairAssets[0];
        expect(hairWithAngles.slot).toBe("detail");
        expect(hairWithAngles.kind).toBe("angles");
        expect(hairWithAngles.thumbUrl).toBe("/yizi/assets/ext/charadb/thumb/H001.webp");
        expect(hairWithAngles.detailUrl).toBe("/yizi/assets/ext/charadb/img/H001.jpg");
        expect(hairWithAngles.angles[0]).toMatchObject({ label: "棕发", en: "brown hair" });
        const hairSingle = hairAssets[1];
        expect(hairSingle.kind).toBe("single");
        expect(hairSingle.thumbUrl).toBe("/yizi/assets/h/t/H002.webp");
        expect(hairSingle.detailUrl).toBe("/yizi/assets/h/m/H002.webp");
        expect(hairSingle.facet).toBe("发色");

        const scene = sceneAssets[0];
        expect(scene.slot).toBe("scene");
        expect(scene.angles[0].thumbUrl).toBe("/yizi/assets/s/t/E001_eye.webp");
        expect(scene.angles[0].detailUrl).toBe("/yizi/assets/s/i/E001_eye.webp");
        expect(scene.detailUrl).toBe("/yizi/assets/s/i/E001_eye.webp");
    });

    test("GHIL 使用 ghilAssetsBase + thumb/full，并按 cat 过滤与进对应槽位", () => {
        const hanfu = buildStudioAssets("ghil:hanfu", ghilPayload, manifest);
        expect(hanfu).toHaveLength(2);
        const first = hanfu[0];
        expect(first.slot).toBe("outfit");
        expect(first.lib).toBe("ghil:hanfu");
        expect(first.kind).toBe("ghil");
        expect(first.thumbUrl).toBe("/yizi/assets/ghil/custom/hanfu/solo/thumbs/0001.webp");
        expect(first.detailUrl).toBe("/yizi/assets/ghil/custom/hanfu/solo/img/0001.jpg");
        expect(first.facet).toBe("单人");
        expect(first.adult).toBe(false);
        expect(first.angles).toEqual([]);
        expect(hanfu[1].facet).toBe("三视图");

        const hair = buildStudioAssets("ghil:hair", ghilPayload, manifest);
        expect(hair).toHaveLength(1);
        expect(hair[0].slot).toBe("detail");
        expect(hair[0].facet).toBe("假人发型");
        expect(hair[0].searchText).toContain("短发");
        expect(hair[0].searchText).toContain("mannequin");

        const marriage = buildStudioAssets("ghil:marriage", ghilPayload, manifest);
        expect(marriage).toHaveLength(1);
        expect(marriage[0].slot).toBe("scene");
    });

    test("joinAssetUrl 兼容相对与绝对基址", () => {
        expect(joinAssetUrl("/yizi/assets/", "p/i/a.webp")).toBe("/yizi/assets/p/i/a.webp");
        expect(joinAssetUrl("/yizi/assets", "/p/i/a.webp")).toBe("/yizi/assets/p/i/a.webp");
        expect(joinAssetUrl("https://cdn.example.com/yizi/", "p/i/a.webp")).toBe("https://cdn.example.com/yizi/p/i/a.webp");
        expect(joinAssetUrl("/yizi/assets/", "")).toBe("");
        expect(joinAssetUrl("/yizi/assets/", "https://other.example/a.webp")).toBe("https://other.example/a.webp");
    });

    test("18+ 默认隐藏、开启后包含全部；不删除数据；facets 随可见范围变化", () => {
        const allPoses = [...poseAssets];
        expect(filterStudioAssets(allPoses, { showAdult: false }).map((item) => item.id)).toEqual(["P001"]);
        expect(filterStudioAssets(allPoses, { showAdult: true }).map((item) => item.id)).toEqual(["P001", "P002"]);
        expect(poseAssets).toHaveLength(2);
        expect(poseAssets[1].adult).toBe(true);

        expect(assetFacets(allPoses, false).map((item) => item.value)).toEqual(["站姿"]);
        expect(
            assetFacets(allPoses, true)
                .map((item) => item.value)
                .sort(),
        ).toEqual(["坐姿", "站姿"]);
        expect(filterStudioAssets(allPoses, { showAdult: true, facet: "坐姿" }).map((item) => item.id)).toEqual(["P002"]);
    });

    test("搜索覆盖名称/编号/英文/标签，多关键词需全部命中", () => {
        expect(filterStudioAssets(costumeAssets, { showAdult: true, query: "SPR-0001" })).toHaveLength(1);
        expect(filterStudioAssets(costumeAssets, { showAdult: true, query: "大衣" })).toHaveLength(1);
        expect(filterStudioAssets(costumeAssets, { showAdult: true, query: "denim coat" }).map((item) => item.id)).toEqual(["SPR-0001"]);
        expect(filterStudioAssets(costumeAssets, { showAdult: true, query: "puffer winter" })).toHaveLength(1);
        expect(filterStudioAssets(costumeAssets, { showAdult: false, query: "puffer" })).toHaveLength(0);
        expect(filterStudioAssets(costumeAssets, { showAdult: true, query: "不存在" })).toHaveLength(0);
        expect(filterStudioAssets(portraitAssets, { showAdult: true, query: "正面肖像" })).toHaveLength(1);
        expect(filterStudioAssets(poseAssets, { showAdult: true, query: "P001" })).toHaveLength(1);
    });

    test("createSelectedReference / switchPoseVariant：线稿↔深度同角度切换并保持 uid", () => {
        // 线稿「俯拍」= 索引 1；对应深度「俯拍」= 索引 2。
        const ref = createSelectedReference(poseLine, 1, poseDepth);
        expect(ref.uid).toBe("pose:P001");
        expect(ref.slot).toBe("pose");
        expect(ref.lib).toBe("poses");
        expect(ref.variant).toBe("line");
        expect(ref.angle).toBe(1);
        expect(ref.angleLabel).toBe("俯拍");
        expect(ref.angleLabelEn).toBe("high angle, from above");
        expect(ref.thumbUrl).toBe("/yizi/assets/p/t/P001_high.webp");
        expect(ref.detailUrl).toBe("/yizi/assets/p/i/P001_high.webp");
        expect(ref.imageUrl).toBe("/yizi/assets/p/i/P001_high.webp");
        expect(ref.alternative).toEqual({
            variant: "depth",
            lib: "depths",
            angle: 2,
            angleLabel: "俯拍",
            angleLabelEn: "high angle, from above",
            thumbUrl: "/yizi/assets/d/thumbs/P001_high.jpg",
            detailUrl: "/yizi/assets/d/img/P001_high.png",
        });

        const depthRef = switchPoseVariant(ref);
        expect(depthRef.uid).toBe("pose:P001");
        expect(depthRef.lib).toBe("depths");
        expect(depthRef.variant).toBe("depth");
        expect(depthRef.angle).toBe(2);
        expect(depthRef.angleLabel).toBe("俯拍");
        expect(depthRef.thumbUrl).toBe("/yizi/assets/d/thumbs/P001_high.jpg");
        expect(depthRef.detailUrl).toBe("/yizi/assets/d/img/P001_high.png");
        expect(depthRef.imageUrl).toBe("/yizi/assets/d/img/P001_high.png");
        expect(depthRef.alternative).toMatchObject({ variant: "line", lib: "poses", angle: 1, angleLabel: "俯拍" });

        const backToLine = switchPoseVariant(depthRef);
        expect(backToLine.variant).toBe("line");
        expect(backToLine.lib).toBe("poses");
        expect(backToLine.angle).toBe(1);
        expect(backToLine.detailUrl).toBe("/yizi/assets/p/i/P001_high.webp");

        // 无配对信息时切换为无操作。
        const noPair = createSelectedReference(poseLine, 0);
        expect(noPair.alternative).toBeUndefined();
        expect(switchPoseVariant(noPair)).toBe(noPair);
    });

    test("非姿态槽位的 uid 与默认角度；从深度库直接选择时 variant=depth", () => {
        const person = createSelectedReference(portrait, 0);
        expect(person).toMatchObject({ uid: "person:portraits:f71f:0", slot: "person", lib: "portraits", variant: "single", angle: 0 });
        expect(person.alternative).toBeUndefined();
        const fromDepth = createSelectedReference(poseDepth, 2, poseLine);
        expect(fromDepth).toMatchObject({ uid: "pose:P001", slot: "pose", lib: "depths", variant: "depth", angle: 2, angleLabel: "俯拍" });
        expect(fromDepth.alternative).toMatchObject({ variant: "line", lib: "poses", angle: 1, angleLabel: "俯拍" });
        const ghil = createSelectedReference(buildStudioAssets("ghil:hanfu", ghilPayload, manifest)[0], 0);
        expect(ghil).toMatchObject({ uid: "outfit:ghil:hanfu:hanfu:solo:0001:0", variant: "ghil", angle: 0 });
        expect(ghil.detailUrl).toBe("/yizi/assets/ghil/custom/hanfu/solo/img/0001.jpg");
        const costume = createSelectedReference(costumeAssets[0], 0);
        expect(costume.uid).toBe("outfit:costumes:SPR-0001:0");
        expect(costume.variant).toBe("single");
        expect(costume.imageUrl).toBe("/yizi/assets/c/i/SPR-0001.webp");
    });

    test("参考图固定顺序 person → outfit → pose → detail → scene，编号图1..N", () => {
        const scene = createSelectedReference(sceneAssets[0], 0);
        const pose = createSelectedReference(poseLine, 0, poseDepth);
        const person1 = createSelectedReference(portrait, 0);
        const person2 = createSelectedReference(portraitAssets[1], 0);
        const outfit = createSelectedReference(costumeAssets[0], 0);
        const detail = createSelectedReference(hairAssets[0], 0);
        const input: SelectedReference[] = [scene, outfit, person1, pose, detail, person2, createSelectedReference(poseLine, 2, poseDepth)];
        const ordered = orderReferences(input);
        expect(ordered.map((ref) => ref.slot)).toEqual(["person", "person", "outfit", "pose", "pose", "detail", "scene"]);
        expect(ordered[0]).toBe(person1);
        expect(ordered[1]).toBe(person2);
        expect(ordered[2]).toBe(outfit);
        expect(ordered[3]).toBe(pose);
        expect(ordered[4].angle).toBe(2);
        const numbered = numberReferences(input);
        expect(numbered.map((item) => [item.number, item.ref.slot])).toEqual([
            [1, "person"],
            [2, "person"],
            [3, "outfit"],
            [4, "pose"],
            [5, "pose"],
            [6, "detail"],
            [7, "scene"],
        ]);
        expect(countBySlot(input, "pose")).toBe(2);
        expect(countBySlot(input, "person")).toBe(2);
        expect(input[0]).toBe(scene); // 不修改入参顺序
    });

    test("findPairedAngleIndex 在标签缺失时按英文或回退到首个角度", () => {
        const depth: StudioAsset = {
            ...poseDepth,
            angles: [
                { label: "正面", en: "front view", thumbUrl: "a", detailUrl: "a" },
                { label: "侧面", en: "side view", thumbUrl: "b", detailUrl: "b" },
            ],
        };
        expect(findPairedAngleIndex(depth, { label: "无匹配", en: "side view", thumbUrl: "", detailUrl: "" })).toBe(1);
        expect(findPairedAngleIndex(depth, { label: "无匹配", en: "nope", thumbUrl: "", detailUrl: "" })).toBe(0);
    });
});

// ---------- 提示词组装 ----------
describe("character-studio · 提示词组装", () => {
    test("完整组合（中文）：参考图说明按槽位分组编号 + 默认/自定义描述 + 风格/镜头/负向", () => {
        const result = composeCharacterPrompt({
            customPrompt: "一位黑金晚宴歌姬，气质成熟",
            // 乱序传入，仍按固定槽位顺序编号
            slots: [
                { slot: "scene", variant: "single" },
                { slot: "pose", variant: "line", angleLabel: "正面" },
                { slot: "person", variant: "single" },
                { slot: "detail", variant: "single" },
                { slot: "person", variant: "single" },
                { slot: "outfit", variant: "single" },
                { slot: "person", variant: "single" },
            ],
            styleId: "studio",
            shotId: "full",
            negative: "多余手指、水印",
            language: "zh",
        });
        expect(result.finalPrompt).toBe(
            [
                "参考图说明：图1-图3为人物形象参考；图4为服饰参考；图5为姿势参考（正面）；图6为发型/表情细节参考；图7为环境与物件参考。请保持人物参考的五官、发型与身份一致，服装参考的款式颜色一致，姿势参考的动作与机位一致，发型与表情细节参考的造型特征一致，场景、背景与陈设和环境参考一致。",
                "一位黑金晚宴歌姬，气质成熟",
                "风格：高端时尚影棚，柔和主光，浅灰无缝背景，杂志画册质感。",
                "镜头：全身构图，完整呈现头顶至鞋履。",
                "避免：多余手指、水印",
            ].join("\n"),
        );
        expect(result.parts.map((part) => part.kind)).toEqual(["references", "description", "style", "shot", "negative"]);
        expect(result.referenceCount).toBe(7);
        expect(result.language).toBe("zh");
    });

    test("无参考图：只输出描述，不出现参考图说明与图号", () => {
        const result = composeCharacterPrompt({ slots: [] });
        expect(result.finalPrompt).toBe(DEFAULT_CUSTOM_PROMPT.zh);
        expect(result.finalPrompt).not.toContain("参考图");
        expect(result.finalPrompt).not.toContain("图1");
        expect(result.parts).toEqual([{ kind: "description", text: DEFAULT_CUSTOM_PROMPT.zh }]);
        expect(result.referenceCount).toBe(0);
    });

    test("自定义描述为空或空白时使用默认文案；未选风格/镜头/负向时不追加对应片段", () => {
        expect(composeCharacterPrompt({ slots: [], customPrompt: "   " }).finalPrompt).toBe(DEFAULT_CUSTOM_PROMPT.zh);
        const result = composeCharacterPrompt({ slots: [], customPrompt: "  只画一位骑士  ", styleId: null, shotId: null, negative: "  " });
        expect(result.finalPrompt).toBe("只画一位骑士");
        expect(result.parts).toHaveLength(1);
        expect(composeCharacterPrompt({ slots: [], styleId: "not-exist", shotId: "not-exist", language: "en" }).finalPrompt).toBe(DEFAULT_CUSTOM_PROMPT.en);
    });

    test("英文：参考图说明、默认描述、风格/镜头/负向均为英文片段", () => {
        const result = composeCharacterPrompt({
            customPrompt: "",
            slots: [
                { slot: "person", variant: "single" },
                { slot: "person", variant: "single" },
                { slot: "outfit", variant: "single" },
                { slot: "pose", variant: "line", angleLabel: "正面", angleLabelEn: "front view" },
            ],
            styleId: "cyber",
            shotId: "low",
            negative: "watermark, extra fingers",
            language: "en",
        });
        expect(result.finalPrompt).toBe(
            [
                "Reference guide: Images 1-2 are character appearance references; Image 3 is the outfit reference; Image 4 is the pose reference (front view). Keep the facial features, hairstyle, and identity consistent with the character references; keep the style and colors consistent with the outfit references; keep the pose and camera angle consistent with the pose references.",
                DEFAULT_CUSTOM_PROMPT.en,
                "Style: cinematic night street scene, cyan and magenta neon reflections on wet pavement, moody atmospheric depth.",
                "Camera: low-angle hero shot looking slightly upward for dynamic presence.",
                "Avoid: watermark, extra fingers",
            ].join("\n"),
        );
        expect(result.language).toBe("en");
    });

    test("英文角度缺失时回退中文角度；单张与多张角色的动词/复数正确", () => {
        const result = composeCharacterPrompt({
            slots: [
                { slot: "pose", variant: "line", angleLabel: "正面" },
                { slot: "pose", variant: "depth", angleLabel: "斜侧", angleLabelEn: "three-quarter view" },
                { slot: "detail", variant: "single" },
                { slot: "scene", variant: "single" },
                { slot: "outfit", variant: "single" },
            ],
            language: "en",
            customPrompt: "a knight",
        });
        expect(result.finalPrompt.split("\n")[0]).toBe(
            "Reference guide: Image 1 is the outfit reference; Images 2-3 are pose references (正面, three-quarter view, depth map); Image 4 is the hair/expression detail reference; Image 5 is the environment and prop reference. Keep the style and colors consistent with the outfit references; keep the pose and camera angle consistent with the pose references; keep the hairstyle and expression details consistent with the detail references; keep the scene, background and props consistent with the environment references.",
        );
    });

    test("按实际已选槽位生成：仅服饰 + 深度姿态，不提及不存在的人物/场景", () => {
        const result = composeCharacterPrompt({
            slots: [
                { slot: "pose", variant: "depth", angleLabel: "正面" },
                { slot: "outfit", variant: "single" },
            ],
            customPrompt: "",
        });
        expect(result.finalPrompt).toBe(["参考图说明：图1为服饰参考；图2为姿势参考（正面，深度图）。请保持服装参考的款式颜色一致，姿势参考的动作与机位一致。", DEFAULT_CUSTOM_PROMPT.zh].join("\n"));
        expect(result.finalPrompt.split("\n")[0]).not.toContain("人物");
        expect(result.finalPrompt.split("\n")[0]).not.toContain("场景");
        expect(result.finalPrompt).not.toContain("图3");
    });

    test("多张姿态：合并图号范围并列出各角度；仅深度图无角度时的文案", () => {
        const multi = composeCharacterPrompt({
            slots: [
                { slot: "pose", variant: "line", angleLabel: "正面" },
                { slot: "pose", variant: "depth", angleLabel: "斜侧" },
                { slot: "pose", variant: "line", angleLabel: "正面" },
            ],
            customPrompt: "x",
        });
        expect(multi.finalPrompt.split("\n")[0]).toBe("参考图说明：图1-图3为姿势参考（正面、斜侧，深度图）。请保持姿势参考的动作与机位一致。");

        const noAngle = composeCharacterPrompt({ slots: [{ slot: "pose", variant: "depth" }], customPrompt: "x" });
        expect(noAngle.finalPrompt.split("\n")[0]).toBe("参考图说明：图1为姿势参考（深度图）。请保持姿势参考的动作与机位一致。");
    });

    test("单张细节 / 单张场景的保持语句", () => {
        const detailOnly = composeCharacterPrompt({ slots: [{ slot: "detail", variant: "single" }], customPrompt: "x" });
        expect(detailOnly.finalPrompt.split("\n")[0]).toBe("参考图说明：图1为发型/表情细节参考。请保持发型与表情细节参考的造型特征一致。");
        const sceneOnly = composeCharacterPrompt({
            slots: [
                { slot: "scene", variant: "single" },
                { slot: "scene", variant: "single" },
            ],
            customPrompt: "x",
        });
        expect(sceneOnly.finalPrompt.split("\n")[0]).toBe("参考图说明：图1-图2为环境与物件参考。请保持场景、背景与陈设和环境参考一致。");
    });

    test("默认描述随参考槽位变化：未选环境/光影时保持浅色背景默认；选环境/光影参考后不再写死背景与光线", () => {
        expect(defaultCharacterDescription("zh")).toBe(DEFAULT_CUSTOM_PROMPT.zh);
        expect(defaultCharacterDescription("en")).toBe(DEFAULT_CUSTOM_PROMPT.en);
        expect(defaultCharacterDescription("zh", { hasEnvironment: true })).not.toContain("浅色背景");
        expect(defaultCharacterDescription("zh", { hasEnvironment: true })).not.toContain("柔和光");
        expect(defaultCharacterDescription("zh", { hasEnvironment: true })).toContain("环境参考图为准");
        expect(defaultCharacterDescription("zh", { hasLight: true })).not.toContain("自然柔和光");
        expect(defaultCharacterDescription("zh", { hasLight: true })).toContain("光影参考图为准");
        const bothZh = defaultCharacterDescription("zh", { hasEnvironment: true, hasLight: true });
        expect(bothZh).toContain("环境参考图为准");
        expect(bothZh).toContain("光影参考图为准");
        expect(bothZh).not.toContain("浅色背景");
        expect(defaultCharacterDescription("en", { hasEnvironment: true })).not.toContain("clean light background");
        expect(defaultCharacterDescription("en", { hasLight: true })).not.toContain("natural soft light");
        expect(isDefaultCharacterDescription(DEFAULT_CUSTOM_PROMPT.zh)).toBe(true);
        expect(isDefaultCharacterDescription("")).toBe(true);
        expect(isDefaultCharacterDescription("一位黑金晚宴歌姬")).toBe(false);
    });

    test("选了环境参考：即使传入旧默认文案也自动换成环境默认描述，自定义描述保持不变", () => {
        const refs = [
            { slot: "person" as const, variant: "single" as const },
            { slot: "scene" as const, variant: "single" as const, lib: "scenes" },
        ];
        const legacy = composeCharacterPrompt({ slots: refs, customPrompt: DEFAULT_CUSTOM_PROMPT.zh, language: "zh" });
        expect(legacy.finalPrompt).not.toContain("浅色背景");
        expect(legacy.finalPrompt).not.toContain("自然柔和光");
        expect(legacy.finalPrompt).toContain(defaultCharacterDescription("zh", { hasEnvironment: true }));
        expect(legacy.finalPrompt).toContain("请保持人物参考的五官、发型与身份一致，场景、背景与陈设和环境参考一致。");
        const custom = composeCharacterPrompt({ slots: refs, customPrompt: "在雨夜霓虹街头撑伞的女孩", language: "zh" });
        expect(custom.finalPrompt).toContain("在雨夜霓虹街头撑伞的女孩");
        expect(custom.finalPrompt).not.toContain(defaultCharacterDescription("zh", { hasEnvironment: true }));
        expect(resolveCharacterDescription("", refs, "en")).toBe(defaultCharacterDescription("en", { hasEnvironment: true }));
    });

    test("光影库单独识别为「光影参考」；环境与光影同选时按图号分别给出说明与默认描述", () => {
        const refs = [
            { slot: "person" as const, variant: "single" as const },
            { slot: "scene" as const, variant: "single" as const, lib: "scenes", name: "现代客厅" },
            { slot: "scene" as const, variant: "single" as const, lib: "lights", name: "暖色黄昏" },
        ];
        const zh = composeCharacterPrompt({ slots: refs, customPrompt: "", language: "zh" });
        expect(zh.finalPrompt.split("\n")[0]).toBe(
            "参考图说明：图1为人物形象参考；图2为环境与物件参考（现代客厅）；图3为光影参考（暖色黄昏）。请保持人物参考的五官、发型与身份一致，场景、背景与陈设和环境参考一致，光影参考的光线方向、明暗与色温氛围一致。",
        );
        expect(zh.parts[1]).toEqual({ kind: "description", text: defaultCharacterDescription("zh", { hasEnvironment: true, hasLight: true }) });
        expect(zh.finalPrompt).not.toContain("浅色背景");
        const en = composeCharacterPrompt({ slots: refs, customPrompt: "", language: "en" });
        expect(en.finalPrompt.split("\n")[0]).toContain("Image 2 is the environment and prop reference; Image 3 is the lighting reference.");
        expect(en.finalPrompt.split("\n")[0]).toContain("keep the lighting direction, contrast and color temperature consistent with the lighting references");
        expect(en.parts[1]).toEqual({ kind: "description", text: defaultCharacterDescription("en", { hasEnvironment: true, hasLight: true }) });
        // 仅光影参考时依旧是光影默认描述
        const lightOnly = composeCharacterPrompt({ slots: [{ slot: "scene", variant: "single", lib: "lights" }], customPrompt: "", language: "zh" });
        expect(lightOnly.parts[0].text).toBe("参考图说明：图1为光影参考。请保持光影参考的光线方向、明暗与色温氛围一致。");
        expect(lightOnly.parts[1].text).toBe(defaultCharacterDescription("zh", { hasLight: true }));
    });

    test("全部 12 风格与 9 镜头预置都有独立文案并可用于组装", () => {
        expect(STYLE_PRESETS).toHaveLength(12);
        expect(SHOT_PRESETS).toHaveLength(9);
        for (const style of STYLE_PRESETS) {
            expect(style.zh.length).toBeGreaterThan(0);
            expect(style.en.length).toBeGreaterThan(0);
            const zh = composeCharacterPrompt({ slots: [], styleId: style.id, language: "zh" }).finalPrompt;
            const en = composeCharacterPrompt({ slots: [], styleId: style.id, language: "en" }).finalPrompt;
            expect(zh).toContain(`风格：${style.zh}。`);
            expect(en).toContain(`Style: ${style.en}.`);
        }
        for (const shot of SHOT_PRESETS) {
            if (shot.id === "auto") {
                expect(composeCharacterPrompt({ slots: [], shotId: shot.id, language: "zh" }).finalPrompt).not.toContain("镜头：");
                expect(composeCharacterPrompt({ slots: [], shotId: shot.id, language: "en" }).finalPrompt).not.toContain("Camera:");
                continue;
            }
            expect(composeCharacterPrompt({ slots: [], shotId: shot.id, language: "zh" }).finalPrompt).toContain(`镜头：${shot.zh}。`);
            expect(composeCharacterPrompt({ slots: [], shotId: shot.id, language: "en" }).finalPrompt).toContain(`Camera: ${shot.en}.`);
        }
    });

    test("语言缺省为中文；不会修改传入的槽位数组", () => {
        const slots = [
            { slot: "outfit" as const, variant: "single" as const },
            { slot: "person" as const, variant: "single" as const },
        ];
        const copy = slots.slice();
        const result = composeCharacterPrompt({ slots });
        expect(result.language).toBe("zh");
        expect(slots).toEqual(copy);
        expect(result.finalPrompt.split("\n")[0]).toContain("图1为人物形象参考；图2为服饰参考");
    });
});

// ---------- 模型能力适配 ----------
describe("character-studio · 模型能力适配", () => {
    test("maxImages=0：禁用参考图但允许纯文字生成", () => {
        const support = getCharacterModelSupport(imageCapability({ references: { promptMaxChars: 32000, maxImages: 0, maxImageBytes: 0, maskSupported: false } }));
        expect(support.hasModel).toBe(true);
        expect(support.maxReferences).toBe(0);
        expect(support.supportsReferences).toBe(false);
        expect(referenceCountIssue(0, support)).toBeNull();
        expect(referenceCountIssue(1, support)).toBe("当前模型不支持参考图，请移除已选参考或更换模型");
        expect(addReferenceBlockReason(0, "person", 0, support)).toBe("当前模型不支持参考图，仅可用文字/风格/镜头生成");
        expect(canAddReference(0, "person", 0, support)).toBe(false);
    });

    test("maxImages=1：超限提示移除数量，达到上限阻止加选", () => {
        const support = getCharacterModelSupport(imageCapability({ references: { promptMaxChars: 32000, maxImages: 1, maxImageBytes: 0, maskSupported: false } }));
        expect(support.maxReferences).toBe(1);
        expect(support.supportsReferences).toBe(true);
        expect(referenceCountIssue(0, support)).toBeNull();
        expect(referenceCountIssue(1, support)).toBeNull();
        expect(referenceCountIssue(2, support)).toBe("当前模型最多 1 张参考图，请移除 1 张参考或换模型");
        expect(referenceCountIssue(4, support)).toBe("当前模型最多 1 张参考图，请移除 3 张参考或换模型");
        expect(canAddReference(0, "person", 0, support)).toBe(true);
        expect(addReferenceBlockReason(1, "person", 1, support)).toBe("已达到当前模型参考图上限（1 张）");
        expect(canAddReference(1, "person", 1, support)).toBe(false);
    });

    test("maxImages=20：15 张槽位上限内全部可用，超过模型上限才报错", () => {
        const support = getCharacterModelSupport(imageCapability({ references: { promptMaxChars: 32000, maxImages: 20, maxImageBytes: 0, maskSupported: false } }));
        expect(support.maxReferences).toBe(20);
        expect(referenceCountIssue(15, support)).toBeNull();
        expect(referenceCountIssue(21, support)).toBe("当前模型最多 20 张参考图，请移除 1 张参考或换模型");
        expect(addReferenceBlockReason(20, "person", 0, support)).toBe("已达到当前模型参考图上限（20 张）");
        // 槽位自身的上限优先提示
        expect(addReferenceBlockReason(2, "person", 3, support)).toBe("人物最多选择 3 张");
        expect(addReferenceBlockReason(2, "outfit", 2, support)).toBe("服饰最多选择 2 张");
        expect(addReferenceBlockReason(5, "pose", 6, support)).toBe("姿态最多选择 6 张");
        expect(addReferenceBlockReason(1, "detail", 2, support)).toBe("人物造型补充最多选择 2 张");
        expect(addReferenceBlockReason(1, "scene", 2, support)).toBe("环境与物件最多选择 2 张");
        expect(canAddReference(0, "person", 0, support)).toBe(true);
    });

    test("无可用模型时所有参考加选被阻止并提示先选模型", () => {
        const support = getCharacterModelSupport(null);
        expect(support).toMatchObject({ hasModel: false, maxReferences: 0, supportsReferences: false, maxOutputs: 1, maxCount: 1 });
        expect(referenceCountIssue(0, support)).toBeNull();
        expect(referenceCountIssue(1, support)).toBe("请先选择可用的图片模型");
        expect(addReferenceBlockReason(0, "pose", 0, support)).toBe("请先选择可用的图片模型");
        expect(canAddReference(0, "pose", 0, support)).toBe(false);
    });

    test("画幅比例：优先 presets.ratio，只展示模型支持的值；支持像素值推断与兜底", () => {
        const presetCapability = imageCapability({
            size: {
                parameter: "aspect_ratio",
                values: ["auto", "16:9", "9:16", "3:4"],
                default: "9:16",
                allowCustom: false,
                presets: [
                    { ratio: "16:9", size: "1600x900", tier: "1k", width: 1600, height: 900 },
                    { ratio: "9:16", size: "900x1600", tier: "1k", width: 900, height: 1600 },
                ],
            },
        });
        expect(characterRatioOptions(presetCapability)).toEqual(["16:9", "9:16"]);
        const presetSupport = getCharacterModelSupport(presetCapability);
        expect(presetSupport.ratios).toEqual(["16:9", "9:16"]);
        expect(presetSupport.defaultRatio).toBe("9:16");
        expect(presetSupport.defaultSize).toBe("9:16");
        expect(presetSupport.sizeEnabled).toBe(true);

        const valueCapability = imageCapability({ size: { parameter: "aspect_ratio", values: ["1:1", "3:4", "4:3"], default: "3:4", allowCustom: false } });
        expect(characterRatioOptions(valueCapability)).toEqual(["1:1", "3:4", "4:3"]);
        expect(getCharacterModelSupport(valueCapability).defaultRatio).toBe("3:4");
        expect(getCharacterModelSupport(valueCapability).defaultSize).toBe("3:4");

        const pixelCapability = imageCapability({ size: { parameter: "size", values: ["1024x1024", "1824x1024", "1024x1536"], default: "1024x1536", allowCustom: false } });
        expect(characterRatioOptions(pixelCapability)).toEqual(["1:1", "16:9", "2:3"]);
        expect(getCharacterModelSupport(pixelCapability).defaultRatio).toBe("2:3");
        expect(getCharacterModelSupport(pixelCapability).defaultSize).toBe("1024x1536");

        const emptyCapability = imageCapability({ size: { parameter: "size", values: [], default: "", allowCustom: false } });
        expect(characterRatioOptions(emptyCapability)).toEqual([...FALLBACK_CHARACTER_RATIOS]);
        const emptySupport = getCharacterModelSupport(emptyCapability);
        expect(emptySupport.ratios).toEqual(["1:1", "3:4", "4:5", "9:16"]);
        expect(emptySupport.defaultRatio).toBe("1:1");
        expect(emptySupport.defaultSize).toBe("1:1");

        const autoCapability = imageCapability({ size: { parameter: "aspect_ratio", values: ["auto", "1:1", "16:9"], default: "auto", allowCustom: false } });
        const autoSupport = getCharacterModelSupport(autoCapability);
        expect(autoSupport.defaultRatio).toBe("1:1");
        expect(autoSupport.defaultSize).toBe("auto");
        expect(characterRatioOptions(autoCapability)).toEqual(["1:1", "16:9"]);
    });

    test("size.parameter=none 不提供画幅；归一化只接受支持的值", () => {
        const noneCapability = imageCapability({ size: { parameter: "none", values: [], default: "auto", allowCustom: false }, resolution: { supported: true, values: ["1k", "2k"], default: "2k" } });
        expect(characterRatioOptions(noneCapability)).toEqual([]);
        const support = getCharacterModelSupport(noneCapability);
        expect(support.sizeEnabled).toBe(false);
        expect(support.ratios).toEqual([]);
        expect(support.defaultRatio).toBe("1:1");
        expect(support.defaultSize).toBe("auto");
        expect(support.resolutionSupported).toBe(true);
        expect(support.resolutions).toEqual(["1k", "2k"]);
        expect(support.defaultResolution).toBe("2k");

        const valueSupport = getCharacterModelSupport(imageCapability({ size: { parameter: "aspect_ratio", values: ["16:9", "9:16"], default: "16:9", allowCustom: false } }));
        expect(normalizeCharacterRatio(valueSupport, "9:16")).toBe("9:16");
        expect(normalizeCharacterRatio(valueSupport, " 9:16 ")).toBe("9:16");
        expect(normalizeCharacterRatio(valueSupport, "1:1")).toBe("16:9");
        expect(normalizeCharacterRatio(valueSupport, "")).toBe("16:9");
        expect(normalizeCharacterRatio(valueSupport, "auto")).toBe("16:9");
        const emptySupport = getCharacterModelSupport(imageCapability({ size: { parameter: "size", values: [], default: "", allowCustom: false } }));
        expect(normalizeCharacterRatio(emptySupport, "16:9")).toBe("1:1");
    });

    test("质量/分辨率/数量上限随能力变化，不渲染不支持项", () => {
        const unsupported = getCharacterModelSupport(imageCapability({ quality: { supported: false, values: [], default: "auto" }, maxOutputs: 1 }));
        expect(unsupported.qualitySupported).toBe(false);
        expect(unsupported.qualities).toEqual([]);
        expect(unsupported.defaultQuality).toBe("auto");
        expect(unsupported.resolutionSupported).toBe(false);
        expect(unsupported.resolutions).toEqual([]);
        expect(unsupported.defaultResolution).toBe("auto");
        expect(unsupported.maxOutputs).toBe(1);
        expect(unsupported.maxCount).toBe(1);

        const many = getCharacterModelSupport(imageCapability({ maxOutputs: 15, resolution: { supported: true, values: ["1k", "1.5k", "2k"], default: "2k" }, quality: { supported: false, values: [], default: "auto" } }));
        expect(many.maxOutputs).toBe(15);
        expect(many.maxCount).toBe(4);
        expect(many.qualitySupported).toBe(false);
        expect(many.resolutions).toEqual(["1k", "1.5k", "2k"]);
        expect(many.defaultResolution).toBe("2k");

        const two = getCharacterModelSupport(imageCapability({ maxOutputs: 2 }));
        expect(two.maxCount).toBe(2);
        expect(two.qualities).toEqual(["auto", "low", "medium", "high"]);
        expect(two.defaultQuality).toBe("auto");
        expect(two.promptMaxChars).toBe(32000);
    });

    test("buildCharacterImageParameters：与工作台同口径映射 size/quality/imageResolution/count", () => {
        const capability = imageCapability({
            references: { promptMaxChars: 16000, maxImages: 10, maxImageBytes: 0, maskSupported: false },
            size: { parameter: "size", values: ["1024x1024", "1824x1024"], default: "1024x1024", allowCustom: false },
            quality: { supported: true, values: ["auto", "high"], default: "auto" },
            resolution: { supported: true, values: ["1k", "2k"], default: "2k" },
            maxOutputs: 4,
        });
        const full = buildCharacterImageParameters(capability, { ratio: "1824x1024", quality: "high", imageResolution: "2k", count: 2 });
        expect(full.count).toBe(2);
        expect(full.parameters).toEqual({ size: "1824x1024", quality: "high", imageResolution: "2k", count: 2 });
        expect(full.normalized).toMatchObject({ size: "1824x1024", quality: "high", imageResolution: "2k", count: "2" });

        const omitted = buildCharacterImageParameters(capability, { ratio: "1024x1024", quality: "auto", imageResolution: "auto", count: 1 });
        expect(omitted.parameters).toEqual({ size: "1024x1024", imageResolution: "2k", count: 1 });

        // 数量受模型 maxOutputs 限制；不支持的值归一化到默认值。
        const clamped = buildCharacterImageParameters(capability, { ratio: "9:16", quality: "ultra", imageResolution: "4k", count: 9 });
        expect(clamped.count).toBe(4);
        expect(clamped.parameters.size).toBe("1024x1024");
        expect(clamped.parameters.imageResolution).toBe("2k");
        expect(clamped.parameters.quality).toBeUndefined();
        expect(clamped.parameters.count).toBe(4);
    });

    test("buildCharacterImageParameters：size=none 不发送 size；无质量/分辨率能力时不发送对应参数", () => {
        const noneCapability = imageCapability({
            size: { parameter: "none", values: [], default: "auto", allowCustom: false },
            quality: { supported: false, values: [], default: "auto" },
            resolution: { supported: false, values: [], default: "auto" },
        });
        const result = buildCharacterImageParameters(noneCapability, { ratio: "1:1", quality: "high", imageResolution: "2k", count: 3 });
        expect(result.parameters).toEqual({ count: 3 });
        expect(result.count).toBe(3);
    });
});

// ---------- 方案序列化 ----------
describe("character-studio · 方案序列化", () => {
    const scene = createSelectedReference(sceneAssets[0], 0);
    const pose = createSelectedReference(poseLine, 1, poseDepth);
    const person = createSelectedReference(portrait, 0);
    const outfit = createSelectedReference(costumeAssets[0], 0);

    test("createRecipeSnapshot 固定槽位顺序并带 schema；serialize → parse 往返一致", () => {
        const snapshot = createRecipeSnapshot({
            slots: [scene, pose, person, outfit],
            styleId: "film",
            shotId: "half",
            language: "zh",
            customPrompt: "黑金晚宴歌姬",
            negative: "水印",
            ratio: "3:4",
            quality: "high",
            imageResolution: "2k",
            count: 2,
            model: "image-model",
            modelLabel: "示例模型",
            finalPrompt: "最终提示词文本",
            promptEdited: true,
            savedAt: "2027-01-01T00:00:00.000Z",
        });
        expect(snapshot.schema).toBe(CHARACTER_RECIPE_SCHEMA);
        expect(snapshot.slots.map((ref) => ref.slot)).toEqual(["person", "outfit", "pose", "scene"]);
        const json = serializeRecipe(snapshot);
        expect(typeof json).toBe("string");
        const parsed = parseRecipe(json);
        expect(parsed.ok).toBe(true);
        if (!parsed.ok) return;
        expect(parsed.skipped).toBe(0);
        expect(parsed.recipe).toEqual({ ...snapshot, slots: snapshot.slots });
        expect(parsed.recipe.slots[2]).toMatchObject({ slot: "pose", lib: "poses", variant: "line", angle: 1, angleLabel: "俯拍" });
        expect(parsed.recipe.slots[2].alternative).toMatchObject({ variant: "depth", lib: "depths", angle: 2, angleLabel: "俯拍" });
        expect(parsed.recipe.language).toBe("zh");
        expect(parsed.recipe.promptEdited).toBe(true);
        expect(parsed.recipe.finalPrompt).toBe("最终提示词文本");
    });

    test("parseRecipe 拒绝非 JSON 与缺少 slots 的内容", () => {
        expect(parseRecipe("not json")).toEqual({ ok: false, error: "方案内容不是有效的 JSON" });
        expect(parseRecipe("[]")).toEqual({ ok: false, error: "方案内容格式不正确" });
        expect(parseRecipe("{}")).toEqual({ ok: false, error: "方案缺少参考槽位信息" });
        expect(parseRecipe(JSON.stringify({ slots: "bad" }))).toEqual({ ok: false, error: "方案缺少参考槽位信息" });
    });

    test("parseRecipe 忽略非法/重复/超槽位上限的参考项并计数 skipped", () => {
        const base = { lib: "portraits", assetId: "f71f", variant: "single", angle: 0, name: "人物", thumbUrl: "/t.webp", detailUrl: "/i.webp", imageUrl: "/i.webp" };
        const result = parseRecipe(
            JSON.stringify({
                slots: [
                    { ...base, slot: "person", uid: "p1", assetId: "a1" },
                    { ...base, slot: "person", uid: "p2", assetId: "a2" },
                    { ...base, slot: "person", uid: "p3", assetId: "a3" },
                    { ...base, slot: "person", uid: "p4", assetId: "a4" },
                    { ...base, slot: "person", uid: "p1", assetId: "a5" },
                    { ...base, slot: "unknown", uid: "bad-slot" },
                    { slot: "outfit", lib: "costumes", uid: "no-asset-id" },
                    { ...base, slot: "outfit", uid: "no-url", assetId: "x", thumbUrl: "", detailUrl: "", imageUrl: "" },
                    { ...base, slot: "outfit", uid: "o1", assetId: "spr-1", lib: "costumes", variant: "single", name: "服饰", thumbUrl: "", detailUrl: "", imageUrl: "/c/i.webp" },
                ],
                language: "fr",
                count: 99,
                ratio: "",
            }),
        );
        expect(result.ok).toBe(true);
        if (!result.ok) return;
        expect(result.recipe.slots.map((ref) => ref.uid)).toEqual(["p1", "p2", "p3", "o1"]);
        expect(result.skipped).toBe(5);
        expect(result.recipe.language).toBe("zh");
        expect(result.recipe.count).toBe(4);
        expect(result.recipe.ratio).toBe("1:1");
        expect(result.recipe.styleId).toBeNull();
        expect(result.recipe.shotId).toBeNull();
        expect(result.recipe.customPrompt).toBe("");
        expect(result.recipe.negative).toBe("");
        expect(result.recipe.slots[3]).toMatchObject({ slot: "outfit", thumbUrl: "/c/i.webp", detailUrl: "/c/i.webp", imageUrl: "/c/i.webp" });
    });

    test("parseRecipe 保留英文语言、可选手动提示词状态与模型信息", () => {
        const snapshot = createRecipeSnapshot({
            slots: [person],
            styleId: null,
            shotId: "lens85",
            language: "en",
            customPrompt: "a knight",
            negative: "",
            ratio: "16:9",
            count: 1,
            model: "m-1",
            finalPrompt: "manual english prompt",
            promptEdited: true,
        });
        const parsed = parseRecipe(serializeRecipe(snapshot));
        expect(parsed.ok).toBe(true);
        if (!parsed.ok) return;
        expect(parsed.recipe.language).toBe("en");
        expect(parsed.recipe.shotId).toBe("lens85");
        expect(parsed.recipe.styleId).toBeNull();
        expect(parsed.recipe.promptEdited).toBe(true);
        expect(parsed.recipe.finalPrompt).toBe("manual english prompt");
        expect(parsed.recipe.model).toBe("m-1");
        expect(parsed.recipe.quality).toBeUndefined();
        expect(parsed.recipe.imageResolution).toBeUndefined();
        expect(parsed.recipe.finalPrompt?.length).toBeGreaterThan(0);
        expect((snapshot.slots[0] as SelectedReference).uid).toBe(person.uid);
    });
});
