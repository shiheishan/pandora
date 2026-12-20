//go:build linux

package main

import "time"

// 上一代排空的时限（xiaobai 12-20 定，照 Amp runner「挂满一天后只要没有进行中的工作就重启」，
// 取代 12-14 的「排空没有时限、不许结束上一代」）。起因：12-19 那次升级后 12 台机器的上一代
// 20 多小时没退，手里只剩一条推送心跳或几条被客户端复用的会话，节点因此一直拒绝下一次升级。
//
// 生产没有开关。演练用 Go overlay 换掉这个文件来缩短（tests/node-upgrade/build.mjs）。
var drainLimits = struct {
	// 排空满 idleAfter，上一代把转发的空闲回收收紧到 idle：只剩心跳的长连接断开，
	// 由客户端重连到新一代。idle 与 Xray 缺省的 connIdle、各协议 UDP 会话的空闲回收同值。
	idleAfter, idle time.Duration
	// 排空满 hard，新一代关掉控制通道，上一代照「控制通道断开」收尾退出（等 shutdown_drain_seconds
	// 后强关剩下的连接）。写在新一代这边，所以对没有前一档的旧版上一代同样生效。
	hard time.Duration
	// 排空期间，客户端复用的外层会话（AnyTLS 会话、Hysteria2 / TUIC 的 QUIC 连接）里没有
	// 在途的流、UDP 会话也没有收发，这样满 outerIdle 就由上一代关掉，客户端下一个请求
	// 重连到新一代（kernel 的 outer_idle.go）。取值依据是真客户端实测的失败率，
	// 见 .agents/rules/pdnd-node-panel-upgrade.md「热升级与上一代」。
	outerIdle time.Duration
}{idleAfter: 24 * time.Hour, idle: 5 * time.Minute, hard: 72 * time.Hour, outerIdle: 10 * time.Second}
