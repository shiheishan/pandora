package clientcore

import (
	"errors"

	"github.com/aegispanel/nodeagent/outbound"
)

// Diagnostic 只含稳定类别和配置数组下标，不含节点名、目标、凭据或底层错误。
// Node 从 0 开始；LocalReady 不能代替远端健康检查。
type Diagnostic struct {
	Level string `json:"level"`
	Code  string `json:"code"`
	Node  int    `json:"node"`
}

func (r *Runtime) report(n *nodeRuntime, code string) {
	if r.onDiagnostic != nil {
		r.onDiagnostic(Diagnostic{Level: "warn", Code: code, Node: n.index})
	}
}

func (r *Runtime) reportUpstream(n *nodeRuntime, err error) {
	code := "upstream_connect_failed"
	switch {
	case errors.Is(err, outbound.ErrHY3Auth):
		code = "upstream_auth_failed"
	case errors.Is(err, outbound.ErrHY3TLS):
		code = "upstream_tls_failed"
	case errors.Is(err, outbound.ErrHY3Target):
		code = "target_unconfirmed"
	}
	if r.ctx.Err() == nil {
		r.report(n, code)
	}
}
