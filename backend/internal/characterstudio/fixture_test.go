package characterstudio

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const syntheticManifestJSON = `{
  "schema": "huabu.character-studio-catalog/1",
  "version": "test-1",
  "assetsBase": "/yizi/assets/",
  "ghilAssetsBase": "/yizi/assets/ghil/",
  "classes": [
    {"id": "pose", "label": "姿态", "libraries": ["poses", "depths"]},
    {"id": "outfit", "label": "服饰", "libraries": ["costumes", "ghil:hanfu"]},
    {"id": "persona", "label": "人物造型", "libraries": ["portraits", "expressions", "hair", "ghil:hair"]},
    {"id": "environment", "label": "环境与物件", "libraries": ["scenes", "lights", "props"]}
  ],
  "libraries": {
    "poses": {"label": "姿势", "file": "poses.json", "total": 8, "adult": 1},
    "depths": {"label": "深度姿势", "file": "depths.json", "total": 2, "adult": 1},
    "costumes": {"label": "服装", "file": "costumes.json", "total": 3, "adult": 1},
    "portraits": {"label": "人像", "file": "portraits.json", "total": 4, "adult": 0},
    "expressions": {"label": "表情", "file": "expressions.json", "total": 1, "adult": 0},
    "hair": {"label": "发型", "file": "hair.json", "total": 1, "adult": 0},
    "scenes": {"label": "场景", "file": "scenes.json", "total": 1, "adult": 0},
    "lights": {"label": "光影", "file": "lights.json", "total": 1, "adult": 0},
    "props": {"label": "道具", "file": "props.json", "total": 1, "adult": 0},
    "ghil": {"label": "GHIL 扩展", "file": "ghil.json", "total": 2, "byCategory": {"hanfu": 1, "hair": 1}}
  },
  "totalEntries": 24,
  "totalAdult": 3
}`

var syntheticLibraryJSON = map[string]string{
	"poses.json": `[
      {"id":"P001","no":"P001","line":"全身·标准","cat":"站姿","zh":"自然站立","en":"standing naturally","angles":[
        {"zh":"正面","en":"front view","t":"p/t/P001_front.webp","i":"p/i/P001_front.webp","o":"o/p/P001_front.png"},
        {"zh":"俯拍","en":"high angle, from above","t":"p/t/P001_high.webp","i":"p/i/P001_high.webp"},
        {"zh":"斜侧","en":"three-quarter view","t":"p/t/P001_diag.webp","i":"p/i/P001_diag.webp"}
      ]},
      {"id":"P002","no":"P002","line":"上半身","cat":"坐姿","zh":"后仰坐","en":"sitting leaning back","a":1,"angles":[
        {"zh":"正面","en":"front view","t":"p/t/P002_front.webp","i":"p/i/P002_front.webp"}
      ]},
      {"id":"P003","no":"P003","line":"全身","cat":"站姿","zh":"侧身站","en":"side stand","angles":[{"zh":"正面","en":"front view","t":"p/t/P003_front.webp","i":"p/i/P003_front.webp"}]},
      {"id":"P004","no":"P004","line":"全身","cat":"站姿","zh":"叉腰站","en":"hands on hips","angles":[{"zh":"正面","en":"front view","t":"p/t/P004_front.webp","i":"p/i/P004_front.webp"}]},
      {"id":"P005","no":"P005","line":"全身","cat":"站姿","zh":"回头看","en":"look back","angles":[{"zh":"正面","en":"front view","t":"p/t/P005_front.webp","i":"p/i/P005_front.webp"}]},
      {"id":"P006","no":"P006","line":"全身","cat":"站姿","zh":"向前走","en":"walking forward","angles":[{"zh":"正面","en":"front view","t":"p/t/P006_front.webp","i":"p/i/P006_front.webp"}]},
      {"id":"P007","no":"P007","line":"全身","cat":"站姿","zh":"坐下","en":"sitting down","angles":[{"zh":"正面","en":"front view","t":"p/t/P007_front.webp","i":"p/i/P007_front.webp"}]},
      {"id":"P008","no":"P008","line":"全身","cat":"站姿","zh":"跳起","en":"jumping","angles":[{"zh":"正面","en":"front view","t":"p/t/P008_front.webp","i":"p/i/P008_front.webp"}]}
    ]`,
	"depths.json": `{"pack":{"name":"gia-depth"},"items":[
      {"id":"P001","no":"P001","zh":"自然站立","en":"standing naturally","cat":"站姿","angles":[
        {"zh":"正面","en":"front view","t":"d/thumbs/P001_front.jpg","i":"d/img/P001_front.png"},
        {"zh":"斜侧","en":"three-quarter view","t":"d/thumbs/P001_diag.jpg","i":"d/img/P001_diag.png"},
        {"zh":"俯拍","en":"high angle, from above","t":"d/thumbs/P001_high.jpg","i":"d/img/P001_high.png"}
      ]},
      {"id":"P002","no":"P002","zh":"后仰坐","a":1,"angles":[{"zh":"正面","t":"d/thumbs/P002_front.jpg","i":"d/img/P002_front.png"}]}
    ]}`,
	"costumes.json": `[
      {"id":"SPR-0001","cat":"春季","ti":"大衣 + 短裙","zh":"象牙白大衣配短裙","en":"ivory coat with mini skirt","kw":"ivory coat denim","t":"c/t/SPR-0001.webp","m":"c/m/SPR-0001.webp","i":"c/i/SPR-0001.webp","o":"o/c/SPR-0001.png"},
      {"id":"SPR-0002","cat":"冬季","ti":"羽绒服","zh":"黑色羽绒服","en":"black puffer","kw":"puffer winter","t":"c/t/SPR-0002.webp","m":"c/m/SPR-0002.webp","i":"c/i/SPR-0002.webp","o":"o/c/SPR-0002.png","a":1},
      {"id":"SPR-0003","cat":"夏季","ti":"连衣裙","zh":"碎花连衣裙","en":"floral dress","kw":"floral dress summer","t":"c/t/SPR-0003.webp","m":"c/m/SPR-0003.webp","i":"c/i/SPR-0003.webp","o":"o/c/SPR-0003.png"}
    ]`,
	"portraits.json": `[
      {"id":"f71f","no":"F001","sec":"正脸","len":"短发","ti":"短发 · 正脸","zh":"年轻女性正面肖像","en":"young woman portrait","t":"r/t/f71f.webp","m":"r/m/f71f.webp","i":"r/m/f71f.webp","o":"o/r/f71f.png"},
      {"id":"f72a","no":"F002","sec":"生活照","len":"长发","ti":"长发 · 生活照","zh":"生活照","en":"casual photo","t":"r/t/f72a.webp","m":"r/m/f72a.webp","i":"r/m/f72a.webp","o":"o/r/f72a.png"},
      {"id":"f73b","no":"F003","sec":"侧脸","len":"短发","ti":"短发 · 侧脸","zh":"侧脸肖像","en":"side portrait","t":"r/t/f73b.webp","m":"r/m/f73b.webp","i":"r/m/f73b.webp","o":"o/r/f73b.png"},
      {"id":"f74c","no":"F004","sec":"正脸","len":"盘发","ti":"盘发 · 正脸","zh":"盘发正面肖像","en":"updo portrait","t":"r/t/f74c.webp","m":"r/m/f74c.webp","i":"r/m/f74c.webp","o":"o/r/f74c.png"}
    ]`,
	"expressions.json": `[
      {"id":"angry-024","cat":"愤怒","ti":"怒视","zh":"从压低的眉毛下怒视","en":"an angry glare","line":"愤怒","no":"angry-024","emo":"愤怒","angles":[
        {"zh":"正面","en":"front view","t":"e/t/angry-024_front.webp","i":"e/i/angry-024_front.webp","o":"o/e/angry-024_front.webp"},
        {"zh":"3/4 侧","en":"three-quarter view","t":"e/t/angry-024_tq.webp","i":"e/i/angry-024_tq.webp","o":"o/e/angry-024_tq.webp"}
      ]}
    ]`,
	"hair.json": `[
      {"id":"H001","no":"H001","cat":"发型","ti":"长发","zh":"长发","en":"long hair","kw":"long hair","angles":[{"zh":"棕发","en":"brown hair","t":"ext/charadb/thumb/H001.webp","i":"ext/charadb/img/H001.jpg"}]}
    ]`,
	"scenes.json": `[
      {"id":"E001","no":"E001","cat":"室内","line":"居家","ti":"现代客厅","zh":"现代客厅（白天）","en":"modern living room","angles":[{"zh":"平视","en":"eye-level view","t":"s/t/E001_eye.webp","i":"s/i/E001_eye.webp","o":"o/s/E001_eye.webp"}]}
    ]`,
	"lights.json": `[
      {"id":"L001","no":"L001","cat":"时段","line":"日出日落","ti":"暖色黄昏","zh":"暖色黄昏","en":"warm sunset","angles":[{"zh":"正面","en":"front view","t":"l/t/L001_front.webp","i":"l/i/L001_front.webp"}]}
    ]`,
	"props.json": `[
      {"id":"T001","no":"T001","cat":"乐器","line":"吉他与提琴","ti":"木吉他","zh":"木吉他","en":"acoustic guitar","angles":[{"zh":"正面","en":"front view","t":"t/t/T001_front.webp","i":"t/i/T001_front.webp"}]}
    ]`,
	"ghil.json": `{"items":[
      {"id":"hanfu:1","gid":"hf-1","cat":"hanfu","sub":"solo","title":"汉服 · 交领","subtitle":"单人 · 交领长袍","length":"长款","lengthId":"long","nameJa":"漢服","sourceId":"src1","file":"f1","thumb":"hanfu/thumbs/1.webp","full":"hanfu/img/1.jpg","tags":["汉服","交领"]},
      {"id":"hair:1","gid":"h-1","cat":"hair","sub":"mannequin","title":"假人短发","subtitle":"假人发型 · 短发","length":"短发","lengthId":"short","nameJa":"ショート","sourceId":"src2","file":"f2","thumb":"hair/thumbs/h1.webp","full":"hair/img/h1.jpg","tags":["假人发型","短发"]}
    ]}`,
}

func writeSyntheticCatalogDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	versionDir := filepath.Join(root, "test-1")
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(versionDir, "manifest.json"), []byte(syntheticManifestJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, content := range syntheticLibraryJSON {
		if err := os.WriteFile(filepath.Join(versionDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("test-1", filepath.Join(root, "current")); err != nil {
		t.Fatal(err)
	}
	return root
}

func loadSyntheticSnapshot(t *testing.T) *Snapshot {
	t.Helper()
	catalog := NewCatalog(NewLocalDirSource(writeSyntheticCatalogDir(t)))
	snapshot, err := catalog.Refresh(context.Background())
	if err != nil {
		t.Fatalf("load synthetic catalog: %v", err)
	}
	return snapshot
}

// fixtureCatalogDir 返回真实资源目录版本目录；本机存在 docs 资源包时运行完整计数对拍，
// 缺失时（例如没有 docs 的独立 CI 检出）跳过该组测试而不是硬编码绝对路径。
func fixtureCatalogDir(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("CHARACTER_STUDIO_CATALOG_FIXTURE"); dir != "" {
		if info, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil && !info.IsDir() {
			return dir
		}
		t.Fatalf("CHARACTER_STUDIO_CATALOG_FIXTURE 不是包含 manifest.json 的目录")
	}
	candidates := []string{
		filepath.Join("..", "..", "..", "..", "docs", "人物角色创作集成-20270101", "dist", "yizi", "catalogs", "20270102-1"),
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(filepath.Join(candidate, "manifest.json")); err == nil && !info.IsDir() {
			absolute, err := filepath.Abs(candidate)
			if err == nil {
				return absolute
			}
			return candidate
		}
	}
	t.Skip("未找到 docs/人物角色创作集成-20270101/dist/yizi/catalogs/20270102-1；可通过 CHARACTER_STUDIO_CATALOG_FIXTURE 指定")
	return ""
}

func loadFixtureSnapshot(t *testing.T) *Snapshot {
	t.Helper()
	dir := fixtureCatalogDir(t)
	catalog := NewCatalog(NewLocalDirSource(filepath.Dir(dir)))
	snapshot, err := catalog.Refresh(context.Background())
	if err != nil {
		t.Fatalf("load fixture catalog: %v", err)
	}
	return snapshot
}

func intPtr(v int) *int { return &v }

func jsonMarshal(value any) ([]byte, error) { return json.Marshal(value) }
