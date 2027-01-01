package skills

import (
	"testing"

	"yingce/backend/internal/model"
)

func TestAdminPublicSkillsAreAutoAvailableWithoutJoining(t *testing.T) {
	svc, db, admin, member, created := newSkillAuthorizationTest(t)
	auto := createEditableSkill(t, svc, admin.ID, false)
	privateSkill := createEditableSkill(t, svc, admin.ID, true)
	author := createSkillTestUser(t, db, "author-auto", model.UserRoleUser, model.UserStatusActive)
	authorPublic := &model.Skill{
		ID: "author-public-auto", OwnerID: author.ID, Name: "普通用户公开技能", Description: "非管理员拥有的公开技能",
		Instruction: "# demo", Tag: "creative", Status: model.SkillStatusEnabled, IsPrivate: false, CurrentVersionID: "v-author-public",
	}
	if err := db.Create(authorPublic).Error; err != nil {
		t.Fatal(err)
	}

	catalog, err := svc.AgentSkillCatalog(member.ID)
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]AgentSkillCatalogEntry{}
	for _, entry := range catalog {
		entries[entry.SkillID] = entry
	}
	if entry, ok := entries[auto.SkillID]; !ok || !entry.Installed || entry.Owned {
		t.Fatalf("admin public enabled skill must be Installed for member without user_skill_state: %+v (catalog=%+v)", entry, catalog)
	}
	if entry, ok := entries[created.SkillID]; !ok || !entry.Installed {
		t.Fatalf("manually added public skill must stay installed: %+v", entry)
	}
	if _, ok := entries[privateSkill.SkillID]; ok {
		t.Fatal("admin private skill leaked into member catalog")
	}
	if _, ok := entries[authorPublic.ID]; ok {
		t.Fatal("non-admin public skill must not auto-enter member catalog without being added")
	}

	// 指定 ID 读取：公开的管理员技能 Installed=true；私有不可见；普通用户公开技能可见但 Installed=false。
	byIDs, err := svc.AgentSkillCatalogByIDs(member.ID, []string{auto.SkillID, privateSkill.SkillID, authorPublic.ID})
	if err != nil {
		t.Fatal(err)
	}
	selected := map[string]AgentSkillCatalogEntry{}
	for _, entry := range byIDs {
		selected[entry.SkillID] = entry
	}
	if _, ok := selected[privateSkill.SkillID]; ok {
		t.Fatal("private admin skill returned by AgentSkillCatalogByIDs")
	}
	if entry := selected[auto.SkillID]; !entry.Installed {
		t.Fatalf("auto available entry not marked Installed: %+v", entry)
	}
	if entry, ok := selected[authorPublic.ID]; !ok || entry.Installed {
		t.Fatalf("non-admin public skill should be visible but not Installed: %+v ok=%v", entry, ok)
	}

	// 用户手动加入后设置 agent_mode=manual：仍留在目录但退出自动可用池。
	if _, err := svc.SetSkillAdded(member.ID, auto.SkillID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSkillAgentMode(member.ID, auto.SkillID, model.UserSkillAgentModeManual); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetSkillAgentMode(member.ID, created.SkillID, model.UserSkillAgentModeManual); err != nil {
		t.Fatal(err)
	}
	versions, err := svc.repo.AgentAutoSkillVersions(member.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := versions[auto.SkillID]; ok {
		t.Fatalf("manual mode did not exclude auto-available admin skill: %v", versions)
	}
	if _, ok := versions[created.SkillID]; ok {
		t.Fatalf("manual mode did not exclude added public skill: %v", versions)
	}
	manualCatalog, err := svc.AgentSkillCatalogByIDs(member.ID, []string{auto.SkillID})
	if err != nil || len(manualCatalog) != 1 || !manualCatalog[0].Installed || manualCatalog[0].AgentMode != model.UserSkillAgentModeManual {
		t.Fatalf("manual catalog entry = %+v, err=%v", manualCatalog, err)
	}
	// 恢复 auto 后重新进入自动池。
	if _, err := svc.SetSkillAgentMode(member.ID, auto.SkillID, model.UserSkillAgentModeAuto); err != nil {
		t.Fatal(err)
	}
	versions, err = svc.repo.AgentAutoSkillVersions(member.ID, 100)
	if err != nil || versions[auto.SkillID] == "" {
		t.Fatalf("auto mode did not restore admin public skill: %v, %v", versions, err)
	}
}
