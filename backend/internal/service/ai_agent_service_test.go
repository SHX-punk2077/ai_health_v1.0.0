package service

import (
	"context"
	"testing"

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
}

func (f *fakeAgentAI) Chat(context.Context, uint64, *request.ChatReq) (*response.ChatAnswer, error) {
	f.chatCalls++
	return &response.ChatAnswer{Answer: "knowledge"}, nil
}
func (f *fakeAgentAI) ChatWithContext(_ context.Context, _ uint64, _ *request.ChatReq, _ string) (*response.ChatAnswer, error) {
	f.contextCalls++
	return &response.ChatAnswer{Answer: "context"}, nil
}
func (f *fakeAgentAI) ChatWithSensitiveContext(context.Context, uint64, *request.ChatReq, string) (*response.ChatAnswer, error) {
	f.contextCalls++
	return &response.ChatAnswer{Answer: "personal"}, nil
}

type fakeAgentHealth struct {
	calls   int
	lastUID uint64
}

func (f *fakeAgentHealth) Categories(string) []string {
	return []string{"血压（收缩压）", "血压（舒张压）"}
}
func (f *fakeAgentHealth) Build(_ context.Context, uid uint64, _ string) (*healthContext, error) {
	f.calls++
	f.lastUID = uid
	return &healthContext{Metrics: []healthContextMetric{{Metric: "systolicPressure"}, {Metric: "diastolicPressure"}}, Text: "授权指标"}, nil
}

func TestAgentDoesNotReadHealthUntilCurrentRequestConsent(t *testing.T) {
	ai := &fakeAgentAI{}
	health := &fakeAgentHealth{}
	svc := &AIAgentService{ai: ai, health: health}
	answer, err := svc.Chat(context.Background(), 17, &request.AgentChatReq{Message: "根据我的血压记录给建议"})
	if err != nil {
		t.Fatalf("Chat returned error: %v", err)
	}
	if !answer.ConsentRequired || health.calls != 0 || ai.contextCalls != 0 {
		t.Fatalf("unauthorized request accessed personal context: response=%+v reads=%d model=%d", answer, health.calls, ai.contextCalls)
	}

	answer, err = svc.Chat(context.Background(), 17, &request.AgentChatReq{Message: "根据我的血压记录给建议", HealthDataConsent: true})
	if err != nil {
		t.Fatalf("consented Chat returned error: %v", err)
	}
	if health.calls != 1 || health.lastUID != 17 || ai.contextCalls != 1 || len(answer.DataCategoriesUsed) != 2 {
		t.Fatalf("consented request did not use the scoped context: response=%+v reads=%d model=%d", answer, health.calls, ai.contextCalls)
	}
}
