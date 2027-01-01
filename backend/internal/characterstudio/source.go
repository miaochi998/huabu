package characterstudio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	// EnvCatalogDir 指向只读目录根（其下应有 current/manifest.json 与各库 JSON）。
	EnvCatalogDir = "CANVAS_CHARACTER_CATALOG_DIR"
	// EnvPublicBaseURL 是同源 HTTP 回退的站点根地址（如 https://huabu.bonnei.com）。
	EnvPublicBaseURL = "CANVAS_PUBLIC_BASE_URL"
	// DefaultCatalogDir 是容器内只读挂载的默认位置；仅在未显式配置环境变量且该目录存在时使用。
	DefaultCatalogDir = "/srv/yizi/catalogs"

	maxManifestBytes = 1 << 20  // manifest 当前约 3.6KB；留足扩展余量
	maxLibraryBytes  = 16 << 20 // 单库最大 ghil.json 约 2.2MB；上限 16MB
	httpTimeout      = 15 * time.Second
)

// catalogFilePattern 只允许 manifest.libraries[].file 是当前目录下的 basename JSON 文件名。
var catalogFilePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.json$`)

// Source 是只读目录来源。name 仅可能是 current/manifest.json 或 current/<basename>.json。
type Source interface {
	Fetch(ctx context.Context, name string, maxBytes int64) ([]byte, error)
}

// allowedCatalogPath 校验固定前缀与 basename，杜绝路径穿越与绝对路径。
func allowedCatalogPath(name string) bool {
	if name == "current/manifest.json" {
		return true
	}
	const prefix = "current/"
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	file := strings.TrimPrefix(name, prefix)
	if file == "manifest.json" {
		return false
	}
	return catalogFilePattern.MatchString(file)
}

func readLimited(reader io.Reader, maxBytes int64) ([]byte, error) {
	limited := io.LimitReader(reader, maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, errors.New("读取资源目录文件失败")
	}
	if int64(len(data)) > maxBytes {
		return nil, errors.New("资源目录文件超过大小限制")
	}
	return data, nil
}

// LocalDirSource 从只读目录读取 current 软链下的 manifest 与库 JSON。
type LocalDirSource struct {
	Root string
}

// NewLocalDirSource 创建本地目录来源；Root 不参与任何错误文案回显。
func NewLocalDirSource(root string) *LocalDirSource {
	return &LocalDirSource{Root: filepath.Clean(strings.TrimSpace(root))}
}

func (s *LocalDirSource) Fetch(_ context.Context, name string, maxBytes int64) ([]byte, error) {
	if strings.TrimSpace(s.Root) == "" || s.Root == "." {
		return nil, errors.New("人物角色资源目录未配置")
	}
	if !allowedCatalogPath(name) {
		return nil, errors.New("资源目录文件路径不合法")
	}
	root, err := filepath.EvalSymlinks(s.Root)
	if err != nil {
		return nil, errors.New("人物角色资源目录不可用")
	}
	target := filepath.Join(s.Root, filepath.FromSlash(name))
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		return nil, errors.New("人物角色资源目录文件不存在或不可读")
	}
	// current 软链必须仍指向目录根内部，防止软链被替换到宿主其他路径。
	relative, err := filepath.Rel(root, resolved)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return nil, errors.New("资源目录文件路径不合法")
	}
	file, err := os.Open(resolved)
	if err != nil {
		return nil, errors.New("人物角色资源目录文件不存在或不可读")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, errors.New("读取资源目录文件失败")
	}
	if info.IsDir() {
		return nil, errors.New("资源目录文件不存在或不可读")
	}
	if info.Size() > maxBytes {
		return nil, errors.New("资源目录文件超过大小限制")
	}
	return readLimited(file, maxBytes)
}

// HTTPSource 通过固定同源站点读取 /yizi/catalogs/current/*.json。
type HTTPSource struct {
	baseURL string
	client  *http.Client
}

// NewHTTPSource 校验并创建 HTTP 来源；只接受 http/https 的绝对站点根地址。
func NewHTTPSource(baseURL string, client *http.Client) (*HTTPSource, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil {
		return nil, errors.New("人物角色资源目录的公开站点地址未配置或格式不正确")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("人物角色资源目录的公开站点地址不能带查询参数")
	}
	if client == nil {
		client = &http.Client{
			Timeout: httpTimeout,
		}
	} else {
		copied := *client
		client = &copied
	}
	// 目录是固定静态文件：拒绝任何重定向，避免被引导到其他主机或路径（注入的 client 也不能绕过）。
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &HTTPSource{baseURL: strings.TrimRight(parsed.String(), "/"), client: client}, nil
}

func (s *HTTPSource) Fetch(ctx context.Context, name string, maxBytes int64) ([]byte, error) {
	if s == nil || s.baseURL == "" || s.client == nil {
		return nil, errors.New("人物角色资源目录的 HTTP 回退不可用")
	}
	if !allowedCatalogPath(name) {
		return nil, errors.New("资源目录文件路径不合法")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL+"/yizi/catalogs/"+name, nil)
	if err != nil {
		return nil, errors.New("构造资源目录请求失败")
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Cache-Control", "no-cache")
	response, err := s.client.Do(request)
	if err != nil {
		return nil, errors.New("请求人物角色资源目录失败或超时")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("人物角色资源目录返回状态 %d", response.StatusCode)
	}
	return readLimited(response.Body, maxBytes)
}

// fallbackSource 优先本地只读目录，读取失败时回退同源 HTTP。
type fallbackSource struct {
	primary   Source
	secondary Source
}

func (s fallbackSource) Fetch(ctx context.Context, name string, maxBytes int64) ([]byte, error) {
	data, err := s.primary.Fetch(ctx, name, maxBytes)
	if err == nil {
		return data, nil
	}
	if s.secondary != nil {
		if fallback, fallbackErr := s.secondary.Fetch(ctx, name, maxBytes); fallbackErr == nil {
			return fallback, nil
		}
	}
	return nil, err
}

// errorSource 在来源配置缺失时给出统一可读错误。
type errorSource struct{ err error }

func (s errorSource) Fetch(context.Context, string, int64) ([]byte, error) { return nil, s.err }

// Config 描述目录来源配置；显式传入便于测试，不直接从全局变量取值。
type Config struct {
	Dir           string
	PublicBaseURL string
}

// ConfigFromEnv 读取当前环境变量；CANVAS_CHARACTER_CATALOG_DIR 优先，否则尝试默认挂载目录，
// 都没有时回退 CANVAS_PUBLIC_BASE_URL 的同源 HTTP。
func ConfigFromEnv() Config {
	dir := strings.TrimSpace(os.Getenv(EnvCatalogDir))
	if dir == "" {
		if info, err := os.Stat(DefaultCatalogDir); err == nil && info.IsDir() {
			dir = DefaultCatalogDir
		}
	}
	return Config{Dir: dir, PublicBaseURL: strings.TrimSpace(os.Getenv(EnvPublicBaseURL))}
}

// CacheKey 标识一组来源配置，使不同配置各自持有内存缓存。
func (c Config) CacheKey() string {
	return strings.TrimSpace(c.Dir) + "\x00" + strings.TrimRight(strings.TrimSpace(c.PublicBaseURL), "/")
}

// NewCatalogFromConfig 按配置构造目录加载器。
func NewCatalogFromConfig(cfg Config) *Catalog {
	var httpSource Source
	if strings.TrimSpace(cfg.PublicBaseURL) != "" {
		if source, err := NewHTTPSource(cfg.PublicBaseURL, nil); err == nil {
			httpSource = source
		} else {
			httpSource = errorSource{err: err}
		}
	}
	var source Source
	if dir := strings.TrimSpace(cfg.Dir); dir != "" {
		local := NewLocalDirSource(dir)
		if httpSource != nil {
			source = fallbackSource{primary: local, secondary: httpSource}
		} else {
			source = local
		}
	} else if httpSource != nil {
		source = httpSource
	} else {
		source = errorSource{err: errors.New("人物角色资源目录未配置：需要 CANVAS_CHARACTER_CATALOG_DIR 或 CANVAS_PUBLIC_BASE_URL")}
	}
	return NewCatalog(source)
}
