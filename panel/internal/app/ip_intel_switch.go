package app

import (
	"context"

	nodetask "github.com/aegispanel/aegis/internal/module/node/task"
	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
)

// 外部 IP 情报下载（ASN 表、Tor 出口名单、云厂商地址段）缺省关：后台开关 security.ip_intel_fetch（迁移 00180：新装种为关闭，升级时已经下载过数据的种为开启）
// 打开以前，定时任务到点也不出网。已经下载过的数据不删，照常参与判定；CrowdSec 名单和自定义灰名单本来就是填了地址才拉，不归这个开关管。

// ipIntelGate 包住 node 的任务面：只拦两个往公网下载的方法，其余原样转给 node。
type ipIntelGate struct {
	nodetask.Service
	switches interface {
		SwitchEnabled(ctx context.Context, code string) (bool, error)
	}
}

// RefreshIPIntel 在开关关着时什么都不做（返回没换数据）；读开关出错原样返回，任务记失败、下个周期再来，不在读不到开关时出网。
func (g ipIntelGate) RefreshIPIntel(ctx context.Context) (bool, error) {
	on, err := g.switches.SwitchEnabled(ctx, settingssvc.SwitchSecurityIPIntelFetch)
	if err != nil || !on {
		return false, err
	}
	return g.Service.RefreshIPIntel(ctx)
}

// RefreshIPLists 同上。
func (g ipIntelGate) RefreshIPLists(ctx context.Context) (int, error) {
	on, err := g.switches.SwitchEnabled(ctx, settingssvc.SwitchSecurityIPIntelFetch)
	if err != nil || !on {
		return 0, err
	}
	return g.Service.RefreshIPLists(ctx)
}
