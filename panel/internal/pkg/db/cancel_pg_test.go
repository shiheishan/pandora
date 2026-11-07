package db_test

// 要库，本机没有 PG 时跳过，以 CI 为准。

import (
	"context"
	"testing"
	"time"

	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/testkit"
)

// 真实 pgx + GORM 在请求取消、到期时返回的错误：取消要被 errs.IsCanceled 认出来（SQL 日志降级才起作用），
// 到期与独立故障不能被当成取消。手写的 %w 包装只能证明判定函数，这里证明驱动真的给出这样的错误链。
func TestRealDriverCancellationClassification(t *testing.T) {
	d := testkit.DB(t)
	var one int
	// 预热连接，免得取消落在建连上而不是查询执行中
	if err := d.Conn(context.Background()).Raw("SELECT 1").Scan(&one).Error; err != nil {
		t.Fatalf("预热: %v", err)
	}

	t.Run("查询执行中被取消", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		time.AfterFunc(100*time.Millisecond, cancel)
		start := time.Now()
		err := d.Conn(ctx).Exec("SELECT pg_sleep(5)").Error
		if err == nil {
			t.Fatal("取消后查询应返回错误")
		}
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Fatalf("取消后 %v 才返回，查询没被打断", elapsed)
		}
		t.Logf("错误形状 %T: %v", err, err)
		if !errs.IsCanceled(ctx, err) {
			t.Fatalf("真实驱动的取消错误没被 errs.IsCanceled 认出: %T %v", err, err)
		}
	})

	t.Run("发起查询前已取消", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := d.Conn(ctx).Exec("SELECT 1").Error
		if err == nil {
			t.Fatal("已取消的 ctx 上查询应返回错误")
		}
		t.Logf("错误形状 %T: %v", err, err)
		if !errs.IsCanceled(ctx, err) {
			t.Fatalf("真实驱动的取消错误没被 errs.IsCanceled 认出: %T %v", err, err)
		}
	})

	t.Run("到期不是取消", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		err := d.Conn(ctx).Exec("SELECT pg_sleep(5)").Error
		if err == nil {
			t.Fatal("到期后查询应返回错误")
		}
		t.Logf("错误形状 %T: %v", err, err)
		if errs.IsCanceled(ctx, err) {
			t.Fatalf("到期被当成了取消: %T %v", err, err)
		}
	})

	t.Run("独立 SQL 故障随后请求也取消了仍不是取消", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		err := d.Conn(ctx).Exec("SELECT * FROM pandora_no_such_table").Error
		cancel()
		if err == nil {
			t.Fatal("查不存在的表应返回错误")
		}
		t.Logf("错误形状 %T: %v", err, err)
		if errs.IsCanceled(ctx, err) {
			t.Fatalf("独立故障被当成了取消: %T %v", err, err)
		}
	})
}
