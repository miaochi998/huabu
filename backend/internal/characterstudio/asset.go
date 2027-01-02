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
	"strings"
	"time"
)

const (
	// AssetURLPrefix 是目录参考图固定前缀；工具不接受任何其他来源的图片地址。
	AssetURLPrefix = "/yizi/assets/"
	// MaxAssetBytes 是单张参考图的默认读取上限（20MB）。
	MaxAssetBytes int64 = 20 << 20

	assetHTTPTimeout = 20 * time.Second
)

// OpenAsset 按当前环境配置读取目录参考图字节；先读本地只读挂载（<catalogDir>/../assets），
// 失败时回退 CANVAS_PUBLIC_BASE_URL 同源 HTTP。只接受 /yizi/assets/ 开头的站内路径。
func OpenAsset(ctx context.Context, imageURL string, maxBytes int64) ([]byte, error) {
	return ConfigFromEnv().OpenAsset(ctx, imageURL, maxBytes)
}

// OpenAsset 用当前配置读取参考图字节；maxBytes<=0 或超过 MaxAssetBytes 时按 MaxAssetBytes 限制。
func (c Config) OpenAsset(ctx context.Context, imageURL string, maxBytes int64) ([]byte, error) {
	assetPath, err := validateAssetURL(imageURL)
	if err != nil {
		return nil, err
	}
	if maxBytes <= 0 || maxBytes > MaxAssetBytes {
		maxBytes = MaxAssetBytes
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var localErr, httpErr error
	dir := strings.TrimSpace(c.Dir)
	if dir != "" {
		data, err := readLocalAsset(dir, assetPath, maxBytes)
		if err == nil {
			return data, nil
		}
		localErr = err
	}
	if base := strings.TrimSpace(c.PublicBaseURL); base != "" {
		data, err := fetchHTTPAsset(ctx, base, assetPath, maxBytes)
		if err == nil {
			return data, nil
		}
		httpErr = err
	}
	if localErr == nil && httpErr == nil {
		return nil, errors.New("参考图资源目录未配置")
	}
	if httpErr != nil && localErr != nil {
		return nil, fmt.Errorf("读取参考图失败：%v；HTTP 回退也失败：%v", localErr, httpErr)
	}
	if localErr != nil {
		return nil, fmt.Errorf("读取参考图失败：%v", localErr)
	}
	return nil, fmt.Errorf("读取参考图失败：%v", httpErr)
}

// validateAssetURL 拒绝前缀不符、查询串/片段、反斜杠、控制字符与路径穿越（含百分号编码形式）。
func validateAssetURL(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if !strings.HasPrefix(value, AssetURLPrefix) {
		return "", errors.New("参考图地址不合法：只接受 /yizi/assets/ 下的目录资源")
	}
	if strings.ContainsAny(value, "?#\\") || strings.Contains(value, "..") {
		return "", errors.New("参考图地址不合法：不能包含查询串、反斜杠或路径穿越")
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("参考图地址不合法")
		}
	}
	decoded, err := url.PathUnescape(value)
	if err != nil {
		return "", errors.New("参考图地址不合法：百分号编码无效")
	}
	if strings.Contains(decoded, "..") || strings.ContainsAny(decoded, "?#\\") {
		return "", errors.New("参考图地址不合法：不能包含查询串、反斜杠或路径穿越")
	}
	if !strings.HasPrefix(decoded, AssetURLPrefix) {
		return "", errors.New("参考图地址不合法")
	}
	return value, nil
}

func readAssetLimited(reader io.Reader, maxBytes int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, errors.New("读取参考图失败")
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("参考图超过大小限制（%d 字节）", maxBytes)
	}
	if len(data) == 0 {
		return nil, errors.New("参考图内容为空")
	}
	return data, nil
}

// readLocalAsset 从 <catalogDir>/../assets 读取参考图；解析软链后必须仍位于 assets 根目录内。
func readLocalAsset(catalogDir, assetPath string, maxBytes int64) ([]byte, error) {
	assetsRoot := filepath.Join(filepath.Clean(catalogDir), "..", "assets")
	resolvedRoot, err := filepath.EvalSymlinks(assetsRoot)
	if err != nil {
		return nil, errors.New("参考图本地目录不可用")
	}
	relative := strings.TrimPrefix(assetPath, AssetURLPrefix)
	target := filepath.Join(assetsRoot, filepath.FromSlash(relative))
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		return nil, errors.New("参考图文件不存在或不可读")
	}
	relativeToRoot, err := filepath.Rel(resolvedRoot, resolved)
	if err != nil || relativeToRoot == ".." || strings.HasPrefix(relativeToRoot, ".."+string(filepath.Separator)) || filepath.IsAbs(relativeToRoot) {
		return nil, errors.New("参考图地址不合法")
	}
	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() {
		return nil, errors.New("参考图文件不存在或不可读")
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("参考图超过大小限制（%d 字节）", maxBytes)
	}
	file, err := os.Open(resolved)
	if err != nil {
		return nil, errors.New("参考图文件不存在或不可读")
	}
	defer file.Close()
	return readAssetLimited(file, maxBytes)
}

// fetchHTTPAsset 从同源公开地址读取参考图；拒绝重定向，避免被引导到其他主机或路径。
func fetchHTTPAsset(ctx context.Context, baseURL, assetPath string, maxBytes int64) ([]byte, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("参考图公开站点地址未配置或格式不正确")
	}
	client := &http.Client{
		Timeout:       assetHTTPTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, trimmed+assetPath, nil)
	if err != nil {
		return nil, errors.New("构造参考图请求失败")
	}
	request.Header.Set("Accept", "image/*")
	response, err := client.Do(request)
	if err != nil {
		return nil, errors.New("请求参考图失败或超时")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("参考图返回状态 %d", response.StatusCode)
	}
	if response.ContentLength > maxBytes {
		return nil, fmt.Errorf("参考图超过大小限制（%d 字节）", maxBytes)
	}
	return readAssetLimited(response.Body, maxBytes)
}
