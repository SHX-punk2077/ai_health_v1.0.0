package middleware

import (
	"crypto/subtle"

	"github.com/gin-gonic/gin"

	"ai_health/internal/pkg/errcode"
	"ai_health/internal/pkg/response"
)

// InternalAuth 校验受控内部接口的 X-Internal-Token。
// 未配置令牌时 fail-closed：拒绝一切内部请求，避免“忘记配置=匿名可写”。
// 令牌只从配置读取，不落日志、不回显。
func InternalAuth(token string) gin.HandlerFunc {
	expected := []byte(token)
	return func(c *gin.Context) {
		if len(expected) == 0 {
			response.Abort(c, errcode.ErrUnauthorized.WithMsg("内部接口未配置访问令牌"))
			return
		}
		provided := []byte(c.GetHeader("X-Internal-Token"))
		if len(provided) != len(expected) || subtle.ConstantTimeCompare(provided, expected) != 1 {
			response.Abort(c, errcode.ErrUnauthorized.WithMsg("内部接口认证失败"))
			return
		}
		c.Next()
	}
}
