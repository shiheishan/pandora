package main

import (
	"bytes"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkConfig(t *testing.T, extra string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "client.json")
	data := `{"version":1,"nodes":[{"name":"test","type":"hy3","listen":"127.0.0.1:0","username":"local-user-fixture","password":"local-pass-fixture","settings":{"server":"node.example.test","server_port":443,"password":"remote-pass-fixture"` + extra + `}}]}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckValidatesProtocolSettings(t *testing.T) {
	for _, extra := range []string{"", `,"caps":"mp"`, `,"certificate_sha256":"invalid"`, `,"mode":"masque"`, `,"unknown":"secret-fixture"`} {
		t.Run(extra, func(t *testing.T) {
			var output bytes.Buffer
			err := run([]string{"--check", "--config", checkConfig(t, extra)}, &output)
			if extra == "" {
				if err != nil || !strings.Contains(output.String(), `"code":"config_valid"`) {
					t.Fatalf("合法配置预检失败: %v %s", err, output.String())
				}
			} else if err == nil {
				t.Fatal("接受了错误的协议参数")
			}
		})
	}
}

func TestCheckDoesNotBind(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	path := checkConfig(t, "")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b = bytes.ReplaceAll(b, []byte("127.0.0.1:0"), []byte(ln.Addr().String()))
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := run([]string{"--check", "--config", path}, &output); err != nil {
		t.Fatal("预检不应尝试绑定端口", err)
	}
	if err := run([]string{"--config", path}, &output); err == nil {
		t.Fatal("实际启动应因端口占用失败")
	} else if exitCode(err) != 4 {
		t.Fatalf("端口失败退出码: %d", exitCode(err))
	}
}

func TestDiagnosticNeverEchoesArgumentsOrConfig(t *testing.T) {
	for _, args := range [][]string{
		{"--unknown-secret-fixture"},
		{"--config", "missing-secret-fixture"},
		{"--check", "--version"},
		{"--check", "--config", checkConfig(t, `,"unknown":"secret-fixture"`)},
	} {
		var output bytes.Buffer
		err := run(args, &output)
		if err == nil {
			t.Fatal("非法输入被接受")
		}
		writeFailure(&output, err)
		if strings.Contains(output.String(), "secret-fixture") {
			t.Fatal("诊断泄露输入")
		}
		var diagnostic map[string]any
		if err := json.Unmarshal(output.Bytes(), &diagnostic); err != nil {
			t.Fatal("诊断不是单个 JSON", err)
		}
		if diagnostic["level"] != "error" || diagnostic["code"] == "" {
			t.Fatal("缺少稳定错误代码")
		}
	}
}
