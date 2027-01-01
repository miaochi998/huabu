// Package characterstudio 实现人物角色创作的目录读取、检索、提示词组装与方案预填规则。
//
// 本包是纯 Go 域包，不依赖 gin、app 或 service；提示词/目录归一化规则与前端
// web/src/pages/character-studio/{presets,prompt-compose,catalog,recipe}.ts 同口径，
// 前端规则变更时必须同步这里并由两端测试对拍。
package characterstudio

import "strings"

const (
	LanguageZh = "zh"
	LanguageEn = "en"
)

// NormalizeLanguage 与前端 composeCharacterPrompt 一致：只有明确 en 才是英文，其余按中文。
func NormalizeLanguage(value string) string {
	if value == LanguageEn {
		return LanguageEn
	}
	return LanguageZh
}

var defaultCustomPrompt = map[string]string{
	LanguageZh: "写实人物角色设定图，干净浅色背景，自然柔和光，完整人物。",
	LanguageEn: "Realistic character design sheet, clean light background, natural soft light, full figure.",
}

var environmentDefaultPrompt = map[string]string{
	LanguageZh: "写实人物角色设定图，完整人物；场景、背景与陈设以环境参考图为准，人物自然置身于该环境中。",
	LanguageEn: "Realistic character design sheet, full figure; follow the environment reference for the scene, background and props, with the character naturally placed in that environment.",
}

var lightDefaultPrompt = map[string]string{
	LanguageZh: "写实人物角色设定图，完整人物，干净简洁背景；光线方向、明暗与色温氛围以光影参考图为准。",
	LanguageEn: "Realistic character design sheet, full figure on a clean simple backdrop; follow the lighting reference for light direction, contrast and color temperature.",
}

var environmentLightDefaultPrompt = map[string]string{
	LanguageZh: "写实人物角色设定图，完整人物；场景、背景与陈设以环境参考图为准，光线方向、明暗与色温氛围以光影参考图为准，人物自然置身于该环境中。",
	LanguageEn: "Realistic character design sheet, full figure; follow the environment reference for the scene, background and props, and the lighting reference for light direction, contrast and color temperature, with the character naturally placed in that environment.",
}

// DefaultCharacterDescription 对应前端 defaultCharacterDescription(language, {hasEnvironment, hasLight})。
func DefaultCharacterDescription(language string, hasEnvironment, hasLight bool) string {
	lang := NormalizeLanguage(language)
	if hasEnvironment && hasLight {
		return environmentLightDefaultPrompt[lang]
	}
	if hasEnvironment {
		return environmentDefaultPrompt[lang]
	}
	if hasLight {
		return lightDefaultPrompt[lang]
	}
	return defaultCustomPrompt[lang]
}

// IsDefaultCharacterDescription 对应前端 isDefaultCharacterDescription：
// 空串、纯空白或任一自动默认文案（中英四套）都不算用户手写描述。
func IsDefaultCharacterDescription(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return true
	}
	for _, text := range []string{
		defaultCustomPrompt[LanguageZh], defaultCustomPrompt[LanguageEn],
		environmentDefaultPrompt[LanguageZh], environmentDefaultPrompt[LanguageEn],
		lightDefaultPrompt[LanguageZh], lightDefaultPrompt[LanguageEn],
		environmentLightDefaultPrompt[LanguageZh], environmentLightDefaultPrompt[LanguageEn],
	} {
		if trimmed == text {
			return true
		}
	}
	return false
}

// StudioPreset 对应前端 presets.ts 的 StudioPreset。
type StudioPreset struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Zh   string `json:"zh"`
	En   string `json:"en"`
}

// StylePresets 是 12 种风格（presets.ts STYLE_PRESETS 原文）。
var StylePresets = []StudioPreset{
	{ID: "keep", Name: "照片质感", Zh: "写实摄影质感，与原照片画质一致", En: "photorealistic, matching the original photo quality"},
	{ID: "studio", Name: "影棚大片", Zh: "高端时尚影棚，柔和主光，浅灰无缝背景，杂志画册质感", En: "clean high-end fashion studio, soft key light, seamless light-grey backdrop, editorial lookbook photo"},
	{ID: "street", Name: "城市街拍", Zh: "城市街拍抓拍，自然日光，浅景深", En: "candid city street-style photo, natural daylight, shallow depth of field"},
	{ID: "ecom", Name: "电商白底", Zh: "电商模特图，纯白背景，均匀布光，全身构图", En: "e-commerce product-model photo, pure white background, even lighting, full body"},
	{ID: "film", Name: "胶片氛围", Zh: "35mm 胶片摄影，暖色调，轻微颗粒，黄金时刻光线", En: "35mm film photograph, warm tones, subtle grain, golden hour light"},
	{ID: "anime", Name: "动漫插画", Zh: "高质量动漫插画，干净线稿，柔和赛璐璐上色", En: "high-quality anime illustration, clean line art, soft cel shading"},
	{ID: "magazine", Name: "杂志画报", Zh: "时尚杂志画报摄影，精致布光，高级调色质感", En: "high-fashion editorial magazine photography, crisp studio lighting, refined color grading"},
	{ID: "concept", Name: "游戏原画", Zh: "2.5D 游戏原画立绘，厚涂笔触，戏剧性轮廓光，精致细节", En: "2.5D stylized game concept art illustration, painterly brushwork, dramatic rim light, rich detail"},
	{ID: "sheet", Name: "角色三视图", Zh: "角色设定集三视图，纯色干净背景，同一角色的正面、侧面与背面展示，比例与服饰细节完全一致", En: "character reference turnaround sheet on clean neutral backdrop showing front, side, and back views with consistent proportions and outfit details"},
	{ID: "manga", Name: "黑白漫画", Zh: "日式黑白漫画插画，利落墨线，经典网点纸质感，高反差光影", En: "Japanese monochrome manga illustration, crisp ink linework, halftone screentones, dramatic contrast"},
	{ID: "figurine", Name: "3D 手办", Zh: "3D 潮玩手办渲染，柔和全局光照，细腻哑光质感", En: "collectible matte vinyl designer figurine render, soft studio global illumination, clean miniature scale"},
	{ID: "cyber", Name: "霓虹夜色", Zh: "赛博霓虹夜景，湿润街道霓虹倒影，电影级冷暖反差氛围", En: "cinematic night street scene, cyan and magenta neon reflections on wet pavement, moody atmospheric depth"},
}

// ShotPresets 是 9 档镜头（presets.ts SHOT_PRESETS 原文；auto 无附加片段）。
var ShotPresets = []StudioPreset{
	{ID: "auto", Name: "自动", Zh: "", En: ""},
	{ID: "closeup", Name: "面部特写", Zh: "面部特写构图，聚焦五官与神态", En: "tight close-up portrait framing focused on face and expression"},
	{ID: "half", Name: "半身肖像", Zh: "半身肖像构图，腰部以上取景", En: "medium close-up waist-up portrait framing"},
	{ID: "cowboy", Name: "七分身", Zh: "七分身构图，大腿中部以上取景", En: "cowboy shot framed from mid-thigh up"},
	{ID: "full", Name: "全身", Zh: "全身构图，完整呈现头顶至鞋履", En: "full-body framing showing head to shoes with clean headroom"},
	{ID: "lens85", Name: "85mm 人像镜头", Zh: "85mm 人像镜头透视，奶油般浅景深虚化", En: "85mm portrait lens perspective with creamy shallow depth of field"},
	{ID: "lens35", Name: "35mm 纪实广角", Zh: "35mm 纪实广角镜头，兼顾人物与环境层次", En: "35mm wide documentary lens capturing subject and surrounding environment"},
	{ID: "low", Name: "低机位仰拍", Zh: "低机位仰拍视角，增强人物气场与修长比例", En: "low-angle hero shot looking slightly upward for dynamic presence"},
	{ID: "high", Name: "高机位俯拍", Zh: "高机位俯拍视角，强化画面空间纵深", En: "high-angle shot looking down from above with clear spatial depth"},
}

var stylePresetByID = func() map[string]*StudioPreset {
	out := make(map[string]*StudioPreset, len(StylePresets))
	for i := range StylePresets {
		out[StylePresets[i].ID] = &StylePresets[i]
	}
	return out
}()

var shotPresetByID = func() map[string]*StudioPreset {
	out := make(map[string]*StudioPreset, len(ShotPresets))
	for i := range ShotPresets {
		out[ShotPresets[i].ID] = &ShotPresets[i]
	}
	return out
}()

// FindStylePreset 按 ID 查找风格；未知/空返回 nil。
func FindStylePreset(id string) *StudioPreset {
	if id == "" {
		return nil
	}
	return stylePresetByID[id]
}

// FindShotPreset 按 ID 查找镜头；未知/空返回 nil。
func FindShotPreset(id string) *StudioPreset {
	if id == "" {
		return nil
	}
	return shotPresetByID[id]
}

// ValidStyleID 判断是否为合法风格 ID（用于入参校验）。
func ValidStyleID(id string) bool { return FindStylePreset(id) != nil }

// ValidShotID 判断是否为合法镜头 ID（用于入参校验）。
func ValidShotID(id string) bool { return FindShotPreset(id) != nil }
