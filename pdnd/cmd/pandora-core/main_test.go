package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestVersionAndArguments(t *testing.T) {
	var output bytes.Buffer
	if err := run([]string{"--version"}, &output); err != nil {
		t.Fatal(err)
	}
	var v struct {
		Core          string   `json:"core"`
		Types         []string `json:"types"`
		ConfigVersion int      `json:"config_version"`
	}
	if err := json.Unmarshal(output.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v.Core != "pandora" || v.ConfigVersion != 1 || len(v.Types) != 1 || v.Types[0] != "hy3" {
		t.Fatalf("版本声明错误: %+v", v)
	}
	for _, args := range [][]string{nil, {"--version", "extra"}, {"--unknown"}} {
		if err := run(args, &output); err == nil {
			t.Fatal("非法参数被接受")
		}
	}
}
