package service

// 防御层的后台开关（期望模式）。面板存一份，修改时审计、推进修订号并让在线会话重算（走配置纪元），
// 节点回报已应用的修订号与各级实际生效的状态，总览页据此显示「期望 vs 实际」。
// 节点本机 defense.json 的总开关是上限：本机写 off，面板设什么都不会生效（docs/node-defense/DESIGN.md I5）。

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	"github.com/aegispanel/aegis/internal/module/node/repo"
	"github.com/aegispanel/aegis/internal/pkg/authn"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// 开关取值。
const (
	DefenseModeOff     = "off"
	DefenseModeMonitor = "monitor"
	DefenseModeEnforce = "enforce"
)

// ActionDefenseSettingsUpdate 是修改防御开关的审计动作（前端 security/logic.ts 的 ACTION_NAMES 要有同名项）。
const ActionDefenseSettingsUpdate = "node.defense_settings.update"

// DefenseSettings 是防御开关。Note 是最近一次修改的原因。
type DefenseSettings struct {
	Mode      string
	Level2    string
	Level3    string
	Level4    string
	Level5    string
	Revision  int64
	Note      string
	UpdatedAt time.Time
	UpdatedBy *uuid.UUID
}

// DefenseSettingsInput 是修改请求的内容。Note 必填：这个开关影响全部节点，审记得能回答「为什么」。
type DefenseSettingsInput struct {
	Mode, Level2, Level3, Level4, Level5 string
	Note                                 string
}

// DefenseSettingsBackend 是 SessionBackend 的可选扩展：实现了才会把开关下发给节点。
type DefenseSettingsBackend interface {
	DefenseSettings(ctx context.Context) (DefenseSettings, error)
}

var _ DefenseSettingsBackend = (*Service)(nil)

func validDefenseMode(m string) bool {
	return m == DefenseModeOff || m == DefenseModeMonitor || m == DefenseModeEnforce
}

func defenseSettingsFrom(r repo.DefenseSettingsRow) DefenseSettings {
	return DefenseSettings{
		Mode: r.Mode, Level2: r.Level2, Level3: r.Level3, Level4: r.Level4, Level5: r.Level5,
		Revision: r.Revision, Note: r.Note, UpdatedAt: r.UpdatedAt.UTC(), UpdatedBy: r.UpdatedBy,
	}
}

// DefenseSettings 读当前开关。
func (s *Service) DefenseSettings(ctx context.Context) (DefenseSettings, error) {
	r, err := s.repo.GetDefenseSettings(ctx)
	if err != nil {
		return DefenseSettings{}, err
	}
	return defenseSettingsFrom(r), nil
}

// UpdateDefenseSettings 校验并保存开关：六个取值任何一个不合法整份拒绝（422，带字段名）；原因必填（会进审计）；
// 内容没变也不推进修订号。保存、审计在同一个事务里，提交后推进配置纪元，在线会话据此重算并下发。
func (s *Service) UpdateDefenseSettings(ctx context.Context, in DefenseSettingsInput) (DefenseSettings, error) {
	fields := map[string]string{}
	for name, v := range map[string]string{"mode": in.Mode, "level2": in.Level2, "level3": in.Level3, "level4": in.Level4, "level5": in.Level5} {
		if !validDefenseMode(v) {
			fields[name] = "取值只能是 off、monitor 或 enforce"
		}
	}
	note := strings.TrimSpace(in.Note)
	if note == "" {
		fields["note"] = "必填：写明为什么改（会进审计）"
	} else if utf8.RuneCountInString(note) > defenseRuleNoteMax {
		fields["note"] = "原因最多 200 字"
	}
	if len(fields) > 0 {
		return DefenseSettings{}, &errs.Error{Code: errs.ValidationFailed, Message: "防御开关取值不合法", Fields: fields}
	}
	var by *uuid.UUID
	if p, ok := authn.From(ctx); ok {
		id := p.UserID
		by = &id
	}
	var out DefenseSettings
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		old, err := s.repo.GetDefenseSettings(ctx)
		if err != nil {
			return err
		}
		next := repo.DefenseSettingsRow{Mode: in.Mode, Level2: in.Level2, Level3: in.Level3, Level4: in.Level4, Level5: in.Level5, Note: note}
		if old.Mode == next.Mode && old.Level2 == next.Level2 && old.Level3 == next.Level3 && old.Level4 == next.Level4 && old.Level5 == next.Level5 {
			out = defenseSettingsFrom(old)
			return nil
		}
		row, err := s.repo.UpdateDefenseSettings(ctx, next, by, s.now().UTC().Truncate(time.Microsecond))
		if err != nil {
			return err
		}
		out = defenseSettingsFrom(row)
		if err := s.audit.Write(ctx, auditsvc.Event{
			Action: ActionDefenseSettingsUpdate, ResourceType: "node_defense",
			Data: map[string]any{
				"revision": row.Revision,
				// 用 reason 而不是 note：审计列表把 data->>'reason' 直接显示成「原因」，note 只进展开详情
				"reason": note,
				"from":   map[string]any{"mode": old.Mode, "level2": old.Level2, "level3": old.Level3, "level4": old.Level4, "level5": old.Level5},
				"to":     map[string]any{"mode": row.Mode, "level2": row.Level2, "level3": row.Level3, "level4": row.Level4, "level5": row.Level5},
			},
		}); err != nil {
			return err
		}
		s.MarkConfigChanged(ctx)
		return nil
	})
	if err != nil {
		return DefenseSettings{}, err
	}
	return out, nil
}
