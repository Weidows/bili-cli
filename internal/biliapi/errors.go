package biliapi

import (
	"errors"
	"fmt"
)

// Kind is a stable error category suitable for CLI exit messages and
// machine-readable error envelopes.
type Kind string

const (
	KindInvalidInput     Kind = "invalid_input"
	KindNotAuthenticated Kind = "not_authenticated"
	KindPermissionDenied Kind = "permission_denied"
	KindNotFound         Kind = "not_found"
	KindRateLimited      Kind = "rate_limited"
	KindNetwork          Kind = "network_error"
	KindUpstream         Kind = "upstream_error"
	KindInternal         Kind = "internal_error"
)

// Error is the only error type returned by this package.
type Error struct {
	Kind    Kind
	Message string
	Code    int // upstream Bilibili code, 0 for local/network errors
	Cause   error
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.Cause }

// NewError builds a categorized error.
func NewError(kind Kind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// Wrap attaches a cause without changing the message.
func (e *Error) Wrap(cause error) *Error {
	e.Cause = cause
	return e
}

// IsKind reports whether err (or anything it wraps) is of the given kind.
func IsKind(err error, kind Kind) bool {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind == kind
	}
	return false
}

// KindOf returns the error category, defaulting to internal_error.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return KindInternal
}

// UpstreamCode returns the Bilibili response code, if any.
func UpstreamCode(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

// mapUpstreamCode translates Bilibili response codes into stable kinds and
// actionable Chinese messages.
func mapUpstreamCode(code int, message string) *Error {
	if message == "" {
		message = "未知错误"
	}
	e := &Error{Code: code, Message: fmt.Sprintf("[%d] %s", code, message)}
	switch code {
	case -101, -111:
		e.Kind = KindNotAuthenticated
		if code == -111 {
			e.Message = "[-111] CSRF 校验失败，凭证中的 bili_jct 无效，请重新登录"
		} else {
			e.Message = "[-101] 未登录或登录已过期，请运行 bili login"
		}
	case -403:
		e.Kind = KindPermissionDenied
	case -404, 62002, 62004, 62012:
		e.Kind = KindNotFound
		e.Message = fmt.Sprintf("[%d] 内容不存在或已失效（%s）", code, message)
	case -412, 412, -509, -799:
		e.Kind = KindRateLimited
		e.Message = fmt.Sprintf("[%d] B站请求频率限制或风控拦截，请稍后重试", code)
	case -352:
		e.Kind = KindUpstream
		e.Message = "[-352] 触发 B站风控校验：请稍后重试；若持续出现，可先运行 bili login 或减少请求频率"
	case 22118:
		e.Kind = KindPermissionDenied
		e.Message = "[22118] 该用户的隐私设置不允许查看粉丝列表"
	case 4126021:
		e.Kind = KindPermissionDenied
		e.Message = "[4126021] 账号未绑定手机号，无法发布动态"
	case 90001:
		e.Kind = KindPermissionDenied
		e.Message = "[90001] 稍后再看列表已满（最多 100 个）"
	case 90003:
		e.Kind = KindNotFound
		e.Message = "[90003] 稿件已被删除"
	default:
		e.Kind = KindUpstream
	}
	return e
}
