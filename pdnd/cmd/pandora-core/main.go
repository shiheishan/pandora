// pandora-core 是统一客户端出站入口，不设置系统代理、路由或 TUN。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/aegispanel/nodeagent/clientcore"
	"github.com/aegispanel/nodeagent/outbound"
)

var buildVersion = "dev"

func run(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("pandora-core", flag.ContinueOnError)
	cfgFile := fs.String("config", "", "中立 JSON 配置文件")
	version := fs.Bool("version", false, "输出构建版本和已支持协议")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("不接受额外参数")
	}
	if *version {
		return json.NewEncoder(stdout).Encode(struct {
			Core          string   `json:"core"`
			Version       string   `json:"version"`
			Types         []string `json:"types"`
			ConfigVersion int      `json:"config_version"`
		}{"pandora", buildVersion, clientcore.SupportedTypes(), 1})
	}
	if *cfgFile == "" {
		return fmt.Errorf("需要 --config 文件或 --version")
	}
	f, err := os.Open(*cfgFile)
	if err != nil {
		return fmt.Errorf("无法打开客户端配置")
	}
	cfg, err := clientcore.Decode(f)
	_ = f.Close()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// 默认仅用于用户态系统代理。TUN/Android 必须由宿主注入受保护的网络能力。
	runtime, err := clientcore.Start(ctx, cfg, clientcore.Options{Dialer: outbound.NewDirect("client-network", "", nil)})
	if err != nil {
		return err
	}
	defer runtime.Close()
	fmt.Fprintln(stdout, "pandora-core: 本地监听就绪（用户态，不接管 TUN）")
	<-ctx.Done()
	return nil
}
func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
