package service

// 看板的流量聚合（只读小时汇总）。

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// NodeTrafficBucket 是一个节点在一个时间桶里的流量（实际字节，含名单外；节点名属 node，由调用方补）。
// At 是桶起点的当地时间，只用年月日时，不带时区。
type NodeTrafficBucket struct {
	NodeID   uuid.UUID
	At       time.Time
	Upload   int64
	Download int64
}

// NodeTrafficBuckets 把小时桶起点落在 [from, to) 的节点流量按 unit（hour / day / month）与时区 tz 切桶；
// nodeID 非空只看这一个节点。没有流量的桶不返回，顺序不保证。
func (s *Service) NodeTrafficBuckets(ctx context.Context, from, to time.Time, unit, tz string, nodeID *uuid.UUID) ([]NodeTrafficBucket, error) {
	rows, err := s.repo.NodeTrafficBuckets(ctx, from, to, unit, tz, nodeID)
	if err != nil {
		return nil, err
	}
	out := make([]NodeTrafficBucket, len(rows))
	for i, r := range rows {
		out[i] = NodeTrafficBucket(r)
	}
	return out, nil
}

// OldestNodeTraffic 是节点流量还留着的最早一小时（保留期之前的已清掉），nodeID 非空只看这一个节点；没有时 ok=false。
func (s *Service) OldestNodeTraffic(ctx context.Context, nodeID *uuid.UUID) (time.Time, bool, error) {
	return s.repo.OldestNodeTrafficHour(ctx, nodeID)
}

// OldestUserTraffic 是按用户的流量还留着的最早一小时（保留期比节点流量短）；没有时 ok=false。
func (s *Service) OldestUserTraffic(ctx context.Context) (time.Time, bool, error) {
	return s.repo.OldestUserTrafficHour(ctx)
}

// SubscriptionTraffic 是一份订阅在窗口内入账的流量（实际字节）。
type SubscriptionTraffic struct {
	SubscriptionID uuid.UUID
	Upload         int64
	Download       int64
}

// SubscriptionTrafficCovering 给要拿流量做决定的调用方（订阅不活跃暂停）：各订阅在 [from, to) 的上下行合计，
// 以及这段数据是否完整。from 先退到北京日零点：超过「按小时」天数的小时行并进了零点那一行，按原 from 截会漏掉边界那天，宁多算。
// covered=false 表示表里最早一行晚于退后的 from（保留期短于窗口、刚把保留期调长而历史已删、或刚装还没攒够），
// 缺的那段不能当成 0。
func (s *Service) SubscriptionTrafficCovering(ctx context.Context, from, to time.Time) (map[uuid.UUID]int64, bool, error) {
	day := usageDay(from)
	from = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, usageLoc).UTC()
	oldest, ok, err := s.repo.OldestUserTrafficHour(ctx)
	if err != nil || !ok || oldest.After(from) {
		return nil, false, err
	}
	rows, err := s.repo.TrafficBySubscription(ctx, from, to)
	if err != nil {
		return nil, false, err
	}
	out := make(map[uuid.UUID]int64, len(rows))
	for _, r := range rows {
		out[r.SubscriptionID] = r.Upload + r.Download
	}
	return out, true, nil
}

// TrafficBySubscription 汇总小时桶起点落在 [from, to) 的订阅流量；只返回合计 > 0 的订阅，顺序不保证。
func (s *Service) TrafficBySubscription(ctx context.Context, from, to time.Time) ([]SubscriptionTraffic, error) {
	rows, err := s.repo.TrafficBySubscription(ctx, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]SubscriptionTraffic, len(rows))
	for i, r := range rows {
		out[i] = SubscriptionTraffic(r)
	}
	return out, nil
}

// NodeTrafficSince 按节点取小时桶起点不早于 since 的上下行合计（实际字节，含名单外；一条 SQL，只读小时汇总）；
// 没有流量记录的节点不在结果里（调用方按 0 处理）。
func (s *Service) NodeTrafficSince(ctx context.Context, nodeIDs []uuid.UUID, since time.Time) (map[uuid.UUID]int64, error) {
	out := make(map[uuid.UUID]int64, len(nodeIDs))
	if len(nodeIDs) == 0 {
		return out, nil
	}
	rows, err := s.repo.NodeTrafficSince(ctx, nodeIDs, since)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.NodeID] = r.Bytes
	}
	return out, nil
}
