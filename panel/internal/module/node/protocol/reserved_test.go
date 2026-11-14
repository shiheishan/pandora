package protocol

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

// 预留协议的 schema 与 nodeapi/protocols 的 reserved 名单一一对应，且不进可下发名单。
func TestReservedSchemasMatchDescriptor(t *testing.T) {
	var names []string
	for _, s := range ReservedSchemas() {
		names = append(names, s.NodeType)
		if s.Status != StatusReserved || s.Version != 1 {
			t.Errorf("%s status=%s version=%d", s.NodeType, s.Status, s.Version)
		}
		if slices.Contains(stableTypes, s.NodeType) {
			t.Errorf("预留协议 %s 不应在可下发名单里", s.NodeType)
		}
		if !IsReserved(s.NodeType) {
			t.Errorf("IsReserved(%s) 应为真", s.NodeType)
		}
	}
	if !reflect.DeepEqual(names, reservedTypes) {
		t.Fatalf("预留 schema %v 与名单 %v 不一致", names, reservedTypes)
	}
	if IsReserved("hysteria2") {
		t.Fatal("hysteria2 不是预留协议")
	}
}

// 表单字段与 AllowedProperties 一一对应，常用字段都有说明。
func TestReservedFormsCoverAllowedProperties(t *testing.T) {
	for _, s := range ReservedSchemas() {
		var paths []string
		for _, f := range s.Fields {
			paths = append(paths, f.Path)
			if !f.Advanced && s.Hints[f.Path] == "" {
				t.Errorf("%s 字段 %s 没有说明", s.NodeType, f.Path)
			}
		}
		slices.Sort(paths)
		allowed := slices.Clone(s.AllowedProperties)
		slices.Sort(allowed)
		if !reflect.DeepEqual(paths, allowed) {
			t.Errorf("%s 表单字段 %v 与 AllowedProperties %v 不一致", s.NodeType, paths, allowed)
		}
		if s.Note == "" {
			t.Errorf("%s 没有协议说明", s.NodeType)
		}
	}
}

// 照缺省预填即可保存成草稿。
func TestReservedDefaultsValidate(t *testing.T) {
	for _, s := range ReservedSchemas() {
		cfg := map[string]any{}
		for _, f := range s.Fields {
			if f.Default != nil {
				setNestedMapValue(cfg, f.Path, f.Default)
			}
		}
		raw, _ := json.Marshal(cfg)
		if version, fields := Validate(s.NodeType, 443, raw); version != 1 || len(fields) != 0 {
			t.Errorf("%s 缺省配置 version=%d fields=%v", s.NodeType, version, fields)
		}
	}
}

func TestValidateReserved(t *testing.T) {
	for _, tc := range []struct {
		nodeType, raw, field string
	}{
		{"hy3", `{"network":"udp","hy3_mode":"masque","obfs":{"type":"salamander","password":"x"}}`, "protocol_config.hy3_mode"},
		{"hy3", `{"hy3_mode":"fast"}`, "protocol_config.hy3_mode"},
		{"hy3", `{"hy3_caps":"fec,bogus"}`, "protocol_config.hy3_caps"},
		{"hy3", `{"adaptive_brutal":"yes"}`, "protocol_config.adaptive_brutal"},
		{"fless", `{"carrier":"smtp"}`, "protocol_config.carrier"},
		{"fless", `{"unknown":1}`, "protocol_config.unknown"},
		{"fless", `{"reality_settings":{"short_id":[1]}}`, "protocol_config.reality_settings.short_id"},
		{"fraw", `{"network":"quic"}`, "protocol_config.network"},
	} {
		version, fields := Validate(tc.nodeType, 443, json.RawMessage(tc.raw))
		if version != 0 || fields[tc.field] == "" {
			t.Errorf("%s %s: version=%d fields=%v，想要 %s 报错", tc.nodeType, tc.raw, version, fields, tc.field)
		}
	}
	ok := `{"network":"tcp","carrier":"webdav","topology":"asymmetric","downlink":{"address":"203.0.113.9:443","carrier":"direct"},"reality_settings":{"short_id":["0a1b","2c3d"]}}`
	if version, fields := Validate("fless", 443, json.RawMessage(ok)); version != 1 || len(fields) != 0 {
		t.Fatalf("fless 合法配置 version=%d fields=%v", version, fields)
	}
	if _, fields := Validate("hy3", 0, json.RawMessage(`{}`)); fields["server_port"] == "" {
		t.Fatal("端口越界应报错")
	}
}

func TestReservedListenL4(t *testing.T) {
	for _, tc := range []struct{ nodeType, raw, want string }{
		{"hy3", `{}`, ListenUDP},
		{"hy3", `{"hy3_caps":"fec,tcp-fallback"}`, ListenTCPUDP},
		{"fless", `{}`, ListenTCP},
		{"fraw", `{"network":"udp"}`, ListenUDP},
		{"fraw", `{"network":"tcp"}`, ListenTCP},
	} {
		if got := ListenL4(tc.nodeType, json.RawMessage(tc.raw)); got != tc.want {
			t.Errorf("%s %s: %s，想要 %s", tc.nodeType, tc.raw, got, tc.want)
		}
	}
}
