package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// 普通出站手填 public_only：写入拒收（不论值是否布尔）。
func TestValidateRoutingInputRejectsPublicOnly(t *testing.T) {
	for _, v := range []string{`true`, `false`, `"yes"`, `null`} {
		in := &RoutingInput{Outbounds: []RoutingOutbound{
			{Tag: "p", Type: "socks", Settings: json.RawMessage(`{"server":"a.example","server_port":1080,"public_only":` + v + `}`)},
		}}
		if _, err := validateRoutingInput(in); err == nil {
			t.Fatalf("public_only=%s: 期望拒收", v)
		}
	}
	// 去掉这个键的同一条出站照常通过（拒收确实是因为 public_only）
	ok := &RoutingInput{Outbounds: []RoutingOutbound{
		{Tag: "p", Type: "socks", Settings: json.RawMessage(`{"server":"a.example","server_port":1080}`)},
	}}
	if _, err := validateRoutingInput(ok); err != nil {
		t.Fatalf("不带 public_only 应通过：%v", err)
	}
	if err := rejectReservedOutboundKeys("p", json.RawMessage(`{"public_only":true}`)); err == nil || !strings.Contains(err.Error(), "public_only") {
		t.Fatalf("报错要点名 public_only：%v", err)
	}
}

// 库里早先已存的 public_only：下发普通出站时去掉，其他键原样；settings 为 null 照旧。
func TestRoutingDocPartStripsPublicOnly(t *testing.T) {
	layers := []routingLayer{{outbounds: []RoutingOutbound{
		{Tag: "p", Type: "socks", Settings: json.RawMessage(`{"server":"a.example","server_port":1080,"public_only":"yes"}`)},
		{Tag: "q", Type: "socks", Settings: json.RawMessage(`null`)},
	}}}
	doc, err := routingDocPart(uuid.New(), layers)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(doc)
	got := string(raw)
	if strings.Contains(got, "public_only") {
		t.Fatalf("下发里不该有 public_only：%s", got)
	}
	if !strings.Contains(got, `"server":"a.example"`) || !strings.Contains(got, `"settings":null`) {
		t.Fatalf("其他键或 null 被改了：%s", got)
	}
}
