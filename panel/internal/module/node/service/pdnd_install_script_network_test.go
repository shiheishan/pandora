package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 安装脚本的系统参数测试：drop-in 只调大不调小、网络质量参数只补缺且只做一次。
// 与 pdnd_install_script_test.go 同包同主题，只是为了控制单文件行数而拆出。

// 系统参数：在桩 sysctl 上只跑那一段函数，看 drop-in 的内容——缺的补上、小的调大、
// 机器上已有更大的值原样保留（只调大不调小），并且立即应用一次。
func TestInstallScriptSysctlDropInOnlyRaises(t *testing.T) {
	bash := bashOrSkip(t)
	script := writeRenderedScript(t)
	root := t.TempDir()
	fakeBin := filepath.Join(root, "bin")
	if err := os.MkdirAll(fakeBin, 0o700); err != nil {
		t.Fatal(err)
	}
	applied := filepath.Join(root, "applied")
	// 当前值：conntrack 只有 1c1g 镜像的 8192；somaxconn、wmem_max 已经比目标大；
	// 端口范围比目标窄；netdev_max_backlog 读不到（模块未加载之类）。
	stub := `#!/bin/sh
if [ "$1" = "-n" ]; then
  case "$2" in
    net.netfilter.nf_conntrack_max) echo 8192 ;;
    net.core.somaxconn) echo 131072 ;;
    net.ipv4.tcp_max_tw_buckets) echo 32768 ;;
    net.ipv4.tcp_max_syn_backlog) echo 4096 ;;
    net.core.rmem_max) echo 212992 ;;
    net.core.wmem_max) echo 33554432 ;;
    net.ipv4.ip_local_port_range) printf '32768\t60999\n' ;;
    *) exit 1 ;;
  esac
  exit 0
fi
echo "$*" >> "` + applied + `"
`
	if err := os.WriteFile(filepath.Join(fakeBin, "sysctl"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	hashsize := filepath.Join(root, "hashsize")
	if err := os.WriteFile(hashsize, []byte("2048\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sysctlDir, modprobeDir := filepath.Join(root, "sysctl.d"), filepath.Join(root, "modprobe.d")
	out, code := runLib(t, bash, script, `pandora_tune_sysctl`, []string{
		"PATH=" + fakeBin + ":" + os.Getenv("PATH"),
		"PANDORA_SYSCTL_DIR=" + sysctlDir,
		"PANDORA_MODPROBE_DIR=" + modprobeDir,
		"PANDORA_CONNTRACK_HASHSIZE_PATH=" + hashsize,
	})
	if code != 0 {
		t.Fatalf("sysctl 段执行失败：%d\n%s", code, out)
	}
	raw, err := os.ReadFile(filepath.Join(sysctlDir, "90-pandora-native.conf"))
	if err != nil {
		t.Fatal(err)
	}
	conf := string(raw)
	for _, line := range []string{
		"net.netfilter.nf_conntrack_max = 524288",
		"net.ipv4.tcp_max_tw_buckets = 262144",
		"net.core.somaxconn = 131072", // 已有更大的值，不调小
		"net.ipv4.tcp_max_syn_backlog = 65535",
		"net.core.rmem_max = 16777216",
		"net.core.wmem_max = 33554432", // 已有更大的值，不调小
		"net.core.netdev_max_backlog = 16384",
		"net.ipv4.ip_local_port_range = 1024 65535",
		"net.ipv4.tcp_tw_reuse = 1",
	} {
		if !strings.Contains(conf, line+"\n") {
			t.Fatalf("drop-in 缺少 %q：\n%s", line, conf)
		}
	}
	modprobe, err := os.ReadFile(filepath.Join(modprobeDir, "pandora-native.conf"))
	if err != nil || strings.TrimSpace(string(modprobe)) != "options nf_conntrack hashsize=131072" {
		t.Fatalf("modprobe 参数=%q err=%v", modprobe, err)
	}
	if got, _ := os.ReadFile(hashsize); strings.TrimSpace(string(got)) != "131072" {
		t.Fatalf("已加载的 conntrack hashsize 应立即调大，got %q", got)
	}
	if got, _ := os.ReadFile(applied); !strings.Contains(string(got), "-e -p "+filepath.Join(sysctlDir, "90-pandora-native.conf")) {
		t.Fatalf("drop-in 应立即应用一次（-e 忽略未加载模块的键），got %q", got)
	}
}

// writeNetworkStubs 造桩 sysctl 与桩 modprobe。sysctl -n <键> 按 values 回，不在表里就读不到（退出 1）。
// loadFlag 非空时：桩 modprobe 一跑就建这个标志文件，此后桩 sysctl 报告的可用拥塞控制里才多出 bbr
// （模拟「模块还没加载，modprobe 之后才有」）。modprobeLog 记下每次 modprobe 的参数。
func writeNetworkStubs(t *testing.T, root string, values map[string]string, loadFlag string) (fakeBin, modprobeLog string) {
	t.Helper()
	fakeBin = filepath.Join(root, "bin")
	if err := os.MkdirAll(fakeBin, 0o700); err != nil {
		t.Fatal(err)
	}
	modprobeLog = filepath.Join(root, "modprobe.log")
	var cases strings.Builder
	for key, value := range values {
		if key == "net.ipv4.tcp_available_congestion_control" && loadFlag != "" {
			cases.WriteString("    " + key + ") printf '%s' '" + value + "'; [ -f '" + loadFlag + "' ] && printf ' bbr'; echo ;;\n")
			continue
		}
		cases.WriteString("    " + key + ") printf '%s\\n' '" + value + "' ;;\n")
	}
	sysctl := "#!/bin/sh\nif [ \"$1\" = \"-n\" ]; then\n  case \"$2\" in\n" + cases.String() + "    *) exit 1 ;;\n  esac\n  exit 0\nfi\nexit 0\n"
	if err := os.WriteFile(filepath.Join(fakeBin, "sysctl"), []byte(sysctl), 0o700); err != nil {
		t.Fatal(err)
	}
	modprobe := "#!/bin/sh\necho \"$*\" >> '" + modprobeLog + "'\n"
	if loadFlag != "" {
		modprobe += "touch '" + loadFlag + "'\n"
	}
	if err := os.WriteFile(filepath.Join(fakeBin, "modprobe"), []byte(modprobe), 0o700); err != nil {
		t.Fatal(err)
	}
	return fakeBin, modprobeLog
}

// 网络质量参数只在第一次装、且当时还没有 bbr（拥塞控制还是发行版缺省的 cubic / reno）时补一整段：
// 内核没加载 bbr 就先试着加载，缓冲上限只放大不缩小；已经有 bbr / 别的拥塞控制设置、或读不到（容器）整段不动。
// 补没补都留一行标记，以后重装不再判断（见 TestInstallScriptNetworkQualityOnlyOnce）。
func TestInstallScriptSysctlNetworkQuality(t *testing.T) {
	bash := bashOrSkip(t)
	script := writeRenderedScript(t)
	const (
		tcpRmem6M = "4096\t131072\t6291456"
		tcpWmem4M = "4096\t16384\t4194304"
	)
	cases := []struct {
		name         string
		values       map[string]string
		loadFlag     bool
		wantLines    []string
		wantAbsent   []string
		wantMarker   string
		wantModprobe bool
	}{
		{
			name: "发行版缺省全部调到位",
			values: map[string]string{
				"net.ipv4.tcp_available_congestion_control": "reno cubic bbr",
				"net.ipv4.tcp_congestion_control":           "cubic",
				"net.core.default_qdisc":                    "fq_codel",
				"net.ipv4.tcp_slow_start_after_idle":        "1",
				"net.ipv4.tcp_mtu_probing":                  "0",
				"net.ipv4.tcp_rmem":                         tcpRmem6M,
				"net.ipv4.tcp_wmem":                         tcpWmem4M,
			},
			wantLines: []string{
				"net.ipv4.tcp_congestion_control = bbr",
				"net.core.default_qdisc = fq",
				"net.ipv4.tcp_slow_start_after_idle = 0",
				"net.ipv4.tcp_mtu_probing = 1",
				"net.ipv4.tcp_rmem = 4096 131072 16777216",
				"net.ipv4.tcp_wmem = 4096 16384 16777216",
			},
			wantMarker: "applied",
		},
		{
			name: "没有 bbr 时补，但机器上已经更大的值保持原值、已有的队列不换",
			values: map[string]string{
				"net.ipv4.tcp_available_congestion_control": "reno cubic bbr",
				"net.ipv4.tcp_congestion_control":           "reno",
				"net.core.default_qdisc":                    "cake",
				"net.ipv4.tcp_slow_start_after_idle":        "0",
				"net.ipv4.tcp_mtu_probing":                  "2",
				"net.ipv4.tcp_rmem":                         tcpRmem6M,
				"net.ipv4.tcp_wmem":                         "4096\t16384\t33554432",
			},
			wantLines: []string{
				"net.ipv4.tcp_congestion_control = bbr",
				"net.ipv4.tcp_slow_start_after_idle = 0",
				"net.ipv4.tcp_mtu_probing = 2",
				"net.ipv4.tcp_rmem = 4096 131072 16777216",
				"net.ipv4.tcp_wmem = 4096 16384 33554432",
			},
			wantAbsent: []string{"net.core.default_qdisc"},
			wantMarker: "applied",
		},
		{
			name: "管理员自己选了 bbr2：整段不动，只留标记",
			values: map[string]string{
				"net.ipv4.tcp_available_congestion_control": "reno cubic bbr2",
				"net.ipv4.tcp_congestion_control":           "bbr2",
				"net.core.default_qdisc":                    "cake",
				"net.ipv4.tcp_slow_start_after_idle":        "1",
				"net.ipv4.tcp_mtu_probing":                  "0",
				"net.ipv4.tcp_rmem":                         tcpRmem6M,
				"net.ipv4.tcp_wmem":                         tcpWmem4M,
			},
			wantAbsent: []string{"tcp_congestion_control", "default_qdisc", "tcp_slow_start_after_idle", "tcp_mtu_probing", "tcp_rmem", "tcp_wmem"},
			wantMarker: "skipped",
		},
		{
			name: "已经有 bbr（别人配好的）：什么都不补，也不去重写它",
			values: map[string]string{
				"net.ipv4.tcp_available_congestion_control": "reno cubic bbr",
				"net.ipv4.tcp_congestion_control":           "bbr",
				"net.core.default_qdisc":                    "pfifo_fast",
				"net.ipv4.tcp_slow_start_after_idle":        "1",
				"net.ipv4.tcp_mtu_probing":                  "0",
				"net.ipv4.tcp_rmem":                         tcpRmem6M,
			},
			wantAbsent: []string{"tcp_congestion_control", "default_qdisc", "tcp_slow_start_after_idle", "tcp_mtu_probing", "tcp_rmem", "tcp_wmem"},
			wantMarker: "skipped",
		},
		{
			name: "bbr 模块还没加载：先 modprobe 再启用",
			values: map[string]string{
				"net.ipv4.tcp_available_congestion_control": "reno cubic",
				"net.ipv4.tcp_congestion_control":           "cubic",
				"net.core.default_qdisc":                    "pfifo_fast",
			},
			loadFlag:     true,
			wantLines:    []string{"net.ipv4.tcp_congestion_control = bbr", "net.core.default_qdisc = fq"},
			wantMarker:   "applied",
			wantModprobe: true,
		},
		{
			name: "内核根本没有 bbr：试过加载，不写拥塞控制，其余照常",
			values: map[string]string{
				"net.ipv4.tcp_available_congestion_control": "reno cubic",
				"net.ipv4.tcp_congestion_control":           "cubic",
				"net.core.default_qdisc":                    "fq_codel",
				"net.ipv4.tcp_mtu_probing":                  "0",
			},
			wantLines:    []string{"net.ipv4.tcp_mtu_probing = 1"},
			wantAbsent:   []string{"net.ipv4.tcp_congestion_control", "net.core.default_qdisc"},
			wantMarker:   "applied",
			wantModprobe: true,
		},
		{
			name:       "什么都读不到（容器）：网络质量整段跳过，原有参数照写",
			values:     map[string]string{},
			wantLines:  []string{"net.ipv4.tcp_tw_reuse = 1"},
			wantAbsent: []string{"tcp_congestion_control", "default_qdisc", "tcp_slow_start_after_idle", "tcp_mtu_probing", "tcp_rmem", "tcp_wmem"},
			wantMarker: "skipped",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			flag := ""
			if tc.loadFlag {
				flag = filepath.Join(root, "bbr-loaded")
			}
			fakeBin, modprobeLog := writeNetworkStubs(t, root, tc.values, flag)
			hashsize := filepath.Join(root, "hashsize")
			if err := os.WriteFile(hashsize, []byte("2048\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			sysctlDir := filepath.Join(root, "sysctl.d")
			out, code := runLib(t, bash, script, `pandora_tune_sysctl`, []string{
				"PATH=" + fakeBin + ":" + os.Getenv("PATH"),
				"PANDORA_SYSCTL_DIR=" + sysctlDir,
				"PANDORA_MODPROBE_DIR=" + filepath.Join(root, "modprobe.d"),
				"PANDORA_CONNTRACK_HASHSIZE_PATH=" + hashsize,
			})
			if code != 0 {
				t.Fatalf("sysctl 段执行失败：%d\n%s", code, out)
			}
			raw, err := os.ReadFile(filepath.Join(sysctlDir, "90-pandora-native.conf"))
			if err != nil {
				t.Fatal(err)
			}
			conf := string(raw)
			for _, line := range tc.wantLines {
				if !strings.Contains(conf, line+"\n") {
					t.Fatalf("drop-in 缺少 %q：\n%s", line, conf)
				}
			}
			for _, key := range tc.wantAbsent {
				if strings.Contains(conf, key) {
					t.Fatalf("drop-in 不该出现 %q：\n%s", key, conf)
				}
			}
			if !strings.Contains(conf, "# pandora-network-quality: "+tc.wantMarker) {
				t.Fatalf("drop-in 应留下标记 %q：\n%s", tc.wantMarker, conf)
			}
			logged, _ := os.ReadFile(modprobeLog)
			if tc.wantModprobe != strings.Contains(string(logged), "tcp_bbr") {
				t.Fatalf("modprobe 调用 = %q，期望尝试加载=%v", logged, tc.wantModprobe)
			}
		})
	}
}

// 只做一次：第一次装时补上的，重装原样保留（哪怕此时机器已经是 bbr，或被别人改回了别的）；
// 第一次装时就已经有 bbr 的，之后机器变成 cubic 也不去补。
func TestInstallScriptNetworkQualityOnlyOnce(t *testing.T) {
	bash := bashOrSkip(t)
	script := writeRenderedScript(t)
	hashsizeOf := func(root string) string {
		p := filepath.Join(root, "hashsize")
		if err := os.WriteFile(p, []byte("2048\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	run := func(t *testing.T, root string, values map[string]string) string {
		t.Helper()
		fakeBin, _ := writeNetworkStubs(t, root, values, "")
		sysctlDir := filepath.Join(root, "sysctl.d")
		out, code := runLib(t, bash, script, `pandora_tune_sysctl`, []string{
			"PATH=" + fakeBin + ":" + os.Getenv("PATH"),
			"PANDORA_SYSCTL_DIR=" + sysctlDir,
			"PANDORA_MODPROBE_DIR=" + filepath.Join(root, "modprobe.d"),
			"PANDORA_CONNTRACK_HASHSIZE_PATH=" + hashsizeOf(root),
		})
		if code != 0 {
			t.Fatalf("sysctl 段执行失败：%d\n%s", code, out)
		}
		raw, err := os.ReadFile(filepath.Join(sysctlDir, "90-pandora-native.conf"))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	cubic := map[string]string{
		"net.ipv4.tcp_available_congestion_control": "reno cubic bbr",
		"net.ipv4.tcp_congestion_control":           "cubic",
		"net.core.default_qdisc":                    "fq_codel",
		"net.ipv4.tcp_slow_start_after_idle":        "1",
		"net.ipv4.tcp_mtu_probing":                  "0",
		"net.ipv4.tcp_rmem":                         "4096\t131072\t6291456",
		"net.ipv4.tcp_wmem":                         "4096\t16384\t4194304",
	}
	afterApply := map[string]string{ // 第一次装完之后机器的样子：已经是 bbr + fq
		"net.ipv4.tcp_available_congestion_control": "reno cubic bbr",
		"net.ipv4.tcp_congestion_control":           "bbr",
		"net.core.default_qdisc":                    "fq",
		"net.ipv4.tcp_slow_start_after_idle":        "0",
		"net.ipv4.tcp_mtu_probing":                  "1",
		"net.ipv4.tcp_rmem":                         "4096\t131072\t16777216",
		"net.ipv4.tcp_wmem":                         "4096\t16384\t16777216",
	}
	block := func(conf string) string {
		_, rest, _ := strings.Cut(conf, "# pandora-network-quality")
		return rest
	}

	t.Run("第一次补上的，重装时原样保留", func(t *testing.T) {
		root := t.TempDir()
		first := run(t, root, cubic)
		if !strings.Contains(first, "net.ipv4.tcp_congestion_control = bbr\n") {
			t.Fatalf("第一次应补 bbr：\n%s", first)
		}
		// 重装时机器已是 bbr（我们自己补的）：不能因为「现在有 bbr 了」就把这段从 drop-in 里丢掉，否则重启后又回 cubic。
		second := run(t, root, afterApply)
		if block(second) != block(first) {
			t.Fatalf("重装应原样保留第一次的内容\n第一次：%q\n第二次：%q", block(first), block(second))
		}
		// 再被别人改回 cubic 也不去争：仍然是原样保留，不重新判断。
		third := run(t, root, cubic)
		if block(third) != block(first) {
			t.Fatalf("第三次也应原样保留\n第一次：%q\n第三次：%q", block(first), block(third))
		}
	})
	t.Run("第一次装时已经有 bbr 的，之后变成 cubic 也不补", func(t *testing.T) {
		root := t.TempDir()
		first := run(t, root, afterApply)
		if strings.Contains(first, "tcp_congestion_control") || !strings.Contains(first, "# pandora-network-quality: skipped") {
			t.Fatalf("已有 bbr 时不该写拥塞控制，只留 skipped 标记：\n%s", first)
		}
		second := run(t, root, cubic)
		if strings.Contains(second, "tcp_congestion_control") || strings.Contains(second, "tcp_rmem") {
			t.Fatalf("以后机器变了也不再补：\n%s", second)
		}
		if block(second) != block(first) {
			t.Fatalf("skipped 标记应原样保留\n第一次：%q\n第二次：%q", block(first), block(second))
		}
	})
}
