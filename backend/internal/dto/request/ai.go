package request

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ConversationCreateReq 新建会话，标题可空（取首条提问自动生成）。
type ConversationCreateReq struct {
	Title string `json:"title" binding:"omitempty,max=150"`
}

// ChatReq 提问。ConversationID 为空时自动建会话。
// Message 是任务书约定的字段名；Content 保留兼容旧调用方，二者取其一。
type ChatReq struct {
	ConversationID *uint64 `json:"conversationId"`
	Message        string  `json:"message" binding:"max=8000"`
	Content        string  `json:"content" binding:"max=8000"`
	// Stream 预留 SSE；Step 4 明确不支持，服务端直接拒绝而不是静默降级。
	Stream bool `json:"stream"`
}

// AgentChatReq 是统一聊天入口请求。
// 两个授权字段都只覆盖当前请求，默认 false；缺失即视为未授权。
// HealthDataConsent 允许读取个人健康数据；HealthThirdPartyConsent 允许把本次必要的
// 个人健康数据发送给第三方模型处理。二者必须同时为 true 才会读取与发送。
type AgentChatReq struct {
	ConversationID          string   `json:"conversationId" binding:"omitempty,max=20"`
	Message                 string   `json:"message" binding:"required,min=1,max=8000"`
	HealthDataConsent       bool     `json:"healthDataConsent"`
	HealthThirdPartyConsent bool     `json:"healthThirdPartyConsent"`
	SymptomFlags            []string `json:"symptomFlags" binding:"max=10,dive,oneof=chest_pain chest_tightness dyspnea syncope severe_dizziness palpitation"`
}

// UnmarshalJSON 让 conversationId 同时接受 JSON 数字与字符串。
// 响应里的 uint64 ID 统一序列化为字符串，前端回填时必须能反解，否则会话续聊会 400。
func (r *ChatReq) UnmarshalJSON(data []byte) error {
	type alias ChatReq
	aux := struct {
		ConversationID json.RawMessage `json:"conversationId"`
		*alias
	}{alias: (*alias)(r)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if len(aux.ConversationID) == 0 || string(aux.ConversationID) == "null" {
		return nil
	}
	raw := strings.Trim(string(aux.ConversationID), "\"")
	if raw == "" {
		return nil
	}
	v, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("conversationId 不是合法的 ID: %w", err)
	}
	r.ConversationID = &v
	return nil
}

// Question 返回实际提问文本（Message 优先）。
func (r *ChatReq) Question() string {
	if r == nil {
		return ""
	}
	if r.Message != "" {
		return r.Message
	}
	return r.Content
}

// MessageQuery 历史消息分页。
type MessageQuery struct {
	PageQuery
	BeforeSeq *uint32 `form:"beforeSeq"`
}
