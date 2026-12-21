package pipeline

import (
	"fmt"
	"testing"
)

func genProxies(n int) []interface{} {
	out := make([]interface{}, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, map[string]interface{}{
			"name":   fmt.Sprintf("node-%d", i),
			"type":   "ss",
			"server": fmt.Sprintf("1.2.3.%d", i%250),
			"port":   8388,
		})
	}
	return out
}

func BenchmarkDedup1000(b *testing.B) {
	proxies := genProxies(1000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dedup(proxies)
	}
}

func BenchmarkDedup5000(b *testing.B) {
	proxies := genProxies(5000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dedup(proxies)
	}
}
