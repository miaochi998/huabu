package characterstudio

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func writeTestAsset(t *testing.T, root, relative string, data []byte) string {
	t.Helper()
	target := filepath.Join(root, "assets", filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return target
}

func TestOpenAssetReadsLocalMountedDirectory(t *testing.T) {
	root := t.TempDir()
	writeTestAsset(t, root, "r/m/f71f.webp", []byte("local-image-bytes"))
	cfg := Config{Dir: filepath.Join(root, "catalogs")}
	data, err := cfg.OpenAsset(context.Background(), "/yizi/assets/r/m/f71f.webp", 0)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "local-image-bytes" {
		t.Fatalf("asset bytes = %q", data)
	}
	// 本地优先：即使配置了 HTTP，也先读挂载目录，不发起网络请求。
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(writer, "should not be called", http.StatusInternalServerError)
	}))
	defer server.Close()
	cfg.PublicBaseURL = server.URL
	if _, err := cfg.OpenAsset(context.Background(), "/yizi/assets/r/m/f71f.webp", 0); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 0 {
		t.Fatalf("local asset read fell back to HTTP: %d requests", requests.Load())
	}
}

func TestOpenAssetRejectsInvalidAndEscapingPaths(t *testing.T) {
	root := t.TempDir()
	writeTestAsset(t, root, "r/m/f71f.webp", []byte("ok"))
	if err := os.WriteFile(filepath.Join(root, "secret.webp"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 软链指向 assets 根目录之外必须拒绝。
	if err := os.MkdirAll(filepath.Join(root, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "secret.webp"), filepath.Join(root, "assets", "escape.webp")); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Dir: filepath.Join(root, "catalogs")}
	for _, raw := range []string{
		"", "https://example.com/yizi/assets/r/m/f71f.webp", "//example.com/yizi/assets/r/m/f71f.webp",
		"/yizi/assets/../secret.webp", "/yizi/assets/r/../../secret.webp", "/yizi/assets/r/m/f71f.webp?x=1",
		"/yizi/assets/r/m/f71f.webp#frag", "/yizi/assets/r\\m\\f71f.webp", "/yizi/assets/%2e%2e/secret.webp",
		"/yizi/assets/escape.webp", "/yizi/assets/", "/yizi/assets/missing.webp", "/yizi/catalogs/current/manifest.json",
	} {
		if _, err := cfg.OpenAsset(context.Background(), raw, 0); err == nil {
			t.Errorf("OpenAsset(%q) accepted invalid path", raw)
		}
	}
}

func TestOpenAssetEnforcesSizeLimit(t *testing.T) {
	root := t.TempDir()
	writeTestAsset(t, root, "r/m/big.webp", []byte("0123456789"))
	cfg := Config{Dir: filepath.Join(root, "catalogs")}
	if _, err := cfg.OpenAsset(context.Background(), "/yizi/assets/r/m/big.webp", 10); err != nil {
		t.Fatalf("exact limit rejected: %v", err)
	}
	if _, err := cfg.OpenAsset(context.Background(), "/yizi/assets/r/m/big.webp", 9); err == nil || !strings.Contains(err.Error(), "大小限制") {
		t.Fatalf("oversized local asset error = %v", err)
	}
	// 默认上限（不传或超过 MaxAssetBytes 时按 MaxAssetBytes 限制）。
	if _, err := cfg.OpenAsset(context.Background(), "/yizi/assets/r/m/big.webp", -1); err != nil {
		t.Fatalf("negative maxBytes should use default limit: %v", err)
	}
}

func TestOpenAssetFallsBackToSameOriginHTTP(t *testing.T) {
	root := t.TempDir()
	data := []byte("http-image-bytes-0123456789")
	var requests atomic.Int64
	var lastPath string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		lastPath = request.URL.Path
		switch request.URL.Path {
		case "/yizi/assets/r/m/f71f.webp":
			_, _ = writer.Write(data)
		case "/yizi/assets/r/m/redirect.webp":
			http.Redirect(writer, request, "/yizi/assets/r/m/f71f.webp", http.StatusFound)
		case "/yizi/assets/r/m/empty.webp":
			_, _ = writer.Write(nil)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	// 本地目录缺失时回退同源 HTTP。
	cfg := Config{Dir: filepath.Join(root, "catalogs"), PublicBaseURL: server.URL}
	got, err := cfg.OpenAsset(context.Background(), "/yizi/assets/r/m/f71f.webp", 0)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) || lastPath != "/yizi/assets/r/m/f71f.webp" {
		t.Fatalf("http asset = %q path=%q", got, lastPath)
	}
	// 只配置 HTTP 也可用。
	httpOnly := Config{PublicBaseURL: server.URL}
	if _, err := httpOnly.OpenAsset(context.Background(), "/yizi/assets/r/m/f71f.webp", 0); err != nil {
		t.Fatal(err)
	}
	// 大小限制。
	if _, err := httpOnly.OpenAsset(context.Background(), "/yizi/assets/r/m/f71f.webp", 5); err == nil || !strings.Contains(err.Error(), "大小限制") {
		t.Fatalf("oversized http asset error = %v", err)
	}
	// 拒绝重定向。
	if _, err := httpOnly.OpenAsset(context.Background(), "/yizi/assets/r/m/redirect.webp", 0); err == nil {
		t.Fatal("redirect accepted")
	}
	if _, err := httpOnly.OpenAsset(context.Background(), "/yizi/assets/r/m/missing.webp", 0); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("missing asset error = %v", err)
	}
	if _, err := httpOnly.OpenAsset(context.Background(), "/yizi/assets/r/m/empty.webp", 0); err == nil {
		t.Fatal("empty asset accepted")
	}
	// 本地优先失败 + HTTP 也失败时给出合并错误，且不回显本地路径。
	both := Config{Dir: filepath.Join(root, "catalogs"), PublicBaseURL: server.URL}
	if _, err := both.OpenAsset(context.Background(), "/yizi/assets/r/m/missing.webp", 0); err == nil || strings.Contains(err.Error(), root) {
		t.Fatalf("combined error = %v", err)
	}
	// 不合法配置。
	if _, err := (Config{PublicBaseURL: "ftp://example.com"}).OpenAsset(context.Background(), "/yizi/assets/r/m/f71f.webp", 0); err == nil {
		t.Fatal("ftp base URL accepted")
	}
	if _, err := (Config{}).OpenAsset(context.Background(), "/yizi/assets/r/m/f71f.webp", 0); err == nil {
		t.Fatal("unconfigured asset reader accepted")
	}
}
