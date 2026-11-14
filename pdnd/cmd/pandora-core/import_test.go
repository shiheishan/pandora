package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/aegispanel/nodeagent/clientinput"
)

func TestImportNode(t *testing.T) {
	var output, diagnostic bytes.Buffer
	text := `{"type":"hy3","tag":"fixture","server":"node.example.test","server_port":443,"password":"public credential","tls":{"enabled":true}}`
	if err := execute([]string{"--import-node", "sing-box"}, strings.NewReader(text), &output, &diagnostic); err != nil {
		t.Fatal(err)
	}
	var n clientinput.Node
	if json.Unmarshal(output.Bytes(), &n) != nil || n.Settings.ServerPort != 443 || diagnostic.Len() != 0 {
		t.Fatal("导入输出错误")
	}
	for _, args := range [][]string{{"--import-node", "xray"}, {"--import-node", "sing-box", "--check"}, {"--import-node", "sing-box", "--version"}} {
		output.Reset()
		if err := execute(args, strings.NewReader(text), &output, &diagnostic); err == nil || output.Len() != 0 {
			t.Fatal("非法导入被接受")
		}
	}
}
