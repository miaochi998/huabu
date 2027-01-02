package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"yingce/backend/internal/characterstudio"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
	"yingce/backend/internal/workbench"
)

const (
	characterStudioGeneratePreviewKind = "character_studio_generation"
	characterStudioGeneratePreviewOp   = "character_studio_generation"
	characterStudioGenerateTitle       = "确认生成人物角色图"
	characterStudioGenerateRequestID   = "character-studio-gen:"
	characterStudioTaskPromptPreview   = 2000
	characterStudioGenerateGuidance    = "图片生成任务已提交，可用 character_studio_task_get(taskId)（可加 waitSeconds=20 等待至完成或超时）查询状态与结果；成功后可用 character_studio_send 发送；不会自动保存为人物角色或发送画布/短剧。"
)

// characterStudioGenerateModelSelection 是 generate 的显式模型选择；必须且只能给一种来源。
type characterStudioGenerateModelSelection struct {
	LogicalModelID  string `json:"logicalModelId"`
	ChannelID       string `json:"channelId"`
	ChannelModelKey string `json:"channelModelKey"`
}

func (s *characterStudioGenerateModelSelection) normalized() (characterStudioGenerateModelSelection, string, error) {
	if s == nil {
		return characterStudioGenerateModelSelection{}, "", BadAuthRequest("modelSelection 必填：请从 character_studio_models 返回的 selection 复制 logicalModelId，或 channelId+channelModelKey")
	}
	logical := strings.TrimSpace(s.LogicalModelID)
	channelID := strings.TrimSpace(s.ChannelID)
	modelKey := strings.TrimSpace(s.ChannelModelKey)
	switch {
	case logical != "" && channelID == "" && modelKey == "":
		return characterStudioGenerateModelSelection{LogicalModelID: logical}, "logical", nil
	case logical == "" && channelID != "" && modelKey != "":
		return characterStudioGenerateModelSelection{ChannelID: channelID, ChannelModelKey: modelKey}, "channel", nil
	default:
		return characterStudioGenerateModelSelection{}, "", BadAuthRequest("modelSelection 必须且只能给一种：logicalModelId，或 channelId+channelModelKey（都取自 character_studio_models 返回的 selection，不接受显示名）")
	}
}

func (s characterStudioGenerateModelSelection) mapValue() map[string]any {
	if s.LogicalModelID != "" {
		return map[string]any{"logicalModelId": s.LogicalModelID}
	}
	return map[string]any{"channelId": s.ChannelID, "channelModelKey": s.ChannelModelKey}
}

func (s characterStudioGenerateModelSelection) matches(raw map[string]any) bool {
	if raw == nil {
		return false
	}
	if s.LogicalModelID != "" {
		return strings.TrimSpace(stringValue(raw["logicalModelId"])) == s.LogicalModelID
	}
	return strings.TrimSpace(stringValue(raw["channelId"])) == s.ChannelID &&
		strings.TrimSpace(stringValue(raw["channelModelKey"])) == s.ChannelModelKey
}

// CharacterStudioGenerateRequest 是 character_studio_generate 的严格入参。
type CharacterStudioGenerateRequest struct {
	ModelSelection  *characterStudioGenerateModelSelection `json:"modelSelection"`
	RecipeID        string                                 `json:"recipeId"`
	Slots           []CharacterStudioSlotRequest           `json:"slots"`
	CustomPrompt    string                                 `json:"customPrompt"`
	StyleID         *string                                `json:"styleId"`
	ShotID          *string                                `json:"shotId"`
	Negative        string                                 `json:"negative"`
	Language        string                                 `json:"language"`
	Ratio           string                                 `json:"ratio"`
	Quality         string                                 `json:"quality"`
	ImageResolution string                                 `json:"imageResolution"`
	Count           *int                                   `json:"count"`
	AdultConfirmed  bool                                   `json:"adultConfirmed"`
}

// draftRequest 把 generate 的 slots 分支参数映射为 draft 共用参数（不包含 modelSelection/recipeId）。
func (r CharacterStudioGenerateRequest) draftRequest() CharacterStudioDraftRequest {
	return CharacterStudioDraftRequest{
		Slots: r.Slots, CustomPrompt: r.CustomPrompt, StyleID: r.StyleID, ShotID: r.ShotID, Negative: r.Negative,
		Language: r.Language, Ratio: r.Ratio, Quality: r.Quality, ImageResolution: r.ImageResolution, Count: r.Count,
		AdultConfirmed: r.AdultConfirmed,
	}
}

// characterStudioDraftRequestFromRecipe 用已保存方案重建 DraftRequest；槽位/资源有效性由 Draft 重新校验。
func characterStudioDraftRequestFromRecipe(recipe characterstudio.Recipe, adultConfirmed bool) characterstudio.DraftRequest {
	slots := make([]characterstudio.SlotSelection, len(recipe.Slots))
	for index, ref := range recipe.Slots {
		angle := ref.Angle
		slots[index] = characterstudio.SlotSelection{
			Lib: ref.Lib, AssetID: ref.AssetID, Angle: &angle, Variant: ref.Variant,
			Slot: ref.Slot, Name: ref.Name,
		}
	}
	out := characterstudio.DraftRequest{
		Slots: slots, CustomPrompt: recipe.CustomPrompt, Negative: recipe.Negative, Language: recipe.Language,
		Ratio: recipe.Ratio, Quality: recipe.Quality, ImageResolution: recipe.ImageResolution,
		Count: recipe.Count, AdultConfirmed: adultConfirmed,
	}
	if recipe.StyleID != nil {
		out.StyleID = *recipe.StyleID
	}
	if recipe.ShotID != nil {
		out.ShotID = *recipe.ShotID
	}
	return out
}

type characterStudioGenerateReference struct {
	Order      int    `json:"order"`
	Lib        string `json:"lib"`
	AssetID    string `json:"assetId"`
	Name       string `json:"name"`
	ResourceID string `json:"resourceId,omitempty"`
}

type characterStudioGeneratePlan struct {
	Args          CharacterStudioGenerateRequest
	Selection     characterStudioGenerateModelSelection
	SelectionMode string
	ModelName     string
	Draft         *characterstudio.DraftResult
	Intent        ModelRequestIntent
	Quote         *LogicalModelQuote
	Credits       string
	Preview       cloudAgentApprovalPreview
}

func characterStudioGenerateOptions(draft *characterstudio.DraftResult) map[string]any {
	count := draft.Recipe.Count
	if count < 1 {
		count = 1
	}
	options := map[string]any{"size": characterStudioGenerateRatio(draft), "count": count}
	if quality := strings.TrimSpace(draft.Recipe.Quality); quality != "" && !strings.EqualFold(quality, "auto") && !strings.EqualFold(quality, "any") {
		options["quality"] = quality
	}
	if resolution := strings.TrimSpace(draft.Recipe.ImageResolution); resolution != "" && !strings.EqualFold(resolution, "auto") && !strings.EqualFold(resolution, "any") {
		options["imageResolution"] = resolution
	}
	return options
}

func characterStudioGenerateRatio(draft *characterstudio.DraftResult) string {
	ratio := strings.TrimSpace(draft.Recipe.Ratio)
	if ratio == "" {
		ratio = "1:1"
	}
	return ratio
}

func characterStudioGenerateParameters(draft *characterstudio.DraftResult) map[string]any {
	options := characterStudioGenerateOptions(draft)
	parameters := map[string]any{"size": options["size"], "count": options["count"]}
	if value, ok := options["quality"]; ok {
		parameters["quality"] = value
	}
	if value, ok := options["imageResolution"]; ok {
		parameters["imageResolution"] = value
	}
	return parameters
}

// characterStudioModelLimits 尽力从目录条目的能力声明中读取参考上限/prompt 上限/输出上限；
// 不同来源（逻辑能力规格/渠道能力配置）字段形状不同，读不到时返回 0 表示不在工具层预检。
func characterStudioModelLimits(options map[string]any) (maxRefs, promptMax, maxOutputs int) {
	if options == nil {
		return 0, 0, 0
	}
	if refs, ok := options["references"].(map[string]any); ok {
		maxRefs = intValue(refs["maxImages"])
		promptMax = intValue(refs["promptMaxChars"])
	}
	if value := intValue(options["maxOutputs"]); value > 0 {
		maxOutputs = value
	}
	if image, ok := options["image"].(map[string]any); ok {
		if refs, ok := image["references"].(map[string]any); ok {
			if maxRefs == 0 {
				maxRefs = intValue(refs["maxImages"])
			}
			if promptMax == 0 {
				promptMax = intValue(refs["promptMaxChars"])
			}
		}
		if maxOutputs == 0 {
			maxOutputs = intValue(image["maxOutputs"])
		}
	}
	if inputs, ok := options["inputs"].(map[string]any); ok && maxRefs == 0 {
		if image, ok := inputs["image"].(map[string]any); ok {
			maxRefs = intValue(image["max"])
		}
	}
	if optionMap, ok := options["options"].(map[string]any); ok {
		if maxOutputs == 0 {
			if count, ok := optionMap["count"].(map[string]any); ok {
				maxOutputs = intValue(count["max"])
			}
		}
	}
	return maxRefs, promptMax, maxOutputs
}

func characterStudioWrapArgumentError(err error) error {
	if err == nil {
		return nil
	}
	var argumentErr *cloudAgentArgumentError
	if errors.As(err, &argumentErr) {
		return err
	}
	var fieldErr *cloudAgentFieldArgumentError
	if errors.As(err, &fieldErr) {
		return err
	}
	return &cloudAgentArgumentError{err}
}

// prepareCharacterStudioGenerate 只读完成参数校验、目录重算、模型目录核对与报价；不写库、不上传、不建任务。
// 审批预览与批准后的执行共用同一份逻辑，执行时会重新调用，不信任预览结果。
func prepareCharacterStudioGenerate(repo *repository.Repository, service *Service, userID string, call cloudAgentCall) (*characterStudioGeneratePlan, error) {
	var args CharacterStudioGenerateRequest
	if err := decodeCloudAgentJSONObject(call.Function.Arguments, &args); err != nil {
		return nil, cloudAgentJSONArgumentError(err)
	}
	if repo == nil || service == nil {
		return nil, BadAuthRequest("人物角色创作服务不可用")
	}
	selection, mode, err := args.ModelSelection.normalized()
	if err != nil {
		return nil, &cloudAgentArgumentError{err}
	}
	recipeID := strings.TrimSpace(args.RecipeID)
	if recipeID != "" && len(args.Slots) > 0 {
		return nil, &cloudAgentArgumentError{BadAuthRequest("recipeId 与 slots 只能二选一：请只传 recipeId 或 slots 之一")}
	}
	if recipeID == "" && len(args.Slots) == 0 {
		return nil, &cloudAgentArgumentError{BadAuthRequest("必须提供 recipeId 或 slots 之一（slots 为 1 到 15 个参考）")}
	}
	var draftReq characterstudio.DraftRequest
	if recipeID != "" {
		if args.CustomPrompt != "" || args.StyleID != nil || args.ShotID != nil || args.Negative != "" || args.Language != "" ||
			args.Ratio != "" || args.Quality != "" || args.ImageResolution != "" || args.Count != nil {
			return nil, &cloudAgentArgumentError{BadAuthRequest("使用 recipeId 时，提示词、风格、镜头、语言、画幅/质量/分辨率与张数都取自方案；只能再传 modelSelection、recipeId 与 adultConfirmed")}
		}
		stored, err := repo.CharacterStudioRecipe(userID, recipeID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, &cloudAgentArgumentError{BadAuthRequest("方案不存在或无权使用：" + recipeID)}
			}
			return nil, err
		}
		recipe, err := characterstudio.ParseRecipe(stored.RecipeJSON)
		if err != nil {
			return nil, &cloudAgentArgumentError{BadAuthRequest("方案内容无法使用：" + err.Error())}
		}
		draftReq = characterStudioDraftRequestFromRecipe(recipe, args.AdultConfirmed)
	} else {
		draftReq = characterStudioDomainDraft(args.draftRequest())
		draftReq.AdultConfirmed = args.AdultConfirmed
	}
	snapshot, err := characterStudioCatalog().Refresh(context.Background())
	if err != nil {
		return nil, &cloudAgentArgumentError{BadAuthRequest(err.Error())}
	}
	draft, err := characterstudio.Draft(snapshot, draftReq)
	if err != nil {
		return nil, &cloudAgentArgumentError{BadAuthRequest(err.Error())}
	}
	// 外部参考（lib=external）必须是当前用户已就绪的图片资源；不泄露跨用户存在性。
	for index, ref := range draft.Recipe.Slots {
		if ref.Lib != characterstudio.ExternalLibrary {
			continue
		}
		resource, err := repo.ResourceForUser(userID, ref.AssetID)
		if err != nil || resource == nil || resource.Status != model.ResourceStatusReady || !strings.HasPrefix(resource.MimeType, "image/") {
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
			return nil, &cloudAgentArgumentError{BadAuthRequest(fmt.Sprintf("图%d 外部参考资源不存在、未就绪、不是图片或无权使用；请改用本人已上传图片资源或目录参考", index+1))}
		}
	}
	refCount := len(draft.Recipe.Slots)
	count := draft.Recipe.Count
	if count < 1 {
		count = 1
	}
	intent := ModelRequestIntent{Capability: "image", Operation: "image_to_image", Inputs: map[string]int{"image": refCount}, Options: characterStudioGenerateOptions(draft)}
	catalogItems, _, err := service.cloudAgentModelCatalogItems(userID, &intent)
	if err != nil {
		return nil, &cloudAgentArgumentError{BadAuthRequest("读取当前账号图片模型目录失败：" + err.Error() + "；请稍后重试或调用 character_studio_models 确认")}
	}
	var matched map[string]any
	modelName := ""
	for _, item := range catalogItems {
		if normalizeCapability(stringValue(item["capability"])) != "image" {
			continue
		}
		rawSelection, _ := item["selection"].(map[string]any)
		if !selection.matches(rawSelection) {
			continue
		}
		matched = item
		modelName = strings.TrimSpace(stringValue(item["name"]))
		break
	}
	if matched == nil {
		return nil, &cloudAgentArgumentError{BadAuthRequest("所选模型不在当前账号可用图片模型目录中，请先调用 character_studio_models 并让用户确认")}
	}
	if modelName == "" {
		modelName = firstNonEmpty(selection.ChannelModelKey, selection.LogicalModelID)
	}
	if optionMap, ok := matched["options"].(map[string]any); ok {
		maxRefs, promptMax, maxOutputs := characterStudioModelLimits(optionMap)
		if maxRefs > 0 && refCount > maxRefs {
			return nil, &cloudAgentArgumentError{BadAuthRequest(fmt.Sprintf("当前模型最多支持 %d 张参考图，所选组合有 %d 张；请删减参考或更换模型", maxRefs, refCount))}
		}
		if maxOutputs > 0 && count > maxOutputs {
			return nil, &cloudAgentArgumentError{BadAuthRequest(fmt.Sprintf("当前模型单次最多生成 %d 张，请把 count 调到 1 到 %d 之间", maxOutputs, maxOutputs))}
		}
		if promptMax > 0 && utf8.RuneCountInString(draft.FinalPrompt) > promptMax {
			return nil, &cloudAgentArgumentError{BadAuthRequest(fmt.Sprintf("最终提示词 %d 字超过当前模型上限 %d 字；请精简描述或更换模型", utf8.RuneCountInString(draft.FinalPrompt), promptMax))}
		}
	}
	var quote *LogicalModelQuote
	if mode == "logical" {
		quote, err = service.QuoteLogicalModel(userID, selection.LogicalModelID, intent)
	} else {
		quote, err = service.QuoteChannelModel(userID, ChannelModelQuoteRequest{ChannelID: selection.ChannelID, ModelKey: selection.ChannelModelKey, Intent: intent})
	}
	if err != nil {
		return nil, &cloudAgentArgumentError{BadAuthRequest("报价失败，请按原因调整模型或规格后重试（可调用 character_studio_models 重新确认）：" + err.Error())}
	}
	if quote == nil {
		return nil, &cloudAgentArgumentError{BadAuthRequest("报价失败：未返回有效报价，请稍后重试或更换模型")}
	}
	plan := &characterStudioGeneratePlan{
		Args: args, Selection: selection, SelectionMode: mode, ModelName: modelName, Draft: draft, Intent: intent,
		Quote: quote, Credits: formatCreditAmount(quote.AmountMicrocredits),
	}
	plan.Preview = characterStudioGeneratePreview(plan)
	return plan, nil
}

// characterStudioClipRunes 截断到不超过 limit 个字符（含省略号），保证审批卡单条详情不超过前端展示上限。
func characterStudioClipRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	if limit <= 1 {
		return string(runes[:limit])
	}
	return string(runes[:limit-1]) + "…"
}

func characterStudioPreviewDetail(value string) string {
	return characterStudioClipRunes(value, 180)
}

func characterStudioGenerateReferenceSummary(slot characterstudio.DraftSlot) string {
	name := strings.TrimSpace(slot.Name)
	if name == "" {
		name = slot.AssetID
	}
	return characterStudioClipRunes(fmt.Sprintf("图%d %s：%s", slot.Order, slot.SlotLabel, name), 180)
}

func characterStudioGenerateReferenceDetails(slot characterstudio.DraftSlot) []string {
	details := []string{characterStudioPreviewDetail(fmt.Sprintf("槽位：%s · 库：%s · 资源 ID：%s", slot.SlotLabel, slot.Lib, slot.AssetID))}
	if slot.AngleLabel != nil && strings.TrimSpace(*slot.AngleLabel) != "" {
		angle := "角度：" + strings.TrimSpace(*slot.AngleLabel)
		if slot.AngleLabelEn != nil && strings.TrimSpace(*slot.AngleLabelEn) != "" {
			angle += " / " + strings.TrimSpace(*slot.AngleLabelEn)
		}
		details = append(details, characterStudioPreviewDetail(angle))
	}
	if slot.Adult {
		details = append(details, "18+：是（用户已确认）")
	}
	return details
}

// characterStudioGeneratePromptDetails 把最终提示词按 180 字分片，最多 10 条；超出时最后一条改为说明。
func characterStudioGeneratePromptDetails(prompt string) []string {
	const chunkRunes = 180
	const maxDetails = 10
	runes := []rune(prompt)
	if len(runes) == 0 {
		return []string{"（空提示词）"}
	}
	chunks := make([]string, 0, maxDetails)
	for start := 0; start < len(runes); start += chunkRunes {
		end := start + chunkRunes
		if end > len(runes) {
			end = len(runes)
		}
		if len(chunks) == maxDetails-1 && end < len(runes) {
			chunks = append(chunks, characterStudioPreviewDetail(fmt.Sprintf("……完整提示词共 %d 字，以上为前 %d 字；批准后返回完整 prompt。", len(runes), start)))
			return chunks
		}
		chunks = append(chunks, string(runes[start:end]))
	}
	return chunks
}

func characterStudioGeneratePreviewItems(plan *characterStudioGeneratePlan) []cloudAgentApprovalPreviewItem {
	slots := plan.Draft.Slots
	items := make([]cloudAgentApprovalPreviewItem, 0, 12)
	const maxReferenceItems = 10
	if len(slots) <= maxReferenceItems {
		for _, slot := range slots {
			items = append(items, cloudAgentApprovalPreviewItem{
				Operation: characterStudioGeneratePreviewOp,
				NodeTitle: fmt.Sprintf("图%d · %s", slot.Order, slot.SlotLabel),
				Summary:   characterStudioGenerateReferenceSummary(slot),
				Details:   characterStudioGenerateReferenceDetails(slot),
			})
		}
	} else {
		for _, slot := range slots[:maxReferenceItems-1] {
			items = append(items, cloudAgentApprovalPreviewItem{
				Operation: characterStudioGeneratePreviewOp,
				NodeTitle: fmt.Sprintf("图%d · %s", slot.Order, slot.SlotLabel),
				Summary:   characterStudioGenerateReferenceSummary(slot),
				Details:   characterStudioGenerateReferenceDetails(slot),
			})
		}
		rest := slots[maxReferenceItems-1:]
		details := make([]string, 0, len(rest))
		for _, slot := range rest {
			details = append(details, characterStudioPreviewDetail(characterStudioGenerateReferenceSummary(slot)))
		}
		items = append(items, cloudAgentApprovalPreviewItem{
			Operation: characterStudioGeneratePreviewOp,
			NodeTitle: fmt.Sprintf("其余 %d 张参考", len(rest)),
			Summary:   characterStudioPreviewDetail(fmt.Sprintf("其余 %d 张参考（图%d-图%d）", len(rest), rest[0].Order, rest[len(rest)-1].Order)),
			Details:   details,
		})
	}
	items = append(items, cloudAgentApprovalPreviewItem{
		Operation: characterStudioGeneratePreviewOp,
		NodeTitle: "最终提示词",
		Summary:   characterStudioPreviewDetail(fmt.Sprintf("最终提示词（%d 字，批准后逐字提交）", utf8.RuneCountInString(plan.Draft.FinalPrompt))),
		Details:   characterStudioGeneratePromptDetails(plan.Draft.FinalPrompt),
	})
	count := plan.Draft.Recipe.Count
	if count < 1 {
		count = 1
	}
	parameters := characterStudioGenerateParameters(plan.Draft)
	spec := fmt.Sprintf("规格：画幅 %v · 数量 %v", parameters["size"], parameters["count"])
	if quality, ok := parameters["quality"]; ok {
		spec += fmt.Sprintf(" · 质量 %v", quality)
	} else {
		spec += " · 质量 自动"
	}
	if resolution, ok := parameters["imageResolution"]; ok {
		spec += fmt.Sprintf(" · 分辨率 %v", resolution)
	} else {
		spec += " · 分辨率 自动"
	}
	details := []string{
		characterStudioPreviewDetail(spec),
		characterStudioPreviewDetail(fmt.Sprintf("参考图：%d 张 · 计费方式：%s（预估价=%t）", len(plan.Draft.Recipe.Slots), plan.Quote.BillingMode, plan.Quote.Estimated)),
		characterStudioPreviewDetail(fmt.Sprintf("报价：预计 %s 积分（%d 微积分）；以提交时实际预扣/结算为准", plan.Credits, plan.Quote.AmountMicrocredits)),
		characterStudioPreviewDetail("批准后将提交真实图片生成任务并产生实际扣费；不会自动发送到画布/短剧，也不会自动保存为人物角色。"),
	}
	items = append(items, cloudAgentApprovalPreviewItem{
		Operation: characterStudioGeneratePreviewOp,
		NodeTitle: "模型与报价",
		Summary:   characterStudioPreviewDetail(fmt.Sprintf("模型：%s · %d 张 · 预计 %s 积分", truncateRunes(plan.ModelName, 60), count, plan.Credits)),
		Details:   details,
	})
	return items
}

func characterStudioGeneratePreview(plan *characterStudioGeneratePlan) cloudAgentApprovalPreview {
	count := plan.Draft.Recipe.Count
	if count < 1 {
		count = 1
	}
	modelName := truncateRunes(plan.ModelName, 60)
	description := fmt.Sprintf(
		"将用模型《%s》生成 %d 张人物角色图，共 %d 张参考图；预计 %s 积分（以提交时实际预扣/结算为准）。批准后将提交真实图片生成任务并产生实际扣费；不会自动发送到画布/短剧，也不会自动保存为人物角色。",
		modelName, count, len(plan.Draft.Recipe.Slots), plan.Credits,
	)
	return cloudAgentApprovalPreview{
		Kind: characterStudioGeneratePreviewKind, Title: characterStudioGenerateTitle,
		Description: characterStudioClipRunes(description, 500), Items: characterStudioGeneratePreviewItems(plan),
	}
}

func cloudAgentPreviewCharacterStudioGenerate(repo *repository.Repository, userID string, _ *CloudAgentPageContext, call cloudAgentCall, service *Service) (cloudAgentApprovalPreview, error) {
	plan, err := prepareCharacterStudioGenerate(repo, service, userID, call)
	if err != nil {
		return cloudAgentApprovalPreview{}, err
	}
	return plan.Preview, nil
}

// cloudAgentCharacterStudioGenerateWriteAdapter / PageWrite 只满足写入绑定契约；
// generate 走 OutsideTransaction，真实执行在 cloudAgentHandleCharacterStudioGenerate。
func cloudAgentCharacterStudioGenerateWriteAdapter(_ *repository.Repository, _ string, _ string, _ cloudAgentCall, _ RuntimePolicySetting, _ ...cloudAgentMutationRecorder) (any, error) {
	return nil, BadAuthRequest("人物角色生成必须在检查点事务外执行")
}

func applyCloudAgentCharacterStudioGeneratePageWrite(_ *repository.Repository, _ string, _ *CloudAgentPageContext, _ cloudAgentCall, _ *Service) (any, error) {
	return nil, BadAuthRequest("人物角色生成必须在检查点事务外执行")
}

func cloudAgentCharacterStudioGenerateApproved(state *cloudAgentRuntime, call cloudAgentCall) bool {
	return state != nil && state.Request.PermissionMode != "read_only" && state.Approval != nil &&
		state.Approval.Decision == "approve" && state.Approval.Call.ID == call.ID &&
		cloudAgentToolCallsEquivalent(state.Approval.Call, call) && state.Approval.CallHash == cloudAgentApprovalCallHash(call)
}

func characterStudioGenerateRequestKeyID(runID, callID string) string {
	sum := sha256.Sum256([]byte(runID + ":" + callID))
	return characterStudioGenerateRequestID + hex.EncodeToString(sum[:16])
}

func characterStudioGenerateBatchID(requestID string) string {
	sum := sha256.Sum256([]byte(requestID))
	return "csgen-" + hex.EncodeToString(sum[:8])
}

func characterStudioGenerateSafeName(value string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' {
			return r
		}
		if r == ':' {
			return '_'
		}
		return '_'
	}, value)
}

// characterStudioGenerateReferenceFileName 生成可读且不含路径的参考图文件名（≤120 字符）。
func characterStudioGenerateReferenceFileName(ref characterstudio.SelectedReference, order int) string {
	path := ref.ImageURL
	if index := strings.IndexAny(path, "?#"); index >= 0 {
		path = path[:index]
	}
	base := path
	if index := strings.LastIndex(path, "/"); index >= 0 {
		base = path[index+1:]
	}
	if decoded, err := url.PathUnescape(base); err == nil {
		base = decoded
	}
	safe := strings.Trim(characterStudioGenerateSafeName(base), "_")
	if safe == "" {
		safe = "ref.webp"
	}
	if !strings.Contains(safe, ".") {
		safe += ".webp"
	}
	lib := strings.Trim(characterStudioGenerateSafeName(ref.Lib), "_")
	if lib == "" {
		lib = "asset"
	}
	name := fmt.Sprintf("character-studio-%s-%d-%s", lib, order, safe)
	if utf8.RuneCountInString(name) > 120 {
		name = string([]rune(name)[:120])
	}
	return name
}

func characterStudioTaskReferenceResourceIDs(inputJSON string) []string {
	var input struct {
		ReferenceImages []struct {
			ResourceID string `json:"resourceId"`
		} `json:"referenceImages"`
	}
	if jsonErr := json.Unmarshal([]byte(inputJSON), &input); jsonErr != nil {
		return nil
	}
	ids := make([]string, 0, len(input.ReferenceImages))
	for _, ref := range input.ReferenceImages {
		ids = append(ids, strings.TrimSpace(ref.ResourceID))
	}
	return ids
}

func characterStudioGenerateResult(task *model.Task, plan *characterStudioGeneratePlan, refs []characterStudioGenerateReference) map[string]any {
	if len(refs) == 0 {
		ids := characterStudioTaskReferenceResourceIDs(task.InputJSON)
		refs = make([]characterStudioGenerateReference, len(plan.Draft.Recipe.Slots))
		for index, slot := range plan.Draft.Recipe.Slots {
			resourceID := ""
			if index < len(ids) {
				resourceID = ids[index]
			}
			refs[index] = characterStudioGenerateReference{Order: index + 1, Lib: slot.Lib, AssetID: slot.AssetID, Name: slot.Name, ResourceID: resourceID}
		}
	}
	count := plan.Draft.Recipe.Count
	if count < 1 {
		count = 1
	}
	return map[string]any{
		"taskId": task.ID, "status": string(task.Status), "model": plan.ModelName, "modelSelection": plan.Selection.mapValue(),
		"prompt": plan.Draft.FinalPrompt, "parameters": characterStudioGenerateParameters(plan.Draft),
		"count": count, "referenceCount": len(plan.Draft.Recipe.Slots),
		"estimatedCredits": plan.Credits,
		"quote": map[string]any{
			"amountMicrocredits": plan.Quote.AmountMicrocredits, "credits": plan.Credits,
			"billingMode": plan.Quote.BillingMode, "estimated": plan.Quote.Estimated, "quantity": plan.Quote.Quantity,
		},
		"referenceResources": refs,
		"guidance":           characterStudioGenerateGuidance,
	}
}

func characterStudioTaskRequestModel(plan *characterStudioGeneratePlan) (string, string, string) {
	if plan.SelectionMode == "logical" {
		return firstNonEmpty(plan.ModelName, plan.Selection.LogicalModelID), plan.Selection.LogicalModelID, ""
	}
	return plan.Selection.ChannelModelKey, "", plan.Selection.ChannelID
}

// characterStudioGenerateExistingResult 是幂等重放时目录/模型已不可用等无法重算计划的降级回执：
// 仍返回已有任务与持久化输入，不重复提交、不再次上传。
func characterStudioGenerateExistingResult(task *model.Task) map[string]any {
	result := map[string]any{
		"taskId": task.ID, "status": string(task.Status), "model": task.Model, "prompt": task.Prompt,
		"guidance": characterStudioGenerateGuidance,
	}
	var input struct {
		Prompt   string `json:"prompt"`
		Metadata struct {
			Workbench struct {
				Parameters map[string]any `json:"parameters"`
				References []struct {
					ResourceID string `json:"resourceId"`
				} `json:"references"`
			} `json:"workbench"`
		} `json:"metadata"`
	}
	if json.Unmarshal([]byte(task.InputJSON), &input) != nil {
		return result
	}
	if input.Prompt != "" {
		result["prompt"] = input.Prompt
	}
	if input.Metadata.Workbench.Parameters != nil {
		result["parameters"] = input.Metadata.Workbench.Parameters
		count := intValue(input.Metadata.Workbench.Parameters["count"])
		if count < 1 {
			count = 1
		}
		result["count"] = count
	}
	refs := make([]characterStudioGenerateReference, 0, len(input.Metadata.Workbench.References))
	for index, ref := range input.Metadata.Workbench.References {
		refs = append(refs, characterStudioGenerateReference{Order: index + 1, ResourceID: ref.ResourceID})
	}
	result["referenceResources"] = refs
	result["referenceCount"] = len(refs)
	return result
}

// cloudAgentHandleCharacterStudioGenerate 是 generate 的事务外执行器（Policy.OutsideTransaction）：
// 必须先校验审批已批准；批准后上传参考图、按幂等 RequestID 提交工作台图片任务。
func cloudAgentHandleCharacterStudioGenerate(repo *repository.Repository, userID string, state *cloudAgentRuntime, call cloudAgentCall, services ...*Service) (any, error) {
	if !cloudAgentCharacterStudioGenerateApproved(state, call) {
		return nil, Forbidden("人物角色生成必须先取得本次调用的明确审批")
	}
	service := cloudAgentToolService(services)
	if service == nil {
		return nil, BadAuthRequest("人物角色创作服务不可用")
	}
	runID := ""
	if state != nil {
		runID = strings.TrimSpace(state.RuntimeRunID)
	}
	callID := strings.TrimSpace(call.ID)
	if runID == "" || callID == "" {
		return nil, BadAuthRequest("人物角色生成缺少运行或调用标识，无法安全提交")
	}
	requestID := characterStudioGenerateRequestKeyID(runID, callID)
	// 先按本人 + 幂等 RequestID 查已有任务：存在则直接返回同一结果，不重复上传或提交。
	existing, lookupErr := repo.TaskForUserByRequestID(userID, requestID)
	if lookupErr != nil && !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
		return nil, lookupErr
	}
	if existing != nil {
		if plan, prepErr := prepareCharacterStudioGenerate(repo, service, userID, call); prepErr == nil {
			return characterStudioGenerateResult(existing, plan, nil), nil
		}
		return characterStudioGenerateExistingResult(existing), nil
	}
	plan, err := prepareCharacterStudioGenerate(repo, service, userID, call)
	if err != nil {
		return nil, err
	}
	refs := make([]characterStudioGenerateReference, 0, len(plan.Draft.Recipe.Slots))
	taskRefs := make([]workbench.TaskReference, 0, len(plan.Draft.Recipe.Slots))
	for index, ref := range plan.Draft.Recipe.Slots {
		var resourceID string
		if ref.Lib == characterstudio.ExternalLibrary {
			resource, err := repo.ResourceForUser(userID, ref.AssetID)
			if err != nil || resource == nil || resource.Status != model.ResourceStatusReady || !strings.HasPrefix(resource.MimeType, "image/") {
				if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
					return nil, err
				}
				return nil, BadAuthRequest(fmt.Sprintf("图%d 外部参考资源不存在、未就绪、不是图片或无权使用；未创建任务、未扣费", index+1))
			}
			resourceID = resource.ID
		} else {
			data, err := characterstudio.OpenAsset(context.Background(), ref.ImageURL, characterstudio.MaxAssetBytes)
			if err != nil {
				return nil, BadAuthRequest(fmt.Sprintf("读取图%d 参考图失败：%s；未创建任务、未扣费", index+1, err.Error()))
			}
			fileName := characterStudioGenerateReferenceFileName(ref, index+1)
			uploadIdentity := fmt.Sprintf("character-studio:%s:%s:%s:%d", plan.Draft.CatalogVersion, ref.Lib, ref.AssetID, ref.Angle)
			resource, err := service.UploadResourceFile(userID, fileName, int64(len(data)), "image", 0, 0, 0, bytes.NewReader(data), uploadIdentity)
			if err != nil {
				return nil, BadAuthRequest(fmt.Sprintf("上传图%d 参考图失败：%s；未创建任务、未扣费", index+1, err.Error()))
			}
			if resource == nil || resource.ID == "" || !strings.HasPrefix(resource.MimeType, "image/") {
				return nil, BadAuthRequest(fmt.Sprintf("图%d 参考图上传后不是有效图片；未创建任务、未扣费", index+1))
			}
			if resource.Status != model.ResourceStatusReady {
				return nil, BadAuthRequest(fmt.Sprintf("图%d 参考图尚未就绪，请稍后重试；未创建任务、未扣费", index+1))
			}
			resourceID = resource.ID
		}
		refs = append(refs, characterStudioGenerateReference{Order: index + 1, Lib: ref.Lib, AssetID: ref.AssetID, Name: ref.Name, ResourceID: resourceID})
		taskRefs = append(taskRefs, workbench.TaskReference{ResourceID: resourceID, Kind: "image", Role: "reference"})
	}
	modelName, logicalModelID, channelID := characterStudioTaskRequestModel(plan)
	input := workbench.TaskInput{
		Kind: WorkbenchKindImage, Prompt: plan.Draft.FinalPrompt, Model: modelName,
		LogicalModelID: logicalModelID, ChannelID: channelID,
		Parameters: characterStudioGenerateParameters(plan.Draft), References: taskRefs,
		Batch: &workbench.TaskBatch{ID: characterStudioGenerateBatchID(requestID), Index: 0, Count: 1},
	}
	task, err := service.CreateWorkbenchTask(userID, input, runID, requestID)
	if err != nil {
		return nil, err
	}
	return characterStudioGenerateResult(task, plan, refs), nil
}

// CharacterStudioTaskGetRequest 是 character_studio_task_get 的严格入参。
type CharacterStudioTaskGetRequest struct {
	TaskID      string `json:"taskId"`
	WaitSeconds *int   `json:"waitSeconds"`
}

func characterStudioTaskGuidance(status model.TaskStatus, outputCount int) string {
	switch status {
	case model.TaskStatusQueued, model.TaskStatusRunning:
		return "图片生成任务仍在排队或生成中，可用 character_studio_task_get(taskId, waitSeconds=20) 等待到完成或超时再查；不要重复调用 character_studio_generate 重复提交。"
	case model.TaskStatusSucceeded:
		if outputCount > 0 {
			return "图片生成已完成。可用 outputs[].resourceId 调用 character_studio_send 发送到画布/短剧/人物角色资产；不会自动保存为人物角色或发送画布/短剧。"
		}
		return "图片生成任务已成功，但结果中没有可读的图片输出；请如实告知用户，不要自动重试。"
	case model.TaskStatusFailed, model.TaskStatusCancelled:
		return "图片生成任务失败或已取消，请如实告知用户错误原因；不要自动重试或更换模型；需要用户确认后再调用 character_studio_generate。"
	default:
		return "任务状态已更新；如仍不确定，请稍后用 character_studio_task_get(taskId) 再查，不要自动重新提交生成。"
	}
}

func characterStudioTaskOutputs(repo *repository.Repository, userID string, task *model.Task) []map[string]any {
	outputs := []map[string]any{}
	if task == nil || strings.TrimSpace(task.ResultJSON) == "" {
		return outputs
	}
	var result map[string]any
	if err := json.Unmarshal([]byte(task.ResultJSON), &result); err != nil || result == nil {
		return outputs
	}
	collect := func(value any) []any {
		switch typed := value.(type) {
		case []any:
			return typed
		case map[string]any:
			return []any{typed}
		default:
			return nil
		}
	}
	candidates := make([]any, 0, 4)
	candidates = append(candidates, collect(result["images"])...)
	candidates = append(candidates, collect(result["image"])...)
	if len(candidates) == 0 {
		for _, key := range []string{"url", "resultUrl", "outputUrl"} {
			if value, exists := result[key]; exists && value != nil {
				candidates = append(candidates, collect(value)...)
			}
		}
	}
	for _, candidate := range candidates {
		var record map[string]any
		if mapValue, ok := candidate.(map[string]any); ok {
			record = mapValue
		} else if text, ok := candidate.(string); ok {
			record = map[string]any{"url": text}
		} else {
			continue
		}
		resourceID := strings.TrimSpace(stringValue(record["resourceId"]))
		storageKey := strings.TrimSpace(stringValue(record["storageKey"]))
		if resourceID == "" && strings.HasPrefix(storageKey, "resource:") {
			resourceID = strings.TrimPrefix(storageKey, "resource:")
		}
		urlValue := firstNonEmpty(
			strings.TrimSpace(stringValue(record["url"])), strings.TrimSpace(stringValue(record["dataUrl"])),
			strings.TrimSpace(stringValue(record["resultUrl"])), strings.TrimSpace(stringValue(record["outputUrl"])),
		)
		if resourceID == "" {
			resourceID = validCanvasResourceID(resourceIDFromFileURL(urlValue))
		}
		if resourceID == "" && urlValue == "" {
			continue
		}
		output := map[string]any{"index": len(outputs), "resourceId": resourceID}
		if resourceID != "" {
			output["url"] = "/api/resources/" + resourceID + "/file"
		} else {
			output["url"] = urlValue
		}
		width := intValue(record["width"])
		height := intValue(record["height"])
		mimeType := firstNonEmpty(strings.TrimSpace(stringValue(record["mimeType"])), strings.TrimSpace(stringValue(record["type"])))
		bytes := int64Value(record["bytes"])
		if bytes == 0 {
			bytes = int64Value(record["size"])
		}
		if resourceID != "" && repo != nil {
			if resource, err := repo.ResourceForUser(userID, resourceID); err == nil && resource != nil && resource.Status == model.ResourceStatusReady {
				if resource.Width > 0 {
					width = resource.Width
				}
				if resource.Height > 0 {
					height = resource.Height
				}
				if resource.MimeType != "" {
					mimeType = resource.MimeType
				}
				if resource.Size > 0 {
					bytes = resource.Size
				}
			}
		}
		if width > 0 {
			output["width"] = width
		}
		if height > 0 {
			output["height"] = height
		}
		if strings.HasPrefix(strings.ToLower(mimeType), "image/") {
			output["mimeType"] = mimeType
		}
		if bytes > 0 {
			output["bytes"] = bytes
		}
		outputs = append(outputs, output)
	}
	return outputs
}

func int64Value(value any) int64 {
	switch number := value.(type) {
	case float64:
		return int64(number)
	case int:
		return int64(number)
	case int64:
		return number
	case uint64:
		return int64(number)
	default:
		return 0
	}
}

// cloudAgentHandleCharacterStudioTaskGet 只读本人且由本工具（RequestID 前缀）创建的生成任务。
func cloudAgentHandleCharacterStudioTaskGet(repo *repository.Repository, userID string, _ *cloudAgentRuntime, call cloudAgentCall, _ ...*Service) (any, error) {
	var args CharacterStudioTaskGetRequest
	if err := decodeCloudAgentJSONObject(call.Function.Arguments, &args); err != nil {
		return nil, cloudAgentJSONArgumentError(err)
	}
	taskID := strings.TrimSpace(args.TaskID)
	if taskID == "" {
		return nil, &cloudAgentArgumentError{BadAuthRequest("taskId 必填：取 character_studio_generate 返回的 taskId")}
	}
	waitSeconds := 0
	if args.WaitSeconds != nil {
		waitSeconds = *args.WaitSeconds
	}
	if waitSeconds < 0 || waitSeconds > 30 {
		return nil, &cloudAgentArgumentError{BadAuthRequest("waitSeconds 需为 0 到 30 的整数（秒）")}
	}
	// 可选在工具内等待到任务终态（最多 30 秒），让模型一次调用即可拿到生成结果并继续下一步；
	// 不轮询重提交、不改任务状态，超时仍如实返回当前 running 状态。
	deadline := time.Now().Add(time.Duration(waitSeconds) * time.Second)
	startedWait := time.Now()
	var task *model.Task
	for {
		loaded, err := repo.TaskForUser(userID, taskID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, &cloudAgentArgumentError{BadAuthRequest("任务不存在或无权查看")}
			}
			return nil, err
		}
		task = loaded
		if !strings.HasPrefix(task.RequestID, characterStudioGenerateRequestID) {
			return nil, &cloudAgentArgumentError{BadAuthRequest("只能查看 character_studio_generate 提交的人物角色生成任务")}
		}
		if task.Status == model.TaskStatusSucceeded || task.Status == model.TaskStatusFailed || task.Status == model.TaskStatusCancelled {
			break
		}
		if !time.Now().Before(deadline) {
			break
		}
		time.Sleep(time.Second)
	}
	result := cloudAgentTaskDiagnostic(repo, task)
	result["taskId"] = task.ID
	result["status"] = string(task.Status)
	result["stage"] = task.Stage
	result["progress"] = task.Progress
	result["prompt"] = truncateRunes(task.Prompt, characterStudioTaskPromptPreview)
	result["model"] = task.Model
	result["createdAt"] = task.CreatedAt
	result["startedAt"] = task.StartedAt
	result["completedAt"] = task.CompletedAt
	result["waitedSeconds"] = int(time.Since(startedWait).Seconds())
	outputs := characterStudioTaskOutputs(repo, userID, task)
	result["outputs"] = outputs
	if task.Status == model.TaskStatusFailed || task.Status == model.TaskStatusCancelled {
		if strings.TrimSpace(stringValue(result["error"])) == "" {
			result["error"] = cloudAgentSafeMediaTaskError(task)
		}
	}
	result["guidance"] = characterStudioTaskGuidance(task.Status, len(outputs))
	return result, nil
}
