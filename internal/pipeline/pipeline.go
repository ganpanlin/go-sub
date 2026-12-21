package pipeline

import (
	"context"
	"fmt"
	"go-sub/internal/healthcheck"
	"go-sub/internal/provider"
	"go-sub/internal/routing"
	"go-sub/internal/rule"
	"go-sub/internal/source"
	"log/slog"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

// SourceInfo records the result of fetching a single subscription source.
type SourceInfo struct {
	URL       string `json:"url"`
	Name      string `json:"name"`
	NodeCount int    `json:"node_count"`
	Error     string `json:"error,omitempty"`
}

// Result holds the fully processed subscription data ready for output.
type Result struct {
	Proxies       []map[string]interface{}
	Groups        []interface{}
	RuleProviders map[string]interface{}
	Rules         []string
	Extra         map[string]interface{} // base config from first source (dns, geox-url, etc.)
	Sources       []SourceInfo
	TotalBefore   int // nodes after dedup, before filter
	TotalAfter    int // nodes after filter
	HealthDropped int // nodes removed by health-based filtering (dead / over max latency)
}

// pipelineTimeout bounds one full pipeline run (source fetches dominate).
// Sources that don't finish in time are skipped with an error recorded in
// Sources — partial results beat a multi-minute hang on flaky free sources.
const pipelineTimeout = 60 * time.Second

// Run fetches all sources for a profile, deduplicates, filters, and builds routing config.
// This is the shared data preparation pipeline used by /sub, /simulate, /preview.
func Run(profile *rule.Profile) (*Result, error) {
	return RunCtx(context.Background(), profile)
}

// RunCtx is like Run but accepts a context for cancellation and timeout propagation.
func RunCtx(ctx context.Context, profile *rule.Profile) (*Result, error) {
	ctx, cancel := context.WithTimeout(ctx, pipelineTimeout)
	defer cancel()
	// 1. Resolve source URLs
	startTs := time.Now()
	sourceURLs := source.EnabledRuntimeURLs(profile.Sources)
	sourceNames := source.NameMap()
	slog.Info("pipeline start", "profile", profile.Name, "sources", len(sourceURLs))

	var mergedProxies []interface{}
	var firstConfig map[string]interface{}
	var sources []SourceInfo

	// Track source per proxy for prefix tagging
	type proxyWithSource struct {
		proxy     interface{}
		sourceURL string
	}
	var taggedProxies []proxyWithSource

	// 2. Fetch and parse each source (parallel, max 8 concurrent)
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)

	for _, u := range sourceURLs {
		url := u
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			config, status, latency, isCached, err := provider.FetchAndParseYAMLCtx(ctx, url, provider.DefaultRetryCount)
			_ = status
			_ = latency
			_ = isCached

			si := SourceInfo{
				URL:       displayURL(url),
				Name:      sourceNames[url],
				NodeCount: provider.ProxyCount(config),
			}
			if err != nil {
				si.Error = err.Error()
			}

			slog.Debug("source fetched", "url", displayURL(url), "ok", err == nil, "nodes", si.NodeCount, "ms", time.Since(startTs).Milliseconds())
			mu.Lock()
			sources = append(sources, si)
			if err == nil {
				if firstConfig == nil && config != nil {
					firstConfig = config
				}
				if config != nil && config["proxies"] != nil {
					if proxies, ok := config["proxies"].([]interface{}); ok {
						for _, p := range proxies {
							taggedProxies = append(taggedProxies, proxyWithSource{proxy: p, sourceURL: url})
						}
						mergedProxies = append(mergedProxies, proxies...)
					}
				}
			}
			mu.Unlock()
		}()
	}
	wg.Wait()

	slog.Debug("pipeline fetch phase done", "profile", profile.Name, "elapsed_ms", time.Since(startTs).Milliseconds())
	if firstConfig == nil {
		return nil, fmt.Errorf("no valid configuration found")
	}
	if len(mergedProxies) == 0 {
		return nil, fmt.Errorf("no proxies found")
	}

	// 3. Deduplicate + validate
	t0 := time.Now()
	mergedProxies = dedup(mergedProxies)
	mergedProxies = validate(mergedProxies)
	totalBefore := len(mergedProxies)
	slog.Debug("pipeline dedup done", "nodes", totalBefore, "ms", time.Since(t0).Milliseconds())

	// 3.5 Health-based filtering: drop dead nodes and nodes over the latency threshold
	// based on the last persisted health check (see /api/health-check).
	mergedProxies, healthDropped := applyHealthFilter(mergedProxies, profile)
	slog.Debug("pipeline health filter done", "dropped", healthDropped, "left", len(mergedProxies), "ms", time.Since(t0).Milliseconds())

	// 4. Apply profile rule engine (filter, rename, sort, etc.)
	engine, err := rule.NewEngine(profile)
	if err != nil {
		return nil, fmt.Errorf("rule engine error: %w", err)
	}
	filteredProxies := engine.Process(mergedProxies)
	slog.Debug("pipeline engine done", "nodes", len(filteredProxies), "ms", time.Since(t0).Milliseconds())

	// 4.5 Latency sort: fastest first, then unchecked, then dead (rule engine ignores "latency")
	if profile.SortBy == "latency" {
		sortByLatency(filteredProxies)
	}
	slog.Debug("pipeline sort done", "ms", time.Since(t0).Milliseconds())

	// 5. Apply source prefix
	if profile.SourcePrefix != "" && profile.SourcePrefix != "off" {
		proxySourceMap := map[string]string{}
		for _, tp := range taggedProxies {
			if pm, ok := tp.proxy.(map[string]interface{}); ok {
				key := fmt.Sprintf("%v:%v:%v", pm["type"], pm["server"], pm["port"])
				proxySourceMap[key] = tp.sourceURL
			}
		}
		for _, p := range filteredProxies {
			if pm, ok := p.(map[string]interface{}); ok {
				key := fmt.Sprintf("%v:%v:%v", pm["type"], pm["server"], pm["port"])
				if srcURL, found := proxySourceMap[key]; found {
					prefix := getSourcePrefix(srcURL, sourceNames[srcURL], profile.SourcePrefix)
					name := fmt.Sprintf("%v", pm["name"])
					pm["name"] = prefix + name
				}
			}
		}
	}

	// 6. Convert to []map[string]interface{}
	proxyMaps := make([]map[string]interface{}, len(filteredProxies))
	for i, p := range filteredProxies {
		if pm, ok := p.(map[string]interface{}); ok {
			proxyMaps[i] = pm
		}
	}

	// 7. Build routing config (proxy-groups, rule-providers, rules)
	rp := routing.GetManager().GetEffective(profile.RoutingID)
	proxyNames := getNames(filteredProxies)
	groups, ruleProviders, rules := routing.BuildConfig(rp, proxyNames)
	slog.Debug("pipeline routing done", "groups", len(groups), "rules", len(rules), "ms", time.Since(t0).Milliseconds())

	// 8. Extra config (base config from first source)
	extra := make(map[string]interface{})
	if firstConfig != nil {
		for k, v := range firstConfig {
			extra[k] = v
		}
	}

	slog.Info("pipeline done", "profile", profile.Name, "total_ms", time.Since(startTs).Milliseconds())
	return &Result{
		Proxies:       proxyMaps,
		Groups:        groups,
		RuleProviders: ruleProviders,
		Rules:         rules,
		Extra:         extra,
		Sources:       sources,
		TotalBefore:   totalBefore,
		TotalAfter:    len(proxyMaps),
		HealthDropped: healthDropped,
	}, nil
}

// applyHealthFilter drops nodes based on persisted health check results.
// Nodes without any recorded status are kept (conservative: never-checked nodes stay).
// When MaxLatency is set, dead nodes are dropped too (unreachable is worse than slow).
func applyHealthFilter(proxies []interface{}, profile *rule.Profile) (filtered []interface{}, dropped int) {
	if profile.MaxLatency <= 0 && !profile.DropDead {
		return proxies, 0
	}
	snap := healthcheck.Snapshot()
	filtered = make([]interface{}, 0, len(proxies))
	for _, p := range proxies {
		m, ok := p.(map[string]interface{})
		if !ok {
			continue
		}
		st, found := snap[healthcheck.Key(fmt.Sprintf("%v", m["server"]), toInt(m["port"]))]
		if !found {
			filtered = append(filtered, p)
			continue
		}
		if !st.Alive {
			dropped++
			continue
		}
		if profile.MaxLatency > 0 && st.Latency > int64(profile.MaxLatency) {
			dropped++
			continue
		}
		filtered = append(filtered, p)
	}
	return filtered, dropped
}

// sortByLatency orders nodes: alive by latency ascending, then unchecked, then dead.
func sortByLatency(proxies []interface{}) {
	snap := healthcheck.Snapshot()
	sort.SliceStable(proxies, func(i, j int) bool {
		return latencyRank(proxies[i], snap) < latencyRank(proxies[j], snap)
	})
}

// latencyRank returns the sort key for a proxy: alive latency (ms),
// unchecked = MaxInt64-1, dead = MaxInt64.
func latencyRank(p interface{}, snap map[string]healthcheck.StatusEntry) int64 {
	m, ok := p.(map[string]interface{})
	if !ok {
		return math.MaxInt64
	}
	st, found := snap[healthcheck.Key(fmt.Sprintf("%v", m["server"]), toInt(m["port"]))]
	if !found {
		return math.MaxInt64 - 1
	}
	if !st.Alive {
		return math.MaxInt64
	}
	if st.Latency < 0 {
		return math.MaxInt64
	}
	return st.Latency
}

func toInt(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	case string:
		var out int
		fmt.Sscanf(n, "%d", &out)
		return out
	}
	return 0
}

// --- internal helpers ---

func displayURL(url string) string {
	if strings.HasPrefix(url, "data:") {
		return "local://subscription"
	}
	return url
}

func getSourcePrefix(url, name, mode string) string {
	switch mode {
	case "name":
		if name != "" && name != url {
			return name + "-"
		}
		return extractDomain(url) + "-"
	case "domain":
		return extractDomain(url) + "-"
	default:
		return ""
	}
}

func extractDomain(rawURL string) string {
	u := rawURL
	if strings.HasPrefix(u, "https://") {
		u = u[8:]
	} else if strings.HasPrefix(u, "http://") {
		u = u[7:]
	}
	for i := 0; i < len(u); i++ {
		if u[i] == '/' {
			u = u[:i]
			break
		}
	}
	for i := 0; i < len(u); i++ {
		if u[i] == ':' {
			u = u[:i]
			break
		}
	}
	return u
}

func getNames(proxies []interface{}) []string {
	names := make([]string, 0, len(proxies))
	for _, p := range proxies {
		if m, ok := p.(map[string]interface{}); ok {
			names = append(names, fmt.Sprintf("%v", m["name"]))
		}
	}
	return names
}

func dedup(proxies []interface{}) []interface{} {
	seen := make(map[string]struct{}, len(proxies))
	result := make([]interface{}, 0, len(proxies))
	var sb strings.Builder
	for _, p := range proxies {
		if m, ok := p.(map[string]interface{}); ok {
			// strings.Builder 复用，避免每节点一次 Sprintf 分配
			sb.Reset()
			sb.WriteString(fmt.Sprintf("%v", m["type"]))
			sb.WriteByte(':')
			sb.WriteString(fmt.Sprintf("%v", m["server"]))
			sb.WriteByte(':')
			sb.WriteString(fmt.Sprintf("%v", m["port"]))
			key := sb.String()
			if _, dup := seen[key]; !dup {
				seen[key] = struct{}{}
				result = append(result, p)
			}
		}
	}
	return result
}

func validate(proxies []interface{}) []interface{} {
	var result []interface{}
	for _, p := range proxies {
		if m, ok := p.(map[string]interface{}); ok {
			if m["name"] != nil && m["server"] != nil && m["type"] != nil && m["port"] != nil {
				result = append(result, p)
			}
		}
	}
	return result
}
