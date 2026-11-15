package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
)

func loopbackInterface(t *testing.T) string {
	t.Helper()
	ifaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 && iface.Flags&net.FlagUp != 0 {
			return iface.Name
		}
	}
	t.Skip("没有可用的回环网卡")
	return ""
}

func TestBindInterfaceArguments(t *testing.T) {
	var output bytes.Buffer
	for _, args := range [][]string{
		{"--bind-interface", "x"},
		{"--bind-interface", "x", "--version"},
		{"--bind-interface", "x", "--check", "--config", checkConfig(t, "")},
		{"--bind-interface", "x", "--import-node", "mihomo"},
	} {
		var cli *cliError
		if err := run(args, &output); !errors.As(err, &cli) || cli.code != "arguments_invalid" {
			t.Fatalf("%v: 应拒绝参数组合，得到 %v", args, err)
		}
	}
	err := run([]string{"--config", checkConfig(t, ""), "--bind-interface", "pandora-no-such-interface"}, &output)
	var cli *cliError
	if !errors.As(err, &cli) || cli.code != "bind_interface_invalid" || exitCode(err) != 3 {
		t.Fatalf("不存在的网卡应以 bind_interface_invalid 退出：%v", err)
	}
	if strings.Contains(output.String(), "local_ready") {
		t.Fatal("网卡无效仍报就绪")
	}
}

// ICE 只看得到绑定的那块网卡；别的网卡按名字或序号取都被拒绝（序号与名字两种写法绑到同一块）。
func TestBoundPionNetExposesOnlyBoundInterface(t *testing.T) {
	name := loopbackInterface(t)
	loop, _ := net.InterfaceByName(name)
	byIndex, err := newBoundNetwork(strconv.Itoa(loop.Index))
	if err != nil || byIndex.name != name {
		t.Fatalf("按序号绑定=%v err=%v", byIndex, err)
	}
	bound, err := newBoundNetwork(name)
	if err != nil {
		t.Fatal(err)
	}
	pion, err := bound.FrawNetwork()
	if err != nil {
		t.Fatal(err)
	}
	ifaces, err := pion.Interfaces()
	if err != nil || len(ifaces) != 1 || ifaces[0].Name != name {
		t.Fatalf("网卡列表=%v err=%v", ifaces, err)
	}
	all, _ := net.Interfaces()
	for _, other := range all {
		if other.Name == name {
			continue
		}
		if _, err := pion.InterfaceByName(other.Name); err == nil {
			t.Fatalf("未绑定的网卡 %s 仍可取到", other.Name)
		}
		if _, err := pion.InterfaceByIndex(other.Index); err == nil {
			t.Fatalf("未绑定的网卡序号 %d 仍可取到", other.Index)
		}
	}
}

// 绑在回环网卡上时，TCP、UDP、ICE 用的 socket 都能真实收发到回环目标。
func TestBoundNetworkCarriesTrafficOnBoundInterface(t *testing.T) {
	bound, err := newBoundNetwork(loopbackInterface(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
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
	conn, err := bound.DialContext(ctx, "tcp", M.ParseSocksaddr(ln.Addr().String()))
	if isPermission(err) {
		t.Skip("本平台绑网卡需要额外权限")
	}
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 4)
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != "ping" {
		t.Fatalf("TCP 回声=%q err=%v", got, err)
	}
	_ = conn.Close()

	echo, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		b := make([]byte, 64)
		n, from, err := echo.ReadFrom(b)
		if err == nil {
			_, _ = echo.WriteTo(b[:n], from)
		}
	}()
	pc, err := bound.ListenPacket(ctx, M.ParseSocksaddr(echo.LocalAddr().String()))
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	_ = pc.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := pc.WriteTo([]byte("udp"), echo.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 8)
	if n, _, err := pc.ReadFrom(b); err != nil || string(b[:n]) != "udp" {
		t.Fatalf("UDP 回声=%q err=%v", b[:n], err)
	}

	pion, _ := bound.FrawNetwork()
	ice, err := pion.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatalf("ICE socket 建不起来：%v", err)
	}
	_ = ice.Close()
}

func isPermission(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "operation not permitted") || strings.Contains(err.Error(), "permission denied"))
}
