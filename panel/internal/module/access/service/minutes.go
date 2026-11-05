package service

import (
	"encoding/hex"
	"time"
)

// 一天按 UTC 分成 1440 个分钟格，日汇总里用一个 1440 位的位图记「哪几分钟有过这条连接」：同一条（账号、来源、目标、端口）
// 一天里重复出现的桶合并成一行，只留活跃的分钟，不留每个桶的明细。位图固定 180 字节，比逐桶存行小一个数量级。
const (
	dayMinutes   = 1440
	bitmapBytes  = dayMinutes / 8
	maxSpanMarks = 10 // 一个桶跨度超过这么多分钟（窗口配得很长）时只标首末两格，免得把中间没有连接的时间也涂上
)

// Spans 是活跃分钟的连续区间（含两端），分钟是 UTC 当天从 0 点起算的序号，0..1439。
type Span struct{ From, To int }

type bitmap [bitmapBytes]byte

// 高位在前，与 PG 把 ('x' || 十六进制)::bit(1440) 还原时的位序一致：第 0 分钟是第 0 字节的最高位。
func (b *bitmap) set(i int) { b[i/8] |= 0x80 >> (uint(i) % 8) }

// markBucket 把一个桶的首末时间覆盖的分钟标进位图；时间落在 day 之外的夹到当天的两端。
func (b *bitmap) markBucket(day string, first, last time.Time) {
	start, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return
	}
	clampMin := func(t time.Time) int {
		return max(0, min(dayMinutes-1, int(t.Sub(start)/time.Minute)))
	}
	f, l := clampMin(first), clampMin(last)
	if l-f+1 > maxSpanMarks {
		b.set(f)
		b.set(l)
		return
	}
	for i := f; i <= l; i++ {
		b.set(i)
	}
}

func (b *bitmap) or(o *bitmap) {
	for i := range b {
		b[i] |= o[i]
	}
}

// hex 是传给库的写法：360 个十六进制字符，库里 ('x' || 值)::bit(1440) 还原。
func (b *bitmap) hex() string { return hex.EncodeToString(b[:]) }

// SpansFromBits 把库里 bit(1440) 的文本（1440 个 0/1）整理成连续区间；长度不对或全零返回空。
func SpansFromBits(bits string) []Span {
	if len(bits) != dayMinutes {
		return nil
	}
	var out []Span
	for i := 0; i < dayMinutes; {
		if bits[i] != '1' {
			i++
			continue
		}
		j := i
		for j+1 < dayMinutes && bits[j+1] == '1' {
			j++
		}
		out = append(out, Span{From: i, To: j})
		i = j + 1
	}
	return out
}
