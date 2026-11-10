package service

import (
	"context"
	"fmt"

	"github.com/aegispanel/aegis/internal/module/notify/model"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// SystemAlert 是系统状态里判为不可用的一项：report 在 serve 里每 5 分钟评估一次，不可用的经这里进告警中心。
type SystemAlert struct {
	Component string // 组件代号（如 task_queues）
	Name      string // 中文名
	Message   string // 系统状态页给的原因
	Day       string // UTC 日期 yyyymmdd：同一组件每天一条，持续不可用只加次数
}

// RaiseSystemAlert 记一条「系统组件不可用」进告警中心（级别严重）。只进告警中心、不发 Telegram：
// 系统状态的提醒放在面板里（用户 11-04 定），而且队列停了时群消息本来也发不出去。
// 去重键 "system:<组件>:<日>"：已确认的同一天不再打开，第二天还不可用会再开一条。
func (s *Service) RaiseSystemAlert(ctx context.Context, in SystemAlert) error {
	if in.Component == "" || len(in.Day) != 8 {
		return errs.Wrap(errs.Internal, fmt.Errorf("notify: 系统告警参数无效 %q %q", in.Component, in.Day))
	}
	detail := in.Message
	if detail == "" {
		detail = "系统状态把这一项判为不可用"
	}
	alert := model.AdminAlert{
		Source: AlertSourceSystem, Severity: AlertCritical,
		DedupKey: "system:" + in.Component + ":" + in.Day,
		Title:    "系统组件不可用：" + in.Name,
		Detail:   detail,
		Advice:   "到仪表盘「系统状态」看这一项的读数；恢复后这条不会自己关，确认即可。",
	}
	return s.tx.Do(ctx, func(ctx context.Context) error { return s.raiseAlert(ctx, alert) })
}
