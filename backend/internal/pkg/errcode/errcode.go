package errcode

import (
	"errors"
	"fmt"
	"net/http"
)

// Error 业务错误：Code 给前端判分支，Msg 给用户看，Detail 只进日志。
type Error struct {
	Code   int    `json:"code"`
	Msg    string `json:"message"`
	Detail string `json:"-"`
	// HTTPStatus 非 0 时覆盖「业务码 → HTTP 状态码」的默认映射。
	// 仅用于必须让调用方按 HTTP 状态判别的接口（如 RAG Sidecar 的 503/504 语义），
	// 其余业务错误仍保持既有约定（HTTP 200 + body.code）。
	HTTPStatus int `json:"-"`
	// Err 保留底层原因（仅用于 errors.Is/As 链式判断，不进入响应与日志）。
	// 例如预算额度超限时保留 *llm.Error / *callcounter.QuotaError，便于上层按类别判断。
	Err error `json:"-"`
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("[%d] %s: %s", e.Code, e.Msg, e.Detail)
	}
	return fmt.Sprintf("[%d] %s", e.Code, e.Msg)
}

// Unwrap 暴露底层原因，让 errors.Is/As 能穿透业务错误；响应层只输出 Code/Msg。
func (e *Error) Unwrap() error { return e.Err }

// WithDetail 返回副本，避免共享变量被并发改写。
func (e *Error) WithDetail(format string, args ...any) *Error {
	cp := *e
	cp.Detail = fmt.Sprintf(format, args...)
	return &cp
}

// WithMsg 返回副本并替换给用户看的文案，错误码保持不变。
func (e *Error) WithMsg(msg string) *Error {
	cp := *e
	cp.Msg = msg
	return &cp
}

// WithHTTPStatus 返回副本并指定 HTTP 状态码，错误码与文案保持不变。
func (e *Error) WithHTTPStatus(status int) *Error {
	cp := *e
	cp.HTTPStatus = status
	return &cp
}

// WithErr 返回副本并保留底层原因；错误码、文案与 HTTP 状态码保持不变。
func (e *Error) WithErr(cause error) *Error {
	cp := *e
	cp.Err = cause
	return &cp
}

// Is 便于 errors.Is 判定。
func (e *Error) Is(target error) bool {
	var t *Error
	if errors.As(target, &t) {
		return t.Code == e.Code
	}
	return false
}

// 错误码分段：1xxxx 通用 / 2xxxx 认证 / 3xxxx 用户 / 4xxxx 健康 / 5xxxx 运动 / 6xxxx AI / 7xxxx 知识库
var (
	ErrOK           = &Error{Code: 0, Msg: "ok"}
	ErrInvalidParam = &Error{Code: 10001, Msg: "参数错误"}
	ErrNotFound     = &Error{Code: 10002, Msg: "资源不存在"}
	ErrNotImpl      = &Error{Code: 10003, Msg: "接口实现中"}
	ErrInternal     = &Error{Code: 10004, Msg: "服务器内部错误"}

	ErrUnauthorized = &Error{Code: 20001, Msg: "未登录或登录已过期"}
	ErrTokenInvalid = &Error{Code: 20002, Msg: "令牌无效"}
	ErrTokenRevoked = &Error{Code: 20003, Msg: "登录状态已失效，请重新登录"}
	ErrBadPassword  = &Error{Code: 20004, Msg: "用户名或密码错误"}
	ErrForbidden    = &Error{Code: 20005, Msg: "没有权限执行该操作"}
	ErrTooManyRetry = &Error{Code: 20006, Msg: "尝试次数过多，请稍后再试"}

	ErrUserExists   = &Error{Code: 30001, Msg: "用户名/邮箱/手机号已存在"}
	ErrUserNotFound = &Error{Code: 30002, Msg: "用户不存在"}
	ErrUserDisabled = &Error{Code: 30003, Msg: "账号已被禁用"}

	ErrRoleExists      = &Error{Code: 30004, Msg: "角色编码已存在"}
	ErrRoleInUse       = &Error{Code: 30005, Msg: "角色仍被用户使用，不能删除"}
	ErrSystemRole      = &Error{Code: 30006, Msg: "系统内置角色不允许该操作"}
	ErrRoleDisabled    = &Error{Code: 30007, Msg: "角色已禁用"}
	ErrMenuExists      = &Error{Code: 30008, Msg: "菜单标识已存在"}
	ErrMenuHasChildren = &Error{Code: 30009, Msg: "存在子菜单，不能删除"}
	ErrMenuParent      = &Error{Code: 30010, Msg: "父菜单不合法"}
	ErrMenuCycle       = &Error{Code: 30011, Msg: "父菜单不能是自身或其后代"}
	ErrLastSuperAdmin  = &Error{Code: 30012, Msg: "系统必须保留至少一个超级管理员"}

	ErrMeasuredAtInvalid = &Error{Code: 40001, Msg: "测量时间不能晚于当前时间"}

	ErrHealthProfileNotFound = &Error{Code: 40002, Msg: "健康档案不存在"}
	ErrHealthProfileExists   = &Error{Code: 40003, Msg: "健康档案已存在"}
	ErrHealthRecordNotFound  = &Error{Code: 40004, Msg: "健康记录不存在"}
	ErrHealthDateInvalid     = &Error{Code: 40005, Msg: "日期格式不正确，应为 YYYY-MM-DD"}
	ErrHealthMetricInvalid   = &Error{Code: 40006, Msg: "不支持的健康指标"}
	ErrHealthGranularity     = &Error{Code: 40007, Msg: "聚合粒度仅支持 day、week、month"}
	ErrHealthRangeInvalid    = &Error{Code: 40008, Msg: "时间范围不合法或超过 366 天"}
	ErrHealthMeasuredInvalid = &Error{Code: 40009, Msg: "测量时间格式不正确"}
	ErrHealthValueInvalid    = &Error{Code: 40010, Msg: "健康指标数值不合法"}

	ErrSportRecommendationNotFound = &Error{Code: 50002, Msg: "运动建议不存在"}
	ErrSportPreferenceTypeInvalid  = &Error{Code: 50003, Msg: "运动偏好类型不存在或已停用"}
	ErrSportTemplateUnavailable    = &Error{Code: 50004, Msg: "暂无可用的运动类型模板"}

	ErrAITimeout = &Error{Code: 60001, Msg: "AI 服务响应超时，请稍后重试", HTTPStatus: 504}
	// ErrAIUnavailable 覆盖上游连接失败、5xx、返回内容为空/格式异常等「模型这一侧不可用」的情况。
	ErrAIUnavailable = &Error{Code: 60002, Msg: "AI 服务暂时不可用，请稍后重试", HTTPStatus: 503}
	// ErrAINotConfigured 表示后端没有拿到 LLM API Key 或模型未配置，属于部署问题，不是用户问题。
	ErrAINotConfigured = &Error{Code: 60003, Msg: "AI 问答服务尚未配置，请联系管理员", HTTPStatus: 503}
	ErrAIRateLimited   = &Error{Code: 60004, Msg: "AI 服务调用过于频繁，请稍后再试", HTTPStatus: 429}
	// ErrAIResponseInvalid 表示模型返回无法解析成约定结构（重试后仍失败）。
	ErrAIResponseInvalid = &Error{Code: 60005, Msg: "AI 返回内容无法解析，请稍后重试", HTTPStatus: 502}
	// ErrAIConversationDenied 同时覆盖「会话不存在」与「会话属于其他用户」，避免通过错误信息探测他人会话。
	ErrAIConversationDenied = &Error{Code: 60006, Msg: "会话不存在或无权访问", HTTPStatus: 403}
	// ErrAIQuotaExceeded 表示预算额度已用尽（S3-F-002 冻结：60007 / HTTP 429 / 不可重试）。
	// 它只用于「额度确实用尽」（callcounter.ErrQuotaExceeded），绝不用于账本损坏、记账失败等内部故障。
	ErrAIQuotaExceeded = &Error{Code: 60007, Msg: "AI 调用额度已用尽", HTTPStatus: http.StatusTooManyRequests}
	// ErrAIOnlineQuotaExhausted 表示当前账号的终身在线咨询次数（3 次）已用完；
	// 与全局预算 60007 区分，避免把“全局额度不足”误报成“用户次数用完”。
	// 文案使用产品名“问安”，不暴露底层供应商名称。
	ErrAIOnlineQuotaExhausted = &Error{Code: 60008, Msg: "问安的在线咨询次数已用完，您仍可继续使用离线健康知识问答。", HTTPStatus: http.StatusTooManyRequests}

	// 7xxxx 知识库（内部导入与索引管理）
	ErrKnowledgeImportInvalid     = &Error{Code: 70001, Msg: "知识文档导入参数不合法"}
	ErrKnowledgeDocumentNotFound  = &Error{Code: 70002, Msg: "知识文档不存在"}
	ErrKnowledgeImportConflict    = &Error{Code: 70003, Msg: "知识文档版本冲突，请重试"}
	ErrKnowledgeChunkHashMismatch = &Error{Code: 70004, Msg: "知识切片内容校验失败"}
	ErrKnowledgeIndexNotFound     = &Error{Code: 70005, Msg: "知识索引版本不存在"}
	ErrKnowledgeIndexConflict     = &Error{Code: 70006, Msg: "知识索引状态不允许该操作"}
	ErrKnowledgeIndexNotReady     = &Error{Code: 70007, Msg: "知识索引产物未就绪"}
	// Step 3C：RAG 检索服务（Sidecar）异常。语义与 Sidecar 的 503/504 对齐，
	// 因此显式带 HTTP 状态码，让调用方既能看 body.code 也能看 HTTP 状态。
	ErrRAGUnavailable = &Error{Code: 70008, Msg: "RAG 检索服务不可用", HTTPStatus: http.StatusServiceUnavailable}
	ErrRAGTimeout     = &Error{Code: 70009, Msg: "RAG 检索服务超时", HTTPStatus: http.StatusGatewayTimeout}
)
