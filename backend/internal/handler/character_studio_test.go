package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"yingce/backend/internal/auth"
	"yingce/backend/internal/database"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const characterStudioHTTPToken = "character-studio-http-token"

type characterStudioEnvelope struct {
	Code   int             `json:"code"`
	Msg    string          `json:"msg"`
	Reason string          `json:"reason"`
	Data   json.RawMessage `json:"data"`
}

type characterStudioRecipeView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	RecipeJSON string `json:"recipeJson"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

type characterStudioRoleView struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	CoverResourceID      string `json:"coverResourceId"`
	ImageResourceIDsJSON string `json:"imageResourceIdsJson"`
	RecipeJSON           string `json:"recipeJson"`
	ModelSnapshotJSON    string `json:"modelSnapshotJson"`
	Source               string `json:"source"`
	CreatedAt            string `json:"createdAt"`
	UpdatedAt            string `json:"updatedAt"`
}

func newCharacterStudioHTTPTest(t *testing.T) (*gin.Engine, *service.Service) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := database.MigrateSchema(db); err != nil {
		t.Fatalf("migrate schema: %v", err)
	}
	for _, id := range []string{"cs-http-owner", "cs-http-other"} {
		if err := db.Create(&model.User{ID: id, Username: id, Role: model.UserRoleUser, Status: model.UserStatusActive}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&model.AuthSession{ID: "session-" + id, UserID: id, TokenHash: auth.HashToken(characterStudioHTTPToken), ExpiresAt: time.Now().Add(time.Hour)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := service.New(repository.New(db), t.TempDir())
	router := gin.New()
	RegisterCharacterStudioRoutes(router.Group("/api"), svc)
	return router, svc
}

func doCharacterStudioRequest(t *testing.T, router *gin.Engine, method, path, userID, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if userID != "" {
		req.AddCookie(&http.Cookie{Name: service.SessionCookieName, Value: "session-" + userID + "." + characterStudioHTTPToken})
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	return recorder
}

func decodeCharacterStudioEnvelope(t *testing.T, recorder *httptest.ResponseRecorder, wantStatus int) characterStudioEnvelope {
	t.Helper()
	if recorder.Code != wantStatus {
		t.Fatalf("status = %d, want %d, body = %s", recorder.Code, wantStatus, recorder.Body.String())
	}
	var envelope characterStudioEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope: %v, body = %s", err, recorder.Body.String())
	}
	if wantStatus == http.StatusOK {
		if envelope.Code != 0 || envelope.Msg != "ok" {
			t.Fatalf("success envelope = code %d msg %q body = %s", envelope.Code, envelope.Msg, recorder.Body.String())
		}
	} else if envelope.Code != wantStatus {
		t.Fatalf("failure envelope code = %d, want %d, body = %s", envelope.Code, wantStatus, recorder.Body.String())
	}
	return envelope
}

func decodeCharacterStudioData(t *testing.T, envelope characterStudioEnvelope, field string) json.RawMessage {
	t.Helper()
	var data map[string]json.RawMessage
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		t.Fatalf("decode data: %v, data = %s", err, string(envelope.Data))
	}
	raw, exists := data[field]
	if !exists {
		t.Fatalf("data missing %q: %s", field, string(envelope.Data))
	}
	return raw
}

func decodeCharacterStudioRecipe(t *testing.T, envelope characterStudioEnvelope) characterStudioRecipeView {
	t.Helper()
	var recipe characterStudioRecipeView
	if err := json.Unmarshal(decodeCharacterStudioData(t, envelope, "recipe"), &recipe); err != nil {
		t.Fatalf("decode recipe: %v", err)
	}
	// 不向客户端暴露归属用户字段。
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(decodeCharacterStudioData(t, envelope, "recipe"), &raw); err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{"userId", "user_id", "UserID"} {
		if _, exists := raw[hidden]; exists {
			t.Fatalf("recipe response exposes %q: %s", hidden, string(envelope.Data))
		}
	}
	return recipe
}

func decodeCharacterStudioRole(t *testing.T, envelope characterStudioEnvelope) characterStudioRoleView {
	t.Helper()
	var role characterStudioRoleView
	if err := json.Unmarshal(decodeCharacterStudioData(t, envelope, "role"), &role); err != nil {
		t.Fatalf("decode role: %v", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(decodeCharacterStudioData(t, envelope, "role"), &raw); err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{"userId", "user_id", "UserID"} {
		if _, exists := raw[hidden]; exists {
			t.Fatalf("role response exposes %q: %s", hidden, string(envelope.Data))
		}
	}
	return role
}

func TestCharacterStudioRoutesRegisteredAndProtected(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterCanvasAPI(router.Group("/api"), &service.Service{})
	wanted := map[string]bool{
		"GET /api/character-studio/recipes":        false,
		"POST /api/character-studio/recipes":       false,
		"PATCH /api/character-studio/recipes/:id":  false,
		"DELETE /api/character-studio/recipes/:id": false,
		"GET /api/character-studio/roles":          false,
		"POST /api/character-studio/roles":         false,
		"PATCH /api/character-studio/roles/:id":    false,
		"DELETE /api/character-studio/roles/:id":   false,
	}
	for _, route := range router.Routes() {
		key := route.Method + " " + route.Path
		if _, exists := wanted[key]; exists {
			wanted[key] = true
		}
	}
	for route, found := range wanted {
		if !found {
			t.Errorf("route %s is not registered", route)
		}
	}
	for _, test := range []struct{ method, path string }{
		{http.MethodGet, "/api/character-studio/recipes"},
		{http.MethodPost, "/api/character-studio/recipes"},
		{http.MethodPatch, "/api/character-studio/recipes/some-id"},
		{http.MethodDelete, "/api/character-studio/recipes/some-id"},
		{http.MethodGet, "/api/character-studio/roles"},
		{http.MethodPost, "/api/character-studio/roles"},
		{http.MethodPatch, "/api/character-studio/roles/some-id"},
		{http.MethodDelete, "/api/character-studio/roles/some-id"},
	} {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(test.method, test.path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(recorder, req)
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s anonymous status = %d, body = %s", test.method, test.path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestCharacterStudioRecipesHTTP(t *testing.T) {
	router, _ := newCharacterStudioHTTPTest(t)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		recorder := doCharacterStudioRequest(t, router, method, "/api/character-studio/recipes", "", "")
		envelope := decodeCharacterStudioEnvelope(t, recorder, http.StatusUnauthorized)
		if strings.Contains(string(envelope.Data), "recipe") {
			t.Fatalf("anonymous %s leaked data: %s", method, recorder.Body.String())
		}
	}
	if recorder := doCharacterStudioRequest(t, router, http.MethodGet, "/api/character-studio/recipes", "", ""); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous GET status = %d", recorder.Code)
	}

	recorder := doCharacterStudioRequest(t, router, http.MethodPost, "/api/character-studio/recipes", "cs-http-owner", `{"name":"  黑金晚宴  ","recipeJson":"{\"look\":\"黑金晚宴\"}"}`)
	envelope := decodeCharacterStudioEnvelope(t, recorder, http.StatusOK)
	first := decodeCharacterStudioRecipe(t, envelope)
	if first.ID == "" || len(first.ID) > 36 || first.Name != "黑金晚宴" || first.RecipeJSON != `{"look":"黑金晚宴"}` || first.CreatedAt == "" || first.UpdatedAt == "" {
		t.Fatalf("created recipe = %+v", first)
	}

	recorder = doCharacterStudioRequest(t, router, http.MethodPost, "/api/character-studio/recipes", "cs-http-owner", `{"name":"第二方案","recipeJson":"{\"look\":\"第二方案\"}"}`)
	second := decodeCharacterStudioRecipe(t, decodeCharacterStudioEnvelope(t, recorder, http.StatusOK))
	if second.ID == "" || second.ID == first.ID {
		t.Fatalf("second recipe = %+v", second)
	}

	recorder = doCharacterStudioRequest(t, router, http.MethodGet, "/api/character-studio/recipes", "cs-http-owner", "")
	var list struct {
		Recipes []characterStudioRecipeView `json:"recipes"`
	}
	if err := json.Unmarshal(decodeCharacterStudioData(t, decodeCharacterStudioEnvelope(t, recorder, http.StatusOK), "recipes"), &list.Recipes); err != nil || len(list.Recipes) != 2 {
		t.Fatalf("owner recipes = %+v, %v", list.Recipes, err)
	}
	if list.Recipes[0].ID != second.ID || list.Recipes[1].ID != first.ID {
		t.Fatalf("recipes order = %+v", list.Recipes)
	}
	recorder = doCharacterStudioRequest(t, router, http.MethodGet, "/api/character-studio/recipes", "cs-http-other", "")
	otherEnvelope := decodeCharacterStudioEnvelope(t, recorder, http.StatusOK)
	if raw := string(decodeCharacterStudioData(t, otherEnvelope, "recipes")); raw != "[]" {
		t.Fatalf("other user recipes = %s, want []", raw)
	}

	// 非本人不能更新或删除，返回 404 且不暴露数据。
	recorder = doCharacterStudioRequest(t, router, http.MethodPatch, "/api/character-studio/recipes/"+first.ID, "cs-http-other", `{"name":"被篡改"}`)
	decodeCharacterStudioEnvelope(t, recorder, http.StatusNotFound)
	recorder = doCharacterStudioRequest(t, router, http.MethodDelete, "/api/character-studio/recipes/"+first.ID, "cs-http-other", "")
	decodeCharacterStudioEnvelope(t, recorder, http.StatusNotFound)

	recorder = doCharacterStudioRequest(t, router, http.MethodPatch, "/api/character-studio/recipes/"+first.ID, "cs-http-owner", `{"name":" 更新方案 "}`)
	updated := decodeCharacterStudioRecipe(t, decodeCharacterStudioEnvelope(t, recorder, http.StatusOK))
	if updated.Name != "更新方案" || updated.RecipeJSON != first.RecipeJSON || updated.ID != first.ID || updated.CreatedAt != first.CreatedAt {
		t.Fatalf("updated recipe = %+v, original = %+v", updated, first)
	}
	recorder = doCharacterStudioRequest(t, router, http.MethodPatch, "/api/character-studio/recipes/"+first.ID, "cs-http-owner", `{"recipeJson":"{\"look\":\"新方案\"}"}`)
	updated = decodeCharacterStudioRecipe(t, decodeCharacterStudioEnvelope(t, recorder, http.StatusOK))
	if updated.Name != "更新方案" || updated.RecipeJSON != `{"look":"新方案"}` {
		t.Fatalf("recipe json patch = %+v", updated)
	}

	invalidCreates := []string{
		`{"name":"","recipeJson":"{}"}`,
		`{"name":"   ","recipeJson":"{}"}`,
		`{"name":"` + strings.Repeat("名", 121) + `","recipeJson":"{}"}`,
		`{"name":"方案","recipeJson":""}`,
		`{"name":"方案","recipeJson":"not-json"}`,
		`{"name":"方案","recipeJson":"{}","extra":1}`,
		`not-json`,
		`{"name":"方案","recipeJson":"{}"} {"name":"拼接","recipeJson":"{}"}`,
	}
	for _, body := range invalidCreates {
		recorder = doCharacterStudioRequest(t, router, http.MethodPost, "/api/character-studio/recipes", "cs-http-owner", body)
		decodeCharacterStudioEnvelope(t, recorder, http.StatusBadRequest)
	}
	for _, body := range []string{`{"name":""}`, `{"name":"   "}`, `{"name":"` + strings.Repeat("名", 121) + `"}`, `{"recipeJson":""}`, `{"recipeJson":"not-json"}`, `{"recipeJson":"` + strings.Repeat("x", 262145) + `"}`, `{"unknown":true}`} {
		recorder = doCharacterStudioRequest(t, router, http.MethodPatch, "/api/character-studio/recipes/"+first.ID, "cs-http-owner", body)
		decodeCharacterStudioEnvelope(t, recorder, http.StatusBadRequest)
	}
	recorder = doCharacterStudioRequest(t, router, http.MethodPatch, "/api/character-studio/recipes/missing-recipe", "cs-http-owner", `{"name":"x"}`)
	decodeCharacterStudioEnvelope(t, recorder, http.StatusNotFound)

	recorder = doCharacterStudioRequest(t, router, http.MethodDelete, "/api/character-studio/recipes/"+second.ID, "cs-http-owner", "")
	if envelope := decodeCharacterStudioEnvelope(t, recorder, http.StatusOK); string(decodeCharacterStudioData(t, envelope, "deleted")) != "true" {
		t.Fatalf("delete response = %s", recorder.Body.String())
	}
	recorder = doCharacterStudioRequest(t, router, http.MethodDelete, "/api/character-studio/recipes/"+second.ID, "cs-http-owner", "")
	decodeCharacterStudioEnvelope(t, recorder, http.StatusNotFound)

	recorder = doCharacterStudioRequest(t, router, http.MethodGet, "/api/character-studio/recipes", "cs-http-owner", "")
	if err := json.Unmarshal(decodeCharacterStudioData(t, decodeCharacterStudioEnvelope(t, recorder, http.StatusOK), "recipes"), &list.Recipes); err != nil || len(list.Recipes) != 1 {
		t.Fatalf("recipes after delete = %+v, %v", list.Recipes, err)
	}
	if list.Recipes[0].ID != first.ID || list.Recipes[0].Name != "更新方案" || list.Recipes[0].RecipeJSON != `{"look":"新方案"}` {
		t.Fatalf("surviving recipe = %+v", list.Recipes[0])
	}
}

func TestCharacterStudioRolesHTTP(t *testing.T) {
	router, _ := newCharacterStudioHTTPTest(t)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		recorder := doCharacterStudioRequest(t, router, method, "/api/character-studio/roles", "", "")
		decodeCharacterStudioEnvelope(t, recorder, http.StatusUnauthorized)
	}

	recorder := doCharacterStudioRequest(t, router, http.MethodPost, "/api/character-studio/roles", "cs-http-owner",
		`{"name":" 爵士歌姬 ","coverResourceId":" res-cover ","imageResourceIdsJson":"[\"res-1\",\"res-2\"]","recipeJson":"{\"look\":\"黑金晚宴\"}","modelSnapshotJson":"{\"model\":\"seedream\"}"}`)
	first := decodeCharacterStudioRole(t, decodeCharacterStudioEnvelope(t, recorder, http.StatusOK))
	if first.ID == "" || len(first.ID) > 36 || first.Name != "爵士歌姬" || first.CoverResourceID != "res-cover" || first.ImageResourceIDsJSON != `["res-1","res-2"]` ||
		first.RecipeJSON != `{"look":"黑金晚宴"}` || first.ModelSnapshotJSON != `{"model":"seedream"}` || first.Source != "character-studio" || first.CreatedAt == "" || first.UpdatedAt == "" {
		t.Fatalf("created role = %+v", first)
	}

	recorder = doCharacterStudioRequest(t, router, http.MethodPost, "/api/character-studio/roles", "cs-http-owner", `{"name":"极简角色","imageResourceIdsJson":"[]"}`)
	second := decodeCharacterStudioRole(t, decodeCharacterStudioEnvelope(t, recorder, http.StatusOK))
	if second.ID == "" || second.ID == first.ID || second.CoverResourceID != "" || second.RecipeJSON != "" || second.ModelSnapshotJSON != "" || second.Source != "character-studio" || second.ImageResourceIDsJSON != "[]" {
		t.Fatalf("minimal role = %+v", second)
	}

	recorder = doCharacterStudioRequest(t, router, http.MethodGet, "/api/character-studio/roles", "cs-http-owner", "")
	var list struct {
		Roles []characterStudioRoleView `json:"roles"`
	}
	if err := json.Unmarshal(decodeCharacterStudioData(t, decodeCharacterStudioEnvelope(t, recorder, http.StatusOK), "roles"), &list.Roles); err != nil || len(list.Roles) != 2 {
		t.Fatalf("owner roles = %+v, %v", list.Roles, err)
	}
	if list.Roles[0].ID != second.ID || list.Roles[1].ID != first.ID {
		t.Fatalf("roles order = %+v", list.Roles)
	}
	recorder = doCharacterStudioRequest(t, router, http.MethodGet, "/api/character-studio/roles", "cs-http-other", "")
	if raw := string(decodeCharacterStudioData(t, decodeCharacterStudioEnvelope(t, recorder, http.StatusOK), "roles")); raw != "[]" {
		t.Fatalf("other user roles = %s, want []", raw)
	}

	recorder = doCharacterStudioRequest(t, router, http.MethodPatch, "/api/character-studio/roles/"+first.ID, "cs-http-other", `{"name":"被篡改"}`)
	decodeCharacterStudioEnvelope(t, recorder, http.StatusNotFound)
	recorder = doCharacterStudioRequest(t, router, http.MethodDelete, "/api/character-studio/roles/"+first.ID, "cs-http-other", "")
	decodeCharacterStudioEnvelope(t, recorder, http.StatusNotFound)
	recorder = doCharacterStudioRequest(t, router, http.MethodPatch, "/api/character-studio/roles/missing-role", "cs-http-owner", `{"name":"x"}`)
	decodeCharacterStudioEnvelope(t, recorder, http.StatusNotFound)

	recorder = doCharacterStudioRequest(t, router, http.MethodPatch, "/api/character-studio/roles/"+first.ID, "cs-http-owner",
		`{"name":" 暗夜歌姬 ","coverResourceId":" res-cover-2 ","imageResourceIdsJson":"[\"res-3\"]","recipeJson":"{\"look\":\"暗夜\"}","modelSnapshotJson":"{\"model\":\"seedream-2\"}"}`)
	updated := decodeCharacterStudioRole(t, decodeCharacterStudioEnvelope(t, recorder, http.StatusOK))
	if updated.ID != first.ID || updated.Name != "暗夜歌姬" || updated.CoverResourceID != "res-cover-2" || updated.ImageResourceIDsJSON != `["res-3"]` ||
		updated.RecipeJSON != `{"look":"暗夜"}` || updated.ModelSnapshotJSON != `{"model":"seedream-2"}` || updated.Source != "character-studio" || updated.CreatedAt != first.CreatedAt {
		t.Fatalf("updated role = %+v", updated)
	}

	recorder = doCharacterStudioRequest(t, router, http.MethodPatch, "/api/character-studio/roles/"+first.ID, "cs-http-owner",
		`{"coverResourceId":"","imageResourceIdsJson":"[]","recipeJson":"","modelSnapshotJson":""}`)
	cleared := decodeCharacterStudioRole(t, decodeCharacterStudioEnvelope(t, recorder, http.StatusOK))
	if cleared.Name != "暗夜歌姬" || cleared.CoverResourceID != "" || cleared.ImageResourceIDsJSON != "[]" || cleared.RecipeJSON != "" || cleared.ModelSnapshotJSON != "" || cleared.Source != "character-studio" {
		t.Fatalf("cleared role = %+v", cleared)
	}
	recorder = doCharacterStudioRequest(t, router, http.MethodPatch, "/api/character-studio/roles/"+first.ID, "cs-http-owner", `{}`)
	unchanged := decodeCharacterStudioRole(t, decodeCharacterStudioEnvelope(t, recorder, http.StatusOK))
	if unchanged.Name != "暗夜歌姬" || unchanged.ImageResourceIDsJSON != "[]" {
		t.Fatalf("no-op role patch = %+v", unchanged)
	}

	invalidRoleCreates := []string{
		`{"name":"","imageResourceIdsJson":"[]"}`,
		`{"name":"   ","imageResourceIdsJson":"[]"}`,
		`{"name":"` + strings.Repeat("名", 121) + `","imageResourceIdsJson":"[]"}`,
		`{"name":"角色"}`,
		`{"name":"角色","imageResourceIdsJson":""}`,
		`{"name":"角色","imageResourceIdsJson":"null"}`,
		`{"name":"角色","imageResourceIdsJson":"{}"}`,
		`{"name":"角色","imageResourceIdsJson":"[\"res-1\",1]"}`,
		`{"name":"角色","imageResourceIdsJson":"[\"res-1\",null]"}`,
		`{"name":"角色","imageResourceIdsJson":"not-json"}`,
		`{"name":"角色","imageResourceIdsJson":"[" + strings.Repeat("\"a\",", 65) + "\"a\"]"}`,
		`{"name":"角色","imageResourceIdsJson":"[]","coverResourceId":"` + strings.Repeat("r", 65) + `"}`,
		`{"name":"角色","imageResourceIdsJson":"[]","recipeJson":"not-json"}`,
		`{"name":"角色","imageResourceIdsJson":"[]","modelSnapshotJson":"not-json"}`,
		`{"name":"角色","imageResourceIdsJson":"[]","source":"other"}`,
		`{"name":"角色","imageResourceIdsJson":"[]","extra":1}`,
	}
	for _, body := range invalidRoleCreates {
		recorder = doCharacterStudioRequest(t, router, http.MethodPost, "/api/character-studio/roles", "cs-http-owner", body)
		decodeCharacterStudioEnvelope(t, recorder, http.StatusBadRequest)
	}
	invalidRolePatches := []string{
		`{"name":""}`,
		`{"name":"` + strings.Repeat("名", 121) + `"}`,
		`{"coverResourceId":"` + strings.Repeat("r", 65) + `"}`,
		`{"imageResourceIdsJson":""}`,
		`{"imageResourceIdsJson":"null"}`,
		`{"imageResourceIdsJson":"[\"res-1\",1]"}`,
		`{"recipeJson":"not-json"}`,
		`{"modelSnapshotJson":"not-json"}`,
		`{"source":"other"}`,
		`{"unknown":true}`,
	}
	for _, body := range invalidRolePatches {
		recorder = doCharacterStudioRequest(t, router, http.MethodPatch, "/api/character-studio/roles/"+first.ID, "cs-http-owner", body)
		decodeCharacterStudioEnvelope(t, recorder, http.StatusBadRequest)
	}

	recorder = doCharacterStudioRequest(t, router, http.MethodDelete, "/api/character-studio/roles/"+second.ID, "cs-http-owner", "")
	if envelope := decodeCharacterStudioEnvelope(t, recorder, http.StatusOK); string(decodeCharacterStudioData(t, envelope, "deleted")) != "true" {
		t.Fatalf("delete role response = %s", recorder.Body.String())
	}
	recorder = doCharacterStudioRequest(t, router, http.MethodDelete, "/api/character-studio/roles/"+second.ID, "cs-http-owner", "")
	decodeCharacterStudioEnvelope(t, recorder, http.StatusNotFound)

	recorder = doCharacterStudioRequest(t, router, http.MethodGet, "/api/character-studio/roles", "cs-http-owner", "")
	if err := json.Unmarshal(decodeCharacterStudioData(t, decodeCharacterStudioEnvelope(t, recorder, http.StatusOK), "roles"), &list.Roles); err != nil || len(list.Roles) != 1 {
		t.Fatalf("roles after delete = %+v, %v", list.Roles, err)
	}
	if list.Roles[0].ID != first.ID || list.Roles[0].Name != "暗夜歌姬" || list.Roles[0].Source != "character-studio" {
		t.Fatalf("surviving role = %+v", list.Roles[0])
	}
}
