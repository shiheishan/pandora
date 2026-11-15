package main

import "testing"

// 选路与 Windows 一致：跃点合计最小；未启用的、虚拟的（类型或名字）不算。
func TestPickUplinkFollowsWindowsMetricAndSkipsVirtual(t *testing.T) {
	ethernet := uplinkRoute{index: 24, metric: 25, up: true, ifType: 6, text: "以太网 Intel Ethernet"}
	wifi := uplinkRoute{index: 21, metric: 30, up: true, ifType: 71, text: "WLAN Intel Wi-Fi"}
	tun := uplinkRoute{index: 40, metric: 1, up: true, ifType: 53, text: "Mihomo Wintun"}
	tap := uplinkRoute{index: 41, metric: 2, up: true, ifType: 6, text: "VPN TAP-Windows Adapter"}
	cases := []struct {
		name   string
		routes []uplinkRoute
		want   int
		ok     bool
	}{
		{"有线跃点小", []uplinkRoute{wifi, ethernet}, 24, true},
		{"TUN 与类型为以太网的 VPN 不算", []uplinkRoute{tun, tap, wifi, ethernet}, 24, true},
		{"网线拔了只剩 Wi-Fi", []uplinkRoute{tun, {index: 24, metric: 25, up: false, ifType: 6}, wifi}, 21, true},
		{"只有虚拟网卡", []uplinkRoute{tun, tap}, 0, false},
		{"没有默认路由", nil, 0, false},
	}
	for _, c := range cases {
		got, ok := pickUplink(c.routes)
		if got != c.want || ok != c.ok {
			t.Fatalf("%s: 得到 %d/%v，应为 %d/%v", c.name, got, ok, c.want, c.ok)
		}
	}
}
