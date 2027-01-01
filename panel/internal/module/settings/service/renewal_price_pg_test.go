package service

import (
	"bytes"
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	"github.com/aegispanel/aegis/internal/module/settings/repo"
	"github.com/aegispanel/aegis/internal/pkg/crypto"
	"github.com/aegispanel/aegis/internal/pkg/testkit"
	"github.com/aegispanel/aegis/internal/pkg/tx"
)

// meetStore 让两次保存都读完（LockValues 返回）再往下走，最多等 wait：没有行可锁时两边都读到缺省值，
// 修之前各写自己改动的那一半。有行锁时后到的一方卡在补缺省值上，等满 wait 先到的一方自己往下走。
type meetStore struct {
	*repo.Repo
	arrived chan struct{}
	wait    time.Duration
}

func (m *meetStore) LockValues(ctx context.Context, keys []string) (map[string]json.RawMessage, error) {
	vals, err := m.Repo.LockValues(ctx, keys)
	m.arrived <- struct{}{}
	deadline := time.After(m.wait)
	for len(m.arrived) < cap(m.arrived) {
		select {
		case <-deadline:
			return vals, err
		case <-time.After(5 * time.Millisecond):
		}
	}
	return vals, err
}

type syncAudit struct{ mu sync.Mutex }

func (a *syncAudit) Write(context.Context, auditsvc.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return nil
}

// 两个键都还没有时两位管理员同时保存（开 + 3 天、关 + 30 天）：结果只能是其中一份整份，不能拼出「开 + 30 天」（审查 7df065c 的致命 2）。
func TestSetRenewalPriceConcurrentFirstSavePG(t *testing.T) {
	d := testkit.DB(t)
	clean := func() {
		if err := d.Conn(context.Background()).Exec(`DELETE FROM settings WHERE key IN ?`, renewalPriceKeys).Error; err != nil {
			t.Fatal(err)
		}
	}
	clean()
	t.Cleanup(clean)
	sealer, err := crypto.NewSealer(bytes.Repeat([]byte{7}, 32), 1)
	if err != nil {
		t.Fatal(err)
	}
	st := &meetStore{Repo: repo.New(d), arrived: make(chan struct{}, 2), wait: 500 * time.Millisecond}
	svc := newService(st.Repo, tx.NewManager(d), sealer, nil, &syncAudit{})
	svc.store = st

	a := RenewalPrice{KeepPrice: true, KeepDays: 3}
	b := RenewalPrice{KeepPrice: false, KeepDays: 30}
	var wg sync.WaitGroup
	errc := make(chan error, 2)
	for _, v := range []RenewalPrice{a, b} {
		wg.Add(1)
		go func(v RenewalPrice) {
			defer wg.Done()
			errc <- svc.SetRenewalPrice(context.Background(), v)
		}(v)
	}
	wg.Wait()
	close(errc)
	for err := range errc {
		if err != nil {
			t.Fatal(err)
		}
	}
	got, err := svc.RenewalPrice(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != a && got != b {
		t.Fatalf("结果应是某一份整份提交（%+v 或 %+v），得到 %+v", a, b, got)
	}
}
