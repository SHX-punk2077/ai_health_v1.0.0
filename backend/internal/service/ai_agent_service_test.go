package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"ai_health/internal/dto/request"
	"ai_health/internal/dto/response"
)

func TestClassifyAgentIntentRequiresExplicitPersonalContext(t *testing.T) {
	tests := []struct {
		name string
		text string
		want AgentIntent
	}{
		{name: "knowledge question", text: "高血压有哪些常见风险？", want: AgentIntentKnowledgeQA},
		{name: "personal reading", text: "根据我的最近血压记录给些建议", want: AgentIntentPersonalHealth},
		{name: "sensitive history still requires explicit supported scope", text: "根据我的过敏史给建议", want: AgentIntentPersonalHealth},
		{name: "sport recommendation", text: "帮我生成一个运动建议", want: AgentIntentSportRecommendation},
		{name: "sport request remains sport when personal data is referenced", text: "结合我的血糖帮我制定运动计划", want: AgentIntentSportRecommendation},
		{name: "unclear request", text: "", want: AgentIntentClarify},
		{name: "underspecified intent", text: "帮我看看", want: AgentIntentClarify},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := classifyAgentIntent(tt.text); got != tt.want {
				t.Fatalf("classifyAgentIntent(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestHealthContextMetricSelectionIsFixedAndKeepsBloodPressurePair(t *testing.T) {
	got := requestedHealthMetrics("根据我的最近血压记录和睡眠情况给建议")
	want := []string{"systolicPressure", "diastolicPressure", "sleepDurationHours"}
	if len(got) != len(want) {
		t.Fatalf("requestedHealthMetrics() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("requestedHealthMetrics() = %v, want %v", got, want)
		}
	}
	if got := requestedHealthMetrics("根据我的过敏史给建议"); len(got) != 0 {
		t.Fatalf("unsupported sensitive category must not be selected, got %v", got)
	}
}

type fakeAgentAI struct {
	chatCalls    int
	contextCalls int
	lastContext  string
}

func (f *fakeAgentAI) Chat(context.Context, uint64, *request.ChatReq) (*response.ChatAnswer, error) {
	f.chatCalls++
	return &response.ChatAnswer{Answer: "knowledge"}, nil
}
func (f *fakeAgentAI) ChatWithContext(_ context.Context, _ uint64, _ *request.ChatReq, _ string) (*response.ChatAnswer, error) {
	f.contextCalls++
	return &response.ChatAnswer{Answer: "context"}, nil
}
func (f *fakeAgentAI) ChatWithSensitiveContext(_ context.Context, _ uint64, _ *request.ChatReq, additionalContext string) (*response.ChatAnswer, error) {
	f.contextCalls++
	f.lastContext = additionalContext
	return &response.ChatAnswer{Answer: "personal"}, nil
}

type fakeAgentHealth struct {
	calls        int
	lastUID      uint64
	lastQuestion string
}

func (f *fakeAgentHealth) Categories(string) []string {
	return []string{"血压（收缩压）", "血压（舒张压）"}
}

func (f *fakeAgentHealth) Build(_ context.Context, uid uint64, question string) (*healthContext, error) {
	f.calls++
	f.lastUID = uid
	f.lastQuestion = question
	return &healthContext{
		Metrics: []healthContextMetric{{Metric: "systolicPressure"}, {Metric: "diastolicPressure"}},
		Text:    "授权指标",
	}, nil
}

// TestAgentDualConsentGate 覆盖四项授权组合与缺省（未提交）情况：
// 只有读取授权与第三方处理授权同时为 true 才允许读取与发送。
func TestAgentDualConsentGate(t *testing.T) {
	tests := []struct {
		name        string
		readConsent bool
		tpConsent   bool
		wantReads   int
		wantModel   int
		wantMissing []string
	}{
		{name: "both refused", wantMissing: []string{consentHealthData, consentThirdParty}},
		{name: "read only", readConsent: true, wantMissing: []string{consentThirdParty}},
		{name: "third party only", tpConsent: true, wantMissing: []string{consentHealthData}},
		{name: "both granted", readConsent: true, tpConsent: true, wantReads: 1, wantModel: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ai := &fakeAgentAI{}
			health := &fakeAgentHealth{}
			svc := &AIAgentService{ai: ai, health: health}
			answer, err := svc.Chat(context.Background(), 17, &request.AgentChatReq{
				Message:                 "根据我的血压记录给建议",
				HealthDataConsent:       tt.readConsent,
				HealthThirdPartyConsent: tt.tpConsent,
			})
			if err != nil {
				t.Fatalf("Chat returned error: %v", err)
			}
			if health.calls != tt.wantReads || ai.contextCalls != tt.wantModel {
				t.Fatalf("reads=%d modelCalls=%d, want reads=%d modelCalls=%d", health.calls, ai.contextCalls, tt.wantReads, tt.wantModel)
			}
			if len(tt.wantMissing) != 0 {
				if !answer.ConsentRequired {
					t.Fatalf("expected consentRequired, got %+v", answer)
				}
				if strings.Join(answer.ConsentMissing, ",") != strings.Join(tt.wantMissing, ",") {
					t.Fatalf("consentMissing=%v, want %v", answer.ConsentMissing, tt.wantMissing)
				}
				if ai.lastContext != "" {
					t.Fatalf("unauthorized request leaked model context: %q", ai.lastContext)
				}
			}
		})
	}
}

// TestAgentConsentIsPerRequest 验证上一轮授权不会被后续请求复用。
func TestAgentConsentIsPerRequest(t *testing.T) {
	ai := &fakeAgentAI{}
	health := &fakeAgentHealth{}
	svc := &AIAgentService{ai: ai, health: health}

	if _, err := svc.Chat(context.Background(), 9, &request.AgentChatReq{
		Message: "根据我的血压记录给建议", HealthDataConsent: true, HealthThirdPartyConsent: true,
	}); err != nil {
		t.Fatalf("first call: %v", err)
	}
	if health.calls != 1 || ai.contextCalls != 1 {
		t.Fatalf("first consented call expected 1 read/1 model, got %d/%d", health.calls, ai.contextCalls)
	}

	// 第二轮不带任何授权：必须重新拒绝，不得沿用上一轮结果。
	answer, err := svc.Chat(context.Background(), 9, &request.AgentChatReq{Message: "根据我的血压记录给建议"})
	if err != nil {
		t.Fatalf("second call: %v", err)
	}
	if health.calls != 1 || ai.contextCalls != 1 {
		t.Fatalf("second unauthorized call reused consent: reads=%d model=%d", health.calls, ai.contextCalls)
	}
	if !answer.ConsentRequired || len(answer.ConsentMissing) != 2 {
		t.Fatalf("second call should require both consents, got %+v", answer)
	}
}

// TestAgentConsentJSONDefaultsAndInvalidType 验证字段缺省为未授权、类型非法被拒绝。
func TestAgentConsentJSONDefaultsAndInvalidType(t *testing.T) {
	var missing request.AgentChatReq
	if err := json.Unmarshal([]byte(`{"message":"根据我的血压给建议"}`), &missing); err != nil {
		t.Fatalf("unmarshal without consent fields: %v", err)
	}
	if missing.HealthDataConsent || missing.HealthThirdPartyConsent {
		t.Fatalf("absent consent fields must default to false")
	}
	if got := missingAgentConsents(&missing); len(got) != 2 {
		t.Fatalf("missing fields must yield two missing consents, got %v", got)
	}

	var invalid request.AgentChatReq
	if err := json.Unmarshal([]byte(`{"message":"x","healthThirdPartyConsent":"yes"}`), &invalid); err == nil {
		t.Fatalf("non-boolean consent must be rejected by JSON binding")
	}
}

// TestHealthContextMinimizesMetricsAndTime 验证指标筛选与时间最小化。
func TestHealthContextMinimizesMetricsAndTime(t *testing.T) {
	metrics := []healthContextMetric{{
		Metric: "systolicPressure", Name: "收缩压", Value: "128", Unit: "mmHg",
		MeasuredAt: time.Date(2026, 11, 20, 8, 30, 0, 0, time.UTC),
	}}

	withoutTime := formatHealthContext(metrics, false)
	if strings.Contains(withoutTime, "2026") || strings.Contains(withoutTime, "测量日期") {
		t.Fatalf("unnecessary measurement time leaked: %q", withoutTime)
	}
	if !strings.Contains(withoutTime, "128") || !strings.Contains(withoutTime, "收缩压") {
		t.Fatalf("expected metric value in context: %q", withoutTime)
	}

	withTime := formatHealthContext(metrics, true)
	if !strings.Contains(withTime, "2026-11-20") {
		t.Fatalf("expected date when question needs time: %q", withTime)
	}
	if strings.Contains(withTime, "08:30") {
		t.Fatalf("time must be date-only, got %q", withTime)
	}

	if !needsMeasurementTime("我最近的血压怎么样") {
		t.Fatalf("recency question should include measurement time")
	}
	if needsMeasurementTime("血压高要注意什么") {
		t.Fatalf("general question should not include measurement time")
	}

	if got := requestedHealthMetrics("我的血糖怎么样"); len(got) != 1 || got[0] != "bloodSugarMmol" {
		t.Fatalf("only the mentioned metric should be selected, got %v", got)
	}
}

// TestAgentRejectsHistoryAndAllergyScopes 验证病史/过敏史不进入可发送范围。
func TestAgentRejectsHistoryAndAllergyScopes(t *testing.T) {
	for _, q := range []string{"结合我的病史给建议", "根据我的过敏史制定方案"} {
		if got := requestedHealthMetrics(q); len(got) != 0 {
			t.Fatalf("%q selected unsupported metrics: %v", q, got)
		}
	}
}

// TestAgentKnowledgeQANeedsNoPersonalConsent 验证拒绝个人授权不影响普通知识问答，
// 且知识问答路径不读取任何个人健康数据。
func TestAgentKnowledgeQANeedsNoPersonalConsent(t *testing.T) {
	ai := &fakeAgentAI{}
	health := &fakeAgentHealth{}
	svc := &AIAgentService{ai: ai, health: health}

	answer, err := svc.Chat(context.Background(), 3, &request.AgentChatReq{Message: "高血压有哪些常见风险？"})
	if err != nil {
		t.Fatalf("knowledge QA returned error: %v", err)
	}
	if answer.Answer == nil || answer.Answer.Answer != "knowledge" {
		t.Fatalf("expected knowledge answer, got %+v", answer)
	}
	if health.calls != 0 || ai.contextCalls != 0 {
		t.Fatalf("knowledge QA must not read personal data: reads=%d model=%d", health.calls, ai.contextCalls)
	}
	if answer.ConsentRequired {
		t.Fatalf("knowledge QA must not require personal data consent")
	}
}
