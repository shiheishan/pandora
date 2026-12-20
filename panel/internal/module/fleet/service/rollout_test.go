package service

// 收敛接线里不连库的一样：读 cgroup 内存（MemBusy）。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadCgroupMemory(t *testing.T) {
	root := t.TempDir()
	proc := filepath.Join(root, "cgroup")
	sys := filepath.Join(root, "sys")
	dir := filepath.Join(sys, "system.slice", "pandora-serve.service")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, ok := readCgroupMemory(proc, sys); ok {
		t.Fatal("没有 /proc/self/cgroup 时应读不出")
	}
	// 只有 v1 的行：不认
	write(proc, "12:memory:/system.slice/pandora-serve.service\n")
	if _, _, ok := readCgroupMemory(proc, sys); ok {
		t.Fatal("没有 0:: 行时应读不出")
	}
	write(proc, "0::/system.slice/pandora-serve.service\n")
	if _, _, ok := readCgroupMemory(proc, sys); ok {
		t.Fatal("没有 memory.current 时应读不出")
	}
	write(filepath.Join(dir, "memory.current"), "322122547\n")
	write(filepath.Join(dir, "memory.max"), "max\n")
	if _, _, ok := readCgroupMemory(proc, sys); ok {
		t.Fatal("上限是 max（没有上限）时应读不出")
	}
	write(filepath.Join(dir, "memory.max"), "536870912\n")
	current, limit, ok := readCgroupMemory(proc, sys)
	if !ok || current != 322122547 || limit != 536870912 {
		t.Fatalf("读到 %d / %d ok=%v", current, limit, ok)
	}
	// 能回收的文件缓存不算占用。数字取自 12-20 生产的 serve：连缓存是上限的 66%，放量被 mem_busy 挡了
	// 一个多小时；去掉 inactive_file 与 active_file 后是 49%。shmem 不在这两项里，不减。
	write(filepath.Join(dir, "memory.current"), "353087488\n")
	write(filepath.Join(dir, "memory.stat"), "anon 254001152\nfile 90415104\nshmem 4096\ninactive_file 46972928\nactive_file 43446272\n")
	current, limit, ok = readCgroupMemory(proc, sys)
	if !ok || current != 353087488-46972928-43446272 || limit != 536870912 {
		t.Fatalf("去掉文件缓存后读到 %d / %d ok=%v", current, limit, ok)
	}
	if float64(current) >= rolloutMemBusyRatio*float64(limit) {
		t.Fatalf("生产那一刻的用量 %d / %d 不该算忙", current, limit)
	}
	// 两个文件不是同一刻读的：缓存比用量大时按 0，不能减成一个极大的数
	write(filepath.Join(dir, "memory.current"), "1000\n")
	if current, _, ok = readCgroupMemory(proc, sys); !ok || current != 0 {
		t.Fatalf("缓存比用量大时读到 %d ok=%v", current, ok)
	}
}

func TestRolloutMemBusy(t *testing.T) {
	s := &Service{}
	for _, c := range []struct {
		current, limit uint64
		ok, want       bool
	}{
		{599, 1000, true, false},
		{600, 1000, true, true},
		{1000, 1000, true, true},
		{900, 1000, false, false}, // 读不出
		{900, 0, true, false},     // 没有上限
	} {
		s.rollout.memUsage = func() (uint64, uint64, bool) { return c.current, c.limit, c.ok }
		if got := s.rolloutMemBusy(); got != c.want {
			t.Errorf("用量 %d / %d ok=%v：得 %v，应 %v", c.current, c.limit, c.ok, got, c.want)
		}
	}
}
