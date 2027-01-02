package repository

import (
	"errors"
	"path/filepath"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"yingce/backend/internal/model"
)

func TestTaskForUserByRequestIDScopesToUser(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "tasks.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.Task{}); err != nil {
		t.Fatal(err)
	}
	for _, task := range []*model.Task{
		{ID: "task-user-a", UserID: "user", Type: "canvas_image", Status: model.TaskStatusQueued, RequestID: "character-studio-gen:abc"},
		{ID: "task-other", UserID: "other", Type: "canvas_image", Status: model.TaskStatusQueued, RequestID: "character-studio-gen:abc"},
		{ID: "task-user-b", UserID: "user", Type: "canvas_image", Status: model.TaskStatusQueued, RequestID: "other:1"},
	} {
		if err := db.Create(task).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := New(db)
	found, err := repo.TaskForUserByRequestID("user", "character-studio-gen:abc")
	if err != nil {
		t.Fatal(err)
	}
	if found == nil || found.ID != "task-user-a" || found.UserID != "user" {
		t.Fatalf("found = %+v, want user's own task", found)
	}
	other, err := repo.TaskForUserByRequestID("other", "character-studio-gen:abc")
	if err != nil || other == nil || other.ID != "task-other" {
		t.Fatalf("other user's lookup = %+v, err=%v", other, err)
	}
	if _, err := repo.TaskForUserByRequestID("user", "missing:key"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("missing lookup error = %v, want ErrRecordNotFound", err)
	}
	if _, err := repo.TaskForUserByRequestID("intruder", "character-studio-gen:abc"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("cross-user lookup error = %v, want ErrRecordNotFound", err)
	}
}
