package service

// 复制节点：把一个已配置协议的节点复制成一份新的草稿。

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/pkg/errs"
)

const (
	// nodeCopySuffix 是自动取名时接在原名后面的字样：「原名 副本」「原名 副本 2」……
	nodeCopySuffix = "副本"
	// nodeCopyNameTries 是自动取名最多试几次；名字全被占用时回 409，让管理员自己起名。
	nodeCopyNameTries = 50
)

// CopyNode 复制一个节点：协议类型与协议配置（含密钥，原样从库里取，不经抹敏感值的响应形态）、池、展示名、国家、倍率与时段倍率、
// 标签、流量上限与重置日、排序都带上；复制出来的是一份草稿，不绑服务器、没有对外地址与端口（端口按服务器占用、地址要对得上具体那台机器，
// 带过来只会指向原节点），也不带中转、ECH 密钥与本周期用量。上线前照常绑定、填地址并上线。
// name 为空时自动取「原名 副本」，重名就加序号；给了名字就原样用，重名回 409。
func (s *Service) CopyNode(ctx context.Context, id uuid.UUID, name string) (AdminNode, error) {
	src, found, err := s.repo.NodeByID(ctx, id, false)
	if err != nil {
		return AdminNode{}, err
	}
	if !found {
		return AdminNode{}, errs.New(errs.NotFound)
	}
	if src.NodeType == nil || *src.NodeType == "" || src.ProtocolSchemaVersion <= 0 {
		return AdminNode{}, inventoryConflict("这个节点还没有配置协议，没有可复制的内容")
	}
	rate := src.TrafficRate
	in := NodeInput{
		PoolIDs:             nodePoolIDs(src.PoolIDs),
		NodeType:            *src.NodeType,
		TrafficRate:         &rate,
		DisplayName:         nodeStr(src.DisplayName),
		CountryCode:         nodeStr(src.CountryCode),
		ProtocolConfig:      json.RawMessage(src.ProtocolConfig),
		SortOrder:           src.SortOrder,
		Tags:                decodeNodeTags(src.Tags),
		TrafficLimitBytes:   src.TrafficLimitBytes,
		TrafficResetDay:     src.TrafficResetDay,
		SpeedLimitKbps:      src.SpeedLimitKbps,
		TrafficRateSchedule: decodeRateScheduleInputs(src.TrafficRateSchedule),
	}
	extra := map[string]any{"copied_from": src.ID.String(), "copied_from_name": src.Name}

	if strings.TrimSpace(name) != "" {
		in.Name = name
		return s.createNode(ctx, in, extra)
	}
	for n := 1; n <= nodeCopyNameTries; n++ {
		in.Name = nodeCopyName(src.Name, n)
		// 先查再建：省掉一次必败的写；两个人同时复制抢同一个名字时，输的那个由下面的重名判断接着往下试
		taken, err := s.repo.NodeNameTaken(ctx, in.Name)
		if err != nil {
			return AdminNode{}, err
		}
		if taken {
			continue
		}
		out, err := s.createNode(ctx, in, extra)
		if err == nil {
			return out, nil
		}
		if !nodeNameTaken(err) {
			return AdminNode{}, err
		}
	}
	return AdminNode{}, inventoryConflict("自动取的副本名都被占用了，请自己起一个名字")
}

// nodeCopyName 返回第 n 个候选名：1 是「原名 副本」，之后是「原名 副本 n」；总长超过名称上限时截短原名。
func nodeCopyName(base string, n int) string {
	suffix := " " + nodeCopySuffix
	if n > 1 {
		suffix = fmt.Sprintf(" %s %d", nodeCopySuffix, n)
	}
	if room := nodeNameMax - utf8.RuneCountInString(suffix); utf8.RuneCountInString(base) > room {
		base = string([]rune(base)[:room])
	}
	return base + suffix
}

// nodeNameTaken 判断是不是「节点名称已存在」的 409（nodeWriteErr 的 repo.ErrNodeNameTaken 分支）。
func nodeNameTaken(err error) bool {
	e := errs.As(err)
	if e.Code != errs.Conflict {
		return false
	}
	_, ok := e.Fields["name"]
	return ok
}
