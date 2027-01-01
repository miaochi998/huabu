package database

import (
	"testing"

	"yingce/backend/internal/model"
)

func TestDramaCastLookProfileMigrationPlan(t *testing.T) {
	if CurrentSchemaVersion < 135 {
		t.Fatalf("CurrentSchemaVersion = %d, want at least 135", CurrentSchemaVersion)
	}
	var target *migration
	count := 0
	for index := range schemaMigrations {
		item := &schemaMigrations[index]
		if item.version == 135 {
			target = item
			count++
		}
		if index > 0 && item.version <= schemaMigrations[index-1].version {
			t.Fatalf("migration versions must be strictly increasing: %d after %d", item.version, schemaMigrations[index-1].version)
		}
	}
	if count != 1 || target == nil {
		t.Fatalf("version 135 entries = %d, want exactly 1", count)
	}
	if target.name != "drama_cast_look_profile" || target.checksum != "sha256:drama-cast-look-profile-v135" || target.apply == nil {
		t.Fatalf("v135 migration metadata changed: %+v", *target)
	}
	if latest := schemaMigrations[len(schemaMigrations)-1].version; latest < 135 {
		t.Fatalf("latest migration = %d, want at least 135", latest)
	}
}

func TestDramaCastLookProfileMigrationAddsColumnToLegacyTable(t *testing.T) {
	db, err := Open(Config{Driver: "sqlite", DSN: "file:" + t.Name() + "?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Exec("CREATE TABLE drama_casts (id TEXT PRIMARY KEY, project_id TEXT, appearance TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO drama_casts (id, project_id, appearance) VALUES ('legacy', 'project', '白衬衫')").Error; err != nil {
		t.Fatal(err)
	}
	var target *migration
	for index := range schemaMigrations {
		if schemaMigrations[index].version == 135 {
			target = &schemaMigrations[index]
			break
		}
	}
	if target == nil || target.apply == nil {
		t.Fatal("missing v135 migration")
	}
	if db.Migrator().HasColumn(&model.DramaCast{}, "LookProfileJSON") {
		t.Fatal("legacy table must not have look_profile_json before v135")
	}
	for attempt := 0; attempt < 2; attempt++ {
		if err := target.apply(db); err != nil {
			t.Fatalf("apply v135 attempt %d: %v", attempt+1, err)
		}
	}
	if !db.Migrator().HasColumn(&model.DramaCast{}, "LookProfileJSON") {
		t.Fatal("v135 did not add LookProfileJSON")
	}
	var columns []struct {
		Name string
	}
	if err := db.Raw("PRAGMA table_info(drama_casts)").Scan(&columns).Error; err != nil {
		t.Fatal(err)
	}
	found := false
	for _, column := range columns {
		if column.Name == "look_profile_json" {
			found = true
		}
	}
	if !found {
		t.Fatalf("drama_casts columns missing look_profile_json: %+v", columns)
	}
	var stored struct {
		Appearance      string
		LookProfileJSON string
	}
	if err := db.Raw("SELECT appearance, COALESCE(look_profile_json, '') AS look_profile_json FROM drama_casts WHERE id = 'legacy'").Scan(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if stored.Appearance != "白衬衫" || stored.LookProfileJSON != "" {
		t.Fatalf("legacy row changed: %+v", stored)
	}
}

func TestDramaCastLookProfileMigrationUpgradeFromV134(t *testing.T) {
	db, err := Open(Config{Driver: "sqlite", DSN: "file:" + t.Name() + "?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := MigrateSchema(db); err != nil {
		t.Fatalf("initial migrate: %v", err)
	}
	// 模拟 v134 数据库：应用已建好其他表，但 drama_casts 还没有造型档案列，且迁移记录止于 134。
	if err := db.Exec("INSERT INTO drama_casts (id, project_id, kind, name, appearance) VALUES ('old-cast', 'old-project', 'character', '旧角色', '旧外观')").Error; err != nil {
		t.Fatalf("seed legacy cast: %v", err)
	}
	if err := db.Migrator().DropColumn(&model.DramaCast{}, "LookProfileJSON"); err != nil {
		t.Fatalf("drop look_profile_json: %v", err)
	}
	if err := db.Exec("DELETE FROM schema_migrations WHERE version = 135").Error; err != nil {
		t.Fatalf("reset v135 record: %v", err)
	}
	if db.Migrator().HasColumn(&model.DramaCast{}, "LookProfileJSON") {
		t.Fatal("v134-shaped table must not have look_profile_json")
	}

	if err := MigrateSchema(db); err != nil {
		t.Fatalf("upgrade from v134: %v", err)
	}
	if err := RequireSchemaVersion(db); err != nil {
		t.Fatalf("RequireSchemaVersion after upgrade: %v", err)
	}
	status, err := ReadSchemaStatus(db)
	if err != nil || !status.Ready || status.Current != CurrentSchemaVersion || status.Expected != CurrentSchemaVersion {
		t.Fatalf("schema status after upgrade = %+v, %v", status, err)
	}
	if !db.Migrator().HasColumn(&model.DramaCast{}, "LookProfileJSON") {
		t.Fatal("upgrade from v134 did not add look_profile_json")
	}
	var record schemaMigration
	if err := db.First(&record, "version = 135").Error; err != nil {
		t.Fatalf("read v135 record: %v", err)
	}
	if record.Name != "drama_cast_look_profile" || record.Checksum != "sha256:drama-cast-look-profile-v135" {
		t.Fatalf("v135 record = %+v", record)
	}
	var legacy struct {
		Name            string
		Appearance      string
		LookProfileJSON string
	}
	if err := db.Raw("SELECT name, appearance, COALESCE(look_profile_json, '') AS look_profile_json FROM drama_casts WHERE id = 'old-cast'").Scan(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if legacy.Name != "旧角色" || legacy.Appearance != "旧外观" || legacy.LookProfileJSON != "" {
		t.Fatalf("legacy cast changed during upgrade: %+v", legacy)
	}
	if err := db.Model(&model.DramaCast{}).Where("id = ?", "old-cast").Update("look_profile_json", `{"schema":"huabu.look-profile/1"}`).Error; err != nil {
		t.Fatalf("write look profile after upgrade: %v", err)
	}
	var stored model.DramaCast
	if err := db.Select("id", "look_profile_json").First(&stored, "id = ?", "old-cast").Error; err != nil {
		t.Fatalf("read upgraded cast: %v", err)
	}
	if stored.LookProfileJSON != `{"schema":"huabu.look-profile/1"}` {
		t.Fatalf("stored look profile = %q", stored.LookProfileJSON)
	}
	// 升级完成后重复执行迁移必须保持幂等。
	if err := MigrateSchema(db); err != nil {
		t.Fatalf("repeat migrate: %v", err)
	}
	if err := RequireSchemaVersion(db); err != nil {
		t.Fatalf("RequireSchemaVersion after repeat migrate: %v", err)
	}
}

func TestDramaCastLookProfileMigrationFreshDatabase(t *testing.T) {
	db, err := Open(Config{Driver: "sqlite", DSN: "file:" + t.Name() + "?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	for attempt := 0; attempt < 2; attempt++ {
		if err := MigrateSchema(db); err != nil {
			t.Fatalf("fresh migrate attempt %d: %v", attempt+1, err)
		}
		if err := RequireSchemaVersion(db); err != nil {
			t.Fatalf("RequireSchemaVersion after fresh migrate attempt %d: %v", attempt+1, err)
		}
	}
	if !db.Migrator().HasColumn(&model.DramaCast{}, "LookProfileJSON") {
		t.Fatal("fresh schema missing look_profile_json")
	}
	var record schemaMigration
	if err := db.First(&record, "version = 135").Error; err != nil {
		t.Fatalf("read v135 record: %v", err)
	}
	if record.Name != "drama_cast_look_profile" || record.Checksum != "sha256:drama-cast-look-profile-v135" {
		t.Fatalf("v135 record = %+v", record)
	}
	cast := model.DramaCast{ID: "fresh-cast", ProjectID: "fresh-project", Kind: "character", Name: "新角色", Appearance: "新外观", LookProfileJSON: `{"schema":"huabu.look-profile/1"}`}
	if err := db.Create(&cast).Error; err != nil {
		t.Fatalf("create cast on fresh schema: %v", err)
	}
	var stored model.DramaCast
	if err := db.First(&stored, "id = ?", "fresh-cast").Error; err != nil {
		t.Fatalf("read fresh cast: %v", err)
	}
	if stored.LookProfileJSON != `{"schema":"huabu.look-profile/1"}` {
		t.Fatalf("fresh cast look profile = %q", stored.LookProfileJSON)
	}
}
