package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newCharacterStudioTestService(t *testing.T) (*Service, *model.User, *model.User) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+newID()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.CharacterStudioRecipe{}, &model.CharacterRole{}); err != nil {
		t.Fatal(err)
	}
	owner := &model.User{ID: "character-studio-owner", Username: "character-studio-owner", Role: model.UserRoleUser, Status: model.UserStatusActive}
	other := &model.User{ID: "character-studio-other", Username: "character-studio-other", Role: model.UserRoleUser, Status: model.UserStatusActive}
	return &Service{repo: repository.New(db)}, owner, other
}

func requireCharacterStudioStatus(t *testing.T, err error, status int) {
	t.Helper()
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Status != status {
		t.Fatalf("error = %v, want app error status %d", err, status)
	}
}

func stringPointer(value string) *string { return &value }

func TestCharacterStudioRecipesCRUDAndOwnership(t *testing.T) {
	svc, owner, other := newCharacterStudioTestService(t)

	empty, err := svc.CharacterStudioRecipes(owner)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty recipes = %#v, %v", empty, err)
	}

	first, err := svc.CreateCharacterStudioRecipe(owner, "  黑金晚宴  ", `{"look":"黑金晚宴"}`)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == "" || len(first.ID) > 36 || first.UserID != owner.ID || first.Name != "黑金晚宴" || first.RecipeJSON != `{"look":"黑金晚宴"}` || first.CreatedAt.IsZero() || first.UpdatedAt.IsZero() {
		t.Fatalf("created recipe = %+v", first)
	}
	time.Sleep(2 * time.Millisecond)
	second, err := svc.CreateCharacterStudioRecipe(owner, "第二方案", `{"look":"第二方案"}`)
	if err != nil {
		t.Fatal(err)
	}

	recipes, err := svc.CharacterStudioRecipes(owner)
	if err != nil || len(recipes) != 2 {
		t.Fatalf("owner recipes = %#v, %v", recipes, err)
	}
	if recipes[0].ID != second.ID || recipes[1].ID != first.ID {
		t.Fatalf("recipes not ordered by updatedAt desc: %+v", recipes)
	}
	otherRecipes, err := svc.CharacterStudioRecipes(other)
	if err != nil || otherRecipes == nil || len(otherRecipes) != 0 {
		t.Fatalf("other recipes = %#v, %v", otherRecipes, err)
	}

	time.Sleep(2 * time.Millisecond)
	updated, err := svc.UpdateCharacterStudioRecipe(owner, first.ID, stringPointer("  更新方案  "), nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "更新方案" || updated.RecipeJSON != first.RecipeJSON || !updated.UpdatedAt.After(first.UpdatedAt) {
		t.Fatalf("updated recipe = %+v", updated)
	}
	recipes, err = svc.CharacterStudioRecipes(owner)
	if err != nil || len(recipes) != 2 || recipes[0].ID != first.ID {
		t.Fatalf("recipes after update = %#v, %v", recipes, err)
	}

	updated, err = svc.UpdateCharacterStudioRecipe(owner, first.ID, nil, stringPointer(`{"look":"新方案"}`))
	if err != nil || updated.Name != "更新方案" || updated.RecipeJSON != `{"look":"新方案"}` {
		t.Fatalf("recipe json update = %+v, %v", updated, err)
	}
	unchanged, err := svc.UpdateCharacterStudioRecipe(owner, first.ID, nil, nil)
	if err != nil || unchanged.ID != first.ID || unchanged.Name != "更新方案" || unchanged.RecipeJSON != `{"look":"新方案"}` {
		t.Fatalf("no-op recipe update = %+v, %v", unchanged, err)
	}

	// 用户隔离：他人不能更新或删除，且拿不到 404 之外的信息。
	_, err = svc.UpdateCharacterStudioRecipe(other, first.ID, stringPointer("被篡改"), nil)
	requireCharacterStudioStatus(t, err, 404)
	requireCharacterStudioStatus(t, svc.DeleteCharacterStudioRecipe(other, first.ID), 404)
	_, err = svc.UpdateCharacterStudioRecipe(owner, "missing-recipe", stringPointer("x"), nil)
	requireCharacterStudioStatus(t, err, 404)
	requireCharacterStudioStatus(t, svc.DeleteCharacterStudioRecipe(owner, "missing-recipe"), 404)
	_, err = svc.UpdateCharacterStudioRecipe(owner, "  ", stringPointer("x"), nil)
	requireCharacterStudioStatus(t, err, 404)

	if err := svc.DeleteCharacterStudioRecipe(owner, second.ID); err != nil {
		t.Fatal(err)
	}
	requireCharacterStudioStatus(t, svc.DeleteCharacterStudioRecipe(owner, second.ID), 404)
	recipes, err = svc.CharacterStudioRecipes(owner)
	if err != nil || len(recipes) != 1 || recipes[0].ID != first.ID || recipes[0].Name != "更新方案" || recipes[0].RecipeJSON != `{"look":"新方案"}` {
		t.Fatalf("recipes after delete = %#v, %v", recipes, err)
	}
}

func TestCharacterStudioRecipeValidation(t *testing.T) {
	svc, owner, _ := newCharacterStudioTestService(t)

	for _, test := range []struct {
		name       string
		recipeJSON string
	}{
		{"", `{"look":"x"}`},
		{"   ", `{"look":"x"}`},
		{strings.Repeat("名", 121), `{"look":"x"}`},
		{"方案", ""},
		{"方案", "not-json"},
		{"方案", `{"look":`},
		{"方案", `{"a":"` + strings.Repeat("x", 262144) + `"}`},
	} {
		if _, err := svc.CreateCharacterStudioRecipe(owner, test.name, test.recipeJSON); err == nil {
			t.Fatalf("create recipe name=%q recipeBytes=%d should fail", test.name, len(test.recipeJSON))
		} else {
			requireCharacterStudioStatus(t, err, 400)
		}
	}
	recipes, err := svc.CharacterStudioRecipes(owner)
	if err != nil || len(recipes) != 0 {
		t.Fatalf("invalid creates must not persist: %#v, %v", recipes, err)
	}

	// 边界：名称正好 120 字符、recipeJson 正好 262144 字节都允许。
	maxName := strings.Repeat("名", 120)
	maxRecipe := `{"a":"` + strings.Repeat("x", 262144-8) + `"}`
	if len(maxRecipe) != 262144 {
		t.Fatalf("test fixture recipe length = %d", len(maxRecipe))
	}
	created, err := svc.CreateCharacterStudioRecipe(owner, maxName, maxRecipe)
	if err != nil {
		t.Fatalf("boundary create: %v", err)
	}
	if created.Name != maxName || len(created.RecipeJSON) != 262144 {
		t.Fatalf("boundary recipe = nameRunes %d recipeBytes %d", len([]rune(created.Name)), len(created.RecipeJSON))
	}
	if _, err := svc.CreateCharacterStudioRecipe(owner, "方案", maxRecipe+" "); err == nil {
		t.Fatal("recipeJson over 262144 bytes should fail")
	} else {
		requireCharacterStudioStatus(t, err, 400)
	}

	// 更新时同样校验：非法名称、非法 JSON、空 JSON 均拒绝且不改动原记录。
	for _, test := range []struct {
		name       *string
		recipeJSON *string
	}{
		{stringPointer("   "), nil},
		{stringPointer(strings.Repeat("名", 121)), nil},
		{nil, stringPointer("")},
		{nil, stringPointer("not-json")},
		{nil, stringPointer(maxRecipe + " ")},
	} {
		_, err := svc.UpdateCharacterStudioRecipe(owner, created.ID, test.name, test.recipeJSON)
		requireCharacterStudioStatus(t, err, 400)
	}
	recipes, err = svc.CharacterStudioRecipes(owner)
	if err != nil || len(recipes) != 1 || recipes[0].Name != maxName || recipes[0].RecipeJSON != maxRecipe {
		t.Fatalf("rejected updates must not persist: %#v, %v", recipes, err)
	}
}

func TestCharacterStudioRolesCRUDAndOwnership(t *testing.T) {
	if CharacterStudioSource != "character-studio" {
		t.Fatalf("CharacterStudioSource = %q", CharacterStudioSource)
	}
	svc, owner, other := newCharacterStudioTestService(t)

	empty, err := svc.CharacterStudioRoles(owner)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty roles = %#v, %v", empty, err)
	}

	first, err := svc.CreateCharacterStudioRole(owner, "  爵士歌姬  ", "  res-cover  ", `["res-1","res-2"]`, `{"look":"黑金晚宴"}`, `{"model":"seedream"}`)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == "" || len(first.ID) > 36 || first.UserID != owner.ID || first.Name != "爵士歌姬" || first.CoverResourceID != "res-cover" ||
		first.ImageResourceIDsJSON != `["res-1","res-2"]` || first.RecipeJSON != `{"look":"黑金晚宴"}` || first.ModelSnapshotJSON != `{"model":"seedream"}` ||
		first.Source != CharacterStudioSource || first.CreatedAt.IsZero() || first.UpdatedAt.IsZero() {
		t.Fatalf("created role = %+v", first)
	}
	time.Sleep(2 * time.Millisecond)
	second, err := svc.CreateCharacterStudioRole(owner, "极简角色", "", `[]`, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if second.CoverResourceID != "" || second.RecipeJSON != "" || second.ModelSnapshotJSON != "" || second.ImageResourceIDsJSON != `[]` || second.Source != "character-studio" {
		t.Fatalf("minimal role = %+v", second)
	}

	roles, err := svc.CharacterStudioRoles(owner)
	if err != nil || len(roles) != 2 || roles[0].ID != second.ID || roles[1].ID != first.ID {
		t.Fatalf("owner roles = %#v, %v", roles, err)
	}
	otherRoles, err := svc.CharacterStudioRoles(other)
	if err != nil || otherRoles == nil || len(otherRoles) != 0 {
		t.Fatalf("other roles = %#v, %v", otherRoles, err)
	}

	time.Sleep(2 * time.Millisecond)
	updated, err := svc.UpdateCharacterStudioRole(owner, first.ID,
		stringPointer(" 暗夜歌姬 "), stringPointer(" res-cover-2 "), stringPointer(`["res-3"]`), stringPointer(`{"look":"暗夜"}`), stringPointer(`{"model":"seedream-2"}`))
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "暗夜歌姬" || updated.CoverResourceID != "res-cover-2" || updated.ImageResourceIDsJSON != `["res-3"]` ||
		updated.RecipeJSON != `{"look":"暗夜"}` || updated.ModelSnapshotJSON != `{"model":"seedream-2"}` || updated.Source != "character-studio" || !updated.UpdatedAt.After(first.UpdatedAt) {
		t.Fatalf("updated role = %+v", updated)
	}
	roles, err = svc.CharacterStudioRoles(owner)
	if err != nil || len(roles) != 2 || roles[0].ID != first.ID {
		t.Fatalf("roles after update = %#v, %v", roles, err)
	}

	// 可选字段传空串表示清空；imageResourceIdsJson 传 [] 表示清空图片列表。
	cleared, err := svc.UpdateCharacterStudioRole(owner, first.ID, nil, stringPointer(""), stringPointer(`[]`), stringPointer(""), stringPointer(""))
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Name != "暗夜歌姬" || cleared.CoverResourceID != "" || cleared.ImageResourceIDsJSON != `[]` || cleared.RecipeJSON != "" || cleared.ModelSnapshotJSON != "" || cleared.Source != "character-studio" {
		t.Fatalf("cleared role = %+v", cleared)
	}
	unchanged, err := svc.UpdateCharacterStudioRole(owner, first.ID, nil, nil, nil, nil, nil)
	if err != nil || unchanged.ID != first.ID || unchanged.Name != "暗夜歌姬" || unchanged.ImageResourceIDsJSON != `[]` {
		t.Fatalf("no-op role update = %+v, %v", unchanged, err)
	}

	// 用户隔离：他人不能更新或删除。
	_, err = svc.UpdateCharacterStudioRole(other, first.ID, stringPointer("被篡改"), nil, nil, nil, nil)
	requireCharacterStudioStatus(t, err, 404)
	requireCharacterStudioStatus(t, svc.DeleteCharacterStudioRole(other, first.ID), 404)
	_, err = svc.UpdateCharacterStudioRole(owner, "missing-role", stringPointer("x"), nil, nil, nil, nil)
	requireCharacterStudioStatus(t, err, 404)
	requireCharacterStudioStatus(t, svc.DeleteCharacterStudioRole(owner, "missing-role"), 404)
	_, err = svc.UpdateCharacterStudioRole(owner, "  ", stringPointer("x"), nil, nil, nil, nil)
	requireCharacterStudioStatus(t, err, 404)

	if err := svc.DeleteCharacterStudioRole(owner, second.ID); err != nil {
		t.Fatal(err)
	}
	requireCharacterStudioStatus(t, svc.DeleteCharacterStudioRole(owner, second.ID), 404)
	roles, err = svc.CharacterStudioRoles(owner)
	if err != nil || len(roles) != 1 || roles[0].ID != first.ID || roles[0].CoverResourceID != "" || roles[0].ImageResourceIDsJSON != `[]` {
		t.Fatalf("roles after delete = %#v, %v", roles, err)
	}
}

func TestCharacterStudioRoleValidation(t *testing.T) {
	svc, owner, _ := newCharacterStudioTestService(t)

	sixtyFourIDs := make([]string, 64)
	for index := range sixtyFourIDs {
		sixtyFourIDs[index] = `"` + strings.Repeat("a", 64) + `"`
	}
	validImageList := "[" + strings.Join(sixtyFourIDs, ",") + "]"

	invalidImageLists := []string{
		"",
		"   ",
		"null",
		"{}",
		`"res-1"`,
		"not-json",
		`["res-1",]`,
		`["res-1",1]`,
		`["res-1",null]`,
		`[["res-1"]]`,
		`[{"id":"res-1"}]`,
		`["` + strings.Repeat("a", 65) + `"]`,
		"[" + strings.Repeat(`"a",`, 64) + `"a"]`,
		`["` + strings.Repeat("a", CharacterStudioMaxImageIDsBytes) + `"]`,
	}
	for _, imageResourceIDsJSON := range invalidImageLists {
		if _, err := svc.CreateCharacterStudioRole(owner, "角色", "", imageResourceIDsJSON, "", ""); err == nil {
			t.Fatalf("imageResourceIdsJson len=%d should fail", len(imageResourceIDsJSON))
		} else {
			requireCharacterStudioStatus(t, err, 400)
		}
	}

	invalidCreate := []struct {
		name, cover, images, recipe, snapshot string
	}{
		{"", "", validImageList, "", ""},
		{"   ", "", validImageList, "", ""},
		{strings.Repeat("名", 121), "", validImageList, "", ""},
		{"角色", strings.Repeat("r", 65), validImageList, "", ""},
		{"角色", "", validImageList, "not-json", ""},
		{"角色", "", validImageList, `{"a":"` + strings.Repeat("x", 262144) + `"}`, ""},
		{"角色", "", validImageList, "", "not-json"},
		{"角色", "", validImageList, "", `{"a":"` + strings.Repeat("x", 262144) + `"}`},
	}
	for _, test := range invalidCreate {
		if _, err := svc.CreateCharacterStudioRole(owner, test.name, test.cover, test.images, test.recipe, test.snapshot); err == nil {
			t.Fatalf("invalid role create should fail: nameRunes=%d cover=%d recipe=%d snapshot=%d", len([]rune(test.name)), len(test.cover), len(test.recipe), len(test.snapshot))
		} else {
			requireCharacterStudioStatus(t, err, 400)
		}
	}
	roles, err := svc.CharacterStudioRoles(owner)
	if err != nil || len(roles) != 0 {
		t.Fatalf("invalid creates must not persist: %#v, %v", roles, err)
	}

	// 边界：64 项、每项 64 字符的 JSON 字符串数组允许。
	created, err := svc.CreateCharacterStudioRole(owner, strings.Repeat("名", 120), strings.Repeat("c", 64), validImageList, `{}`, `null`)
	if err != nil {
		t.Fatalf("boundary role create: %v", err)
	}
	if created.CoverResourceID != strings.Repeat("c", 64) || created.ImageResourceIDsJSON != validImageList || created.RecipeJSON != `{}` || created.ModelSnapshotJSON != `null` {
		t.Fatalf("boundary role = %+v", created)
	}

	// 更新时同样校验，失败不改动原记录。
	invalidPatches := []struct {
		name, cover, images, recipe, snapshot *string
	}{
		{stringPointer("   "), nil, nil, nil, nil},
		{stringPointer(strings.Repeat("名", 121)), nil, nil, nil, nil},
		{nil, stringPointer(strings.Repeat("r", 65)), nil, nil, nil},
		{nil, nil, stringPointer(""), nil, nil},
		{nil, nil, stringPointer("null"), nil, nil},
		{nil, nil, stringPointer(`["res-1",1]`), nil, nil},
		{nil, nil, nil, stringPointer("not-json"), nil},
		{nil, nil, nil, nil, stringPointer("not-json")},
		{nil, nil, nil, nil, stringPointer(`{"a":"` + strings.Repeat("x", 262144) + `"}`)},
	}
	for _, patch := range invalidPatches {
		_, err := svc.UpdateCharacterStudioRole(owner, created.ID, patch.name, patch.cover, patch.images, patch.recipe, patch.snapshot)
		requireCharacterStudioStatus(t, err, 400)
	}
	roles, err = svc.CharacterStudioRoles(owner)
	if err != nil || len(roles) != 1 || roles[0].Name != strings.Repeat("名", 120) || roles[0].ImageResourceIDsJSON != validImageList || roles[0].RecipeJSON != `{}` || roles[0].ModelSnapshotJSON != `null` {
		t.Fatalf("rejected role updates must not persist: %#v, %v", roles, err)
	}
}
