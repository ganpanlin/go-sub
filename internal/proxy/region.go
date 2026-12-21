package proxy

import (
	"go-sub/internal/geoip"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// RegionShortCode maps Chinese region names to short codes (HK, JP, US, ...).
var RegionShortCode = map[string]string{
	"香港": "HK", "台湾": "TW", "日本": "JP", "韩国": "KR",
	"新加坡": "SG", "美国": "US", "英国": "GB", "德国": "DE",
	"法国": "FR", "印度": "IN", "加拿大": "CA", "澳大利亚": "AU",
	"俄罗斯": "RU", "巴西": "BR", "荷兰": "NL", "菲律宾": "PH",
	"泰国": "TH", "越南": "VN", "马来西亚": "MY", "印尼": "ID",
	"土耳其": "TR", "南非": "ZA", "阿根廷": "AR", "波兰": "PL",
	"乌克兰": "UA", "瑞典": "SE", "瑞士": "CH", "意大利": "IT",
	"西班牙": "ES", "爱尔兰": "IE", "芬兰": "FI", "丹麦": "DK",
	"挪威": "NO", "捷克": "CZ", "罗马尼亚": "RO", "以色列": "IL",
	"阿联酋": "AE", "沙特": "SA", "智利": "CL", "哥伦比亚": "CO",
	"秘鲁": "PE", "墨西哥": "MX", "新西兰": "NZ", "澳门": "MO",
}

// regionKeywords maps short codes to all searchable keywords.
// Includes emoji flags, Chinese names, English names, abbreviations, and city names.
var regionKeywords = map[string][]string{
	"HK": {"香港", "hk", "hongkong", "hong kong", "🇭🇰"},
	"TW": {"台湾", "tw", "taiwan", "🇹🇼"},
	"JP": {"日本", "东京", "大阪", "jp", "japan", "🇯🇵"},
	"KR": {"韩国", "韓國", "首尔", "kr", "korea", "🇰🇷"},
	"SG": {"新加坡", "sg", "singapore", "🇸🇬"},
	"US": {"美国", "洛杉矶", "纽约", "硅谷", "西雅图", "us", "usa", "united states", "america", "🇺🇸"},
	"GB": {"英国", "伦敦", "gb", "uk", "united kingdom", "britain", "🇬🇧"},
	"DE": {"德国", "法兰克福", "deutschland", "de", "germany", "ger", "🇩🇪"},
	"FR": {"法国", "巴黎", "fr", "france", "🇫🇷"},
	"IN": {"印度", "孟买", "in", "india", "🇮🇳"},
	"CA": {"加拿大", "温哥华", "多伦多", "ca", "canada", "🇨🇦"},
	"AU": {"澳大利亚", "悉尼", "墨尔本", "au", "australia", "🇦🇺"},
	"RU": {"俄罗斯", "莫斯科", "ru", "russia", "moscow", "🇷🇺"},
	"BR": {"巴西", "圣保罗", "br", "brazil", "🇧🇷"},
	"NL": {"荷兰", "阿姆斯特丹", "nl", "netherlands", "🇳🇱"},
	"PH": {"菲律宾", "马尼拉", "ph", "philippines", "🇵🇭"},
	"TH": {"泰国", "曼谷", "th", "thailand", "🇹🇭"},
	"VN": {"越南", "胡志明", "vn", "vietnam", "🇻🇳"},
	"MY": {"马来西亚", "my", "malaysia", "🇲🇾"},
	"ID": {"印尼", "雅加达", "id", "indonesia", "🇮🇩"},
	"TR": {"土耳其", "tr", "turkey", "türkiye", "🇹🇷"},
	"ZA": {"南非", "za", "south africa", "🇿🇦"},
	"AR": {"阿根廷", "布宜诺斯", "ar", "argentina", "🇦🇷"},
	"PL": {"波兰", "pl", "poland", "🇵🇱"},
	"UA": {"乌克兰", "ua", "ukraine", "🇺🇦"},
	"SE": {"瑞典", "se", "sweden", "🇸🇪"},
	"CH": {"瑞士", "ch", "switzerland", "🇨🇭"},
	"IT": {"意大利", "米兰", "it", "italy", "🇮🇹"},
	"ES": {"西班牙", "马德里", "es", "spain", "🇪🇸"},
	"IE": {"爱尔兰", "都柏林", "ie", "ireland", "🇮🇪"},
	"FI": {"芬兰", "赫尔辛基", "fi", "finland", "🇫🇮"},
	"DK": {"丹麦", "dk", "denmark", "🇩🇰"},
	"NO": {"挪威", "no", "norway", "🇳🇴"},
	"CZ": {"捷克", "cz", "czech", "🇨🇿"},
	"RO": {"罗马尼亚", "ro", "romania", "🇷🇴"},
	"IL": {"以色列", "il", "israel", "🇮🇱"},
	"AE": {"阿联酋", "迪拜", "ae", "uae", "🇦🇪"},
	"SA": {"沙特", "sa", "saudi", "🇸🇦"},
	"CL": {"智利", "cl", "chile", "🇨🇱"},
	"CO": {"哥伦比亚", "co", "colombia", "🇨🇴"},
	"PE": {"秘鲁", "pe", "peru", "🇵🇪"},
	"MX": {"墨西哥", "mx", "mexico", "🇲🇽"},
	"NZ": {"新西兰", "nz", "new zealand", "🇳🇿"},
	"MO": {"澳门", "mo", "macau", "macao", "🇲🇴"},
}

// allKeywordsFlat is a sorted list of all keywords, longest first, for efficient stripping.
var allKeywordsFlat []string

// kwEntry 是预计算的关键词条目：避免热路径每节点每关键词重复 ToLower/rune 切片。
type kwEntry struct {
	kw         string // 原始关键词
	lower      string // 预小写化
	lowerRunes []rune // 预小写化的 rune 切片（StripRegionKeywords 位置对比用）
	runes      []rune // 原始关键词的 rune 切片
	nonASCII   bool   // 含非 ASCII（中文/emoji），匹配时用子串而非词边界
}

// allKeywordEntries 按关键词 rune 长度降序排序（长词优先，匹配更具体），
// 同时让 detectRegionFromName 的匹配顺序从 map 随机序变为确定性。
var allKeywordEntries []kwEntry

// entryCode[i] 是 allKeywordEntries[i] 对应的区域短码。
var entryCode []string

// stripSepRe 预编译：StripRegionKeywords 的分隔符归一化（原来每节点 MustCompile 一次）。
var stripSepRe = regexp.MustCompile(`[\s_\-+|:：]+`)

// nameSplitRe 预编译：getRegionFromNode 的名称切分。
var nameSplitRe = regexp.MustCompile(`[\s_\-+|:：]`)

// detectMemo 缓存 detectRegionFromName 结果：同名节点在不同 profile/请求间反复出现，
// 命中可跳过 ~350 个关键词扫描。
var detectMemo sync.Map

// stripMemo 缓存 StripRegionKeywords 结果（清洗结果只依赖输入名，可安全缓存）。
// 该函数是 O(关键词×位置) 的重循环（~83µs/次），同名节点跨请求反复出现，必须缓存。
var stripMemo sync.Map

// 超限整表重置用的计数器（近似值；重置时同步清零）。
var (
	detectMemoMu    sync.Mutex
	detectMemoCount int
)

const detectMemoCap = 16384

func init() {
	seen := make(map[string]bool)
	for _, keywords := range regionKeywords {
		for _, kw := range keywords {
			if !seen[kw] {
				seen[kw] = true
				allKeywordsFlat = append(allKeywordsFlat, kw)
			}
		}
	}
	sort.Slice(allKeywordsFlat, func(i, j int) bool {
		return len([]rune(allKeywordsFlat[i])) > len([]rune(allKeywordsFlat[j]))
	})

	// 反查短码：同一关键词可能被多个 code 共享（去重后以首个为准）
	kwToCode := make(map[string]string, len(allKeywordsFlat))
	for code, keywords := range regionKeywords {
		for _, kw := range keywords {
			if _, ok := kwToCode[kw]; !ok {
				kwToCode[kw] = code
			}
		}
	}

	allKeywordEntries = make([]kwEntry, 0, len(allKeywordsFlat))
	entryCode = make([]string, 0, len(allKeywordsFlat))
	for _, kw := range allKeywordsFlat {
		nonASCII := false
		for _, r := range kw {
			if r > 127 {
				nonASCII = true
				break
			}
		}
		allKeywordEntries = append(allKeywordEntries, kwEntry{
			kw:         kw,
			lower:      strings.ToLower(kw),
			lowerRunes: []rune(strings.ToLower(kw)),
			runes:      []rune(kw),
			nonASCII:   nonASCII,
		})
		entryCode = append(entryCode, kwToCode[kw])
	}
}

// ExpandRegionNameFilter expands a user-provided region name filter into a regex
// that matches all known aliases for that region.
func ExpandRegionNameFilter(nameFilter string) string {
	if nameFilter == "" {
		return ".*"
	}

	filterLower := strings.ToLower(nameFilter)

	// Check if it's a short code directly
	if keywords, ok := regionKeywords[strings.ToUpper(nameFilter)]; ok {
		return `(?i)` + strings.Join(keywords, "|")
	}

	// Check if any known keyword is contained in the filter
	for code, keywords := range regionKeywords {
		for _, kw := range keywords {
			if matchKeyword(filterLower, kw) {
				return `(?i)` + strings.Join(keywords, "|")
			}
		}
		// Also check if the Chinese region name matches
		for cnName := range RegionShortCode {
			if code == getCodeForRegion(cnName) {
				if matchKeyword(filterLower, cnName) {
					return `(?i)` + strings.Join(keywords, "|")
				}
			}
		}
	}

	return `(?i)` + nameFilter
}

// DetectRegion tries to detect region from node name, then falls back to IP GeoIP.
// Returns the short code (e.g., "HK", "JP", "US").
func DetectRegion(nodeName, server string) string {
	if code := detectRegionFromName(nodeName); code != "" {
		return code
	}
	if server != "" {
		// 管线热路径只读缓存——网络查询由 /api/geoip 或后台任务填充
		if region := geoip.LookupRegionCached(server); region != "" {
			if code, ok := RegionShortCode[region]; ok {
				return code
			}
			return region
		}
	}
	return ""
}

// detectRegionFromName searches node name for known region keywords.
// Returns the short code or empty string.
// 优化：文本只小写化一次；关键词用预计算条目（已小写、已标记 nonASCII）；
// 确定性长词优先顺序；结果 memo 缓存（同名节点跨请求反复出现）。
func detectRegionFromName(nodeName string) string {
	if nodeName == "" {
		return ""
	}
	if v, ok := detectMemo.Load(nodeName); ok {
		return v.(string)
	}

	textLower := strings.ToLower(nodeName)
	code := ""
	for i := range allKeywordEntries {
		e := &allKeywordEntries[i]
		if e.nonASCII {
			// 中文/emoji：子串匹配即可（与原 matchKeyword 语义一致）
			if strings.Contains(textLower, e.lower) {
				code = entryCode[i]
				break
			}
		} else if matchASCIIBoundary(textLower, e.lower) {
			code = entryCode[i]
			break
		}
	}

	detectMemoMu.Lock()
	if detectMemoCount >= detectMemoCap {
		detectMemo = sync.Map{}
		detectMemoCount = 0
	}
	detectMemo.Store(nodeName, code)
	detectMemoCount++
	detectMemoMu.Unlock()
	return code
}

// matchASCIIBoundary 与原 matchKeyword 的 ASCII 路径语义一致：
// 词边界匹配（前后非字母数字）。调用方需预先小写化文本。
func matchASCIIBoundary(textLower, kwLower string) bool {
	idx := strings.Index(textLower, kwLower)
	for idx != -1 {
		beforeOK := idx == 0 || !isLetterOrDigit(rune(textLower[idx-1]))
		afterIdx := idx + len(kwLower)
		afterOK := afterIdx >= len(textLower) || !isLetterOrDigit(rune(textLower[afterIdx]))
		if beforeOK && afterOK {
			return true
		}
		nextIdx := strings.Index(textLower[idx+1:], kwLower)
		if nextIdx == -1 {
			break
		}
		idx = idx + 1 + nextIdx
	}
	return false
}

// StripRegionKeywords removes all known region keywords from a node name,
// returning a cleaned name suitable for use as a suffix in renamed nodes.
func StripRegionKeywords(nodeName string) string {
	if nodeName == "" {
		return ""
	}
	if v, ok := stripMemo.Load(nodeName); ok {
		return v.(string)
	}
	cleaned := stripRegionKeywordsUncached(nodeName)

	stripMemo.Store(nodeName, cleaned)
	return cleaned
}

func stripRegionKeywordsUncached(nodeName string) string {
	// Collect all keywords, sorted longest first for greedy matching.
	// Remove them iteratively using the matchKeyword logic.
	// We need to track which character positions have been "consumed" by a match.
	runes := []rune(nodeName)
	removed := make([]bool, len(runes))

	// 姓名也预小写化一次：下面每位置对比用预小写 rune 序列，避免每位置 string(runes[a:b]) + ToLower 分配
	textLower := []rune(strings.ToLower(nodeName))

	for i := range allKeywordEntries {
		e := &allKeywordEntries[i]
		kwRunes := e.runes // 预切好的 rune（原来每节点每关键词 []rune(kw)）
		kwLowerSlice := e.lowerRunes
		kwLen := len(kwRunes)
		if kwLen > len(runes) {
			continue
		}
		for pos := 0; pos <= len(runes)-len(kwRunes); pos++ {
			// Skip if any rune in this range is already removed
			allAvailable := true
			for i := 0; i < len(kwRunes); i++ {
				if removed[pos+i] {
					allAvailable = false
					break
				}
			}
			if !allAvailable {
				continue
			}

			// Check if keyword matches at this position（预小写序列对比，无分配）
			matched := true
			for i := 0; i < kwLen; i++ {
				if textLower[pos+i] != kwLowerSlice[i] {
					matched = false
					break
				}
			}
			if !matched {
				continue
			}

			// Check word boundary (same logic as matchKeyword, but using rune positions)
			if !e.nonASCII {
				beforeOK := pos == 0 || !isLetterOrDigit(runes[pos-1])
				afterOK := pos+len(kwRunes) >= len(runes) || !isLetterOrDigit(runes[pos+len(kwRunes)])
				if !(beforeOK && afterOK) {
					continue
				}
			}

			// Mark these runes as removed
			for i := 0; i < kwLen; i++ {
				removed[pos+i] = true
			}
		}
	}

	// Rebuild string from non-removed runes
	var result []rune
	for i, r := range runes {
		if !removed[i] {
			result = append(result, r)
		}
	}

	// Normalize whitespace/separators（预编译正则）
	cleaned := stripSepRe.ReplaceAllString(string(result), " ")
	cleaned = strings.TrimSpace(cleaned)
	return cleaned
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return true
}

// matchKeyword checks if keyword appears in text at a word boundary.
// For ASCII keywords, it requires non-alphanumeric before/after.
// For non-ASCII (Chinese etc.), it does substring matching since Chinese doesn't have word boundaries.
func matchKeyword(text, keyword string) bool {
	textLower := strings.ToLower(text)
	kwLower := strings.ToLower(keyword)

	// If keyword contains non-ASCII characters, use simple substring matching
	for _, r := range kwLower {
		if r > 127 {
			return strings.Contains(textLower, kwLower)
		}
	}

	idx := strings.Index(textLower, kwLower)
	for idx != -1 {
		beforeOK := idx == 0 || !isLetterOrDigit(rune(textLower[idx-1]))
		afterIdx := idx + len(kwLower)
		afterOK := afterIdx >= len(textLower) || !isLetterOrDigit(rune(textLower[afterIdx]))

		if beforeOK && afterOK {
			return true
		}
		nextIdx := strings.Index(textLower[idx+1:], kwLower)
		if nextIdx == -1 {
			break
		}
		idx = idx + 1 + nextIdx
	}
	return false
}

func isLetterOrDigit(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

func getCodeForRegion(region string) string {
	if code, ok := RegionShortCode[region]; ok {
		return code
	}
	return ""
}

// GetRegionFromIP resolves an IP or domain to a Chinese region name via GeoIP.
func GetRegionFromIP(host string) string {
	return geoip.LookupRegion(host)
}

// getRegionFromNode is the legacy helper used by RenameProxies.
func getRegionFromNode(nodeName, server string) string {
	code := DetectRegion(nodeName, server)
	if code == "" {
		// Last resort: extract prefix from node name
		parts := nameSplitRe.Split(nodeName, -1)
		if len(parts) > 0 {
			return parts[0]
		}
		return "node"
	}
	return code
}
