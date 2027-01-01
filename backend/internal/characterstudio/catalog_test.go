package characterstudio

import (
	"context"
	"strings"
	"sync"
	"testing"
)

func TestFixtureCatalogCountsMatchFrontend(t *testing.T) {
	snapshot := loadFixtureSnapshot(t)
	if snapshot.Version != "20270102-1" {
		t.Fatalf("version = %q", snapshot.Version)
	}
	if snapshot.Total != 10096 || snapshot.Adult != 964 {
		t.Fatalf("total/adult = %d/%d, want 10096/964", snapshot.Total, snapshot.Adult)
	}
	type wantLib struct {
		total int
		adult int
		slot  string
	}
	want := map[string]wantLib{
		"poses":               {288, 190, SlotPose},
		"depths":              {288, 55, SlotPose},
		"costumes":            {1407, 339, SlotOutfit},
		"anime":               {1760, 380, SlotOutfit},
		"dynasties":           {57, 0, SlotOutfit},
		"portraits":           {1499, 0, SlotPerson},
		"expressions":         {95, 0, SlotDetail},
		"hair":                {122, 0, SlotDetail},
		"scenes":              {64, 0, SlotScene},
		"lights":              {50, 0, SlotScene},
		"props":               {32, 0, SlotScene},
		"furniture":           {41, 0, SlotScene},
		"ghil:hair":           {1255, 0, SlotDetail},
		"ghil:hanfu":          {2820, 0, SlotOutfit},
		"ghil:marriage":       {81, 0, SlotScene},
		"ghil:portrait-photo": {235, 0, SlotPerson},
		"ghil:personal":       {2, 0, SlotPerson},
	}
	if len(snapshot.Libraries) != len(want) {
		t.Fatalf("libraries = %d, want %d", len(snapshot.Libraries), len(want))
	}
	for _, lib := range snapshot.Libraries {
		expected, ok := want[lib.ID]
		if !ok {
			t.Fatalf("unexpected library %q", lib.ID)
		}
		if lib.Total != expected.total || lib.Adult != expected.adult || lib.Slot != expected.slot {
			t.Errorf("library %s = %+v, want total=%d adult=%d slot=%s", lib.ID, lib, expected.total, expected.adult, expected.slot)
		}
	}
	// 归一化后的资产字段与同源 URL（前端 buildStudioAssets 规则）。
	portrait := snapshot.Asset("portraits", "f71f980dde3")
	if portrait == nil {
		t.Fatal("missing fixture portrait")
	}
	if portrait.Slot != SlotPerson || portrait.Variant != "single" || portrait.Name != "短发 · 正脸" || portrait.NameEn == "" || len(portrait.Angles) != 0 {
		t.Fatalf("portrait normalized = %+v", portrait)
	}
	if portrait.ThumbURL != "/yizi/assets/r/t/f71f980dde3.webp" || portrait.DetailURL != "/yizi/assets/r/m/f71f980dde3.webp" {
		t.Fatalf("portrait urls = %+v", portrait)
	}
	pose := snapshot.Asset("poses", "full_single_P001")
	if pose == nil || pose.Slot != SlotPose || pose.Variant != "line" || len(pose.Angles) < 2 {
		t.Fatalf("pose normalized = %+v", pose)
	}
	if pose.Angles[0].Label != "正面" || pose.Angles[0].LabelEn != "front view" ||
		pose.Angles[0].ThumbURL != "/yizi/assets/p/t/full_single_P001_front.webp" ||
		pose.Angles[0].DetailURL != "/yizi/assets/p/i/full_single_P001_front.webp" {
		t.Fatalf("pose angle normalized = %+v", pose.Angles[0])
	}
	depth := snapshot.Asset("depths", "full_single_P001")
	if depth == nil || depth.Variant != "depth" || depth.Angles[0].ThumbURL != "/yizi/assets/d/thumbs/full_single_P001_front.jpg" ||
		depth.Angles[0].DetailURL != "/yizi/assets/d/img/full_single_P001_front.png" {
		t.Fatalf("depth normalized = %+v", depth)
	}
	ghilAssets := snapshot.Assets["ghil:hanfu"]
	if len(ghilAssets) != 2820 {
		t.Fatalf("ghil:hanfu assets = %d", len(ghilAssets))
	}
	first := ghilAssets[0]
	if !strings.HasPrefix(first.ThumbURL, "/yizi/assets/ghil/") || !strings.HasPrefix(first.DetailURL, "/yizi/assets/ghil/") || first.Variant != "ghil" || first.Slot != SlotOutfit {
		t.Fatalf("ghil asset normalized = %+v", first)
	}
	// 搜索文本口径：name/nameEn/subtitle/category/facet/no/id/tags 小写拼接。
	search := snapshot.Asset("costumes", "SPR-0001")
	if search == nil || !strings.Contains(search.SearchText, "spr-0001") || !strings.Contains(search.SearchText, "spring") || !strings.Contains(search.SearchText, "春季") {
		t.Fatalf("search text = %q", search.SearchText)
	}
}

func TestOverviewAndSearchSemantics(t *testing.T) {
	snapshot := loadFixtureSnapshot(t)
	overview, err := snapshot.Search(SearchRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if overview.Overview == nil || len(overview.Items) != 0 || len(overview.Facets) != 0 || overview.Total != 0 || overview.HasMore {
		t.Fatalf("unfiltered result = %+v", overview)
	}
	got := overview.Overview
	if got.CatalogVersion != "20270102-1" || got.TotalEntries != 10096 || got.TotalAdult != 964 || got.VisibleEntries != 9132 || got.AdultIncluded {
		t.Fatalf("overview = %+v", got)
	}
	if !strings.Contains(got.AdultNote, "964") || !strings.Contains(got.AdultNote, "18+") {
		t.Fatalf("adult note = %q", got.AdultNote)
	}
	classCounts := map[string]int{}
	for _, class := range got.Classes {
		classCounts[class.ID] = class.Count
	}
	if classCounts["pose"] != 576 || classCounts["outfit"] != 6044 || classCounts["persona"] != 3208 || classCounts["environment"] != 268 || len(got.Classes) != 4 {
		t.Fatalf("class counts = %#v", classCounts)
	}
	if len(got.Libraries) != 17 {
		t.Fatalf("overview libraries = %d", len(got.Libraries))
	}
	adultOverview, err := snapshot.Search(SearchRequest{IncludeAdult: true})
	if err != nil {
		t.Fatal(err)
	}
	if adultOverview.Overview.VisibleEntries != 10096 || !adultOverview.Overview.AdultIncluded || !strings.Contains(adultOverview.Overview.AdultNote, "adult=true") {
		t.Fatalf("adult overview = %+v", adultOverview.Overview)
	}

	// 18+ 默认隐藏：查询一个真实 18+ 条目的 ID，未确认时不能命中；确认后可命中并标记 adult。
	var adultCostumeID string
	for _, asset := range snapshot.Assets["costumes"] {
		if asset.Adult {
			adultCostumeID = asset.ID
			break
		}
	}
	if adultCostumeID == "" {
		t.Fatal("fixture has no adult costume")
	}
	hidden, err := snapshot.Search(SearchRequest{Library: "costumes", Query: adultCostumeID})
	if err != nil {
		t.Fatal(err)
	}
	if hidden.Total != 0 || len(hidden.Items) != 0 {
		t.Fatalf("adult item leaked when includeAdult=false: %+v", hidden)
	}
	shown, err := snapshot.Search(SearchRequest{Library: "costumes", Query: adultCostumeID, IncludeAdult: true})
	if err != nil {
		t.Fatal(err)
	}
	if shown.Total < 1 || len(shown.Items) == 0 || shown.Items[0].ID != adultCostumeID || !shown.Items[0].Adult {
		t.Fatalf("confirmed adult search = %+v", shown)
	}

	// 关键词 AND + 大小写 + 中英文命中。
	andHit, err := snapshot.Search(SearchRequest{Library: "costumes", Query: "大衣 荷叶边"})
	if err != nil {
		t.Fatal(err)
	}
	if andHit.Total < 1 {
		t.Fatalf("AND query should hit SPR-0001: %+v", andHit)
	}
	andMiss, err := snapshot.Search(SearchRequest{Library: "costumes", Query: "大衣 完全不存在的词xyz"})
	if err != nil || andMiss.Total != 0 {
		t.Fatalf("AND query miss = %+v, %v", andMiss, err)
	}
	upper, err := snapshot.Search(SearchRequest{Library: "costumes", Query: "SPRING"})
	if err != nil {
		t.Fatal(err)
	}
	lower, err := snapshot.Search(SearchRequest{Library: "costumes", Query: "spring"})
	if err != nil || upper.Total == 0 || upper.Total != lower.Total {
		t.Fatalf("case-insensitive query: upper=%d lower=%d err=%v", upper.Total, lower.Total, err)
	}

	// slot + library 交集与不兼容库提示。
	poseLib, err := snapshot.Search(SearchRequest{Slot: "pose", Library: "poses", IncludeAdult: true, Limit: 20})
	if err != nil || poseLib.Total != 288 || len(poseLib.Items) != 20 {
		t.Fatalf("slot+library intersection = %+v, %v", poseLib, err)
	}
	for _, item := range poseLib.Items {
		if item.Slot != "pose" || item.Lib != "poses" {
			t.Fatalf("intersection leaked item %+v", item)
		}
	}
	poseAll, err := snapshot.Search(SearchRequest{Slot: "pose", IncludeAdult: true, Limit: 20})
	if err != nil || poseAll.Total != 576 {
		t.Fatalf("pose slot total = %+v, %v", poseAll, err)
	}
	mismatch, err := snapshot.Search(SearchRequest{Slot: "outfit", Library: "poses"})
	if err != nil {
		t.Fatal(err)
	}
	if mismatch.Total != 0 || len(mismatch.Items) != 0 || !strings.Contains(mismatch.Guidance, "不属于") {
		t.Fatalf("incompatible slot/library = %+v", mismatch)
	}
	personAll, err := snapshot.Search(SearchRequest{Slot: "person", IncludeAdult: true, Limit: 20})
	if err != nil || personAll.Total != 1736 {
		t.Fatalf("person slot total = %+v, %v", personAll, err)
	}
	ghilHanfu, err := snapshot.Search(SearchRequest{Library: "ghil:hanfu", Limit: 20})
	if err != nil || ghilHanfu.Total != 2820 || len(ghilHanfu.Items) != 20 {
		t.Fatalf("ghil library search = %+v, %v", ghilHanfu, err)
	}
	if ghilHanfu.Items[0].Lib != "ghil:hanfu" || ghilHanfu.Items[0].Variant != "ghil" || ghilHanfu.Items[0].Angles == nil {
		t.Fatalf("ghil item shape = %+v", ghilHanfu.Items[0])
	}
	// 响应不含图片 URL 与长描述（item 是裁剪结构，序列化检查字段）。
	rawItemJSON := marshalForTest(t, poseLib.Items[0])
	for _, forbidden := range []string{"thumbUrl", "detailUrl", "imageUrl", "searchText", "zh", "raw"} {
		if strings.Contains(rawItemJSON, `"`+forbidden+`"`) {
			t.Fatalf("search item leaked field %q: %s", forbidden, rawItemJSON)
		}
	}
	for _, required := range []string{`"lib"`, `"id"`, `"slot"`, `"variant"`, `"name"`, `"adult"`, `"angles"`, `"index"`, `"label"`, `"en"`} {
		if !strings.Contains(rawItemJSON, required) {
			t.Fatalf("search item missing %s: %s", required, rawItemJSON)
		}
	}

	// 稳定顺序与分页不重不漏。
	firstPage, err := snapshot.Search(SearchRequest{Library: "costumes", IncludeAdult: true, Limit: 20})
	if err != nil || firstPage.Total != 1407 || len(firstPage.Items) != 20 || !firstPage.HasMore {
		t.Fatalf("first page = %+v, %v", firstPage, err)
	}
	for i, item := range firstPage.Items {
		if item.ID != snapshot.Assets["costumes"][i].ID {
			t.Fatalf("stable order broken at %d: %s vs %s", i, item.ID, snapshot.Assets["costumes"][i].ID)
		}
	}
	costumesOffset, err := snapshot.Search(SearchRequest{Library: "costumes", IncludeAdult: true, Limit: 20, Offset: 1000})
	if err != nil || costumesOffset.Total != 1407 || len(costumesOffset.Items) != 20 || !costumesOffset.HasMore {
		t.Fatalf("offset 1000 page = %+v, %v", costumesOffset, err)
	}
	lastPage, err := snapshot.Search(SearchRequest{Library: "scenes", IncludeAdult: true, Limit: 20, Offset: 60})
	if err != nil || lastPage.Total != 64 || len(lastPage.Items) != 4 || lastPage.HasMore {
		t.Fatalf("last page = %+v, %v", lastPage, err)
	}
	beyond, err := snapshot.Search(SearchRequest{Library: "dynasties", Limit: 20, Offset: 1000})
	if err != nil || beyond.Total != 57 || len(beyond.Items) != 0 || beyond.HasMore {
		t.Fatalf("offset beyond total = %+v, %v", beyond, err)
	}

	// facets 按数量倒序、最多 20，且 facet 过滤生效。
	facets := firstPage.Facets
	if len(facets) == 0 || len(facets) > 20 {
		t.Fatalf("facets = %+v", facets)
	}
	for i := 1; i < len(facets); i++ {
		if facets[i-1].Count < facets[i].Count || (facets[i-1].Count == facets[i].Count && facets[i-1].Value > facets[i].Value) {
			t.Fatalf("facets not sorted: %+v", facets)
		}
	}
	target := facets[0]
	filtered, err := snapshot.Search(SearchRequest{Library: "costumes", IncludeAdult: true, Facet: target.Value, Limit: 5})
	if err != nil || filtered.Total != target.Count {
		t.Fatalf("facet filter total = %d, want %d (err=%v)", filtered.Total, target.Count, err)
	}
	for _, item := range filtered.Items {
		if item.Facet != target.Value {
			t.Fatalf("facet filter leaked %+v", item)
		}
	}
	// facets 仍在 facet 过滤后返回其它类目，便于收窄/切换。
	if len(filtered.Facets) != len(facets) {
		t.Fatalf("facets should be computed before facet filter: %d vs %d", len(filtered.Facets), len(facets))
	}

	// 入参校验。
	for name, req := range map[string]SearchRequest{
		"bad slot":       {Slot: "nope"},
		"bad library":    {Library: "nope"},
		"bad limit":      {Library: "costumes", Limit: 21},
		"negative off":   {Library: "costumes", Offset: -1},
		"offset too big": {Library: "costumes", Offset: 1001},
		"query too long": {Query: strings.Repeat("长", 81)},
		"facet too long": {Facet: strings.Repeat("长", 41)},
		"too many terms": {Query: "a b c d e f g h i"},
	} {
		if _, err := snapshot.Search(req); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if result, err := snapshot.Search(SearchRequest{Library: "costumes", Limit: 1}); err != nil || len(result.Items) != 1 || len(result.Items[0].Angles) != 0 {
		t.Fatalf("single-lib item angles should be [] not nil: %+v, %v", result, err)
	}
}

func TestCatalogCachesByVersionAndConcurrentReads(t *testing.T) {
	dir := writeSyntheticCatalogDir(t)
	catalog := NewCatalog(NewLocalDirSource(dir))
	if catalog.CachedSnapshot() != nil {
		t.Fatal("cold catalog must not have a cached snapshot")
	}
	var wg sync.WaitGroup
	results := make(chan *Snapshot, 8)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			snapshot, err := catalog.Refresh(context.Background())
			if err != nil {
				errs <- err
				return
			}
			results <- snapshot
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent refresh: %v", err)
	}
	var first *Snapshot
	for snapshot := range results {
		if first == nil {
			first = snapshot
		} else if snapshot != first {
			t.Fatal("same version must reuse the same snapshot pointer")
		}
	}
	if first == nil || catalog.CachedSnapshot() != first {
		t.Fatal("cached snapshot not stored")
	}
}

func TestNormalizeManifestValidation(t *testing.T) {
	valid := Manifest{Version: "v1", Libraries: map[string]ManifestLibrary{"poses": {File: "poses.json"}}}
	normalized, err := NormalizeManifest(valid)
	if err != nil {
		t.Fatal(err)
	}
	if normalized.AssetsBase != "/yizi/assets/" || normalized.GhilAssetsBase != "/yizi/assets/ghil/" || normalized.Schema != CatalogSchema {
		t.Fatalf("normalized defaults = %+v", normalized)
	}
	for name, manifest := range map[string]Manifest{
		"missing version": {Libraries: map[string]ManifestLibrary{"poses": {File: "poses.json"}}},
		"bad schema":      {Schema: "other/1", Version: "v1", Libraries: map[string]ManifestLibrary{"poses": {File: "poses.json"}}},
		"no libraries":    {Version: "v1", Libraries: map[string]ManifestLibrary{}},
		"path traversal":  {Version: "v1", Libraries: map[string]ManifestLibrary{"poses": {File: "../secret.json"}}},
		"nested path":     {Version: "v1", Libraries: map[string]ManifestLibrary{"poses": {File: "a/poses.json"}}},
		"absolute path":   {Version: "v1", Libraries: map[string]ManifestLibrary{"poses": {File: "/etc/passwd.json"}}},
		"non-json file":   {Version: "v1", Libraries: map[string]ManifestLibrary{"poses": {File: "poses.txt"}}},
	} {
		if _, err := NormalizeManifest(manifest); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func marshalForTest(t *testing.T, value any) string {
	t.Helper()
	data, err := jsonMarshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
