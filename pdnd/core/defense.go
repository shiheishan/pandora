package core

import "time"

// 防御层向面板上报的数据（docs/node-defense/DESIGN.md I9：只含来源键、场景编号、计数、时间与入站标签）。

// DefenseBucket 是一个时间窗内一个 (来源, 场景, 入站) 的聚合。
type DefenseBucket struct {
	// Source 是来源键：IPv4 地址，或 IPv6 的 /64 前缀地址（与设备键同口径）。
	Source string
	// Scenario 是场景编号，与 nodeapi 的 DefenseScenario 一一对应。
	Scenario uint8
	Count    uint32
	First    time.Time
	Last     time.Time
	// Inbound 是入站标签；经 ScopedCore 取出时已还原成面板自己的节点 id。
	Inbound string
	// Level 是窗口结束时节点对该来源的级别（0..3）。
	Level uint8
	// Authenticated 表示该来源在节点上认证成功过。
	Authenticated bool
	// ObserveOnly 表示来源是 UDP，只观察、不得据此处置。
	ObserveOnly bool
}

// DefenseStats 是防御层的累计计数（进程启动起单调增）与当前状态。
type DefenseStats struct {
	ThrottledHandshakes uint64
	RefusedFallbacks    uint64
	Tarpitted           uint64
	UDPObserved         uint64
	WouldDegrade        uint64
	WouldTarpit         uint64
	DegradedEvents      uint64
	TrackedSources      uint32
	Mode                string
	Panics              uint64
	Tripped             bool
}

// DefenseWindow 是 DrainDefenseWindow 一次取出的内容。
type DefenseWindow struct {
	Start, End time.Time
	Buckets    []DefenseBucket
	// Dropped 是这个窗口里因桶数到上限而没记下的 (来源, 场景, 入站) 个数。
	Dropped uint64
	Stats   DefenseStats
}

// DefenseReporter 由带防御层的内核实现；node 用类型断言取，没实现就是没有防御层。
type DefenseReporter interface {
	// DrainDefenseWindow 取走 consumer 自上次取以来的窗口并开始下一个。
	// 同一进程里每个面板用自己的 consumer，互不抢数据。第一次调用只登记，窗口从此刻开始。
	DrainDefenseWindow(consumer string, now time.Time) DefenseWindow
}
