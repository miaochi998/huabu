package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"yingce/backend/internal/characterstudio"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

const (
	characterStudioPrefillPreviewKind   = "canvas_mutation"
	characterStudioPrefillPreviewOp     = "character_studio_slot"
	characterStudioPrefillTitle         = "确认预填人物角色创作方案"
	characterStudioPrefillDefaultPrefix = "小影方案 · 人物角色 · "
	characterStudioCatalogColdMessage   = "人物角色资源目录缓存尚未预热，请先调用 character_studio_search 或 character_studio_draft 预热目录后再预填"
	characterStudioModelGuidance        = "以上为当前账号已启用且可用的图片模型与公开报价/能力，仅供回答与推荐；不要在 character_studio_draft/prefill 中写 model 字段，方案模型由用户在 /character-studio 页面模型选择器确认。价格优先看 priceTiers[].priceCredits，单位为积分。"
)

// characterStudioCatalogCache 按来源配置复用内存缓存；不同配置（测试/环境变化）互不干扰。
var characterStudioCatalogCache = struct {
	sync.Mutex
	byKey map[string]*characterstudio.Catalog
}{byKey: map[string]*characterstudio.Catalog{}}

func characterStudioCatalog() *characterstudio.Catalog {
	cfg := characterstudio.ConfigFromEnv()
	key := cfg.CacheKey()
	characterStudioCatalogCache.Lock()
	defer characterStudioCatalogCache.Unlock()
	if catalog := characterStudioCatalogCache.byKey[key]; catalog != nil {
		return catalog
	}
	catalog := characterstudio.NewCatalogFromConfig(cfg)
	characterStudioCatalogCache.byKey[key] = catalog
	return catalog
}

// resetCharacterStudioCatalogCache 仅供测试隔离不同夹具。
func resetCharacterStudioCatalogCache() {
	characterStudioCatalogCache.Lock()
	defer characterStudioCatalogCache.Unlock()
	characterStudioCatalogCache.byKey = map[string]*characterstudio.Catalog{}
}

// CharacterStudioSearchRequest 是 character_studio_search 的严格入参。
type CharacterStudioSearchRequest struct {
	Query        string `json:"query"`
	Slot         string `json:"slot"`
	Library      string `json:"library"`
	Facet        string `json:"facet"`
	IncludeAdult bool   `json:"includeAdult"`
	Limit        *int   `json:"limit"`
	Offset       *int   `json:"offset"`
}

// CharacterStudioSlotRequest 是 draft/prefill 的单个参考入参。
type CharacterStudioSlotRequest struct {
	Lib     string `json:"lib"`
	AssetID string `json:"assetId"`
	Angle   *int   `json:"angle"`
	Variant string `json:"variant"`
}

// CharacterStudioDraftRequest 是 draft/prefill 共用的严格入参（不接受 model/finalPrompt/recipe/userId）。
type CharacterStudioDraftRequest struct {
	Slots           []CharacterStudioSlotRequest `json:"slots"`
	CustomPrompt    string                       `json:"customPrompt"`
	StyleID         *string                      `json:"styleId"`
	ShotID          *string                      `json:"shotId"`
	Negative        string                       `json:"negative"`
	Language        string                       `json:"language"`
	Ratio           string                       `json:"ratio"`
	Quality         string                       `json:"quality"`
	ImageResolution string                       `json:"imageResolution"`
	Count           *int                         `json:"count"`
	AdultConfirmed  bool                         `json:"adultConfirmed"`
}

// CharacterStudioPrefillRequest 在 draft 入参基础上只多一个可选 name。
type CharacterStudioPrefillRequest struct {
	CharacterStudioDraftRequest
	Name string `json:"name"`
}

func characterStudioDomainSearch(req CharacterStudioSearchRequest) characterstudio.SearchRequest {
	out := characterstudio.SearchRequest{
		Query: req.Query, Slot: req.Slot, Library: req.Library, Facet: req.Facet, IncludeAdult: req.IncludeAdult,
	}
	if req.Limit != nil {
		out.Limit = *req.Limit
	}
	if req.Offset != nil {
		out.Offset = *req.Offset
	}
	return out
}

func characterStudioDomainDraft(req CharacterStudioDraftRequest) characterstudio.DraftRequest {
	slots := make([]characterstudio.SlotSelection, len(req.Slots))
	for index, slot := range req.Slots {
		slots[index] = characterstudio.SlotSelection{Lib: slot.Lib, AssetID: slot.AssetID, Angle: slot.Angle, Variant: slot.Variant}
	}
	out := characterstudio.DraftRequest{
		Slots: slots, CustomPrompt: req.CustomPrompt, Negative: req.Negative, Language: req.Language,
		Ratio: req.Ratio, Quality: req.Quality, ImageResolution: req.ImageResolution, AdultConfirmed: req.AdultConfirmed,
	}
	if req.StyleID != nil {
		out.StyleID = *req.StyleID
	}
	if req.ShotID != nil {
		out.ShotID = *req.ShotID
	}
	if req.Count != nil {
		out.Count = *req.Count
	}
	return out
}

// CharacterStudioSearch 读取/刷新目录并执行检索；非法参数与目录不可用都返回可读的 BadAuthRequest。
func (s *Service) CharacterStudioSearch(userID string, req CharacterStudioSearchRequest) (*characterstudio.SearchResult, error) {
	domainReq := characterStudioDomainSearch(req)
	if err := characterstudio.ValidateSearchRequest(&domainReq); err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	snapshot, err := characterStudioCatalog().Refresh(context.Background())
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	result, err := snapshot.Search(domainReq)
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	return result, nil
}

// CharacterStudioDraft 只读校验并组装最终提示词与 recipe 预览，不写入任何数据。
func (s *Service) CharacterStudioDraft(userID string, req CharacterStudioDraftRequest) (*characterstudio.DraftResult, error) {
	snapshot, err := characterStudioCatalog().Refresh(context.Background())
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	result, err := characterstudio.Draft(snapshot, characterStudioDomainDraft(req))
	if err != nil {
		return nil, BadAuthRequest(err.Error())
	}
	return result, nil
}

// CharacterStudioModels 返回当前账号可用图片模型的公开目录（无画布上下文也可用，不写死模型名）。
func (s *Service) CharacterStudioModels(userID string) (any, error) {
	if s == nil || s.repo == nil {
		return nil, BadAuthRequest("模型目录服务不可用")
	}
	items, source, err := s.cloudAgentModelCatalogItems(userID, nil)
	if err != nil {
		return nil, err
	}
	models := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if normalizeCapability(stringValue(item["capability"])) != "image" {
			continue
		}
		delete(item, "generationArguments")
		models = append(models, item)
	}
	guidance := characterStudioModelGuidance
	if len(models) == 0 {
		guidance = "当前账号没有已启用且可用的图片模型；请引导用户到 /character-studio 页面或模型设置确认已启用图片模型后再由用户点击生成。不要编造模型名或价格。"
	}
	return map[string]any{
		"source": source, "models": models,
		"pricingUnit":     "credits",
		"pricingScale":    CreditScale,
		"pricingGuidance": "所有价格字段 unitPriceMicrocredits 和 Token 单价均为微积分；1 积分 = 1,000,000 微积分。优先使用每个价格档的 priceCredits，不要自行猜测或移动小数点。报价、预算和用户回复统一使用 priceCredits / 积分。",
		"guidance":        guidance,
	}, nil
}

func characterStudioPrefillName(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		// 未传 name 时生成默认名；显式传空白（"   "）按空名称校验拒绝。
		if value != "" {
			return "", BadAuthRequest("方案名称不能为空")
		}
		return characterStudioPrefillDefaultPrefix + time.Now().Format("01-02 15:04"), nil
	}
	return normalizeCharacterStudioName(value)
}

type characterStudioPrefillPlan struct {
	Name    string
	Draft   *characterstudio.DraftResult
	Preview cloudAgentApprovalPreview
}

func characterStudioPromptPreviewDetails(prompt string) []string {
	const chunkRunes = 180
	const maxDetails = 12
	lines := strings.Split(prompt, "\n")
	chunks := make([]string, 0, len(lines))
	for _, line := range lines {
		if line == "" {
			continue
		}
		runes := []rune(line)
		for start := 0; start < len(runes); start += chunkRunes {
			end := start + chunkRunes
			if end > len(runes) {
				end = len(runes)
			}
			chunks = append(chunks, string(runes[start:end]))
		}
	}
	if len(chunks) == 0 {
		return []string{"（空提示词）"}
	}
	if len(chunks) <= maxDetails {
		return chunks
	}
	total := utf8.RuneCountInString(prompt)
	trimmed := append([]string(nil), chunks[:maxDetails-1]...)
	trimmed = append(trimmed, fmt.Sprintf("……完整提示词共 %d 字，批准保存后在页面「我的方案」查看；以上为前 %d 条分片。", total, maxDetails-1))
	return trimmed
}

func characterStudioPrefillPreview(name string, draft *characterstudio.DraftResult) cloudAgentApprovalPreview {
	counts := draft.Counts
	description := fmt.Sprintf(
		"小影准备把方案《%s》保存到你的「我的方案」：共 %d 张参考（人物 %d、服饰 %d、姿态 %d、人物造型补充 %d、环境与物件 %d）。只保存方案、不生成图片、不扣积分；批准后可在 /character-studio 载入（页面会返回 recipeId 与链接），由你确认模型并点击生成。拒绝则不会保存。",
		name, len(draft.Recipe.Slots), counts.Person, counts.Outfit, counts.Pose, counts.Detail, counts.Scene,
	)
	items := make([]cloudAgentApprovalPreviewItem, 0, len(draft.Slots)+1)
	for _, slot := range draft.Slots {
		details := []string{
			"槽位：" + slot.SlotLabel,
			"库：" + slot.Lib + " · 资源 ID：" + slot.AssetID,
			"名称：" + slot.Name,
		}
		if slot.AngleLabel != nil && strings.TrimSpace(*slot.AngleLabel) != "" {
			angle := "角度：" + strings.TrimSpace(*slot.AngleLabel)
			if slot.AngleLabelEn != nil && strings.TrimSpace(*slot.AngleLabelEn) != "" {
				angle += " / " + strings.TrimSpace(*slot.AngleLabelEn)
			}
			details = append(details, angle)
		}
		if slot.Adult {
			details = append(details, "18+：是（用户已确认）")
		}
		items = append(items, cloudAgentApprovalPreviewItem{
			Operation: characterStudioPrefillPreviewOp,
			NodeTitle: fmt.Sprintf("图%d · %s", slot.Order, slot.Name),
			Details:   details,
			Summary:   fmt.Sprintf("图%d %s：%s/%s %s", slot.Order, slot.SlotLabel, slot.Lib, slot.AssetID, slot.Name),
		})
	}
	items = append(items, cloudAgentApprovalPreviewItem{
		Operation: characterStudioPrefillPreviewOp,
		NodeTitle: "最终提示词",
		Summary:   fmt.Sprintf("最终提示词（%d 字，保存后页面逐字使用）", utf8.RuneCountInString(draft.FinalPrompt)),
		Details:   characterStudioPromptPreviewDetails(draft.FinalPrompt),
	})
	return cloudAgentApprovalPreview{
		Kind: characterStudioPrefillPreviewKind, Title: characterStudioPrefillTitle,
		Description: description, Items: items,
	}
}

// prepareCharacterStudioPrefill 只读取内存目录快照（不做网络/文件 I/O），供事务内预览与执行共用。
func prepareCharacterStudioPrefill(repo *repository.Repository, userID, canvasID string, call cloudAgentCall) (*characterStudioPrefillPlan, error) {
	var args CharacterStudioPrefillRequest
	if err := decodeCloudAgentJSONObject(call.Function.Arguments, &args); err != nil {
		return nil, cloudAgentJSONArgumentError(err)
	}
	name, err := characterStudioPrefillName(args.Name)
	if err != nil {
		return nil, &cloudAgentArgumentError{err}
	}
	snapshot := characterStudioCatalog().CachedSnapshot()
	if snapshot == nil {
		return nil, &cloudAgentArgumentError{BadAuthRequest(characterStudioCatalogColdMessage)}
	}
	draft, err := characterstudio.Draft(snapshot, characterStudioDomainDraft(args.CharacterStudioDraftRequest))
	if err != nil {
		return nil, &cloudAgentArgumentError{BadAuthRequest(err.Error())}
	}
	return &characterStudioPrefillPlan{
		Name: name, Draft: draft, Preview: characterStudioPrefillPreview(name, draft),
	}, nil
}

func cloudAgentPreviewCharacterStudioPrefill(repo *repository.Repository, userID, canvasID string, call cloudAgentCall) (cloudAgentApprovalPreview, error) {
	plan, err := prepareCharacterStudioPrefill(repo, userID, canvasID, call)
	if err != nil {
		return cloudAgentApprovalPreview{}, err
	}
	return plan.Preview, nil
}

type characterStudioPrefillSlot struct {
	Order      int     `json:"order"`
	Slot       string  `json:"slot"`
	Lib        string  `json:"lib"`
	AssetID    string  `json:"assetId"`
	Name       string  `json:"name"`
	AngleLabel *string `json:"angleLabel"`
	Adult      bool    `json:"adult"`
}

// applyCloudAgentCharacterStudioPrefill 在检查点事务内重新校验并只写当前用户的 character_studio_recipes。
// 不写 character_roles、不创建任务、不扣积分；校验/写入失败随事务回滚。
func applyCloudAgentCharacterStudioPrefill(repo *repository.Repository, userID, canvasID string, call cloudAgentCall, policy RuntimePolicySetting, recorder ...cloudAgentMutationRecorder) (any, error) {
	plan, err := prepareCharacterStudioPrefill(repo, userID, canvasID, call)
	if err != nil {
		return nil, err
	}
	recipe := plan.Draft.Recipe
	recipe.SavedAt = time.Now().UTC().Format(time.RFC3339)
	recipeJSON, err := recipe.JSON()
	if err != nil {
		return nil, BadAuthRequest("方案序列化失败")
	}
	created, err := (&Service{repo: repo}).CreateCharacterStudioRecipe(&model.User{ID: userID}, plan.Name, recipeJSON)
	if err != nil {
		return nil, err
	}
	slots := make([]characterStudioPrefillSlot, 0, len(plan.Draft.Slots))
	for _, slot := range plan.Draft.Slots {
		slots = append(slots, characterStudioPrefillSlot{
			Order: slot.Order, Slot: slot.Slot, Lib: slot.Lib, AssetID: slot.AssetID, Name: slot.Name, AngleLabel: slot.AngleLabel, Adult: slot.Adult,
		})
	}
	url := "/character-studio?recipeId=" + created.ID
	guidance := fmt.Sprintf("已保存到你的「我的方案」。请打开 %s 载入（或在 /character-studio → 我的方案 手动载入）→ 确认当前账号已启用的图片模型 → 由你点击生成。本次没有生成图片、没有消耗积分。", url)
	return map[string]any{
		"saved": true, "recipeId": created.ID, "name": created.Name, "url": url,
		"catalogVersion": plan.Draft.CatalogVersion,
		"slots":          slots,
		"finalPrompt":    plan.Draft.FinalPrompt,
		"generated":      false,
		"creditsCharged": 0,
		"guidance":       guidance,
	}, nil
}

func cloudAgentHandleCharacterStudioSearch(repo *repository.Repository, userID string, state *cloudAgentRuntime, call cloudAgentCall, services ...*Service) (any, error) {
	var args CharacterStudioSearchRequest
	if err := decodeCloudAgentJSONObject(call.Function.Arguments, &args); err != nil {
		return nil, cloudAgentJSONArgumentError(err)
	}
	service := cloudAgentToolService(services)
	if service == nil {
		return nil, BadAuthRequest("人物角色创作服务不可用")
	}
	return service.CharacterStudioSearch(userID, args)
}

func cloudAgentHandleCharacterStudioDraft(repo *repository.Repository, userID string, state *cloudAgentRuntime, call cloudAgentCall, services ...*Service) (any, error) {
	var args CharacterStudioDraftRequest
	if err := decodeCloudAgentJSONObject(call.Function.Arguments, &args); err != nil {
		return nil, cloudAgentJSONArgumentError(err)
	}
	service := cloudAgentToolService(services)
	if service == nil {
		return nil, BadAuthRequest("人物角色创作服务不可用")
	}
	return service.CharacterStudioDraft(userID, args)
}

func cloudAgentHandleCharacterStudioModels(repo *repository.Repository, userID string, state *cloudAgentRuntime, call cloudAgentCall, services ...*Service) (any, error) {
	if err := decodeCloudAgentJSONObject(call.Function.Arguments, &struct{}{}); err != nil {
		return nil, cloudAgentJSONArgumentError(err)
	}
	service := cloudAgentToolService(services)
	if service == nil {
		return nil, BadAuthRequest("模型目录服务不可用")
	}
	return service.CharacterStudioModels(userID)
}
