//go:build windows

package main

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	"golang.org/x/sys/windows"
)

// 本机没开 TUN/VPN 时，自动取到的网卡就是系统去公网实际走的那块。
func TestPhysicalUplinkMatchesSystemChoice(t *testing.T) {
	var best uint32
	if err := windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: [4]byte{8, 8, 8, 8}}, &best); err != nil {
		t.Skip("本机没有默认路由")
	}
	routes, err := defaultRoutes()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range routes {
		if r.index == int(best) && looksVirtual(r.ifType, r.text) {
			t.Skip("本机默认路由在虚拟网卡上（开着 TUN/VPN），系统选择不可作对照")
		}
	}
	got, err := physicalUplink()
	if err != nil || got != int(best) {
		t.Fatalf("自动取到 %d err=%v，系统实际走 %d", got, err, best)
	}
}

// auto 模式：ICE 只看得到当前物理出口网卡，TCP 经绑定的 socket 能真实收发。
func TestAutoNetworkUsesCurrentUplink(t *testing.T) {
	index, err := physicalUplink()
	if err != nil {
		t.Skip("本机没有物理出口网卡")
	}
	auto, err := newBoundNetwork(autoInterface)
	if err != nil {
		t.Fatal(err)
	}
	pion, err := auto.FrawNetwork()
	if err != nil {
		t.Fatal(err)
	}
	ifaces, err := pion.Interfaces()
	if err != nil || len(ifaces) != 1 || ifaces[0].Index != index {
		t.Fatalf("网卡列表=%v err=%v，应只有 %d", ifaces, err, index)
	}
	uplink, err := net.InterfaceByIndex(index)
	if err != nil {
		t.Fatal(err)
	}
	addrs, _ := uplink.Addrs()
	var local net.IP
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
			local = n.IP
		}
	}
	if local == nil {
		t.Skip("出口网卡没有 IPv4 地址")
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort(local.String(), "0"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err == nil {
			_, _ = io.Copy(c, c)
			_ = c.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	conn, err := auto.DialContext(ctx, "tcp", M.ParseSocksaddr(ln.Addr().String()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 4)
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != "ping" {
		t.Fatalf("TCP 回声=%q err=%v", got, err)
	}
}
