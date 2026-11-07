package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

// 同一服务器的不同机器各占一条流，互不取代；同一台机器的新流才取代旧流。
func TestOpenInstancesCoexist(t *testing.T) {
	b := newFakeBackend()
	m := NewSessionManager(b, nil, fastOptions())
	ctx := context.Background()
	srv, instA, instB := uuid.New(), uuid.New(), uuid.New()

	a1, err := m.OpenInstanceVerified(ctx, srv, instA, Hello{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b1, err := m.OpenInstanceVerified(ctx, srv, instB, Hello{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.Len() != 2 || !m.Online(srv) || len(m.sessionsOf(srv)) != 2 {
		t.Fatalf("两台机器应同时在线：Len=%d", m.Len())
	}
	if len(m.onlineIDs()) != 1 {
		t.Fatalf("按服务器去重后只有 1 台服务器：%v", m.onlineIDs())
	}

	// 同一台机器的新流取代它自己的旧流，另一台不受影响
	a2, err := m.OpenInstanceVerified(ctx, srv, instA, Hello{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a1.Next(ctx); !errors.Is(err, ErrSessionSuperseded) {
		t.Fatalf("同一台机器的旧流应被取代，得 %v", err)
	}
	if m.Len() != 2 {
		t.Fatalf("取代后仍是 2 条流，得 %d", m.Len())
	}
	select {
	case <-b1.Done():
		t.Fatal("另一台机器的流不该被关")
	default:
	}

	// 只吊销一台：另一台的流照旧
	m.TombstoneInstance(srv, instB, TombstoneIdentityRevoked)
	select {
	case <-b1.Done():
	default:
		// Tombstone 发出后才结束，先把排队的消息取完
		for {
			if _, err := b1.Next(ctx); err != nil {
				if !errors.Is(err, ErrSessionTombstoned) {
					t.Fatalf("被吊销的机器应以 Tombstone 结束，得 %v", err)
				}
				break
			}
		}
	}
	select {
	case <-a2.Done():
		t.Fatal("没被吊销的机器不该被断流")
	default:
	}

	// 全服务器 Tombstone 断掉剩下的
	m.Tombstone(srv, TombstoneIdentityRevoked)
}
