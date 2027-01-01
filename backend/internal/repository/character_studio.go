package repository

import (
	"yingce/backend/internal/model"

	"gorm.io/gorm"
)

// CharacterStudioRecipes 返回当前用户自己的方案，最近更新的在前。
func (r *Repository) CharacterStudioRecipes(userID string) ([]model.CharacterStudioRecipe, error) {
	recipes := make([]model.CharacterStudioRecipe, 0)
	err := r.db.Where("user_id = ?", userID).Order("updated_at desc, created_at desc, id desc").Find(&recipes).Error
	return recipes, err
}

// CharacterStudioRecipe 按 ID 与归属用户读取方案；不存在或不属于该用户时返回 gorm.ErrRecordNotFound。
func (r *Repository) CharacterStudioRecipe(userID, id string) (*model.CharacterStudioRecipe, error) {
	var recipe model.CharacterStudioRecipe
	if err := r.db.Where("id = ? AND user_id = ?", id, userID).First(&recipe).Error; err != nil {
		return nil, err
	}
	return &recipe, nil
}

func (r *Repository) CreateCharacterStudioRecipe(recipe *model.CharacterStudioRecipe) error {
	return r.db.Create(recipe).Error
}

// UpdateCharacterStudioRecipe 只更新给定的列，并限定在归属用户名下；未命中记录返回 gorm.ErrRecordNotFound。
func (r *Repository) UpdateCharacterStudioRecipe(userID, id string, fields map[string]any) (*model.CharacterStudioRecipe, error) {
	result := r.db.Model(&model.CharacterStudioRecipe{}).Where("id = ? AND user_id = ?", id, userID).Updates(fields)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return r.CharacterStudioRecipe(userID, id)
}

// DeleteCharacterStudioRecipe 只删除归属用户自己的方案；返回是否删除了记录。
func (r *Repository) DeleteCharacterStudioRecipe(userID, id string) (bool, error) {
	result := r.db.Where("id = ? AND user_id = ?", id, userID).Delete(&model.CharacterStudioRecipe{})
	return result.RowsAffected > 0, result.Error
}

// CharacterStudioRoles 返回当前用户自己的人物角色资产，最近更新的在前。
func (r *Repository) CharacterStudioRoles(userID string) ([]model.CharacterRole, error) {
	roles := make([]model.CharacterRole, 0)
	err := r.db.Where("user_id = ?", userID).Order("updated_at desc, created_at desc, id desc").Find(&roles).Error
	return roles, err
}

// CharacterStudioRole 按 ID 与归属用户读取角色；不存在或不属于该用户时返回 gorm.ErrRecordNotFound。
func (r *Repository) CharacterStudioRole(userID, id string) (*model.CharacterRole, error) {
	var role model.CharacterRole
	if err := r.db.Where("id = ? AND user_id = ?", id, userID).First(&role).Error; err != nil {
		return nil, err
	}
	return &role, nil
}

func (r *Repository) CreateCharacterStudioRole(role *model.CharacterRole) error {
	return r.db.Create(role).Error
}

// UpdateCharacterStudioRole 只更新给定的列，并限定在归属用户名下；未命中记录返回 gorm.ErrRecordNotFound。
func (r *Repository) UpdateCharacterStudioRole(userID, id string, fields map[string]any) (*model.CharacterRole, error) {
	result := r.db.Model(&model.CharacterRole{}).Where("id = ? AND user_id = ?", id, userID).Updates(fields)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return r.CharacterStudioRole(userID, id)
}

// DeleteCharacterStudioRole 只删除归属用户自己的角色；返回是否删除了记录。
func (r *Repository) DeleteCharacterStudioRole(userID, id string) (bool, error) {
	result := r.db.Where("id = ? AND user_id = ?", id, userID).Delete(&model.CharacterRole{})
	return result.RowsAffected > 0, result.Error
}
