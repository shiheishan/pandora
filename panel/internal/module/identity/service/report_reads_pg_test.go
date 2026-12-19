package service

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

// 注册按时段计数：第 k 段是 (end − k 天 − 6 小时, end − k 天]，只数走完注册入口的（注册会话 consumed_at 落在段里）。
// 分销商挂靠账号、后台批量生成这类直接建的账号成批出现、不经注册入口，不算：
// 生产 12-19 一个分销商前几天在同一钟点成批建号撑高了基准，那晚没建，就报了「注册骤降」。时间放在 2001 年，避开别的用例的数据。
func TestSignupWindowsPG(t *testing.T) {
	e, ctx := newEnv(t)
	end := time.Date(2001, 1, 8, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	for _, at := range []time.Time{
		end,                                      // k=0：右端点算
		end.Add(-5 * time.Hour),                  // k=0
		end.Add(-6*time.Hour + time.Microsecond), // k=0
		end.Add(-6 * time.Hour),                  // 左端点不算
		end.Add(-day),                            // k=1
		end.Add(-day - 7*time.Hour),              // 两段之间，不算
		end.Add(-2*day - time.Hour),              // k=2
		end.Add(time.Second),                     // 晚于 end，不算
	} {
		email := "win-" + uuid.NewString() + "@example.test"
		if err := e.exec(ctx, `INSERT INTO registration_sessions (token_hash, email, status, expires_at, consumed_at, created_at)
			VALUES (sha256(convert_to(?, 'UTF8')), ?, 'consumed', ?, ?, ?)`, email, email, at.Add(time.Hour), at, at.Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	// 没走完的注册会话不算；不经注册入口直接建的账号（挂靠、批量生成）不算
	pending := "pending-" + uuid.NewString() + "@example.test"
	if err := e.exec(ctx, `INSERT INTO registration_sessions (token_hash, email, status, expires_at, created_at)
		VALUES (sha256(convert_to(?, 'UTF8')), ?, 'pending', ?, ?)`, pending, pending, end.Add(time.Hour), end.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		if err := e.exec(ctx, `INSERT INTO users (email, created_at) VALUES (?, ?)`, "agent-"+uuid.NewString()+"@example.test", end.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := e.svc.SignupWindows(ctx, end, 6*time.Hour, 3)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int64{3, 1, 1, 0}; !slices.Equal(got, want) {
		t.Fatalf("按时段计数 %v，想要 %v", got, want)
	}
}
