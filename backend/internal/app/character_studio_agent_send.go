package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/canvas/layout"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

const (
	characterStudioSendPreviewOp    = "character_studio_send"
	characterStudioSendDefaultTitle = "人物角色图片"
)

// CharacterStudioSendRequest 是 character_studio_send 的严格入参。
type CharacterStudioSendRequest struct {
	ResourceID      string `json:"resourceId"`
	RoleID          string `json:"roleId"`
	Target          string `json:"target"`
	CanvasID        string `json:"canvasId"`
	ProjectID       string `json:"projectId"`
	CastID          string `json:"castId"`
	Name            string `json:"name"`
	RecipeID        string `json:"recipeId"`
	RestyleSegments bool   `json:"restyleSegments"`
}

type characterStudioSendPlan struct {
	Args           CharacterStudioSendRequest
	Target         string
	Resource       *model.Resource
	Role           *model.CharacterRole
	RecipeJSON     string
	AssetName      string
	ImageTitle     string
	TargetCanvasID string
	NodeTitle      string
	Project        *model.Project
	Cast           *model.DramaCast
	Preview        cloudAgentApprovalPreview
}

func characterStudioSendPreviewDetail(value string) string {
	return characterStudioClipRunes(value, 180)
}

// prepareCharacterStudioSend 只做数据库读取与参数校验，供审批预览与事务内执行共用；不写库、不外呼。
func prepareCharacterStudioSend(repo *repository.Repository, userID, canvasID string, call cloudAgentCall) (*characterStudioSendPlan, error) {
	var args CharacterStudioSendRequest
	if err := decodeCloudAgentJSONObject(call.Function.Arguments, &args); err != nil {
		return nil, cloudAgentJSONArgumentError(err)
	}
	resourceID := strings.TrimSpace(args.ResourceID)
	roleID := strings.TrimSpace(args.RoleID)
	target := strings.TrimSpace(args.Target)
	switch target {
	case "canvas", "drama", "assets":
	default:
		return nil, &cloudAgentArgumentError{BadAuthRequest("target 必填且只能是 canvas、drama 或 assets")}
	}
	if resourceID != "" && roleID != "" {
		return nil, &cloudAgentArgumentError{BadAuthRequest("resourceId 与 roleId 只能二选一：请只传图片来源之一")}
	}
	if resourceID == "" && roleID == "" {
		return nil, &cloudAgentArgumentError{BadAuthRequest("必须提供 resourceId 或 roleId 之一作为图片来源")}
	}
	plan := &characterStudioSendPlan{Args: args, Target: target}
	if roleID != "" {
		role, err := repo.CharacterStudioRole(userID, roleID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, &cloudAgentArgumentError{BadAuthRequest("人物角色资产不存在或无权使用")}
			}
			return nil, err
		}
		plan.Role = role
		resourceID = strings.TrimSpace(role.CoverResourceID)
		if resourceID == "" {
			var ids []string
			if json.Unmarshal([]byte(role.ImageResourceIDsJSON), &ids) == nil {
				for _, id := range ids {
					if trimmed := strings.TrimSpace(id); trimmed != "" {
						resourceID = trimmed
						break
					}
				}
			}
		}
		if resourceID == "" {
			return nil, &cloudAgentArgumentError{BadAuthRequest("人物角色资产没有可发送的图片（缺少封面与图片列表）")}
		}
	}
	resource, err := repo.ResourceForUser(userID, resourceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, &cloudAgentArgumentError{BadAuthRequest("图片资源不存在、未就绪、不是图片或无权使用")}
		}
		return nil, err
	}
	if resource == nil || resource.Status != model.ResourceStatusReady || !strings.HasPrefix(resource.MimeType, "image/") {
		return nil, &cloudAgentArgumentError{BadAuthRequest("图片资源不存在、未就绪、不是图片或无权使用")}
	}
	plan.Resource = resource
	plan.ImageTitle = characterStudioSendDefaultTitle
	if plan.Role != nil {
		if name := truncateRunes(strings.TrimSpace(plan.Role.Name), 60); name != "" {
			plan.ImageTitle = name
		}
	}
	switch target {
	case "canvas":
		runCanvas := strings.TrimSpace(canvasID)
		argCanvas := strings.TrimSpace(args.CanvasID)
		targetCanvasID := ""
		if runCanvas != "" {
			if argCanvas != "" && argCanvas != runCanvas {
				return nil, &cloudAgentArgumentError{BadAuthRequest("canvasId 与当前对话画布不一致：只能发送到当前对话绑定的画布")}
			}
			targetCanvasID = runCanvas
		} else {
			if argCanvas == "" {
				return nil, &cloudAgentArgumentError{BadAuthRequest("当前对话没有绑定画布，请提供本人有效的 canvasId")}
			}
			targetCanvasID = argCanvas
		}
		canvas, err := repo.CanvasProjectForUser(userID, targetCanvasID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, &cloudAgentArgumentError{BadAuthRequest("画布不存在或无权访问")}
			}
			return nil, err
		}
		plan.TargetCanvasID = targetCanvasID
		nodeTitle := ""
		if args.Name != "" {
			normalized, err := normalizeCharacterStudioName(args.Name)
			if err != nil {
				return nil, &cloudAgentArgumentError{err}
			}
			nodeTitle = normalized
		} else if plan.Role != nil {
			nodeTitle = truncateRunes(strings.TrimSpace(plan.Role.Name), 120)
		}
		if nodeTitle == "" {
			nodeTitle = "人物角色图片"
		}
		plan.NodeTitle = nodeTitle
		canvasTitle := truncateRunes(firstNonEmpty(strings.TrimSpace(canvas.Title), "未命名画布"), 60)
		imageTitle := truncateRunes(plan.ImageTitle, 60)
		nodeTitleShow := truncateRunes(nodeTitle, 60)
		plan.Preview = cloudAgentApprovalPreview{
			Kind: "canvas_mutation", Title: "确认发送到画布",
			Description: characterStudioClipRunes(fmt.Sprintf("把图片《%s》作为图片节点发送到画布《%s》；不生成、不扣费。", imageTitle, canvasTitle), 500),
			Items: []cloudAgentApprovalPreviewItem{{
				Operation: characterStudioSendPreviewOp, NodeTitle: nodeTitleShow, NodeType: "image", NodeTypeLabel: "图片",
				Summary: truncateRunes(fmt.Sprintf("发送图片到画布《%s》", canvasTitle), 180),
				Details: []string{
					characterStudioSendPreviewDetail("画布：《" + canvasTitle + "》"),
					characterStudioSendPreviewDetail("节点标题：《" + nodeTitleShow + "》"),
					characterStudioSendPreviewDetail("位置：自动放在画布空位，不覆盖已有节点"),
				},
			}},
		}
	case "drama":
		projectID := strings.TrimSpace(args.ProjectID)
		castID := strings.TrimSpace(args.CastID)
		if projectID == "" || castID == "" {
			return nil, &cloudAgentArgumentError{BadAuthRequest("target=drama 需要 projectId 与 castId：先用 drama_get_context 读取短剧作品与角色设定 ID")}
		}
		project, _, err := (&Service{repo: repo}).dramaForUser(userID, projectID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, &cloudAgentArgumentError{BadAuthRequest("短剧作品不存在或无权访问")}
			}
			return nil, err
		}
		cast, err := repo.DramaCast(project.ID, castID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, &cloudAgentArgumentError{BadAuthRequest("短剧设定不存在或不属于该作品：请用 drama_get_context 返回的 castId")}
			}
			return nil, err
		}
		if cast.Kind != "character" || strings.TrimSpace(cast.ParentID) != "" {
			return nil, &cloudAgentArgumentError{BadAuthRequest("只能把图片设为短剧「角色」本体设定的参考图；道具/场景或其他设定不支持")}
		}
		plan.Project, plan.Cast = project, cast
		projectName := truncateRunes(firstNonEmpty(strings.TrimSpace(project.Name), "未命名短剧"), 60)
		castName := truncateRunes(firstNonEmpty(strings.TrimSpace(cast.Name), "未命名角色"), 60)
		imageTitle := truncateRunes(plan.ImageTitle, 60)
		details := []string{
			characterStudioSendPreviewDetail("短剧：《" + projectName + "》"),
			characterStudioSendPreviewDetail("角色：《" + castName + "》（character）"),
		}
		if args.RestyleSegments {
			details = append(details, characterStudioSendPreviewDetail("引用该角色、已生成的剧情段视频会标记过期待重做，后续重新生成可能产生费用"))
		} else {
			details = append(details, characterStudioSendPreviewDetail("只更新角色参考图，不重做已有剧情段"))
		}
		plan.Preview = cloudAgentApprovalPreview{
			Kind: "character_studio_send", Title: "确认用于短剧角色",
			Description: characterStudioClipRunes(fmt.Sprintf("把图片《%s》设为短剧《%s》角色《%s》的参考图；不生成、不扣费。", imageTitle, projectName, castName), 500),
			Items: []cloudAgentApprovalPreviewItem{{
				Operation: characterStudioSendPreviewOp, TargetNodeID: cast.ID, TargetNodeTitle: castName, TargetNodeType: "character",
				Summary: truncateRunes(fmt.Sprintf("设为短剧《%s》角色《%s》的参考图", projectName, castName), 180),
				Details: details,
			}},
		}
	case "assets":
		recipeID := strings.TrimSpace(args.RecipeID)
		if plan.Role != nil {
			plan.AssetName = plan.Role.Name
		} else {
			assetName := ""
			if args.Name != "" {
				normalized, err := normalizeCharacterStudioName(args.Name)
				if err != nil {
					return nil, &cloudAgentArgumentError{err}
				}
				assetName = normalized
			} else {
				assetName = "人物角色-" + time.Now().Format("01-02 15:04")
			}
			plan.AssetName = assetName
			if recipeID != "" {
				stored, err := repo.CharacterStudioRecipe(userID, recipeID)
				if err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						return nil, &cloudAgentArgumentError{BadAuthRequest("方案不存在或无权使用：" + recipeID)}
					}
					return nil, err
				}
				plan.RecipeJSON = stored.RecipeJSON
			}
		}
		imageTitle := truncateRunes(plan.ImageTitle, 60)
		nameShow := truncateRunes(plan.AssetName, 60)
		details := []string{
			characterStudioSendPreviewDetail("资产名称：《" + nameShow + "》"),
			characterStudioSendPreviewDetail("封面图片资源：" + plan.Resource.ID),
		}
		if plan.Role != nil {
			details = append(details, "该人物角色资产已存在，批准后不会重复创建")
		} else if recipeID != "" {
			details = append(details, characterStudioSendPreviewDetail("附带本人方案："+recipeID))
		}
		plan.Preview = cloudAgentApprovalPreview{
			Kind: "character_studio_send", Title: "确认保存为人物角色资产",
			Description: characterStudioClipRunes(fmt.Sprintf("把图片《%s》保存到人物角色资产《%s》；不生成、不扣费。", imageTitle, nameShow), 500),
			Items: []cloudAgentApprovalPreviewItem{{
				Operation: characterStudioSendPreviewOp,
				Summary:   truncateRunes(fmt.Sprintf("保存为人物角色资产《%s》", nameShow), 180),
				Details:   details,
			}},
		}
	}
	return plan, nil
}

func cloudAgentPreviewCharacterStudioSend(repo *repository.Repository, userID, canvasID string, call cloudAgentCall) (cloudAgentApprovalPreview, error) {
	plan, err := prepareCharacterStudioSend(repo, userID, canvasID, call)
	if err != nil {
		return cloudAgentApprovalPreview{}, err
	}
	return plan.Preview, nil
}

// applyCloudAgentCharacterStudioSend 在检查点事务内把已有图片发送到画布/短剧角色/人物角色资产。
// 只做数据库与画布文档写入（repo-only），不生成、不扣费、不发起外部 I/O。
func applyCloudAgentCharacterStudioSend(repo *repository.Repository, userID, canvasID string, call cloudAgentCall, policy RuntimePolicySetting, recorder ...cloudAgentMutationRecorder) (any, error) {
	plan, err := prepareCharacterStudioSend(repo, userID, canvasID, call)
	if err != nil {
		return nil, err
	}
	rid := plan.Resource.ID
	switch plan.Target {
	case "canvas":
		canvas, err := repo.CanvasProjectForUser(userID, plan.TargetCanvasID)
		if err != nil {
			return nil, err
		}
		doc, err := creationDocument(canvas.PayloadJSON)
		if err != nil {
			return nil, err
		}
		beforeJSON, beforeHash := canvas.PayloadJSON, cloudAgentCanvasHash(doc)
		nodes := creationMaps(doc["nodes"])
		canvasTitle := firstNonEmpty(strings.TrimSpace(canvas.Title), "未命名画布")
		for _, node := range nodes {
			if stringValue(node["type"]) != "image" || stringValue(node["title"]) != plan.NodeTitle {
				continue
			}
			meta, _ := node["metadata"].(map[string]any)
			if stringValue(meta["storageKey"]) == "resource:"+rid {
				return map[string]any{
					"target": "canvas", "canvasId": plan.TargetCanvasID, "nodeId": stringValue(node["id"]), "title": plan.NodeTitle,
					"snapshotHash": beforeHash, "alreadyExists": true,
					"summary": fmt.Sprintf("画布《%s》中已存在图片《%s》的相同节点，未重复发送。", canvasTitle, plan.ImageTitle),
				}, nil
			}
		}
		width := 360.0
		height := 270.0
		if plan.Resource.Width > 0 && plan.Resource.Height > 0 {
			if computed := width * float64(plan.Resource.Height) / float64(plan.Resource.Width); computed > 0 && computed <= 4000 {
				height = computed
			}
		}
		position := layout.FreeSlot(width, height, "image", cloudAgentLayoutNodes(doc), nil, layout.PlacementGap)
		meta := map[string]any{
			"content": "/api/resources/" + rid + "/file", "storageKey": "resource:" + rid,
			"naturalWidth": float64(plan.Resource.Width), "naturalHeight": float64(plan.Resource.Height),
			"durationMs": float64(plan.Resource.DurationMs), "bytes": float64(plan.Resource.Size),
			"mimeType": plan.Resource.MimeType, "status": "success", "source": "character-studio-send",
		}
		nodeID := newID()
		node := map[string]any{
			"id": nodeID, "type": "image", "title": plan.NodeTitle,
			"position": map[string]any{"x": position.X, "y": position.Y},
			"width":    width, "height": height, "metadata": meta,
		}
		doc["nodes"] = append(nodes, node)
		if err := saveCloudAgentDocument(repo, canvas, doc, policy); err != nil {
			return nil, err
		}
		afterHash := cloudAgentCanvasHash(doc)
		appliedPreview := cloudAgentCanvasAppliedPreview(plan.Preview)
		if len(recorder) > 0 && recorder[0] != nil {
			if err := recorder[0](repo, cloudAgentMutationInput{
				UserID: userID, CanvasID: plan.TargetCanvasID, StepID: call.ID, Operation: call.Function.Name,
				BeforeSnapshotHash: beforeHash, AfterSnapshotHash: afterHash, BeforeJSON: beforeJSON, Preview: &appliedPreview,
			}); err != nil {
				return nil, err
			}
		}
		return map[string]any{
			"target": "canvas", "canvasId": plan.TargetCanvasID, "nodeId": nodeID, "title": plan.NodeTitle,
			"snapshotHash": afterHash,
			"summary":      fmt.Sprintf("已把图片《%s》作为图片节点发送到画布《%s》；未生成、未扣费。", plan.ImageTitle, canvasTitle),
		}, nil
	case "drama":
		project, cast := plan.Project, plan.Cast
		outcome, err := (&Service{repo: repo}).SetDramaCastImage(userID, project.ID, cast.ID, SetDramaCastImageRequest{
			ResourceID: rid, RestyleSegments: plan.Args.RestyleSegments,
		})
		if err != nil {
			return nil, err
		}
		affected := 0
		if value, ok := outcome["affectedSegments"]; ok {
			if number, ok := value.(int); ok {
				affected = number
			}
		}
		result := map[string]any{
			"target": "drama", "projectId": project.ID, "castId": cast.ID, "resourceId": rid, "affectedSegments": affected,
			"summary": fmt.Sprintf("已把图片《%s》设为短剧《%s》角色《%s》的参考图；未生成、未扣费。", plan.ImageTitle, project.Name, cast.Name),
		}
		if value, ok := outcome["unchanged"]; ok {
			result["unchanged"] = value
		}
		return result, nil
	case "assets":
		if plan.Role != nil {
			return map[string]any{
				"target": "assets", "roleId": plan.Role.ID, "name": plan.Role.Name, "resourceId": rid,
				"saved": true, "alreadyExists": true,
				"summary": fmt.Sprintf("人物角色资产《%s》已存在，未重复创建。", plan.Role.Name),
			}, nil
		}
		idsJSON, err := json.Marshal([]string{rid})
		if err != nil {
			return nil, err
		}
		role, err := (&Service{repo: repo}).CreateCharacterStudioRole(&model.User{ID: userID}, plan.AssetName, rid, string(idsJSON), plan.RecipeJSON, "")
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"target": "assets", "roleId": role.ID, "name": role.Name, "resourceId": rid, "saved": true,
			"summary": fmt.Sprintf("已把图片《%s》保存为人物角色资产《%s》；未生成、未扣费。", plan.ImageTitle, role.Name),
		}, nil
	}
	return nil, BadAuthRequest("target 无效")
}
