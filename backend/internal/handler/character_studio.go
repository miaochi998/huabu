package handler

import (
	"yingce/backend/internal/model"

	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
)

// 请求体上限给 JSON 字符串转义留出余量；业务字段本身的字节上限由 service 校验。
const (
	characterStudioRecipeBodyLimit = 2 << 20
	characterStudioRoleBodyLimit   = 4 << 20
)

type characterStudioRecipeRequest struct {
	Name       string `json:"name"`
	RecipeJSON string `json:"recipeJson"`
}

type characterStudioRecipePatchRequest struct {
	Name       *string `json:"name"`
	RecipeJSON *string `json:"recipeJson"`
}

type characterStudioRoleRequest struct {
	Name                 string `json:"name"`
	CoverResourceID      string `json:"coverResourceId"`
	ImageResourceIDsJSON string `json:"imageResourceIdsJson"`
	RecipeJSON           string `json:"recipeJson"`
	ModelSnapshotJSON    string `json:"modelSnapshotJson"`
}

type characterStudioRolePatchRequest struct {
	Name                 *string `json:"name"`
	CoverResourceID      *string `json:"coverResourceId"`
	ImageResourceIDsJSON *string `json:"imageResourceIdsJson"`
	RecipeJSON           *string `json:"recipeJson"`
	ModelSnapshotJSON    *string `json:"modelSnapshotJson"`
}

// RegisterCharacterStudioRoutes 注册「人物角色创作」的方案与人物角色资产持久化接口；所有端点仅限登录用户读写自己的数据。
func RegisterCharacterStudioRoutes(r *gin.RouterGroup, svc *service.Service) {
	r.GET("/character-studio/recipes", withUser(svc, func(c *gin.Context, user *model.User) {
		recipes, err := svc.CharacterStudioRecipes(user)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"recipes": recipes})
	}))
	r.POST("/character-studio/recipes", withUser(svc, func(c *gin.Context, user *model.User) {
		var req characterStudioRecipeRequest
		if err := decodeStrictJSON(c, &req, characterStudioRecipeBodyLimit); err != nil {
			failBind(c, err)
			return
		}
		recipe, err := svc.CreateCharacterStudioRecipe(user, req.Name, req.RecipeJSON)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"recipe": recipe})
	}))
	r.PATCH("/character-studio/recipes/:id", withUser(svc, func(c *gin.Context, user *model.User) {
		var req characterStudioRecipePatchRequest
		if err := decodeStrictJSON(c, &req, characterStudioRecipeBodyLimit); err != nil {
			failBind(c, err)
			return
		}
		recipe, err := svc.UpdateCharacterStudioRecipe(user, c.Param("id"), req.Name, req.RecipeJSON)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"recipe": recipe})
	}))
	r.DELETE("/character-studio/recipes/:id", withUser(svc, func(c *gin.Context, user *model.User) {
		if err := svc.DeleteCharacterStudioRecipe(user, c.Param("id")); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"deleted": true})
	}))

	r.GET("/character-studio/roles", withUser(svc, func(c *gin.Context, user *model.User) {
		roles, err := svc.CharacterStudioRoles(user)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"roles": roles})
	}))
	r.POST("/character-studio/roles", withUser(svc, func(c *gin.Context, user *model.User) {
		var req characterStudioRoleRequest
		if err := decodeStrictJSON(c, &req, characterStudioRoleBodyLimit); err != nil {
			failBind(c, err)
			return
		}
		role, err := svc.CreateCharacterStudioRole(user, req.Name, req.CoverResourceID, req.ImageResourceIDsJSON, req.RecipeJSON, req.ModelSnapshotJSON)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"role": role})
	}))
	r.PATCH("/character-studio/roles/:id", withUser(svc, func(c *gin.Context, user *model.User) {
		var req characterStudioRolePatchRequest
		if err := decodeStrictJSON(c, &req, characterStudioRoleBodyLimit); err != nil {
			failBind(c, err)
			return
		}
		role, err := svc.UpdateCharacterStudioRole(user, c.Param("id"), req.Name, req.CoverResourceID, req.ImageResourceIDsJSON, req.RecipeJSON, req.ModelSnapshotJSON)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"role": role})
	}))
	r.DELETE("/character-studio/roles/:id", withUser(svc, func(c *gin.Context, user *model.User) {
		if err := svc.DeleteCharacterStudioRole(user, c.Param("id")); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"deleted": true})
	}))
}
