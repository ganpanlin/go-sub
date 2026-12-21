package parser

import (
	"bytes"
	"testing"
)

// 模拟一个中等规模订阅：200 节点 Clash YAML
func genBigYAML(n int) []byte {
	var buf bytes.Buffer
	buf.WriteString("port: 7890\nsocks-port: 7891\nproxies:\n")
	for i := 0; i < n; i++ {
		buf.WriteString("  - name: \"HK- node ")
		buf.WriteString(itoa(i))
		buf.WriteString("\" type: ss server: 1.2.3.4 port: 8388 cipher: aes-256-gcm password: \"pw")
		buf.WriteString(itoa(i))
		buf.WriteString("\"\n")
	}
	return buf.Bytes()
}
func itoa(i int) string {
	if i == 0 { return "0" }
	var b [8]byte
	p := len(b)
	for i > 0 { p--; b[p] = byte('0' + i%10); i /= 10 }
	return string(b[p:])
}

func BenchmarkParseYAML200Nodes(b *testing.B) {
	data := genBigYAML(200)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseYAML(data); err != nil {
			b.Fatal(err)
		}
	}
}
