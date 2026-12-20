package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"testing"
	"time"

	"github.com/aegispanel/nodeagent/core"
	"github.com/aegispanel/nodeagent/kernel"
)

// shortDrainLimits 把排空时限换成测试用的短值，结束时还原（连同进程级的转发空闲时间）。
func shortDrainLimits(t *testing.T, idleAfter, idle, hard time.Duration) {
	saved := drainLimits
	relayIdle, halfClose := core.RelayTimeouts()
	t.Cleanup(func() {
		drainLimits = saved
		core.SetRelayTimeouts(relayIdle, halfClose)
	})
	drainLimits.idleAfter, drainLimits.idle, drainLimits.hard = idleAfter, idle, hard
}

// busyKernel 是没启动的内核：UpgradeBusy 恒为真，上一代永远等不到「没有流」。
func busyKernel() *kernel.NativeCore { return kernel.NewNativeCoreWithLogger(nil, nil) }

// 第二档：排空满 idleAfter 才收紧空闲回收，只收紧不放宽。
func TestDrainOldTightensRelayIdle(t *testing.T) {
	for name, tc := range map[string]struct{ before, want time.Duration }{
		"比时限宽的收紧到时限": {30 * time.Minute, 7 * time.Second},
		"已经更紧的不动":    {2 * time.Second, 2 * time.Second},
		"关掉空闲回收的也收紧": {0, 7 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			shortDrainLimits(t, 600*time.Millisecond, 7*time.Second, time.Hour)
			core.SetRelayTimeouts(tc.before, time.Second)
			old, next := net.Pipe()
			defer next.Close()
			go func() { _, _ = io.Copy(io.Discard, next) }()
			request, client := net.Pipe()
			client.Close()
			c := &channel{Conn: old, in: json.NewDecoder(old), out: json.NewEncoder(old)}
			ctx, cancel := context.WithCancel(t.Context())
			result := make(chan string, 1)
			go func() { result <- c.drainOld(ctx, nil, busyKernel(), request) }()
			time.Sleep(300 * time.Millisecond)
			if idle, _ := core.RelayTimeouts(); idle != tc.before {
				t.Fatalf("没到时限就改了空闲回收：%v", idle)
			}
			time.Sleep(700 * time.Millisecond)
			if idle, _ := core.RelayTimeouts(); idle != tc.want {
				t.Fatalf("到时限后空闲回收是 %v，期望 %v", idle, tc.want)
			}
			cancel()
			if got := <-result; got != "cancelled" {
				t.Fatalf("退出原因 %s", got)
			}
		})
	}
}

// 第三档：上一代一直有流，新一代到硬上限关掉控制通道，上一代照通道断开退出；没到上限不动它。
func TestDrainHardCapEndsOld(t *testing.T) {
	shortDrainLimits(t, time.Hour, time.Hour, 800*time.Millisecond)
	old, next := net.Pipe()
	request, client := net.Pipe()
	client.Close()
	oldSide := &channel{Conn: old, in: json.NewDecoder(old), out: json.NewEncoder(old)}
	newSide := &channel{Conn: next, in: json.NewDecoder(next), out: json.NewEncoder(next), detach: func() {}}
	result := make(chan string, 1)
	go func() { result <- oldSide.drainOld(t.Context(), nil, busyKernel(), request) }()
	if err := newSide.expect("promoted"); err != nil {
		t.Fatal(err)
	}
	newer := kernel.NewNativeCoreWithLogger(nil, nil)
	newer.AttachDrain(func(string, []string, bool) {})
	watched := make(chan struct{})
	go func() { newSide.watchOld(t.Context(), newer); close(watched) }()
	select {
	case got := <-result:
		t.Fatalf("没到上限上一代就退出了：%s", got)
	case <-time.After(500 * time.Millisecond):
	}
	if !newer.Draining() {
		t.Fatal("没到上限新一代就不再等上一代")
	}
	select {
	case got := <-result:
		// 上一代先读到通道断开还是先写快照失败，取决于调度，两种都照停机流程收尾。
		if got != "control_read" && got != "snapshot_write" {
			t.Fatalf("退出原因 %s", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("过了硬上限，上一代还在排空")
	}
	<-watched
	if newer.Draining() {
		t.Fatal("上一代退出后新一代仍报排空中")
	}
}

func TestDrainOld(t *testing.T) {
	for _, want := range []string{"idle", "cancelled", "control_read", "promotion_write"} {
		t.Run(want, func(t *testing.T) {
			k := kernel.NewNativeCoreWithLogger(nil, nil)
			if err := k.Start(t.Context()); err != nil {
				t.Fatal(err)
			}
			defer k.Close()
			old, next := net.Pipe()
			defer old.Close()
			defer next.Close()
			request, client := net.Pipe()
			client.Close()
			c := &channel{Conn: old, in: json.NewDecoder(old), out: json.NewEncoder(old)}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			result := make(chan string, 1)
			go func() { result <- c.drainOld(ctx, nil, k, request) }()
			if want == "promotion_write" {
				next.Close()
			} else {
				dec := json.NewDecoder(next)
				var msg string
				if err := dec.Decode(&msg); err != nil || msg != "promoted" {
					t.Fatalf("交接确认 %q: %v", msg, err)
				}
				switch want {
				case "control_read":
					next.Close()
				case "cancelled":
					cancel()
				case "idle":
					for range 3 {
						var frame drainFrame
						if err := dec.Decode(&frame); err != nil || frame.Done || frame.Outcome != "" {
							t.Fatalf("过早报告排空: %+v %v", frame, err)
						}
					}
				}
			}
			if got := <-result; got != want {
				t.Fatalf("退出原因 %s，期望 %s", got, want)
			}
		})
	}
}
