package protocol

import (
	"encoding/json"
	"testing"
)

func TestClientParamsValidate(t *testing.T) {
	ok := `{"transport":"TCP","client_multiplexing":"MULTIPLEXING_LOW","client_handshake_mode":"HANDSHAKE_NO_WAIT"}`
	if _, fields := Validate("mieru", 2999, json.RawMessage(ok)); len(fields) != 0 {
		t.Fatalf("合法的客户端参数被拒: %v", fields)
	}
	bad := `{"transport":"TCP","client_multiplexing":"HIGH"}`
	if _, fields := Validate("mieru", 2999, json.RawMessage(bad)); fields["protocol_config.client_multiplexing"] == "" {
		t.Fatalf("非法取值没报错: %v", fields)
	}
	other := `{"transport":"TCP","client_bbr_profile":"standard"}`
	if _, fields := Validate("mieru", 2999, json.RawMessage(other)); fields["protocol_config.client_bbr_profile"] == "" {
		t.Fatalf("别的协议的参数没报错: %v", fields)
	}
}

func TestStripClientParams(t *testing.T) {
	doc := map[string]any{"transport": "tcp", "client_multiplexing": "MULTIPLEXING_LOW"}
	StripClientParams(doc)
	if _, has := doc["client_multiplexing"]; has || doc["transport"] == nil {
		t.Fatalf("strip: %v", doc)
	}
}

func TestCertModeSelfValidates(t *testing.T) {
	cfg := `{"network":"udp","cert_mode":"self"}`
	if _, fields := Validate("hysteria2", 443, json.RawMessage(cfg)); len(fields) != 0 {
		t.Fatalf("cert_mode=self 被拒: %v", fields)
	}
	bad := `{"network":"udp","cert_mode":"self","cert_path":"/a","key_path":"/b"}`
	if _, fields := Validate("hysteria2", 443, json.RawMessage(bad)); fields["protocol_config.cert_path"] == "" {
		t.Fatalf("self 带路径应报错: %v", fields)
	}
}
