package database

import (
	"strings"
	"testing"
	"time"

	"yingce/backend/internal/model"

	"gorm.io/gorm"
)

func openCharacterStudioMigrationDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := Open(Config{Driver: "sqlite", DSN: "file:" + t.Name() + "?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

func characterStudioMigrationTarget(t *testing.T) *migration {
	t.Helper()
	var target *migration
	count := 0
	for index := range schemaMigrations {
		if schemaMigrations[index].version == 136 {
			target = &schemaMigrations[index]
			count++
		}
	}
	if count != 1 || target == nil {
		t.Fatalf("version 136 entries = %d, want exactly 1", count)
	}
	return target
}

func TestCharacterStudioMigrationPlan(t *testing.T) {
	if CurrentSchemaVersion != 136 {
		t.Fatalf("CurrentSchemaVersion = %d, want 136", CurrentSchemaVersion)
	}
	if latest := schemaMigrations[len(schemaMigrations)-1].version; latest != 136 {
		t.Fatalf("latest migration = %d, want 136", latest)
	}
	target := characterStudioMigrationTarget(t)
	if target.name != "character_studio_recipes_roles" || target.checksum != "sha256:character-studio-v136" || target.apply == nil {
		t.Fatalf("v136 migration metadata changed: %+v", *target)
	}
}

func TestCharacterStudioMigrationUpgradeFromV135(t *testing.T) {
	db := openCharacterStudioMigrationDB(t)
	if err := MigrateSchema(db); err != nil {
		t.Fatalf("initial migrate: %v", err)
	}
	if !db.Migrator().HasTable(&model.CharacterStudioRecipe{}) || !db.Migrator().HasTable(&model.CharacterRole{}) {
		t.Fatal("fresh schema missing character studio tables")
	}

	// 构造 v135 形态的旧库：新表不存在、迁移记录止于 135，既有用户数据保持不动。
	legacyUser := model.User{ID: "character-studio-legacy-user", Username: "character-studio-legacy-user", Role: model.UserRoleUser, Status: model.UserStatusActive}
	if err := db.Create(&legacyUser).Error; err != nil {
		t.Fatalf("seed legacy user: %v", err)
	}
	if err := db.Migrator().DropTable(&model.CharacterStudioRecipe{}, &model.CharacterRole{}); err != nil {
		t.Fatalf("drop v136 tables: %v", err)
	}
	if err := db.Exec("DELETE FROM schema_migrations WHERE version = 136").Error; err != nil {
		t.Fatalf("reset v136 record: %v", err)
	}
	if db.Migrator().HasTable(&model.CharacterStudioRecipe{}) || db.Migrator().HasTable(&model.CharacterRole{}) {
		t.Fatal("v135-shaped database must not have character studio tables")
	}
	status, err := ReadSchemaStatus(db)
	if err != nil {
		t.Fatalf("read v135 status: %v", err)
	}
	if status.Current != 135 || status.Expected != 136 || status.Ready {
		t.Fatalf("v135-shaped status = %+v, want current 135 expected 136 not ready", status)
	}
	if err := RequireSchemaVersion(db); err == nil {
		t.Fatal("RequireSchemaVersion must reject a v135 database before upgrade")
	}

	if err := MigrateSchema(db); err != nil {
		t.Fatalf("upgrade from v135: %v", err)
	}
	if err := RequireSchemaVersion(db); err != nil {
		t.Fatalf("RequireSchemaVersion after upgrade: %v", err)
	}
	status, err = ReadSchemaStatus(db)
	if err != nil || !status.Ready || status.Current != 136 || status.Expected != 136 {
		t.Fatalf("schema status after upgrade = %+v, %v", status, err)
	}
	if !db.Migrator().HasTable(&model.CharacterStudioRecipe{}) || !db.Migrator().HasTable(&model.CharacterRole{}) {
		t.Fatal("upgrade from v135 did not create character studio tables")
	}
	for _, column := range []string{"id", "user_id", "name", "recipe_json", "created_at", "updated_at"} {
		if !db.Migrator().HasColumn(&model.CharacterStudioRecipe{}, column) {
			t.Fatalf("character_studio_recipes missing column %s", column)
		}
	}
	for _, column := range []string{"id", "user_id", "name", "cover_resource_id", "image_resource_ids_json", "recipe_json", "model_snapshot_json", "source", "created_at", "updated_at"} {
		if !db.Migrator().HasColumn(&model.CharacterRole{}, column) {
			t.Fatalf("character_roles missing column %s", column)
		}
	}
	if !db.Migrator().HasIndex(&model.CharacterStudioRecipe{}, "UserID") || !db.Migrator().HasIndex(&model.CharacterRole{}, "UserID") {
		t.Fatal("character studio tables must index user_id")
	}
	var record schemaMigration
	if err := db.First(&record, "version = 136").Error; err != nil {
		t.Fatalf("read v136 record: %v", err)
	}
	if record.Name != "character_studio_recipes_roles" || record.Checksum != "sha256:character-studio-v136" {
		t.Fatalf("v136 record = %+v", record)
	}
	var storedUser model.User
	if err := db.First(&storedUser, "id = ?", legacyUser.ID).Error; err != nil || storedUser.Username != legacyUser.Username {
		t.Fatalf("legacy user changed during upgrade: %+v, %v", storedUser, err)
	}

	// 升级后新表可正常写入，默认来源为 character-studio。
	now := time.Now()
	recipe := model.CharacterStudioRecipe{ID: "recipe-1", UserID: legacyUser.ID, Name: "黑金晚宴", RecipeJSON: `{"look":"黑金晚宴"}`, CreatedAt: now, UpdatedAt: now}
	if err := db.Create(&recipe).Error; err != nil {
		t.Fatalf("create recipe after upgrade: %v", err)
	}
	role := model.CharacterRole{ID: "role-1", UserID: legacyUser.ID, Name: "歌姬", CoverResourceID: "res-cover", ImageResourceIDsJSON: `["res-1","res-2"]`, RecipeJSON: `{"look":"黑金晚宴"}`, ModelSnapshotJSON: `{"model":"seedream"}`, CreatedAt: now, UpdatedAt: now}
	if err := db.Create(&role).Error; err != nil {
		t.Fatalf("create role after upgrade: %v", err)
	}
	var storedRole model.CharacterRole
	if err := db.First(&storedRole, "id = ?", "role-1").Error; err != nil {
		t.Fatalf("read role after upgrade: %v", err)
	}
	if storedRole.Source != "character-studio" || storedRole.ImageResourceIDsJSON != `["res-1","res-2"]` || storedRole.ModelSnapshotJSON != `{"model":"seedream"}` {
		t.Fatalf("stored role = %+v", storedRole)
	}

	// 迁移完成后重复执行必须保持幂等。
	for attempt := 0; attempt < 2; attempt++ {
		if err := MigrateSchema(db); err != nil {
			t.Fatalf("repeat migrate attempt %d: %v", attempt+1, err)
		}
		if err := RequireSchemaVersion(db); err != nil {
			t.Fatalf("RequireSchemaVersion after repeat migrate attempt %d: %v", attempt+1, err)
		}
	}

	// 直接二次 apply 同一个迁移也必须保持幂等。
	target := characterStudioMigrationTarget(t)
	for attempt := 0; attempt < 2; attempt++ {
		if err := target.apply(db); err != nil {
			t.Fatalf("apply v136 attempt %d: %v", attempt+1, err)
		}
	}
	var recipeCount int64
	if err := db.Model(&model.CharacterStudioRecipe{}).Where("id = ?", "recipe-1").Count(&recipeCount).Error; err != nil || recipeCount != 1 {
		t.Fatalf("recipe rows after repeated apply = %d, %v", recipeCount, err)
	}
}

func TestCharacterStudioMigrationFreshDatabaseIdempotent(t *testing.T) {
	db := openCharacterStudioMigrationDB(t)
	for attempt := 0; attempt < 2; attempt++ {
		if err := MigrateSchema(db); err != nil {
			t.Fatalf("fresh migrate attempt %d: %v", attempt+1, err)
		}
		if err := RequireSchemaVersion(db); err != nil {
			t.Fatalf("RequireSchemaVersion after fresh migrate attempt %d: %v", attempt+1, err)
		}
	}
	status, err := ReadSchemaStatus(db)
	if err != nil || !status.Ready || status.Current != 136 || status.Expected != 136 {
		t.Fatalf("fresh schema status = %+v, %v", status, err)
	}
	if !db.Migrator().HasTable(&model.CharacterStudioRecipe{}) || !db.Migrator().HasTable(&model.CharacterRole{}) {
		t.Fatal("fresh schema missing character studio tables")
	}
	target := characterStudioMigrationTarget(t)
	if err := target.apply(db); err != nil {
		t.Fatalf("apply v136 on fresh schema: %v", err)
	}
	var tableNames []string
	if err := db.Raw("SELECT name FROM sqlite_master WHERE type = 'table' AND name IN ('character_studio_recipes', 'character_roles')").Scan(&tableNames).Error; err != nil {
		t.Fatal(err)
	}
	if len(tableNames) != 2 {
		t.Fatalf("character studio tables = %v, want 2 tables", tableNames)
	}
}

func TestCharacterStudioMigrationLeavesExistingTablesUntouched(t *testing.T) {
	db := openCharacterStudioMigrationDB(t)
	// 只建一张既有表并写入数据，确认 v136 不会改写既有表。
	if err := db.AutoMigrate(&model.PoseLibrarySource{}); err != nil {
		t.Fatal(err)
	}
	source := model.PoseLibrarySource{Key: "legacy-pose-source", Name: "旧姿势来源"}
	if err := db.Create(&source).Error; err != nil {
		t.Fatal(err)
	}
	dialects := db.Dialector.Name()
	if dialects != "sqlite" {
		t.Fatalf("unexpected dialect %q", dialects)
	}
	target := characterStudioMigrationTarget(t)
	for attempt := 0; attempt < 2; attempt++ {
		if err := target.apply(db); err != nil {
			t.Fatalf("apply v136 attempt %d: %v", attempt+1, err)
		}
	}
	var stored model.PoseLibrarySource
	if err := db.First(&stored, "key = ?", "legacy-pose-source").Error; err != nil {
		t.Fatalf("legacy pose source missing: %v", err)
	}
	if stored.Name != "旧姿势来源" {
		t.Fatalf("legacy pose source changed: %+v", stored)
	}
	var columns []struct {
		Name string
	}
	if err := db.Raw("PRAGMA table_info(pose_library_sources)").Scan(&columns).Error; err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(columns))
	for _, column := range columns {
		names = append(names, column.Name)
	}
	if strings.Join(names, ",") != "key,name,attribution,homepage,base_url,created_by,created_at,updated_at" {
		t.Fatalf("pose_library_sources columns changed: %v", names)
	}
}
