package skills

import (
	"testing"

	"yingce/backend/internal/model"
)

func TestSkillItemsExposeAutoAvailableFlag(t *testing.T) {
	svc, db, admin, member, adminPublic := newSkillAuthorizationTest(t)
	adminPrivate := createEditableSkill(t, svc, admin.ID, true)
	author := createSkillTestUser(t, db, "auto-flag-author", model.UserRoleUser, model.UserStatusActive)
	authorPublic := &model.Skill{
		ID: "auto-flag-author-public", OwnerID: author.ID, Name: "普通用户公开技能", Description: "公开但非管理员拥有",
		Instruction: "# demo", Tag: "creative", Status: model.SkillStatusEnabled, IsPrivate: false, CurrentVersionID: "v-auto-flag-author-public",
	}
	if err := db.Create(authorPublic).Error; err != nil {
		t.Fatal(err)
	}
	// 成员可见的公开列表：管理员公开启用技能 autoAvailable=true；普通用户公开技能 autoAvailable=false。
	publicList, err := svc.Skills(member.ID, SkillListRequest{Scope: "public", PageSize: 80})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]SkillItem{}
	for _, item := range publicList.Skills {
		byID[item.SkillID] = item
	}
	if item, ok := byID[adminPublic.SkillID]; !ok || !item.AutoAvailable {
		t.Fatalf("admin public enabled skill must be autoAvailable=true for member: %+v (list=%+v)", item, publicList.Skills)
	}
	if item, ok := byID[authorPublic.ID]; !ok || item.AutoAvailable {
		t.Fatalf("ordinary user's public skill must be autoAvailable=false: %+v", item)
	}
	if _, ok := byID[adminPrivate.SkillID]; ok {
		t.Fatal("admin private skill leaked into member public list")
	}
	// 管理员自己的私有技能：autoAvailable=false。
	mine, err := svc.Skills(admin.ID, SkillListRequest{Scope: "mine", PageSize: 80})
	if err != nil {
		t.Fatal(err)
	}
	authorFlag, publicFlag, privateFlag := false, false, false
	for _, item := range mine.Skills {
		switch item.SkillID {
		case adminPublic.SkillID:
			publicFlag = item.AutoAvailable
		case adminPrivate.SkillID:
			privateFlag = item.AutoAvailable
			authorFlag = true
		}
	}
	if !authorFlag || !publicFlag || privateFlag {
		t.Fatalf("admin mine list flags: public=%t private=%t foundPrivate=%t", publicFlag, privateFlag, authorFlag)
	}
	// 普通用户自己的私有技能也不是默认全员可用。
	authorPrivate := &model.Skill{
		ID: "auto-flag-author-private", OwnerID: author.ID, Name: "普通用户私有技能", Description: "私有",
		Instruction: "# demo", Tag: "creative", Status: model.SkillStatusEnabled, IsPrivate: true, CurrentVersionID: "v-auto-flag-author-private",
	}
	if err := db.Create(authorPrivate).Error; err != nil {
		t.Fatal(err)
	}
	authorList, err := svc.Skills(author.ID, SkillListRequest{Scope: "mine", PageSize: 80})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range authorList.Skills {
		if item.SkillID == authorPrivate.ID && item.AutoAvailable {
			t.Fatalf("private skill must be autoAvailable=false: %+v", item)
		}
	}
	// JSON 字段名固定为 autoAvailable。
	raw, err := jsonMarshal(byID[adminPublic.SkillID])
	if err != nil {
		t.Fatal(err)
	}
	if !containsJSONKey(raw, `"autoAvailable":true`) {
		t.Fatalf("skill JSON missing autoAvailable=true: %s", raw)
	}
}
