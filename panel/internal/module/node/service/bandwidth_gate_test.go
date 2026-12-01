package service

import "testing"

func TestDocUsesBandwidthLimit(t *testing.T) {
	for doc, want := range map[string]bool{
		`{"server_port":443}`:                             false,
		`{"server_port":443,"bandwidth_limit_mbps":null}`: false,
		`{"server_port":443,"bandwidth_limit_mbps":300}`:  true,
		`不是 JSON`: false,
	} {
		if got := docUsesBandwidthLimit([]byte(doc)); got != want {
			t.Errorf("%s：得到 %v，期望 %v", doc, got, want)
		}
	}
}
