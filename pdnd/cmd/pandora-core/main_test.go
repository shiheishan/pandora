package main

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"
)

func run(args []string, stdout io.Writer) error {
	return runWithDiagnostics(args, stdout, io.Discard)
}

func TestVersionAndArguments(t *testing.T) {
	var output bytes.Buffer
	if err := run([]string{"--version"}, &output); err != nil {
		t.Fatal(err)
	}
	var v struct {
		Core          string              `json:"core"`
		Types         []string            `json:"types"`
		ConfigVersion int                 `json:"config_version"`
		Features      map[string][]string `json:"features"`
	}
	if err := json.Unmarshal(output.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v.Core != "pandora" || v.ConfigVersion != 1 || len(v.Types) != 3 || v.Types[0] != "fless" || v.Types[1] != "fraw" || v.Types[2] != "hy3" {
		t.Fatalf("版本声明错误: %+v", v)
	}
	if len(v.Features["hy3"]) != 6 {
		t.Fatal("缺少实际 HY3 特性声明")
	}
	for _, args := range [][]string{nil, {"--version", "extra"}, {"--unknown"}} {
		if err := run(args, &output); err == nil {
			t.Fatal("非法参数被接受")
		}
	}
}
