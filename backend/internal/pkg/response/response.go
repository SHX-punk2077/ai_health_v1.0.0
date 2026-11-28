package response

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"ai_health/internal/pkg/errcode"
)

// Body 全局统一响应体。
type Body struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data,omitempty"`
	RequestID string `json:"requestId,omitempty"`
}

// PageData 分页结构。
type PageData struct {
	List     any   `json:"list"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
}

const ctxRequestID = "requestID"

// OK 成功响应。
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Body{Code: 0, Message: "ok", Data: data, RequestID: c.GetString(ctxRequestID)})
}

// Page 分页响应。
func Page(c *gin.Context, list any, total int64, page, pageSize int) {
	OK(c, PageData{List: list, Total: total, Page: page, PageSize: pageSize})
}

// Fail 失败响应：errcode.Error 映射业务码，其余一律 500。
func Fail(c *gin.Context, err error) {
	var e *errcode.Error
	if errors.As(err, &e) {
		status := httpStatus(e.Code)
		// 显式 HTTPStatus 优先：仅少数必须按 HTTP 状态判别的接口（如 RAG 503/504）使用，
		// 其余业务错误保持「HTTP 200 + body.code」的既有约定。
		if e.HTTPStatus > 0 {
			status = e.HTTPStatus
		}
		c.JSON(status, Body{Code: e.Code, Message: e.Msg, RequestID: c.GetString(ctxRequestID)})
		return
	}
	c.JSON(http.StatusInternalServerError, Body{
		Code:      errcode.ErrInternal.Code,
		Message:   errcode.ErrInternal.Msg,
		RequestID: c.GetString(ctxRequestID),
	})
}

// httpStatus 业务码 → HTTP 状态码。
//
// 默认 200：业务错误靠 body.code 判别，避免浏览器/网关把 4xx 当网络失败重试。
// 例外是认证与权限：前端需要区分「没登录」(401)、「登录了没权限」(403)、「重试过多」(429)。
func httpStatus(code int) int {
	switch {
	case code == errcode.ErrForbidden.Code:
		return http.StatusForbidden
	case code == errcode.ErrTooManyRetry.Code:
		return http.StatusTooManyRequests
	case code/10000 == 2:
		return http.StatusUnauthorized
	case code/10000 == 3:
		return http.StatusBadRequest
	}
	return http.StatusOK
}

// Abort 中断请求（中间件使用），只写响应不再执行后续 handler。
func Abort(c *gin.Context, e *errcode.Error) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, Body{Code: e.Code, Message: e.Msg, RequestID: c.GetString(ctxRequestID)})
}
