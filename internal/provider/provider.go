package provider

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"go-sub/internal/appconfig"
	"go-sub/internal/cache"
	"go-sub/internal/parser"
	"go-sub/internal/source"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Predefined User-Agent presets for subscription fetching.
var UAPresets = map[string]string{
	"clash":        "clash-verge/v2.2.0 Mihomo/1.18.1",
	"mihomo":       "Mihomo/1.18.1",
	"surge":        "Surge/5.0",
	"shadowrocket": "Shadowrocket/1908 CFNetwork/1404.0.5",
	"quantumult":   "Quantumult%20X/1.3.0",
	"loon":         "Loon/3.2.4",
	"browser":      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
}

// DefaultRetryCount is the number of retries for transient network errors.
const DefaultRetryCount = 2

// DefaultRetryBackoff is the base delay between retries (doubles each attempt).
var DefaultRetryBackoff = time.Second

// 包级共享 HTTP client：复用 keep-alive 连接池，避免每个请求新建 client/Transport。
// insecure 变体用于 TLS 证书校验失败时的降级重试。
var (
	httpClientSecure = &http.Client{
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			MaxIdleConns:          64,
			MaxIdleConnsPerHost:   8,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
		},
	}
	httpClientInsecure = &http.Client{
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			MaxIdleConns:          32,
			MaxIdleConnsPerHost:   8,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			TLSClientConfig:       &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // 降级重试专用
		},
	}
)

// 出站代理专用 client：配置了 fetch_proxy 时使用（国内拉境外订阅）。
// 按配置惰性重建，配置变更后自动跟随。
var (
	fetchProxyMu        sync.Mutex
	fetchProxyCurrent   string
	fetchProxyClientPtr *http.Client
)

// FetchProxyConfigured reports whether a dedicated fetch proxy is configured.
func FetchProxyConfigured() bool {
	if cfg := appconfig.Get(); cfg != nil {
		return cfg.FetchProxy != ""
	}
	return false
}

// fetchProxyClient returns a client whose Transport routes through the configured
// outbound proxy. Rebuilt only when the proxy URL changes.
func fetchProxyClient(insecure bool) (*http.Client, error) {
	px := appconfig.Get().FetchProxy
	fetchProxyMu.Lock()
	defer fetchProxyMu.Unlock()
	if fetchProxyClientPtr != nil && fetchProxyCurrent == px && !insecure {
		return fetchProxyClientPtr, nil
	}
	u, err := url.Parse(px)
	if err != nil {
		return nil, fmt.Errorf("invalid fetch_proxy URL: %w", err)
	}
	tr := &http.Transport{
		Proxy:                 http.ProxyURL(u),
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}
	if insecure {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // 降级重试专用
	}
	c := &http.Client{Transport: tr}
	if !insecure {
		fetchProxyClientPtr = c
		fetchProxyCurrent = px
	}
	return c, nil
}

// GetRequestUA returns the User-Agent to use, from config or default.
func GetRequestUA() string {
	cfg := appconfig.Get()
	if cfg != nil && cfg.RequestUA != "" {
		if ua, ok := UAPresets[cfg.RequestUA]; ok {
			return ua
		}
		return cfg.RequestUA
	}
	return UAPresets["clash"]
}

// CachedItem stores the raw HTTP response for disk caching.
type CachedItem struct {
	Body   []byte
	Status int
}

// parsedCacheKey 返回解析结果缓存 key（"parsed:" 前缀 + 原始 key）。
// 解析后的 config map 命中可避免重复 YAML parse（200 节点 ≈ 45µs/92KB alloc，万级节点更高）。
// 注意：返回的 map 是共享引用，调用方（pipeline/converters）约定只读不修改；
// filter/renamer 需要写节点时走 parser.ParseYAML 的新副本（见 RunCached 缓存链）。
func parsedCacheKey(key string) string { return "parsed:" + key }

// ProxyCount returns the number of proxies in a parsed config map.
func ProxyCount(config map[string]interface{}) int {
	if config == nil || config["proxies"] == nil {
		return 0
	}
	proxies, ok := config["proxies"].([]interface{})
	if !ok {
		return 0
	}
	return len(proxies)
}

// FetchAndParseYAML fetches and parses a source URL with caching and retry.
// Uses context.Background() and DefaultRetryCount retries.
func FetchAndParseYAML(yamlURL string) (map[string]interface{}, int, int64, bool, error) {
	ua := source.UAForRuntimeURL(yamlURL)
	return fetchAndParseYAML(context.Background(), yamlURL, false, ua, DefaultRetryCount)
}

// FetchAndParseYAMLForce forces a fresh fetch (skips cache) with retry.
func FetchAndParseYAMLForce(yamlURL string) (map[string]interface{}, int, int64, bool, error) {
	ua := source.UAForRuntimeURL(yamlURL)
	return fetchAndParseYAML(context.Background(), yamlURL, true, ua, DefaultRetryCount)
}

// FetchAndParseYAMLCtx fetches with a caller-provided context and retry count.
func FetchAndParseYAMLCtx(ctx context.Context, yamlURL string, maxRetries int) (map[string]interface{}, int, int64, bool, error) {
	ua := source.UAForRuntimeURL(yamlURL)
	return fetchAndParseYAML(ctx, yamlURL, false, ua, maxRetries)
}

// fetchAndParseYAML is the core implementation with context, caching, and retry.
func fetchAndParseYAML(ctx context.Context, yamlURL string, skipCache bool, overrideUA string, maxRetries int) (map[string]interface{}, int, int64, bool, error) {
	// --- data: URL (local content) ---
	if strings.HasPrefix(yamlURL, "data:") {
		return parseDataURL(ctx, yamlURL)
	}

	// --- Cache lookup ---
	if !skipCache {
		// 1) 解析结果缓存命中：跳过 YAML parse
		if v, found := cache.Get(parsedCacheKey(yamlURL)); found {
			if config, ok := v.(map[string]interface{}); ok {
				return config, http.StatusOK, 0, true, nil
			}
		}
		// 2) 原始 body 缓存命中：解析后写入 parsed 缓存
		if cached, found := cache.Get(yamlURL); found {
			if item, ok := cached.(CachedItem); ok {
				start := time.Now()
				config, err := parser.ParseYAML(item.Body)
				latency := time.Since(start).Milliseconds()
				if err != nil {
					return nil, item.Status, latency, true, err
				}
				cache.Set(parsedCacheKey(yamlURL), config, time.Duration(appconfig.Get().CacheTTLMinutes)*time.Minute)
				return config, item.Status, latency, true, nil
			}
		}
		// Cache expired: serve the stale body immediately and refresh in the
		// background, so slow/dead sources never block subscriptions or
		// health checks. First-ever fetch still goes to the network.
		if stale, found := cache.GetStale(yamlURL); found {
			if item, ok := stale.(CachedItem); ok {
				go refreshSourceInBackground(yamlURL, overrideUA, maxRetries)
				start := time.Now()
				config, err := parser.ParseYAML(item.Body)
				latency := time.Since(start).Milliseconds()
				if err != nil {
					return nil, item.Status, latency, true, err
				}
				cache.Set(parsedCacheKey(yamlURL), config, time.Duration(appconfig.Get().CacheTTLMinutes)*time.Minute)
				return config, item.Status, latency, true, nil
			}
		}
	}

	// --- HTTP fetch with retry ---
	ua := GetRequestUA()
	if overrideUA != "" {
		if preset, ok := UAPresets[overrideUA]; ok {
			ua = preset
		} else {
			ua = overrideUA
		}
	}

	var (
		lastErr  error
		lastStat int
		body     []byte
		latency  int64
	)

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			backoff := DefaultRetryBackoff * (1 << (attempt - 1)) // 1s, 2s, 4s...
			select {
			case <-ctx.Done():
				return nil, 0, 0, false, ctx.Err()
			case <-time.After(backoff):
			}
		}

		config, status, lat, cached, err := doHTTPRequest(ctx, yamlURL, ua)
		if err == nil {
			return config, status, lat, cached, nil
		}

		lastErr = err
		lastStat = status
		if lat > 0 {
			latency = lat
		}

		// Don't retry on client errors (4xx) — the server won't give a different answer.
		if status >= 400 && status < 500 {
			break
		}
		// Don't retry if context was cancelled.
		if ctx.Err() != nil {
			return nil, lastStat, latency, false, ctx.Err()
		}
	}

	if body == nil {
		return nil, lastStat, latency, false, lastErr
	}
	return nil, lastStat, latency, false, lastErr
}

// doHTTPRequest performs a single HTTP GET, parses and caches the result.
// On TLS certificate errors, automatically retries once with InsecureSkipVerify.
func doHTTPRequest(ctx context.Context, yamlURL, ua string) (map[string]interface{}, int, int64, bool, error) {
	config, status, latency, cached, err := doHTTPRequestOnce(ctx, yamlURL, ua, false)
	if err != nil && isTLSError(err) {
		// Retry with TLS verification disabled
		config, status, latency, cached, err = doHTTPRequestOnce(ctx, yamlURL, ua, true)
	}
	return config, status, latency, cached, err
}

// Background refresh dedup: many concurrent requests may hit the same expired
// source; only one refresh runs at a time per URL.
var (
	refreshMu      sync.Mutex
	refreshOngoing = make(map[string]bool)
)

// refreshSourceInBackground re-fetches an expired source off the hot path and
// updates its cache entry. Used by stale-while-revalidate.
func refreshSourceInBackground(yamlURL, overrideUA string, maxRetries int) {
	refreshMu.Lock()
	if refreshOngoing[yamlURL] {
		refreshMu.Unlock()
		return
	}
	refreshOngoing[yamlURL] = true
	refreshMu.Unlock()
	defer func() {
		refreshMu.Lock()
		delete(refreshOngoing, yamlURL)
		refreshMu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	ua := GetRequestUA()
	if overrideUA != "" {
		if preset, ok := UAPresets[overrideUA]; ok {
			ua = preset
		} else {
			ua = overrideUA
		}
	}

	config, status, lat, _, err := doHTTPRequest(ctx, yamlURL, ua)
	if err != nil {
		slog.Warn("background source refresh failed", "url", yamlURL, "status", status, "error", err)
		return
	}
	slog.Info("background source refreshed", "url", yamlURL, "status", status, "nodes", ProxyCount(config), "latency_ms", lat)
}

// doHTTPRequestOnce performs a single HTTP GET attempt.
func doHTTPRequestOnce(ctx context.Context, yamlURL, ua string, skipTLSVerify bool) (map[string]interface{}, int, int64, bool, error) {
	client := httpClientSecure
	if skipTLSVerify {
		client = httpClientInsecure
	}
	// 出站代理优先：配置了 fetch_proxy 的部署（如国内拉境外订阅）所有请求走代理；
	// TLS 降级重试同样经代理。未配置时回退到 client 的 ProxyFromEnvironment。
	if FetchProxyConfigured() {
		var err error
		client, err = fetchProxyClient(skipTLSVerify)
		if err != nil {
			return nil, 0, 0, false, err
		}
	}
	// 单请求超时用 context 控制（共享 client 不能设 Timeout，否则会取消其他在途请求）
	timeout := time.Duration(appconfig.Get().HTTPTimeoutSec) * time.Second
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "GET", yamlURL, nil)
	if err != nil {
		return nil, 0, 0, false, err
	}
	req.Header.Set("User-Agent", ua)

	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		return nil, 0, latency, false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, latency, false, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, latency, false, fmt.Errorf("HTTP request failed with status code: %d", resp.StatusCode)
	}

	// Cache the successful response
	cache.SetWithDisk(yamlURL, CachedItem{Body: body, Status: resp.StatusCode}, time.Duration(appconfig.Get().CacheTTLMinutes)*time.Minute)

	// Invalidate filter caches because the source data has changed
	cache.DeleteByPrefix("filter:")
	cache.DeleteByPrefix("parsed:") // 旧解析结果作废

	config, err := parser.ParseYAML(body)
	if err != nil {
		return nil, resp.StatusCode, latency, false, err
	}
	cache.Set(parsedCacheKey(yamlURL), config, time.Duration(appconfig.Get().CacheTTLMinutes)*time.Minute)

	return config, resp.StatusCode, latency, false, nil
}

// isTLSError checks if an error is caused by TLS/certificate verification failure.
func isTLSError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "certificate") ||
		strings.Contains(msg, "x509:") ||
		strings.Contains(msg, "TLS handshake")
}

// parseDataURL handles data:text/plain;base64,<content> URLs (local subscriptions).
func parseDataURL(_ context.Context, yamlURL string) (map[string]interface{}, int, int64, bool, error) {
	start := time.Now()
	idx := strings.Index(yamlURL, ",")
	if idx < 0 {
		return nil, 0, 0, false, fmt.Errorf("invalid data url")
	}
	payload := yamlURL[idx+1:]
	var body []byte
	var err error
	if strings.Contains(yamlURL[:idx], ";base64") {
		body, err = base64.StdEncoding.DecodeString(payload)
	} else {
		body = []byte(payload)
	}
	if err != nil {
		return nil, 0, time.Since(start).Milliseconds(), false, err
	}
	cache.SetWithDisk(yamlURL, CachedItem{Body: body, Status: http.StatusOK}, time.Duration(appconfig.Get().CacheTTLMinutes)*time.Minute)
	config, err := parser.ParseYAML(body)
	return config, http.StatusOK, time.Since(start).Milliseconds(), false, err
}
