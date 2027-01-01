package characterstudio

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type catalogHTTPServer struct {
	mu       sync.Mutex
	version  string
	requests map[string]int
	fail     map[string]int
	delay    time.Duration
	redirect string
}

func newCatalogHTTPServer(t *testing.T, version string) (*httptest.Server, *catalogHTTPServer) {
	t.Helper()
	state := &catalogHTTPServer{version: version, requests: map[string]int{}, fail: map[string]int{}}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		state.mu.Lock()
		state.requests[request.URL.Path]++
		delay := state.delay
		redirect := state.redirect
		version := state.version
		status := state.fail[request.URL.Path]
		state.mu.Unlock()
		if redirect != "" {
			http.Redirect(writer, request, redirect, http.StatusFound)
			return
		}
		if delay > 0 {
			time.Sleep(delay)
		}
		if status != 0 {
			writer.WriteHeader(status)
			return
		}
		const prefix = "/yizi/catalogs/current/"
		if !strings.HasPrefix(request.URL.Path, prefix) {
			http.NotFound(writer, request)
			return
		}
		name := strings.TrimPrefix(request.URL.Path, prefix)
		switch name {
		case "manifest.json":
			content := strings.Replace(syntheticManifestJSON, `"version": "test-1"`, `"version": "`+version+`"`, 1)
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(content))
		default:
			content, ok := syntheticLibraryJSON[name]
			if !ok {
				http.NotFound(writer, request)
				return
			}
			if version == "test-2" && name == "portraits.json" {
				content = `[{"id":"f71f","no":"F001","sec":"正脸","len":"短发","ti":"短发 · 正脸","zh":"仅在第二版","en":"v2 portrait","t":"r/t/f71f.webp","m":"r/m/f71f.webp","i":"r/m/f71f.webp","o":"o/r/f71f.png"}]`
			}
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(content))
		}
	}))
	t.Cleanup(server.Close)
	return server, state
}

func (s *catalogHTTPServer) resetRequests() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = map[string]int{}
}

func (s *catalogHTTPServer) count(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests[path]
}

func (s *catalogHTTPServer) totalRequests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, count := range s.requests {
		total += count
	}
	return total
}

func TestHTTPSourceCachesByVersionAndReloadsOnChange(t *testing.T) {
	server, state := newCatalogHTTPServer(t, "test-1")
	source, err := NewHTTPSource(server.URL+"/", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	catalog := NewCatalog(source)
	first, err := catalog.Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if first.Version != "test-1" || first.Total != 24 || first.Adult != 3 {
		t.Fatalf("first snapshot = %+v", first)
	}
	manifestPath := "/yizi/catalogs/current/manifest.json"
	if state.count(manifestPath) != 1 || state.count("/yizi/catalogs/current/portraits.json") != 1 {
		t.Fatalf("requests = %+v", state.requests)
	}
	// 版本未变：只重读 manifest，不重新拉全部库。
	state.resetRequests()
	second, err := catalog.Refresh(context.Background())
	if err != nil || second != first {
		t.Fatalf("same version refresh = %p, %v", second, err)
	}
	if state.totalRequests() != 1 || state.count(manifestPath) != 1 || state.count("/yizi/catalogs/current/portraits.json") != 0 {
		t.Fatalf("same-version requests = %+v", state.requests)
	}
	// 版本变化：重新加载并原子替换快照。
	state.mu.Lock()
	state.version = "test-2"
	state.mu.Unlock()
	state.resetRequests()
	third, err := catalog.Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if third == first || third.Version != "test-2" || len(third.Assets["portraits"]) != 1 || third.Total != 21 {
		t.Fatalf("changed version snapshot = %+v", third)
	}
	if state.count(manifestPath) != 1 || state.count("/yizi/catalogs/current/portraits.json") != 1 {
		t.Fatalf("version-change requests = %+v", state.requests)
	}
	// 请求路径不得包含图片地址；目录加载只读 JSON。
	for path := range state.requests {
		if strings.Contains(path, "/assets") {
			t.Fatalf("catalog loader requested an image: %s", path)
		}
	}
}

func TestHTTPSourceFailuresAndLimits(t *testing.T) {
	server, state := newCatalogHTTPServer(t, "test-1")
	source, err := NewHTTPSource(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	state.mu.Lock()
	state.fail["/yizi/catalogs/current/manifest.json"] = http.StatusInternalServerError
	state.mu.Unlock()
	if _, err := NewCatalog(source).Refresh(context.Background()); err == nil {
		t.Fatal("500 manifest accepted")
	}
	// 失败后缓存仍为空，可重试。
	state.mu.Lock()
	state.fail = map[string]int{}
	state.mu.Unlock()
	if _, err := NewCatalog(source).Refresh(context.Background()); err != nil {
		t.Fatalf("retry after failure: %v", err)
	}
	// 404 库文件报错且不回显绝对路径。
	state.mu.Lock()
	state.fail["/yizi/catalogs/current/costumes.json"] = http.StatusNotFound
	state.mu.Unlock()
	_, err = NewCatalog(source).Refresh(context.Background())
	if err == nil || strings.Contains(err.Error(), server.URL) || strings.Contains(err.Error(), "/yizi/catalogs/current/costumes.json") {
		t.Fatalf("404 library error = %v", err)
	}
	// 响应体超过限制。
	oversized := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(strings.Repeat("a", maxManifestBytes+10)))
	}))
	t.Cleanup(oversized.Close)
	oversizedSource, err := NewHTTPSource(oversized.URL, oversized.Client())
	if err != nil {
		t.Fatal(err)
	}
	catalog := NewCatalog(oversizedSource)
	if _, err := catalog.Refresh(context.Background()); err == nil {
		t.Fatal("oversized response accepted")
	}
	if catalog.CachedSnapshot() != nil {
		t.Fatal("failed oversized load populated cache")
	}
	// 超时。
	slow, slowState := newCatalogHTTPServer(t, "test-1")
	slowState.mu.Lock()
	slowState.delay = 300 * time.Millisecond
	slowState.mu.Unlock()
	timeoutSource, err := NewHTTPSource(slow.URL, &http.Client{Timeout: 40 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewCatalog(timeoutSource).Refresh(context.Background()); err == nil {
		t.Fatal("slow response accepted")
	}
	// 拒绝重定向（不跟随到其他来源）。
	target, targetState := newCatalogHTTPServer(t, "test-1")
	redirector, redirectState := newCatalogHTTPServer(t, "test-1")
	redirectState.mu.Lock()
	redirectState.redirect = target.URL + "/yizi/catalogs/current/manifest.json"
	redirectState.mu.Unlock()
	redirectSource, err := NewHTTPSource(redirector.URL, redirector.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewCatalog(redirectSource).Refresh(context.Background()); err == nil {
		t.Fatal("redirect accepted")
	}
	if targetState.totalRequests() != 0 {
		t.Fatal("redirect target was requested")
	}
}

func TestSourceConfigAndValidation(t *testing.T) {
	if _, err := NewHTTPSource("", nil); err == nil {
		t.Fatal("empty base accepted")
	}
	for _, bad := range []string{"ftp://example.com", "https://example.com/?x=1", "https://user:pass@example.com", "not a url"} {
		if _, err := NewHTTPSource(bad, nil); err == nil {
			t.Fatalf("bad base %q accepted", bad)
		}
	}
	dir := writeSyntheticCatalogDir(t)
	local := NewLocalDirSource(dir)
	if _, err := local.Fetch(context.Background(), "current/manifest.json", maxManifestBytes); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"current/../manifest.json", "current/../secret.json", "current/a/b.json", "current/" + strings.Repeat("a", 10) + "/manifest.json",
		"/etc/passwd", "current/manifest.json/../x.json", "current/poses.txt", "versions/test-1/manifest.json",
	} {
		if data, err := local.Fetch(context.Background(), bad, maxManifestBytes); err == nil {
			t.Errorf("invalid local path %q accepted: %s", bad, string(data))
		}
	}
	// 本地文件超限。
	if _, err := local.Fetch(context.Background(), "current/manifest.json", 10); err == nil {
		t.Fatal("oversized local file accepted")
	}
	// current 软链逃逸到根目录外必须被拒绝。
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	escapeRoot := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(escapeRoot, "current")); err != nil {
		t.Fatal(err)
	}
	if _, err := NewLocalDirSource(escapeRoot).Fetch(context.Background(), "current/manifest.json", maxManifestBytes); err == nil {
		t.Fatal("symlink escape accepted")
	}

	// 未配置任何来源：给出可理解的错误。
	noSource := NewCatalogFromConfig(Config{})
	if _, err := noSource.Refresh(context.Background()); err == nil || !strings.Contains(err.Error(), "CANVAS_CHARACTER_CATALOG_DIR") {
		t.Fatalf("missing config error = %v", err)
	}
	// 本地不可用时回退 HTTP。
	server, state := newCatalogHTTPServer(t, "test-1")
	fallback := NewCatalogFromConfig(Config{Dir: filepath.Join(t.TempDir(), "missing"), PublicBaseURL: server.URL})
	snapshot, err := fallback.Refresh(context.Background())
	if err != nil || snapshot.Version != "test-1" || state.totalRequests() == 0 {
		t.Fatalf("fallback refresh = %+v, %v, requests=%d", snapshot, err, state.totalRequests())
	}
	// 本地可用时不访问 HTTP。
	state.resetRequests()
	localFirst := NewCatalogFromConfig(Config{Dir: dir, PublicBaseURL: server.URL})
	if _, err := localFirst.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if state.totalRequests() != 0 {
		t.Fatalf("HTTP requested even though local dir worked: %+v", state.requests)
	}
	// 仅配置 HTTP 也可用。
	httpOnly := NewCatalogFromConfig(Config{PublicBaseURL: server.URL})
	if snapshot, err := httpOnly.Refresh(context.Background()); err != nil || snapshot.Version != "test-1" {
		t.Fatalf("http-only refresh = %+v, %v", snapshot, err)
	}
	// CacheKey 区分配置。
	if (Config{Dir: "/a"}).CacheKey() == (Config{PublicBaseURL: "https://x"}).CacheKey() {
		t.Fatal("cache key collision")
	}
}
