// pandora-core 是统一客户端出站入口，不设置系统代理、路由或 TUN。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/aegispanel/nodeagent/clientcore"
	"github.com/aegispanel/nodeagent/clientinput"
	"github.com/aegispanel/nodeagent/outbound"
)

var buildVersion = "dev"

type cliError struct {
	code string
	exit int
}

func (e *cliError) Error() string { return e.code }

func exitCode(err error) int {
	var failure *cliError
	if errors.As(err, &failure) {
		return failure.exit
	}
	return 1
}

func writeFailure(w io.Writer, err error) {
	code := "internal_error"
	var failure *cliError
	if errors.As(err, &failure) {
		code = failure.code
	}
	_ = json.NewEncoder(w).Encode(struct {
		Level string `json:"level"`
		Code  string `json:"code"`
	}{"error", code})
}

func runWithDiagnostics(args []string, stdout, stderr io.Writer) error {
	return execute(args, os.Stdin, stdout, stderr)
}

func execute(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("pandora-core", flag.ContinueOnError)
	// flag 的默认错误含原始参数；不让它将未知输入或路径打印到日志。
	fs.SetOutput(io.Discard)
	cfgFile := fs.String("config", "", "中立 JSON 配置文件")
	version := fs.Bool("version", false, "输出构建版本和已支持协议")
	check := fs.Bool("check", false, "只做完整配置校验，不监听或联网")
	inputFormat := fs.String("import-node", "", "从 stdin 导入单节点，stdout 输出中立节点（含凭据）")
	bindInterface := fs.String("bind-interface", "", "到节点的连接全部绑定到这块网卡（宿主开 TUN 时用）；auto 表示每次现取物理出口网卡")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return &cliError{"arguments_invalid", 2}
	}
	if *bindInterface != "" && (*cfgFile == "" || *check || *version || *inputFormat != "") {
		return &cliError{"arguments_invalid", 2}
	}
	if *inputFormat != "" {
		if *version || *check || *cfgFile != "" {
			return &cliError{"arguments_invalid", 2}
		}
		node, err := clientinput.Decode(*inputFormat, stdin)
		if err != nil {
			return &cliError{"node_input_invalid", 3}
		}
		return json.NewEncoder(stdout).Encode(node)
	}
	if *version {
		if *check || *cfgFile != "" {
			return &cliError{"arguments_invalid", 2}
		}
		return json.NewEncoder(stdout).Encode(struct {
			Core          string              `json:"core"`
			Version       string              `json:"version"`
			Types         []string            `json:"types"`
			ConfigVersion int                 `json:"config_version"`
			Features      map[string][]string `json:"features"`
		}{"pandora", buildVersion, clientcore.SupportedTypes(), 1, clientcore.SupportedFeatures()})
	}
	if *cfgFile == "" {
		return &cliError{"arguments_invalid", 2}
	}
	f, err := os.Open(*cfgFile)
	if err != nil {
		return &cliError{"config_read_failed", 3}
	}
	cfg, err := clientcore.Decode(f)
	_ = f.Close()
	if err != nil {
		return &cliError{"config_invalid", 3}
	}
	if *check {
		return json.NewEncoder(stdout).Encode(struct {
			Code string `json:"code"`
		}{"config_valid"})
	}
	// 默认仅用于用户态系统代理；宿主开 TUN 时用 --bind-interface 绑物理网卡。Android 由宿主注入 protect。
	var network outbound.Dialer = userNetwork{outbound.NewDirect("client-network", "", nil)}
	mode := "user"
	if *bindInterface != "" {
		bound, err := newBoundNetwork(*bindInterface)
		if err != nil {
			return &cliError{"bind_interface_invalid", 3}
		}
		network, mode = bound, "bound"
		if *bindInterface == autoInterface {
			mode = "bound-auto"
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var diagnosticMu sync.Mutex
	runtime, err := clientcore.Start(ctx, cfg, clientcore.Options{
		Dialer: network,
		OnDiagnostic: func(d clientcore.Diagnostic) {
			diagnosticMu.Lock()
			defer diagnosticMu.Unlock()
			_ = json.NewEncoder(stderr).Encode(d)
		},
	})
	if err != nil {
		if errors.Is(err, clientcore.ErrListen) {
			return &cliError{"listen_failed", 4}
		}
		return &cliError{"startup_failed", 1}
	}
	defer runtime.Close()
	if _, err := fmt.Fprintf(stdout, "{\"code\":\"local_ready\",\"mode\":%q}\n", mode); err != nil {
		return &cliError{"output_failed", 1}
	}
	<-ctx.Done()
	return nil
}

func main() {
	if err := runWithDiagnostics(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		writeFailure(os.Stderr, err)
		os.Exit(exitCode(err))
	}
}
