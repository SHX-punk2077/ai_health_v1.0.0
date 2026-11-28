package llm

import (
	"context"
	"crypto/rand"
	"encoding/hex"
)

// traceContextKey 保存一次业务请求（L0）的调用追踪信息。
// 用 context 传递是为了不在 HTTP 请求/响应结构里增加字段，也不改变 Provider 协议。
type traceContextKey struct{}

type traceInfo struct {
	businessRequestID string
	attemptKind       string
	userID            uint64
}

// NewBusinessRequestID 生成一次业务请求的关联 ID（不含用户信息）。
func NewBusinessRequestID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		// 随机数不可用时退化为空字符串由调用方补默认值，不阻断请求。
		return ""
	}
	return "br-" + hex.EncodeToString(buf)
}

// WithBusinessRequestID 把业务请求 ID 放入 context。
func WithBusinessRequestID(ctx context.Context, id string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	t, _ := ctx.Value(traceContextKey{}).(traceInfo)
	t.businessRequestID = id
	return context.WithValue(ctx, traceContextKey{}, t)
}

// BusinessRequestID 读取业务请求 ID，未设置时返回空串。
func BusinessRequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	t, _ := ctx.Value(traceContextKey{}).(traceInfo)
	return t.businessRequestID
}

// WithUserID 把可信身份上下文中的用户 ID 放入 context。
// 该值只能由服务端认证链写入，不得来自请求体或请求头。
func WithUserID(ctx context.Context, uid uint64) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	t, _ := ctx.Value(traceContextKey{}).(traceInfo)
	t.userID = uid
	return context.WithValue(ctx, traceContextKey{}, t)
}

// UserID 读取用户 ID，未设置时返回 0。
// 0 表示「无可信身份」，严格模式下调用方必须拒绝发起真实调用。
func UserID(ctx context.Context) uint64 {
	if ctx == nil {
		return 0
	}
	t, _ := ctx.Value(traceContextKey{}).(traceInfo)
	return t.userID
}

// WithAttemptKind 标记本次 Generate 的重试类型（initial/json_fallback/repair/retry）。
func WithAttemptKind(ctx context.Context, kind string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	t, _ := ctx.Value(traceContextKey{}).(traceInfo)
	t.attemptKind = kind
	return context.WithValue(ctx, traceContextKey{}, t)
}

// AttemptKind 读取尝试类型，未设置时返回空串。
func AttemptKind(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	t, _ := ctx.Value(traceContextKey{}).(traceInfo)
	return t.attemptKind
}
