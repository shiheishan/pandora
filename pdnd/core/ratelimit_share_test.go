package core

import (
	"sync"
	"testing"
)

// 共用后两个适配器拿到同一个令牌桶：同一用户同时连两个入站，限速不翻倍。
func TestSpeedLimitersShareOneBucket(t *testing.T) {
	var hub, a, b SpeedLimiters
	a.Share(&hub)
	b.Share(&hub)
	u := User{ID: 7, SpeedLimit: 1000}
	la, lb := a.For(u), b.For(u)
	if la == nil || la != lb {
		t.Fatalf("两个入站应共用同一个桶：%p %p", la, lb)
	}
	// 改限速：任一入站取到的都是重建后的同一个新桶。
	u.SpeedLimit = 2000
	na, nb := a.For(u), b.For(u)
	if na == la || na != nb {
		t.Fatalf("改限速后应共用新桶：old=%p a=%p b=%p", la, na, nb)
	}
	// 改成不限：任一入站取到 nil，旧桶被清。
	u.SpeedLimit = 0
	if a.For(u) != nil || b.For(u) != nil {
		t.Fatal("不限速应返回 nil")
	}
	u.SpeedLimit = 2000
	if a.For(u) == na {
		t.Fatal("不限速后再限速应是新桶")
	}
}

// 没共用时各入站各一个桶（旧行为），不同用户互不影响，Share 自己或 nil 不生效。
func TestSpeedLimitersDefaultIndependent(t *testing.T) {
	var a, b SpeedLimiters
	a.Share(nil)
	a.Share(&a)
	u := User{ID: 1, SpeedLimit: 500}
	if a.For(u) == b.For(u) {
		t.Fatal("未共用时两个入站应各有一个桶")
	}
	if a.For(User{ID: 2, SpeedLimit: 500}) == a.For(u) {
		t.Fatal("不同用户不能共用桶")
	}
}

// 并发取桶：-race 下不出数据竞争，且始终是同一个桶。
func TestSpeedLimitersSharedConcurrent(t *testing.T) {
	var hub SpeedLimiters
	var ls [4]SpeedLimiters
	for i := range ls {
		ls[i].Share(&hub)
	}
	u := User{ID: 3, SpeedLimit: 800}
	want := ls[0].For(u)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if ls[i%4].For(u) != want {
					t.Error("桶不一致")
					return
				}
				ls[i%4].For(User{ID: 99, SpeedLimit: 0})
			}
		}(i)
	}
	wg.Wait()
}
