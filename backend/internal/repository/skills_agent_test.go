package repository

import (
	"testing"

	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newSkillAgentTestRepository(t *testing.T) *Repository {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+kernel.NewID()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.User{}, &model.Skill{}, &model.UserSkillState{}); err != nil {
		t.Fatal(err)
	}
	for _, user := range []model.User{
		{ID: "admin-owner", Username: "admin-owner", Role: model.UserRoleAdmin, Status: model.UserStatusActive},
		{ID: "author-owner", Username: "author-owner", Role: model.UserRoleUser, Status: model.UserStatusActive},
		{ID: "member", Username: "member", Role: model.UserRoleUser, Status: model.UserStatusActive},
	} {
		if err := db.Create(&user).Error; err != nil {
			t.Fatal(err)
		}
	}
	skills := []model.Skill{
		{ID: "admin-public", OwnerID: "admin-owner", Name: "管理员公开启用", Status: model.SkillStatusEnabled, IsPrivate: false, CurrentVersionID: "v-admin-public", Tag: "creative"},
		{ID: "admin-public-retired", OwnerID: "admin-owner", Name: "管理员公开停用", Status: model.SkillStatusRetired, IsPrivate: false, CurrentVersionID: "v-admin-retired"},
		{ID: "admin-public-disabled", OwnerID: "admin-owner", Name: "管理员公开禁用", Status: model.SkillStatusDisabled, IsPrivate: false, CurrentVersionID: "v-admin-disabled"},
		{ID: "admin-private", OwnerID: "admin-owner", Name: "管理员私有", Status: model.SkillStatusEnabled, IsPrivate: true, CurrentVersionID: "v-admin-private"},
		{ID: "author-public", OwnerID: "author-owner", Name: "普通用户公开", Status: model.SkillStatusEnabled, IsPrivate: false, CurrentVersionID: "v-author-public"},
		{ID: "member-private", OwnerID: "member", Name: "成员自建私有", Status: model.SkillStatusEnabled, IsPrivate: true, CurrentVersionID: "v-member-private"},
		{ID: "added-public", OwnerID: "author-owner", Name: "成员手动加入公开", Status: model.SkillStatusEnabled, IsPrivate: false, CurrentVersionID: "v-added-public"},
		{ID: "added-private", OwnerID: "admin-owner", Name: "成员态异常私有", Status: model.SkillStatusEnabled, IsPrivate: true, CurrentVersionID: "v-added-private"},
		{ID: "admin-manual", OwnerID: "admin-owner", Name: "成员手动模式", Status: model.SkillStatusEnabled, IsPrivate: false, CurrentVersionID: "v-admin-manual"},
	}
	if err := db.Create(&skills).Error; err != nil {
		t.Fatal(err)
	}
	states := []model.UserSkillState{
		{ID: "state-added-public", UserID: "member", SkillID: "added-public", Added: true},
		{ID: "state-added-private", UserID: "member", SkillID: "added-private", Added: true},
		{ID: "state-manual", UserID: "member", SkillID: "admin-manual", Added: false, AgentMode: model.UserSkillAgentModeManual},
	}
	if err := db.Create(&states).Error; err != nil {
		t.Fatal(err)
	}
	return New(db)
}

func TestAgentAutoSkillVersionsIncludesAdminPublicEnabled(t *testing.T) {
	repo := newSkillAgentTestRepository(t)
	versions, err := repo.AgentAutoSkillVersions("member", 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"admin-public", "added-public", "member-private"} {
		if versions[id] == "" {
			t.Errorf("expected %s auto-available, got versions=%v", id, versions)
		}
	}
	for _, id := range []string{"admin-public-retired", "admin-public-disabled", "admin-private", "author-public", "added-private", "admin-manual"} {
		if _, ok := versions[id]; ok {
			t.Errorf("%s must not be auto-available: %v", id, versions)
		}
	}
	if len(versions) != 3 {
		t.Fatalf("auto versions = %v, want exactly 3", versions)
	}
	// 手动加入的公开技能（added=true）即使被用户设为 manual 也退出自动池；这里用独立状态行验证 general manual 过滤。
	if versions["admin-manual"] != "" {
		t.Fatal("manual override was ignored")
	}
}

func TestAgentSkillCatalogRowsAutoAvailableFlagAndInstalledScope(t *testing.T) {
	repo := newSkillAgentTestRepository(t)
	rows, err := repo.AgentSkillCatalogRows("member")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]AgentSkillCatalogRow{}
	for _, row := range rows {
		byID[row.ID] = row
	}
	for _, id := range []string{"admin-public", "added-public", "member-private", "admin-manual"} {
		if _, ok := byID[id]; !ok {
			t.Errorf("catalog rows missing %s: %+v", id, rows)
		}
	}
	for _, id := range []string{"admin-public-retired", "admin-public-disabled", "admin-private", "author-public", "added-private"} {
		if _, ok := byID[id]; ok {
			t.Errorf("catalog rows unexpectedly include %s", id)
		}
	}
	if len(rows) != 4 {
		t.Fatalf("catalog row count = %d, want 4", len(rows))
	}
	if !byID["admin-public"].AutoAvailable || byID["admin-public"].Added {
		t.Fatalf("admin-public row = %+v, want auto_available=true added=false", byID["admin-public"])
	}
	if !byID["admin-manual"].AutoAvailable || byID["admin-manual"].AgentMode != model.UserSkillAgentModeManual {
		t.Fatalf("admin-manual row = %+v", byID["admin-manual"])
	}
	if byID["added-public"].AutoAvailable || !byID["added-public"].Added {
		t.Fatalf("added-public row = %+v", byID["added-public"])
	}
	if byID["member-private"].AutoAvailable {
		t.Fatalf("member-owned private must not be auto_available: %+v", byID["member-private"])
	}

	// 指定 ID：权限仍限于本人技能或公开技能；停用的管理员公开技能可读但不自动可用。
	selected, err := repo.AgentSkillCatalogRowsByIDs("member", []string{"admin-public", "author-public", "admin-private", "admin-public-retired", "missing"})
	if err != nil {
		t.Fatal(err)
	}
	selectedByID := map[string]AgentSkillCatalogRow{}
	for _, row := range selected {
		selectedByID[row.ID] = row
	}
	if len(selected) != 3 {
		t.Fatalf("selected rows = %+v, want 3", selected)
	}
	if _, ok := selectedByID["admin-private"]; ok {
		t.Fatal("private admin skill leaked to member via RowsByIDs")
	}
	if !selectedByID["admin-public"].AutoAvailable {
		t.Fatalf("admin-public via RowsByIDs auto_available=false: %+v", selectedByID["admin-public"])
	}
	if selectedByID["author-public"].AutoAvailable || selectedByID["admin-public-retired"].AutoAvailable {
		t.Fatalf("non-admin-owned or retired skill marked auto_available: %+v", selectedByID)
	}
	// Market 推荐排除管理员公开启用的自动可用技能（避免推荐全员已可用的技能“加入”），
	// 普通用户拥有的公开启用技能仍是市场候选。
	market, err := repo.MarketSkillCatalogRows("member", 100)
	if err != nil {
		t.Fatal(err)
	}
	marketByID := map[string]AgentSkillCatalogRow{}
	for index := range market {
		marketByID[market[index].ID] = market[index]
	}
	for _, id := range []string{"admin-public", "admin-manual"} {
		if _, ok := marketByID[id]; ok {
			t.Fatalf("auto-available admin skill %s must not appear in market rows: %+v", id, market)
		}
	}
	if author, ok := marketByID["author-public"]; !ok || author.AutoAvailable {
		t.Fatalf("ordinary author's public skill should remain a market candidate: %+v", market)
	}
}
