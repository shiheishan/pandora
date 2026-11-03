package render

import "testing"

func TestSetClashClientParams(t *testing.T) {
	p := map[string]any{}
	setClashClientParams(p, "mieru", map[string]any{
		"client_multiplexing": "MULTIPLEXING_HIGH", "client_handshake_mode": "",
	})
	if p["multiplexing"] != "MULTIPLEXING_HIGH" {
		t.Fatalf("multiplexing: %v", p)
	}
	if _, ok := p["handshake-mode"]; ok {
		t.Fatalf("空值不该输出: %v", p)
	}

	p = map[string]any{}
	setClashClientParams(p, "anytls", map[string]any{"client_min_idle_session": float64(2), "client_idle_session_timeout": float64(60)})
	if p["min-idle-session"] != 2 || p["idle-session-timeout"] != 60 {
		t.Fatalf("anytls: %v", p)
	}

	p = map[string]any{}
	setClashClientParams(p, "tuic", map[string]any{"client_reduce_rtt": false, "client_udp_relay_mode": "quic"})
	if _, ok := p["reduce-rtt"]; ok || p["udp-relay-mode"] != "quic" {
		t.Fatalf("tuic: %v", p)
	}

	p = map[string]any{}
	setClashClientParams(p, "hysteria2", map[string]any{"client_bbr_profile": "aggressive"})
	if p["bbr-profile"] != "aggressive" {
		t.Fatalf("hy2: %v", p)
	}
}
