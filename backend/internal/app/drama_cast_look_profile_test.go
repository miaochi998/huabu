package app

import (
	"encoding/json"
	"strings"
	"testing"

	"yingce/backend/internal/model"
)

func lookProfilePtr(value string) *string {
	return &value
}

func requireLookProfileError(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %q, want containing %q", err.Error(), want)
	}
}

func rereadLookProfileCast(t *testing.T, svc *Service, projectID, castID string) model.DramaCast {
	t.Helper()
	cast, err := svc.repo.DramaCast(projectID, castID)
	if err != nil {
		t.Fatalf("reread cast %s: %v", castID, err)
	}
	return *cast
}

func TestNormalizeLookProfileJSON(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want string
		fail string
	}{
		{name: "empty", raw: "", want: ""},
		{name: "blank", raw: " \n\t ", want: ""},
		{name: "object preserved", raw: "  { \"schema\": \"huabu.look-profile/1\", \"b\": [2, 1] }\n", want: `{ "schema": "huabu.look-profile/1", "b": [2, 1] }`},
		{name: "empty object", raw: "{}", want: "{}"},
		{name: "invalid text", raw: "abc", fail: "造型档案 JSON 无效"},
		{name: "array", raw: "[]", fail: "造型档案 JSON 无效"},
		{name: "null", raw: "null", fail: "造型档案 JSON 无效"},
		{name: "number", raw: "123", fail: "造型档案 JSON 无效"},
		{name: "string", raw: `"text"`, fail: "造型档案 JSON 无效"},
		{name: "boolean", raw: "true", fail: "造型档案 JSON 无效"},
		{name: "truncated", raw: `{"schema":`, fail: "造型档案 JSON 无效"},
		{name: "over limit", raw: `{"pad":"` + strings.Repeat("a", 32768) + `"}`, fail: "造型档案过大（最多 32768 字节）"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeLookProfileJSON(tc.raw)
			if tc.fail != "" {
				requireLookProfileError(t, err, tc.fail)
				if got != "" {
					t.Fatalf("rejected value = %q, want empty", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("normalizeLookProfileJSON(%q) error = %v", tc.raw, err)
			}
			if got != tc.want {
				t.Fatalf("normalizeLookProfileJSON(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestDramaCastLookProfilePersistsOnCast(t *testing.T) {
	svc, fake := newDramaTestService(t)
	project := newDramaMaterialProject(t, svc, "造型档案角色")
	profile := `{ "schema": "huabu.look-profile/1", "source": "妆造间", "layers": ["唇妆", "服装"], "nested": {"z": 1, "a": 2} }`

	created, err := svc.CreateDramaCast("usr-drama", project, CreateDramaCastRequest{
		Kind: "character", Name: "妆造角色", Appearance: "黑色长裙", ImagePrompt: "原始定妆提示词",
		LookProfileJSON: "  \n" + profile + "\t ",
	})
	if err != nil {
		t.Fatalf("create with profile: %v", err)
	}
	if created.LookProfileJSON != profile || strings.HasPrefix(created.LookProfileJSON, " ") || strings.HasSuffix(created.LookProfileJSON, "\n") {
		t.Fatalf("created profile = %q, want trimmed raw %q", created.LookProfileJSON, profile)
	}
	if stored := rereadLookProfileCast(t, svc, project, created.ID); stored.LookProfileJSON != profile {
		t.Fatalf("stored profile = %q, want %q", stored.LookProfileJSON, profile)
	}
	listed, err := svc.DramaCasts("usr-drama", project)
	if err != nil {
		t.Fatalf("list casts: %v", err)
	}
	found := false
	for _, cast := range listed {
		if cast.ID == created.ID && cast.LookProfileJSON == profile {
			found = true
		}
	}
	if !found {
		t.Fatal("listed casts must expose the persisted look profile")
	}

	withoutProfile, err := svc.CreateDramaCast("usr-drama", project, CreateDramaCastRequest{Kind: "character", Name: "无档案角色", Appearance: "白色短衫"})
	if err != nil || withoutProfile.LookProfileJSON != "" {
		t.Fatalf("create without profile = %q, %v", withoutProfile.LookProfileJSON, err)
	}

	castsBefore, err := svc.repo.DramaCasts(project)
	if err != nil {
		t.Fatalf("count casts: %v", err)
	}
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"abc", "造型档案 JSON 无效"},
		{"[]", "造型档案 JSON 无效"},
		{"null", "造型档案 JSON 无效"},
		{`{"pad":"` + strings.Repeat("a", 32768) + `"}`, "造型档案过大（最多 32768 字节）"},
	} {
		_, err := svc.CreateDramaCast("usr-drama", project, CreateDramaCastRequest{Kind: "character", Name: "非法档案", Appearance: "灰色外袍", LookProfileJSON: tc.raw})
		requireLookProfileError(t, err, tc.want)
	}
	castsAfter, err := svc.repo.DramaCasts(project)
	if err != nil {
		t.Fatalf("count casts after invalid create: %v", err)
	}
	if len(castsAfter) != len(castsBefore) {
		t.Fatalf("invalid profile create inserted rows: before=%d after=%d", len(castsBefore), len(castsAfter))
	}

	before := created
	next := `{"schema":"huabu.look-profile/1","selection":{"b":"女","a":"妆造间"},"order":["b","a"]}`
	updated, err := svc.UpdateDramaCast("usr-drama", project, created.ID, UpdateDramaCastRequest{LookProfileJSON: lookProfilePtr("  " + next + "\n")})
	if err != nil {
		t.Fatalf("update profile: %v", err)
	}
	if updated.LookProfileJSON != next {
		t.Fatalf("updated profile = %q, want raw %q", updated.LookProfileJSON, next)
	}
	if stored := rereadLookProfileCast(t, svc, project, created.ID); stored.LookProfileJSON != next {
		t.Fatalf("reread updated profile = %q, want %q", stored.LookProfileJSON, next)
	}
	if updated.Appearance != before.Appearance || updated.ImagePrompt != before.ImagePrompt || updated.Revision != before.Revision || updated.ImageStatus != before.ImageStatus {
		t.Fatalf("profile-only update changed generation inputs: before=%+v after=%+v", before, updated)
	}

	description := "补充说明"
	kept, err := svc.UpdateDramaCast("usr-drama", project, created.ID, UpdateDramaCastRequest{Description: &description})
	if err != nil {
		t.Fatalf("update without profile: %v", err)
	}
	if kept.Description != description || kept.LookProfileJSON != next {
		t.Fatalf("nil profile must keep stored value: %+v", kept)
	}

	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"abc", "造型档案 JSON 无效"},
		{"[]", "造型档案 JSON 无效"},
		{"null", "造型档案 JSON 无效"},
		{`"text"`, "造型档案 JSON 无效"},
		{`{"schema":`, "造型档案 JSON 无效"},
		{`{"pad":"` + strings.Repeat("a", 32768) + `"}`, "造型档案过大（最多 32768 字节）"},
	} {
		_, err := svc.UpdateDramaCast("usr-drama", project, created.ID, UpdateDramaCastRequest{LookProfileJSON: lookProfilePtr(tc.raw), Description: lookProfilePtr("不应保存")})
		requireLookProfileError(t, err, tc.want)
		if stored := rereadLookProfileCast(t, svc, project, created.ID); stored.LookProfileJSON != next || stored.Description != description {
			t.Fatalf("rejected update changed stored cast: %+v", stored)
		}
	}

	maxProfile := `{"pad":"` + strings.Repeat("a", 32768-len(`{"pad":""}`)) + `"}`
	if len(maxProfile) != 32768 {
		t.Fatalf("boundary profile length = %d, want 32768", len(maxProfile))
	}
	if _, err := svc.UpdateDramaCast("usr-drama", project, created.ID, UpdateDramaCastRequest{LookProfileJSON: &maxProfile}); err != nil {
		t.Fatalf("accept 32768-byte profile: %v", err)
	}
	if stored := rereadLookProfileCast(t, svc, project, created.ID); stored.LookProfileJSON != maxProfile {
		t.Fatal("32768-byte profile was not stored verbatim")
	}
	overMax := `{"pad":"` + strings.Repeat("a", 32768-len(`{"pad":""}`)+1) + `"}`
	_, err = svc.UpdateDramaCast("usr-drama", project, created.ID, UpdateDramaCastRequest{LookProfileJSON: &overMax})
	requireLookProfileError(t, err, "造型档案过大（最多 32768 字节）")
	if stored := rereadLookProfileCast(t, svc, project, created.ID); stored.LookProfileJSON != maxProfile {
		t.Fatal("over-limit update must not change the stored profile")
	}

	cleared, err := svc.UpdateDramaCast("usr-drama", project, created.ID, UpdateDramaCastRequest{LookProfileJSON: lookProfilePtr("")})
	if err != nil || cleared.LookProfileJSON != "" {
		t.Fatalf("clear profile by empty string = %q, %v", cleared.LookProfileJSON, err)
	}
	if stored := rereadLookProfileCast(t, svc, project, created.ID); stored.LookProfileJSON != "" {
		t.Fatalf("cleared profile read back = %q", stored.LookProfileJSON)
	}
	if _, err := svc.UpdateDramaCast("usr-drama", project, created.ID, UpdateDramaCastRequest{LookProfileJSON: lookProfilePtr(next)}); err != nil {
		t.Fatalf("restore profile: %v", err)
	}
	blankCleared, err := svc.UpdateDramaCast("usr-drama", project, created.ID, UpdateDramaCastRequest{LookProfileJSON: lookProfilePtr(" \n\t ")})
	if err != nil || blankCleared.LookProfileJSON != "" {
		t.Fatalf("clear profile by whitespace = %q, %v", blankCleared.LookProfileJSON, err)
	}
	if stored := rereadLookProfileCast(t, svc, project, created.ID); stored.LookProfileJSON != "" {
		t.Fatalf("blank-cleared profile read back = %q", stored.LookProfileJSON)
	}

	encoded, err := json.Marshal(model.DramaCast{LookProfileJSON: next})
	if err != nil || !strings.Contains(string(encoded), `"lookProfileJson":`) {
		t.Fatalf("marshal cast with profile = %s, %v", encoded, err)
	}
	emptyEncoded, err := json.Marshal(model.DramaCast{})
	if err != nil || strings.Contains(string(emptyEncoded), `"lookProfileJson"`) {
		t.Fatalf("empty profile should be omitted: %s, %v", emptyEncoded, err)
	}
	if len(fake.requests) != 0 {
		t.Fatalf("saving look profiles must not call models: %d requests", len(fake.requests))
	}
}

func TestDramaCastLookProfilePersistsOnLooks(t *testing.T) {
	svc, fake := newDramaTestService(t)
	project := newDramaMaterialProject(t, svc, "造型档案造型")
	character := createDramaMaterial(t, svc, project, "character", "造型角色")

	plainResult, err := svc.AddDramaCastLook("usr-drama", project, character.ID, DramaCastLookRequest{LookName: "素衣", Appearance: "素色长衫"})
	if err != nil {
		t.Fatalf("add look without profile: %v", err)
	}
	plain := plainResult["look"].(model.DramaCast)
	if plain.LookProfileJSON != "" {
		t.Fatalf("look without profile = %q", plain.LookProfileJSON)
	}

	profileA := `{ "schema": "huabu.look-profile/1", "source": "女性之美", "features": ["黑长直", "红唇"], "b": 2, "a": 1 }`
	addedResult, err := svc.AddDramaCastLook("usr-drama", project, character.ID, DramaCastLookRequest{
		LookName: "晚宴", Appearance: "黑色晚宴裙",
		LookProfileJSON: lookProfilePtr("\n" + profileA + "  "),
	})
	if err != nil {
		t.Fatalf("add look with profile: %v", err)
	}
	added := addedResult["look"].(model.DramaCast)
	if added.LookProfileJSON != profileA {
		t.Fatalf("added look profile = %q, want raw %q", added.LookProfileJSON, profileA)
	}
	if stored := rereadLookProfileCast(t, svc, project, added.ID); stored.LookProfileJSON != profileA {
		t.Fatalf("stored look profile = %q, want %q", stored.LookProfileJSON, profileA)
	}

	looksBefore, err := svc.repo.DramaCasts(project)
	if err != nil {
		t.Fatalf("count looks: %v", err)
	}
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"abc", "造型档案 JSON 无效"},
		{"[]", "造型档案 JSON 无效"},
		{"null", "造型档案 JSON 无效"},
		{`{"pad":"` + strings.Repeat("a", 32768) + `"}`, "造型档案过大（最多 32768 字节）"},
	} {
		_, err := svc.AddDramaCastLook("usr-drama", project, character.ID, DramaCastLookRequest{
			LookName: "非法档案", Appearance: "灰色外袍", LookProfileJSON: lookProfilePtr(tc.raw),
		})
		requireLookProfileError(t, err, tc.want)
	}
	looksAfter, err := svc.repo.DramaCasts(project)
	if err != nil {
		t.Fatalf("count looks after invalid add: %v", err)
	}
	if len(looksAfter) != len(looksBefore) {
		t.Fatalf("invalid profile add inserted rows: before=%d after=%d", len(looksBefore), len(looksAfter))
	}

	profileB := `{"schema":"huabu.look-profile/1","selection":{"outfit":"黑色晚宴裙"},"note":"保留原字段顺序"}`
	updatedResult, err := svc.UpdateDramaCastLook("usr-drama", project, added.ID, DramaCastLookRequest{LookProfileJSON: lookProfilePtr("  " + profileB + "\n")})
	if err != nil {
		t.Fatalf("update look profile: %v", err)
	}
	updated, ok := updatedResult["look"].(*model.DramaCast)
	if !ok || updated.LookProfileJSON != profileB {
		t.Fatalf("updated look result = %#v, want profile %q", updatedResult["look"], profileB)
	}
	if stored := rereadLookProfileCast(t, svc, project, added.ID); stored.LookProfileJSON != profileB || stored.Appearance != "黑色晚宴裙" {
		t.Fatalf("reread updated look = %+v", stored)
	}

	keptResult, err := svc.UpdateDramaCastLook("usr-drama", project, added.ID, DramaCastLookRequest{Appearance: "更新后的礼服外观"})
	if err != nil {
		t.Fatalf("update look appearance without profile: %v", err)
	}
	kept := keptResult["look"].(*model.DramaCast)
	if kept.LookProfileJSON != profileB || kept.Appearance != "更新后的礼服外观" {
		t.Fatalf("nil profile must keep stored look profile: %+v", kept)
	}

	noopResult, err := svc.UpdateDramaCastLook("usr-drama", project, added.ID, DramaCastLookRequest{})
	if err != nil {
		t.Fatalf("no-op look update: %v", err)
	}
	if noop := noopResult["look"].(*model.DramaCast); noop.LookProfileJSON != profileB {
		t.Fatalf("no-op look update changed profile: %+v", noop)
	}

	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"abc", "造型档案 JSON 无效"},
		{"[]", "造型档案 JSON 无效"},
		{"null", "造型档案 JSON 无效"},
		{`{"pad":"` + strings.Repeat("a", 32768) + `"}`, "造型档案过大（最多 32768 字节）"},
	} {
		_, err := svc.UpdateDramaCastLook("usr-drama", project, added.ID, DramaCastLookRequest{
			LookProfileJSON: lookProfilePtr(tc.raw), Appearance: "不应保存的外观",
		})
		requireLookProfileError(t, err, tc.want)
		if stored := rereadLookProfileCast(t, svc, project, added.ID); stored.LookProfileJSON != profileB || stored.Appearance != "更新后的礼服外观" {
			t.Fatalf("rejected look update changed stored row: %+v", stored)
		}
	}

	maxProfile := `{"pad":"` + strings.Repeat("a", 32768-len(`{"pad":""}`)) + `"}`
	if _, err := svc.UpdateDramaCastLook("usr-drama", project, added.ID, DramaCastLookRequest{LookProfileJSON: &maxProfile}); err != nil {
		t.Fatalf("look accepts 32768-byte profile: %v", err)
	}
	if stored := rereadLookProfileCast(t, svc, project, added.ID); stored.LookProfileJSON != maxProfile {
		t.Fatal("look did not store 32768-byte profile verbatim")
	}

	clearedResult, err := svc.UpdateDramaCastLook("usr-drama", project, added.ID, DramaCastLookRequest{LookProfileJSON: lookProfilePtr("")})
	if err != nil {
		t.Fatalf("clear look profile: %v", err)
	}
	if cleared := clearedResult["look"].(*model.DramaCast); cleared.LookProfileJSON != "" {
		t.Fatalf("cleared look profile = %q", cleared.LookProfileJSON)
	}
	if stored := rereadLookProfileCast(t, svc, project, added.ID); stored.LookProfileJSON != "" {
		t.Fatalf("cleared look profile read back = %q", stored.LookProfileJSON)
	}
	if stored := rereadLookProfileCast(t, svc, project, character.ID); stored.LookProfileJSON != "" {
		t.Fatalf("look profile must not leak to parent character: %q", stored.LookProfileJSON)
	}
	if len(fake.requests) != 0 {
		t.Fatalf("saving look profiles must not call models: %d requests", len(fake.requests))
	}
}
