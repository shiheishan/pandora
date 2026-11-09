package wire

import "fmt"

// Code 是会话驱动与接入核心给传输层的结束原因，与传输无关；gRPC 译成 status code（加 reenroll trailer），
// WebSocket 译成关闭码，HTTPS 译成状态码与响应头。
type Code int

// 结束原因。
const (
	// CodeUnauthenticated：没有或拿不到经面板 CA 验证的客户端证书。
	CodeUnauthenticated Code = iota + 1
	// CodeReenroll：接入身份已失效，节点要在后台生成新令牌重新接入（gRPC 的 PermissionDenied + trailer）。
	CodeReenroll
	// CodeUnavailable：面板暂不可用、在停止或繁忙，节点稍后重连。
	CodeUnavailable
	// CodeInvalidArgument：第一条消息不是 Hello 一类的协议错误。
	CodeInvalidArgument
	// CodeDeadline：建流后没有按时发 Hello。
	CodeDeadline
	// CodeSuperseded：被同一实例的新流取代。
	CodeSuperseded
	// CodeOverflow：发送队列满，请重连。
	CodeOverflow
	// CodeCanceled：会话已结束（含 ctx 取消）。
	CodeCanceled
	// CodeInternal：处理时 panic 或其他内部错误。
	CodeInternal
	// CodeRateLimited：接入请求太频繁。
	CodeRateLimited
	// CodeEnrollDenied：接入被拒绝（令牌无效、已用或已过期）。
	CodeEnrollDenied
)

// Error 是带结束原因的错误。
type Error struct {
	Code Code
	Msg  string
	// Cause 是底层错误（可空），只进日志。
	Cause error
}

func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Msg, e.Cause)
	}
	return e.Msg
}

func (e *Error) Unwrap() error { return e.Cause }

// Errorf 构造一条 Error。
func Errorf(code Code, msg string) *Error { return &Error{Code: code, Msg: msg} }
