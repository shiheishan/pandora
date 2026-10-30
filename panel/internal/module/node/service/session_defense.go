package service

// 防御开关的下发（特性 defense_v1）：建流对齐之后发一次当前开关；之后开关一改，配置纪元推进、
// 会话管理器的配置轮次里再对每条协商了 defense_v1 的在途会话发一次。每条会话只发修订号比已发的新的，
// 读库失败只记日志，下一轮（纪元兜底最多几秒）再试，不影响配置与名单的下发。

import (
	"context"

	"github.com/google/uuid"
	"go.uber.org/zap"

	plog "github.com/aegispanel/aegis/internal/pkg/log"
)

// loadDefenseSettings 读当前开关；后端没实现 DefenseSettingsBackend 或读库失败时 ok 为 false。
func (m *Sessions) loadDefenseSettings(ctx context.Context) (cur DefenseSettings, ok bool) {
	be, isBackend := m.b.(DefenseSettingsBackend)
	if !isBackend {
		return DefenseSettings{}, false
	}
	cur, err := be.DefenseSettings(ctx)
	if err != nil {
		plog.From(ctx).Warn("读取防御开关失败，稍后重试", zap.Error(err))
		return DefenseSettings{}, false
	}
	return cur, true
}

// pushDefenseFromBackend 给刚建好的会话发当前开关。
func (s *Session) pushDefenseFromBackend(ctx context.Context) {
	if !s.defenseV1 {
		return
	}
	if cur, ok := s.m.loadDefenseSettings(ctx); ok {
		s.pushDefense(cur)
	}
}

// pushDefenseAll 给全部在线会话发当前开关（只发协商了 defense_v1 且修订号更新的）。
func (m *Sessions) pushDefenseAll(ctx context.Context, ids []uuid.UUID) {
	cur, ok := m.loadDefenseSettings(ctx)
	if !ok {
		return
	}
	for _, id := range ids {
		if s := m.get(id); s != nil {
			s.pushDefense(cur)
		}
	}
}

// pushDefense 在修订号比已发的新时排一条开关消息。会话在结束中、队列满时不发（下一轮再试）。
func (s *Session) pushDefense(cur DefenseSettings) {
	if !s.defenseV1 {
		return
	}
	s.mu.Lock()
	if cur.Revision <= s.defenseSent {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	if !s.enqueue(Outbound{Kind: OutDefenseSettings, Defense: cur}) {
		return
	}
	s.mu.Lock()
	s.defenseSent = max(s.defenseSent, cur.Revision)
	s.mu.Unlock()
}
