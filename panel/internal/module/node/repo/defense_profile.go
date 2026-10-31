package repo

// 来源画像要读的小时汇总与入站数（docs/node-defense/DESIGN.md 第 5 节）。

import (
	"context"
	"net/netip"
	"time"
)

// SourceHourRow 是一个来源一个小时一台服务器一个场景的汇总。
type SourceHourRow struct {
	HourStart     time.Time `gorm:"column:hour_start"`
	ServerID      string    `gorm:"column:server_id"`
	Source        string    `gorm:"column:source"` // host(source)
	Scenario      int       `gorm:"column:scenario"`
	EventCount    int64     `gorm:"column:event_count"`
	MaxLevel      int       `gorm:"column:max_level"`
	Authenticated bool      `gorm:"column:authenticated"`
	PortPairs     int64     `gorm:"column:port_pairs"`
	PortSame      int64     `gorm:"column:port_same"`
	PortSeq       int64     `gorm:"column:port_seq"`
}

// DefenseSourceHours 一次读多个来源自 since 起的小时汇总（走 (source, hour_start) 索引）。
func (r *Repo) DefenseSourceHours(ctx context.Context, sources []string, since time.Time) ([]SourceHourRow, error) {
	if len(sources) == 0 {
		return nil, nil
	}
	var out []SourceHourRow
	err := r.d.Conn(ctx).Raw(`
		SELECT hour_start, server_id::text AS server_id, host(source) AS source, scenario, event_count, max_level, authenticated,
		       port_pairs, port_same, port_seq
		  FROM node_defense_hourly WHERE source = ANY(?::inet[]) AND hour_start >= ?`, inetArray(sources), since).Scan(&out).Error
	return out, err
}

// DefenseSourceInbounds 读每个来源自 since 起碰过的不同入站数（原始事件保留期内；监听层没有标签的不算）。
func (r *Repo) DefenseSourceInbounds(ctx context.Context, sources []string, since time.Time) (map[string]int, error) {
	out := map[string]int{}
	if len(sources) == 0 {
		return out, nil
	}
	var rows []struct {
		Source   string `gorm:"column:source"`
		Inbounds int    `gorm:"column:inbounds"`
	}
	err := r.d.Conn(ctx).Raw(`
		SELECT host(source) AS source, count(DISTINCT inbound)::int AS inbounds
		  FROM node_defense_events WHERE source = ANY(?::inet[]) AND inbound <> '' AND last_at >= ? GROUP BY source`,
		inetArray(sources), since).Scan(&rows).Error
	for _, row := range rows {
		out[row.Source] = row.Inbounds
	}
	return out, err
}

// inetArray 把来源键列表写成 PostgreSQL 数组字面量：IPv4 写地址，IPv6 写 /64 前缀（库里 IPv6 来源就是带 /64 掩码的 inet，掩码不同比不相等）。
// 只收能被 netip 解析的，其余丢弃，所以字面量里不会有引号、逗号或花括号。
func inetArray(keys []string) string {
	b := make([]byte, 0, 16*len(keys)+2)
	b = append(b, '{')
	n := 0
	for _, k := range keys {
		var text string
		if p, err := netip.ParsePrefix(k); err == nil {
			text = p.Masked().String()
		} else if ip, err := netip.ParseAddr(k); err == nil {
			text = ip.WithZone("").String()
		} else {
			continue
		}
		if n > 0 {
			b = append(b, ',')
		}
		b = append(b, text...)
		n++
	}
	return string(append(b, '}'))
}
