package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"ai_health/internal/pkg/errcode"
	"ai_health/internal/pkg/response"
)

// BodyLimit 限制请求体大小，防止内部导入接口被超大 JSON 拖垮。
// http.MaxBytesReader 会在读取超限时返回错误，这里提前给出稳定业务码。
func BodyLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > maxBytes {
			response.Fail(c, errcode.ErrInvalidParam.WithMsg("请求体超过大小上限"))
			c.Abort()
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		c.Next()
	}
}
