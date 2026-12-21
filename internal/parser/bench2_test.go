package parser

import (
	"regexp"
	"strings"
	"testing"
)

var precompiledTag = regexp.MustCompile(`!<[^>]+>\s+`)
var precompiledB64 = regexp.MustCompile(`^[A-Za-z0-9+/=\s]+$`)
var precompiledIP = regexp.MustCompile(`^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$`)
var precompiledDomain = regexp.MustCompile(`^([a-zA-Z0-9_]([a-zA-Z0-9\-_]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z0-9\-]{2,}$`)

func BenchmarkTagRegexpCompile(b *testing.B) {
	for i := 0; i < b.N; i++ {
		regexp.MustCompile(`!<[^>]+>\s+`)
	}
}

func BenchmarkTagRegexpPrecompiled(b *testing.B) {
	s := "port: 7890\nproxies:\n  - name: !<str> HK 1\n"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		precompiledTag.ReplaceAllString(s, "")
	}
}

func BenchmarkIsBase64Precompiled(b *testing.B) {
	s := "YWJjZGVmZ2hpamtsbW5vcA=="
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(s)%4 == 0 && precompiledB64.MatchString(s) {
			_ = s
		}
	}
}

func BenchmarkContainsURICheck(b *testing.B) {
	s := "some random yaml content with no uris"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if strings.Contains(s, "vmess://") || strings.Contains(s, "ss://") {
			b.Fatal("unexpected")
		}
	}
}
