package service

import (
	"context"

	"go.uber.org/zap"

	settingssvc "github.com/aegispanel/aegis/internal/module/settings/service"
	plog "github.com/aegispanel/aegis/internal/pkg/log"
)

// 访问留证的总开关（后台「开关」里的 security.access_evidence，迁移 00179：新装种为关闭，升级时近 35 天有节点上报过的种为开启）。
// 留证记的是「哪个账号、从哪个来源地址、在什么时候、连了哪个目标域名或 IP 的哪个端口」，属敏感数据，所以装好以后缺省不收：
//   - 关着时面板不向节点声明 access_v1（node 的会话建立时问 Enabled），节点不上传；
//   - 关掉之前就连着的节点还会发，IngestAccess 收到就丢、照样让会话回 ack（节点推进游标，不无限重发）；
//   - 已经入库的行不动，照常按保留期清理、后台照常能查。
// 开关管的是面板收不收、存不存。节点本机记不记由节点自己的 access.json 定，面板关着时节点本地的文件还在。

// SwitchReader 读降级开关（settings 模块实现）。
type SwitchReader interface {
	SwitchEnabled(ctx context.Context, code string) (bool, error)
}

// UseSwitches 只在启动装配时调用（不并发安全）。没接上就一律按关处理。
func (s *Service) UseSwitches(r SwitchReader) { s.switches = r }

// Enabled 回答面板现在收不收访问留证。读开关出错按关处理并记一条 Warn：宁可少收，不在没人打开的时候收。
func (s *Service) Enabled(ctx context.Context) bool {
	if s.switches == nil {
		return false
	}
	on, err := s.switches.SwitchEnabled(ctx, settingssvc.SwitchSecurityAccessEvidence)
	if err != nil {
		plog.From(ctx).Warn("读访问留证开关失败，按关闭处理", zap.Error(err))
		return false
	}
	return on
}
