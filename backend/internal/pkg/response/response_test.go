package response

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"ai_health/internal/pkg/errcode"
)

func TestFailDoesNotLeakInternalDetail(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("requestID", "req-test")
	detail := "Error 1146: Table 'ai_health_test.health_record' doesn't exist; SELECT * FROM health_record WHERE user_id=1; host=127.0.0.1"
	Fail(c, errcode.ErrInternal.WithDetail("%v", errors.New(detail)))

	body := w.Body.String()
	for _, forbidden := range []string{"Error 1146", "SELECT", "health_record", "127.0.0.1", "user_id", "mysql"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("错误响应泄露内部信息 %q: %s", forbidden, body)
		}
	}
	var got Body
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if got.Code != errcode.ErrInternal.Code || got.Message != errcode.ErrInternal.Msg {
		t.Fatalf("内部错误响应结构错误: %+v", got)
	}
}

// TestFailQuotaContract429（P2-10-R5-E，S3-F-002 冻结契约）：
// 额度超限必须是 HTTP 429 + body.code=60007；预算内部故障与其他错误不得被误映射为额度超限。
func TestFailQuotaContract429(t *testing.T) {
	gin.SetMode(gin.TestMode)
	quotaCause := errors.New("callcounter: lifetime quota exceeded: used=200/200")
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   int
	}{
		{"额度超限（超出额度）", errcode.ErrAIQuotaExceeded.WithErr(quotaCause), http.StatusTooManyRequests, 60007},
		{"额度刚好用尽后再次请求", errcode.ErrAIQuotaExceeded, http.StatusTooManyRequests, 60007},
		{"预算账本异常/记账失败（内部故障）", errcode.ErrAIUnavailable.WithDetail("accounting"), http.StatusServiceUnavailable, 60002},
		{"预算状态不可用（未配置/部署问题）", errcode.ErrAINotConfigured, http.StatusServiceUnavailable, 60003},
		{"其他内部错误（非 errcode）", errors.New("unexpected failure"), http.StatusInternalServerError, 10004},
		{"上游限流（非预算额度）", errcode.ErrAIRateLimited, http.StatusTooManyRequests, 60004},
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		Fail(c, tc.err)
		if w.Code != tc.wantStatus {
			t.Errorf("%s: http status=%d, want %d", tc.name, w.Code, tc.wantStatus)
		}
		var got Body
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("%s: 解析响应失败: %v", tc.name, err)
		}
		if got.Code != tc.wantCode {
			t.Errorf("%s: code=%d, want %d (body=%s)", tc.name, got.Code, tc.wantCode, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "callcounter") || strings.Contains(w.Body.String(), "/app/") {
			t.Errorf("%s: 响应泄露预算内部信息: %s", tc.name, w.Body.String())
		}
	}
}

func TestHTTPStatus(t *testing.T) {
	cases := []struct {
		name string
		code int
		want int
	}{
		{"成功", 0, http.StatusOK},
		{"参数错误", errcode.ErrInvalidParam.Code, http.StatusOK},
		{"未登录", errcode.ErrUnauthorized.Code, http.StatusUnauthorized},
		{"令牌失效", errcode.ErrTokenRevoked.Code, http.StatusUnauthorized},
		{"权限不足", errcode.ErrForbidden.Code, http.StatusForbidden},
		{"限流", errcode.ErrTooManyRetry.Code, http.StatusTooManyRequests},
		{"用户已存在", errcode.ErrUserExists.Code, http.StatusBadRequest},
		{"健康数据非法", errcode.ErrMeasuredAtInvalid.Code, http.StatusOK},
	}
	for _, tc := range cases {
		if got := httpStatus(tc.code); got != tc.want {
			t.Errorf("%s: httpStatus(%d) = %d, want %d", tc.name, tc.code, got, tc.want)
		}
	}
}
