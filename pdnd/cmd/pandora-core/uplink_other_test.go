//go:build !windows

package main

import (
	"bytes"
	"errors"
	"testing"
)

// 读不了路由表的平台上 auto 直接拒绝，不退回不绑定（那样会绕回宿主 TUN）。
func TestAutoInterfaceUnsupportedElsewhere(t *testing.T) {
	var output bytes.Buffer
	err := run([]string{"--config", checkConfig(t, ""), "--bind-interface", "auto"}, &output)
	var cli *cliError
	if !errors.As(err, &cli) || cli.code != "bind_interface_invalid" {
		t.Fatalf("应以 bind_interface_invalid 拒绝：%v", err)
	}
}
