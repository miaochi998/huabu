package model

import "time"

// CharacterStudioRecipe 是「人物角色创作」页面保存的方案（Recipes），按用户隔离。
type CharacterStudioRecipe struct {
	ID         string    `json:"id" gorm:"primaryKey;size:36"`
	UserID     string    `json:"-" gorm:"size:36;not null;index"`
	Name       string    `json:"name" gorm:"size:120;not null"`
	RecipeJSON string    `json:"recipeJson" gorm:"column:recipe_json;type:text;not null"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

func (CharacterStudioRecipe) TableName() string { return "character_studio_recipes" }

// CharacterRole 是「人物角色创作」页面保存的人物角色资产，按用户隔离。
// ImageResourceIDsJSON 存资源 ID 的 JSON 字符串数组；CoverResourceID 指向封面图资源。
type CharacterRole struct {
	ID                   string    `json:"id" gorm:"primaryKey;size:36"`
	UserID               string    `json:"-" gorm:"size:36;not null;index"`
	Name                 string    `json:"name" gorm:"size:120;not null"`
	CoverResourceID      string    `json:"coverResourceId" gorm:"column:cover_resource_id;size:64"`
	ImageResourceIDsJSON string    `json:"imageResourceIdsJson" gorm:"column:image_resource_ids_json;type:text"`
	RecipeJSON           string    `json:"recipeJson" gorm:"column:recipe_json;type:text"`
	ModelSnapshotJSON    string    `json:"modelSnapshotJson" gorm:"column:model_snapshot_json;type:text"`
	Source               string    `json:"source" gorm:"size:32;not null;default:character-studio"`
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

func (CharacterRole) TableName() string { return "character_roles" }
