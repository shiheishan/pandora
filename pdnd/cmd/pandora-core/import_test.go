package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/aegispanel/nodeagent/clientinput"
)

func TestImportProtocolExtensions(t *testing.T) {
	for _, typ := range []string{"fless", "fraw"} {
		settings := `{"endpoint":"https://signal.example.test","user":"public-fixture","password":"public credential","candidate_ips":["192.0.2.1"],"mode":"datachannel","wire_version":1}`
		if typ == "fless" {
			settings = `{"server":"node.example.test","server_port":443,"password":"public credential","server_name":"node.example.test","public_key":"CQAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","short_id":"01020304","wire_version":1}`
		}
		for _, format := range []string{"mihomo", "clash-meta", "sing-box"} {
			nameKey := "name"
			if format == "sing-box" {
				nameKey = "tag"
			}
			text := `{"` + nameKey + `":"fixture","type":"` + typ + `","pandora":{"version":1,"settings":` + settings + `}}`
			var output, diagnostic bytes.Buffer
			if err := execute([]string{"--import-node", format}, strings.NewReader(text), &output, &diagnostic); err != nil {
				t.Fatal(typ, format, err)
			}
			var node clientinput.Node
			if json.Unmarshal(output.Bytes(), &node) != nil || node.Type != typ || node.Name != "fixture" || diagnostic.Len() != 0 {
				t.Fatal("协议导入输出或诊断不合法")
			}
			output.Reset()
			bad := strings.Replace(text, `"wire_version":1`, `"wire_version":2`, 1)
			err := execute([]string{"--import-node", format}, strings.NewReader(bad), &output, &diagnostic)
			if err == nil || exitCode(err) != 3 || output.Len() != 0 {
				t.Fatal("非法协议导入没有中性拒绝")
			}
		}
	}
}

func TestImportNode(t *testing.T) {
	var output, diagnostic bytes.Buffer
	text := `{"type":"hy3","tag":"fixture","server":"node.example.test","server_port":443,"password":"public credential","tls":{"enabled":true}}`
	if err := execute([]string{"--import-node", "sing-box"}, strings.NewReader(text), &output, &diagnostic); err != nil {
		t.Fatal(err)
	}
	var n clientinput.Node
	if json.Unmarshal(output.Bytes(), &n) != nil || diagnostic.Len() != 0 {
		t.Fatal("导入输出错误")
	}
	var settings struct {
		ServerPort uint16 `json:"server_port"`
	}
	if json.Unmarshal(n.Settings, &settings) != nil || settings.ServerPort != 443 {
		t.Fatal("导入输出错误")
	}
	for _, args := range [][]string{{"--import-node", "xray"}, {"--import-node", "sing-box", "--check"}, {"--import-node", "sing-box", "--version"}} {
		output.Reset()
		if err := execute(args, strings.NewReader(text), &output, &diagnostic); err == nil || output.Len() != 0 {
			t.Fatal("非法导入被接受")
		}
	}
}
