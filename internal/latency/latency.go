// Package latency performs real url-test style latency measurement:
// it dials THROUGH each proxy node (via the embedded mihomo core) and
// requests a test URL, measuring the end-to-end round trip exactly like
// Clash/Mihomo clients do — not just a TCP handshake to the entry server.
package latency

import (
	"context"
	"fmt"
	"go-sub/internal/appconfig"
	"go-sub/internal/proxy"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/adapter"
	U "github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/log"

	"go-sub/internal/healthcheck"
)

func init() {
	// mihomo logs to stdout on its own; keep the server log clean.
	log.SetLevel(log.SILENT)
}

// DefaultTestURL is the standard zero-body latency probe used by Clash clients.
const DefaultTestURL = "http://www.gstatic.com/generate_204"

// CNDirectTestURL 是国内直连可达的 204 探针（小米 connect 服务）。
// 国外部署测国内入口/回国链路节点时用这个才能反映真实可用性。
const CNDirectTestURL = "http://connect.rom.miui.com/generate_204"

// ResolveTestURL 根据请求的 testURL 参数解析实际探针：
//   - ""           → 全局默认（config health_test_url，默认 gstatic）
//   - "auto"       → 按节点区域：国内入口节点用国内探针，其他用默认探针
//   - 其他         → 原样使用
// 返回 (默认探针, 是否 auto)。
func ResolveTestURL(testURL string) (string, bool) {
	if testURL == "auto" {
		def := DefaultTestURL
		if cfg := appconfig.Get(); cfg != nil && cfg.HealthTestURL != "" {
			def = cfg.HealthTestURL
		}
		return def, true
	}
	if testURL != "" {
		return testURL, false
	}
	if cfg := appconfig.Get(); cfg != nil && cfg.HealthTestURL != "" {
		return cfg.HealthTestURL, false
	}
	return DefaultTestURL, false
}

// cnProbeURL 返回国内探针 URL（config 可覆盖）。
func cnProbeURL() string {
	if cfg := appconfig.Get(); cfg != nil && cfg.HealthTestURLCN != "" {
		return cfg.HealthTestURLCN
	}
	return CNDirectTestURL
}

// isCNEntryNode 粗判节点是否国内入口（区域码 HK/MO/TW/CN 或国内域名/IP）。
// 国内部署时这些节点通常直连可达，用国外探针测会误报超时；反之亦然。
func isCNEntryNode(nodeName, server string) bool {
	code := proxy.DetectRegion(nodeName, server)
	switch code {
	case "HK", "MO", "TW", "CN":
		return true
	}
	return false
}

// defaultExpectedStatus accepts any 2xx response (some nodes return 200 instead of 204).
const defaultExpectedStatus = "200-299"

// TestNode dials through a single proxy node and measures the HTTP round trip
// to testURL. The returned NodeResult carries TestType "url".
func TestNode(proxy map[string]interface{}, testURL string, timeout time.Duration) healthcheck.NodeResult {
	return testNodeAuto(proxy, testURL, timeout, false)
}

// TestNodeAuto is TestNode with auto probe selection (国内入口节点自动换国内探针).
func TestNodeAuto(proxyMap map[string]interface{}, testURL string, timeout time.Duration, autoMode bool) healthcheck.NodeResult {
	return testNodeAuto(proxyMap, testURL, timeout, autoMode)
}

func testNodeAuto(proxyMap map[string]interface{}, testURL string, timeout time.Duration, autoMode bool) healthcheck.NodeResult {
	name := fieldStr(proxyMap, "name")
	server := fieldStr(proxyMap, "server")
	port := fieldInt(proxyMap, "port")

	res := healthcheck.NodeResult{
		Name:     name,
		Server:   server,
		Port:     port,
		Alive:    false,
		Latency:  -1,
		TestType: "url",
	}
	if autoMode && isCNEntryNode(name, server) {
		testURL = cnProbeURL()
	}
	if testURL == "" {
		testURL = DefaultTestURL
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}

	p, err := adapter.ParseProxy(proxyMap)
	if err != nil {
		res.Error = fmt.Sprintf("unsupported proxy config: %v", err)
		return res
	}

	expected, err := U.NewUnsignedRanges[uint16](defaultExpectedStatus)
	if err != nil {
		res.Error = fmt.Sprintf("bad expected status: %v", err)
		return res
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	delay, err := p.URLTest(ctx, testURL, expected)
	if err != nil || delay == 0 {
		if err == nil {
			err = fmt.Errorf("no delay measured")
		}
		res.Error = err.Error()
		return res
	}

	res.Alive = true
	res.Latency = int64(delay)
	return res
}

// TestNodes batch-tests proxies through the proxy channel itself.
// maxConcurrent <= 0 defaults to 8 (url tests are heavier than TCP checks).
func TestNodes(proxies []map[string]interface{}, testURL string, timeout time.Duration, maxConcurrent int) []healthcheck.NodeResult {
	return TestNodesProgress(proxies, testURL, timeout, maxConcurrent, nil)
}

// TestNodesProgress is TestNodes with an optional (done, total) progress callback.
// testURL == "auto" 时按节点区域自动选择探针。
func TestNodesProgress(proxies []map[string]interface{}, testURL string, timeout time.Duration, maxConcurrent int, onProgress func(done, total int)) []healthcheck.NodeResult {
	if maxConcurrent <= 0 {
		maxConcurrent = 8
	}
	resolvedURL, autoMode := ResolveTestURL(testURL)
	results := make([]healthcheck.NodeResult, len(proxies))
	var done atomic.Int64
	var wg sync.WaitGroup
	sem := make(chan struct{}, maxConcurrent)

	for i, p := range proxies {
		wg.Add(1)
		go func(idx int, proxyMap map[string]interface{}) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[idx] = testNodeAuto(proxyMap, resolvedURL, timeout, autoMode)
			if onProgress != nil {
				n := done.Add(1)
				onProgress(int(n), len(proxies))
			}
		}(i, p)
	}
	wg.Wait()
	return results
}

func fieldStr(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		return fmt.Sprintf("%v", v)
	}
	return ""
}

func fieldInt(m map[string]interface{}, key string) int {
	if v, ok := m[key]; ok {
		switch val := v.(type) {
		case int:
			return val
		case float64:
			return int(val)
		case string:
			var n int
			fmt.Sscanf(val, "%d", &n)
			return n
		}
	}
	return 0
}
