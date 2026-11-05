package service

import (
	"strings"
	"testing"
	"time"
)

func TestBitmapMarkAndSpans(t *testing.T) {
	var b bitmap
	day := "2026-11-05"
	at := func(h, m int) time.Time { return time.Date(2026, 11, 5, h, m, 0, 0, time.UTC) }
	b.markBucket(day, at(3, 5), at(3, 7))
	b.markBucket(day, at(20, 0), at(20, 0))
	// 跨度超过上限只标首末
	b.markBucket(day, at(10, 0), at(11, 0))
	// 落在当天之外的夹到两端
	b.markBucket(day, at(0, 0).Add(-time.Hour), at(0, 0).Add(-time.Hour))
	b.markBucket(day, at(23, 59).Add(time.Hour), at(23, 59).Add(time.Hour))
	h := b.hex()
	if len(h) != 360 {
		t.Fatalf("十六进制应为 360 字符，得 %d", len(h))
	}
	if h[0] != '8' {
		t.Fatalf("第 0 分钟应是第 0 字节的最高位，得 %s", h[:2])
	}
	// 与 PG 的位序一致：位串第 i 个字符对应第 i 分钟
	var sb strings.Builder
	for i := 0; i < dayMinutes; i++ {
		if b[i/8]&(0x80>>(uint(i)%8)) != 0 {
			sb.WriteByte('1')
		} else {
			sb.WriteByte('0')
		}
	}
	got := SpansFromBits(sb.String())
	want := []Span{{0, 0}, {185, 187}, {600, 600}, {660, 660}, {1200, 1200}, {1439, 1439}}
	if len(got) != len(want) {
		t.Fatalf("区间 %v，要 %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("区间 %v，要 %v", got, want)
		}
	}
	if SpansFromBits("101") != nil {
		t.Fatal("长度不对应返回空")
	}
}
