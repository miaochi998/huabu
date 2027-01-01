package app

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"yingce/backend/internal/model"

	"gorm.io/gorm"
)

const (
	// CharacterStudioSource 是人物角色资产的固定来源标识，客户端不能改写。
	CharacterStudioSource             = "character-studio"
	CharacterStudioMaxNameRunes       = 120
	CharacterStudioMaxRecipeBytes     = 262144
	CharacterStudioMaxSnapshotBytes   = 262144
	CharacterStudioMaxImageIDs        = 64
	CharacterStudioMaxImageIDsBytes   = 16 << 10
	CharacterStudioMaxResourceIDRunes = 64
)

func normalizeCharacterStudioName(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" {
		return "", BadAuthRequest("名称不能为空")
	}
	if utf8.RuneCountInString(name) > CharacterStudioMaxNameRunes {
		return "", BadAuthRequest("名称不能超过 120 个字符")
	}
	return name, nil
}

// validateCharacterStudioJSONField 校验 JSON 字段：required 为 false 时允许空串（表示未设置或清空）。
func validateCharacterStudioJSONField(value string, maxBytes int, label string, required bool) error {
	if value == "" {
		if required {
			return BadAuthRequest(label + " 必须为合法 JSON")
		}
		return nil
	}
	if len(value) > maxBytes {
		return BadAuthRequest(label + " 不能超过 256KB")
	}
	if !json.Valid([]byte(value)) {
		return BadAuthRequest(label + " 必须为合法 JSON")
	}
	return nil
}

func normalizeCharacterStudioResourceID(value string) (string, error) {
	id := strings.TrimSpace(value)
	if utf8.RuneCountInString(id) > CharacterStudioMaxResourceIDRunes {
		return "", BadAuthRequest("资源 ID 不能超过 64 个字符")
	}
	return id, nil
}

// validateCharacterStudioImageResourceIDs 要求 imageResourceIdsJson 是字符串数组：
// 不允许 null、数字、对象等元素；最多 64 项，单项 ID 不超过 64 个字符，整体不超过 16KB。
func validateCharacterStudioImageResourceIDs(value string) error {
	if len(value) > CharacterStudioMaxImageIDsBytes {
		return BadAuthRequest("imageResourceIdsJson 不能超过 16KB")
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || !strings.HasPrefix(trimmed, "[") || !json.Valid([]byte(trimmed)) {
		return BadAuthRequest("imageResourceIdsJson 必须为 JSON 字符串数组")
	}
	var rawItems []json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &rawItems); err != nil {
		return BadAuthRequest("imageResourceIdsJson 必须为 JSON 字符串数组")
	}
	if len(rawItems) > CharacterStudioMaxImageIDs {
		return BadAuthRequest("imageResourceIdsJson 最多包含 64 个资源 ID")
	}
	for _, raw := range rawItems {
		item := strings.TrimSpace(string(raw))
		if len(item) < 2 || item[0] != '"' {
			return BadAuthRequest("imageResourceIdsJson 的每一项必须为字符串")
		}
		var id string
		if err := json.Unmarshal([]byte(item), &id); err != nil {
			return BadAuthRequest("imageResourceIdsJson 的每一项必须为字符串")
		}
		if utf8.RuneCountInString(id) > CharacterStudioMaxResourceIDRunes {
			return BadAuthRequest("图片资源 ID 不能超过 64 个字符")
		}
	}
	return nil
}

func (s *Service) CharacterStudioRecipes(user *model.User) ([]model.CharacterStudioRecipe, error) {
	if user == nil || strings.TrimSpace(user.ID) == "" {
		return nil, Unauthorized("请先登录")
	}
	return s.repo.CharacterStudioRecipes(user.ID)
}

func (s *Service) CreateCharacterStudioRecipe(user *model.User, name, recipeJSON string) (*model.CharacterStudioRecipe, error) {
	if user == nil || strings.TrimSpace(user.ID) == "" {
		return nil, Unauthorized("请先登录")
	}
	normalizedName, err := normalizeCharacterStudioName(name)
	if err != nil {
		return nil, err
	}
	if err := validateCharacterStudioJSONField(recipeJSON, CharacterStudioMaxRecipeBytes, "recipeJson", true); err != nil {
		return nil, err
	}
	now := time.Now()
	recipe := &model.CharacterStudioRecipe{
		ID: newID(), UserID: user.ID, Name: normalizedName, RecipeJSON: recipeJSON, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.CreateCharacterStudioRecipe(recipe); err != nil {
		return nil, err
	}
	return recipe, nil
}

// UpdateCharacterStudioRecipe 只更新传入的非 nil 字段；空串 recipeJson 不是合法 JSON，会被拒绝。
func (s *Service) UpdateCharacterStudioRecipe(user *model.User, id string, name, recipeJSON *string) (*model.CharacterStudioRecipe, error) {
	if user == nil || strings.TrimSpace(user.ID) == "" {
		return nil, Unauthorized("请先登录")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, NotFound("方案不存在")
	}
	if _, err := s.repo.CharacterStudioRecipe(user.ID, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NotFound("方案不存在")
		}
		return nil, err
	}
	fields := map[string]any{}
	if name != nil {
		normalizedName, err := normalizeCharacterStudioName(*name)
		if err != nil {
			return nil, err
		}
		fields["name"] = normalizedName
	}
	if recipeJSON != nil {
		if err := validateCharacterStudioJSONField(*recipeJSON, CharacterStudioMaxRecipeBytes, "recipeJson", true); err != nil {
			return nil, err
		}
		fields["recipe_json"] = *recipeJSON
	}
	if len(fields) == 0 {
		// 没有任何可更新字段时不触碰记录，直接返回当前数据。
		return s.repo.CharacterStudioRecipe(user.ID, id)
	}
	fields["updated_at"] = time.Now()
	updated, err := s.repo.UpdateCharacterStudioRecipe(user.ID, id, fields)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NotFound("方案不存在")
		}
		return nil, err
	}
	return updated, nil
}

func (s *Service) DeleteCharacterStudioRecipe(user *model.User, id string) error {
	if user == nil || strings.TrimSpace(user.ID) == "" {
		return Unauthorized("请先登录")
	}
	deleted, err := s.repo.DeleteCharacterStudioRecipe(user.ID, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if !deleted {
		return NotFound("方案不存在")
	}
	return nil
}

func (s *Service) CharacterStudioRoles(user *model.User) ([]model.CharacterRole, error) {
	if user == nil || strings.TrimSpace(user.ID) == "" {
		return nil, Unauthorized("请先登录")
	}
	return s.repo.CharacterStudioRoles(user.ID)
}

func (s *Service) CreateCharacterStudioRole(user *model.User, name, coverResourceID, imageResourceIDsJSON, recipeJSON, modelSnapshotJSON string) (*model.CharacterRole, error) {
	if user == nil || strings.TrimSpace(user.ID) == "" {
		return nil, Unauthorized("请先登录")
	}
	normalizedName, err := normalizeCharacterStudioName(name)
	if err != nil {
		return nil, err
	}
	coverResourceID, err = normalizeCharacterStudioResourceID(coverResourceID)
	if err != nil {
		return nil, err
	}
	if err := validateCharacterStudioImageResourceIDs(imageResourceIDsJSON); err != nil {
		return nil, err
	}
	if err := validateCharacterStudioJSONField(recipeJSON, CharacterStudioMaxRecipeBytes, "recipeJson", false); err != nil {
		return nil, err
	}
	if err := validateCharacterStudioJSONField(modelSnapshotJSON, CharacterStudioMaxSnapshotBytes, "modelSnapshotJson", false); err != nil {
		return nil, err
	}
	now := time.Now()
	role := &model.CharacterRole{
		ID: newID(), UserID: user.ID, Name: normalizedName, CoverResourceID: coverResourceID,
		ImageResourceIDsJSON: imageResourceIDsJSON, RecipeJSON: recipeJSON, ModelSnapshotJSON: modelSnapshotJSON,
		Source: CharacterStudioSource, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.repo.CreateCharacterStudioRole(role); err != nil {
		return nil, err
	}
	return role, nil
}

// UpdateCharacterStudioRole 只更新传入的非 nil 字段；source 固定为 character-studio，不随更新变化。
func (s *Service) UpdateCharacterStudioRole(user *model.User, id string, name, coverResourceID, imageResourceIDsJSON, recipeJSON, modelSnapshotJSON *string) (*model.CharacterRole, error) {
	if user == nil || strings.TrimSpace(user.ID) == "" {
		return nil, Unauthorized("请先登录")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, NotFound("角色不存在")
	}
	if _, err := s.repo.CharacterStudioRole(user.ID, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NotFound("角色不存在")
		}
		return nil, err
	}
	fields := map[string]any{}
	if name != nil {
		normalizedName, err := normalizeCharacterStudioName(*name)
		if err != nil {
			return nil, err
		}
		fields["name"] = normalizedName
	}
	if coverResourceID != nil {
		normalizedID, err := normalizeCharacterStudioResourceID(*coverResourceID)
		if err != nil {
			return nil, err
		}
		fields["cover_resource_id"] = normalizedID
	}
	if imageResourceIDsJSON != nil {
		if err := validateCharacterStudioImageResourceIDs(*imageResourceIDsJSON); err != nil {
			return nil, err
		}
		fields["image_resource_ids_json"] = *imageResourceIDsJSON
	}
	if recipeJSON != nil {
		if err := validateCharacterStudioJSONField(*recipeJSON, CharacterStudioMaxRecipeBytes, "recipeJson", false); err != nil {
			return nil, err
		}
		fields["recipe_json"] = *recipeJSON
	}
	if modelSnapshotJSON != nil {
		if err := validateCharacterStudioJSONField(*modelSnapshotJSON, CharacterStudioMaxSnapshotBytes, "modelSnapshotJson", false); err != nil {
			return nil, err
		}
		fields["model_snapshot_json"] = *modelSnapshotJSON
	}
	if len(fields) == 0 {
		return s.repo.CharacterStudioRole(user.ID, id)
	}
	fields["updated_at"] = time.Now()
	updated, err := s.repo.UpdateCharacterStudioRole(user.ID, id, fields)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, NotFound("角色不存在")
		}
		return nil, err
	}
	return updated, nil
}

func (s *Service) DeleteCharacterStudioRole(user *model.User, id string) error {
	if user == nil || strings.TrimSpace(user.ID) == "" {
		return Unauthorized("请先登录")
	}
	deleted, err := s.repo.DeleteCharacterStudioRole(user.ID, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	if !deleted {
		return NotFound("角色不存在")
	}
	return nil
}
