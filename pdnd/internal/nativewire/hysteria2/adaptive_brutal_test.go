package hysteria2

import (
	"testing"
	"time"
)

var testNow = time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)

func TestDecideBrutalCutsWhenQueueFull(t *testing.T) {
	// 基准 10ms，当前 350ms：队列被灌满，目标 1000 降到 700。
	target, apply := decideBrutal(100e6, 1000e6, 1e6, 350*time.Millisecond, 10*time.Millisecond,
		testNow, testNow)
	if !apply || target != 70e6 {
		t.Fatalf("target=%d apply=%v, want 70000000 true", target, apply)
	}
}

func TestDecideBrutalIgnoresSmallRTTGrowth(t *testing.T) {
	// 2 倍基准且只多 15ms：不算拥塞。
	target, apply := decideBrutal(100e6, 1000e6, 1e6, 30*time.Millisecond, 15*time.Millisecond,
		testNow, testNow)
	if apply || target != 100e6 {
		t.Fatalf("target=%d apply=%v, want 100000000 false", target, apply)
	}
}

func TestDecideBrutalFloor(t *testing.T) {
	// 已经在下限，不再降。
	target, apply := decideBrutal(5e6, 1000e6, 5e6, 500*time.Millisecond, 10*time.Millisecond,
		testNow, testNow)
	if apply || target != 5e6 {
		t.Fatalf("target=%d apply=%v, want 5000000 false", target, apply)
	}
	// 降到地板以下时夹住。
	target, apply = decideBrutal(6e6, 1000e6, 5e6, 500*time.Millisecond, 10*time.Millisecond,
		testNow, testNow)
	if !apply || target != 5e6 {
		t.Fatalf("target=%d apply=%v, want 5000000 true", target, apply)
	}
}

func TestDecideBrutalProbe(t *testing.T) {
	// RTT 正常、未到试探时间：不动。
	target, apply := decideBrutal(50e6, 100e6, 1e6, 10*time.Millisecond, 10*time.Millisecond,
		testNow, testNow.Add(time.Minute))
	if apply || target != 50e6 {
		t.Fatalf("未到试探时间 target=%d apply=%v", target, apply)
	}
	// 到点：+10%。
	target, apply = decideBrutal(50e6, 100e6, 1e6, 10*time.Millisecond, 10*time.Millisecond,
		testNow, testNow.Add(-time.Second))
	if !apply || target != 55e6 {
		t.Fatalf("试探 target=%d apply=%v, want 55000000 true", target, apply)
	}
	// 已达声明值：不再探。
	target, apply = decideBrutal(100e6, 100e6, 1e6, 10*time.Millisecond, 10*time.Millisecond,
		testNow, testNow.Add(-time.Second))
	if apply || target != 100e6 {
		t.Fatalf("达上限 target=%d apply=%v", target, apply)
	}
}
