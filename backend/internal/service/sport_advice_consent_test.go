package service

import (
	"context"
	"errors"
	"testing"

	"ai_health/internal/dto/request"
	"ai_health/internal/dto/response"
	"ai_health/internal/pkg/errcode"
)

// countingSportRisk 只统计调用次数，用于证明未授权请求没有进入健康数据读取边界。
type countingSportRisk struct {
	calls   int
	lastUID uint64
	last    SportRiskInput
	result  *SportAnalysis
	err     error
}

func (f *countingSportRisk) Analyze(_ context.Context, uid uint64, in SportRiskInput) (*SportAnalysis, error) {
	f.calls++
	f.lastUID = uid
	f.last = in
	if f.err != nil {
		return nil, f.err
	}
	if f.result == nil {
		return &SportAnalysis{RiskLevel: SportRiskUnknown}, nil
	}
	return f.result, nil
}

func TestDirectSportAPIWithoutConsentDoesNotAnalyzeHealthData(t *testing.T) {
	risk := &countingSportRisk{}
	svc := &SportService{risk: risk}
	flags := []string{"chest_pain"}

	out, err := svc.GenerateRecommendation(context.Background(), 42, request.SportRecommendationCreateReq{SymptomFlags: &flags})
	if err != nil {
		t.Fatalf("unauthorized request returned error: %v", err)
	}
	if !out.ConsentRequired {
		t.Fatalf("expected consentRequired, got %+v", out)
	}
	if len(out.DataCategories) != 3 {
		t.Fatalf("expected fixed data categories, got %v", out.DataCategories)
	}
	if out.Saved || out.DraftID != nil || out.ID != nil {
		t.Fatalf("unauthorized request produced saved result: %+v", out)
	}
	if out.RiskLevel != "" || out.SeekMedicalAttention {
		t.Fatalf("unauthorized request produced risk classification: %+v", out)
	}
	if len(out.Plan) != 0 || len(out.Warnings) != 0 || len(out.SymptomFlags) != 0 {
		t.Fatalf("unauthorized request produced recommendation content: %+v", out)
	}
	if out.GeneratedAt.IsZero() {
		t.Fatalf("unauthorized response should still be timestamped")
	}
	if risk.calls != 0 {
		t.Fatalf("unauthorized request read health data: analyze calls=%d", risk.calls)
	}
}

func TestDirectSportAPIWithConsentAnalyzesOnlyCurrentUser(t *testing.T) {
	risk := &countingSportRisk{result: &SportAnalysis{RiskLevel: SportRiskHigh, SeekMedicalAttention: true}}
	svc := &SportService{risk: risk}
	flags := []string{"chest_pain"}

	out, err := svc.GenerateRecommendation(context.Background(), 42, request.SportRecommendationCreateReq{
		HealthDataConsent: true,
		SymptomFlags:      &flags,
	})
	if err != nil {
		t.Fatalf("consented request returned error: %v", err)
	}
	if risk.calls != 1 || risk.lastUID != 42 {
		t.Fatalf("consented request analyze calls=%d uid=%d, want 1/42", risk.calls, risk.lastUID)
	}
	if len(risk.last.SymptomFlags) != 1 || risk.last.SymptomFlags[0] != "chest_pain" {
		t.Fatalf("symptom flags not passed through: %v", risk.last.SymptomFlags)
	}
	if out.ConsentRequired || out.RiskLevel != "high" || !out.SeekMedicalAttention {
		t.Fatalf("consented result mismatch: %+v", out)
	}
	if out.Saved || out.DraftID != nil {
		t.Fatalf("high risk must not create draft: %+v", out)
	}
}

func TestDirectSportAPIConsentIsPerRequest(t *testing.T) {
	risk := &countingSportRisk{result: &SportAnalysis{RiskLevel: SportRiskHigh, SeekMedicalAttention: true}}
	svc := &SportService{risk: risk}

	if _, err := svc.GenerateRecommendation(context.Background(), 7, request.SportRecommendationCreateReq{HealthDataConsent: true}); err != nil {
		t.Fatalf("first consented request failed: %v", err)
	}
	if risk.calls != 1 {
		t.Fatalf("first request analyze calls=%d, want 1", risk.calls)
	}

	out, err := svc.GenerateRecommendation(context.Background(), 7, request.SportRecommendationCreateReq{})
	if err != nil {
		t.Fatalf("second unconsented request failed: %v", err)
	}
	if !out.ConsentRequired || risk.calls != 1 {
		t.Fatalf("previous consent was reused: out=%+v analyze calls=%d", out, risk.calls)
	}
}

func TestDirectSportAPIRejectsZeroUIDBeforeConsent(t *testing.T) {
	risk := &countingSportRisk{}
	svc := &SportService{risk: risk}

	if _, err := svc.GenerateRecommendation(context.Background(), 0, request.SportRecommendationCreateReq{HealthDataConsent: true}); !errors.Is(err, errcode.ErrUnauthorized) {
		t.Fatalf("uid=0 error = %v, want unauthorized", err)
	}
	if risk.calls != 0 {
		t.Fatalf("uid=0 request read health data: analyze calls=%d", risk.calls)
	}
}

func TestDirectSportAPIConsentCategoriesAreCopy(t *testing.T) {
	risk := &countingSportRisk{}
	svc := &SportService{risk: risk}

	first, err := svc.GenerateRecommendation(context.Background(), 9, request.SportRecommendationCreateReq{})
	if err != nil {
		t.Fatalf("first request failed: %v", err)
	}
	original := sportAdviceConsentCategories[0]
	first.DataCategories[0] = "tampered"

	second, err := svc.GenerateRecommendation(context.Background(), 9, request.SportRecommendationCreateReq{})
	if err != nil {
		t.Fatalf("second request failed: %v", err)
	}
	if second.DataCategories[0] != original || sportAdviceConsentCategories[0] != original {
		t.Fatalf("shared consent categories were mutated: second=%v package=%v", second.DataCategories, sportAdviceConsentCategories)
	}
}

func TestDirectSportAPIConsentGatePrecedesAnalyzeError(t *testing.T) {
	risk := &countingSportRisk{err: errors.New("should not be called")}
	svc := &SportService{risk: risk}

	out, err := svc.GenerateRecommendation(context.Background(), 11, request.SportRecommendationCreateReq{})
	if err != nil || !out.ConsentRequired || risk.calls != 0 {
		t.Fatalf("gate did not precede analyze: out=%+v err=%v calls=%d", out, err, risk.calls)
	}
}

type fakeAgentSport struct {
	calls int
	last  request.SportRecommendationCreateReq
}

func (f *fakeAgentSport) GenerateRecommendation(_ context.Context, _ uint64, req request.SportRecommendationCreateReq) (*response.SportRecommendation, error) {
	f.calls++
	f.last = req
	return &response.SportRecommendation{RiskLevel: "high", SeekMedicalAttention: true}, nil
}

func TestAgentSportDoesNotCallServiceWithoutConsent(t *testing.T) {
	sport := &fakeAgentSport{}
	svc := &AIAgentService{ai: &fakeAgentAI{}, health: &fakeAgentHealth{}, sport: sport}

	out, err := svc.Chat(context.Background(), 17, &request.AgentChatReq{Message: "帮我生成一个运动建议"})
	if err != nil {
		t.Fatalf("Chat returned error: %v", err)
	}
	if !out.ConsentRequired || len(out.DataCategories) == 0 {
		t.Fatalf("expected consent request with categories: %+v", out)
	}
	if sport.calls != 0 {
		t.Fatalf("unconsented agent request called sport service: calls=%d", sport.calls)
	}
}

func TestAgentPassesCurrentRequestConsentToSportService(t *testing.T) {
	sport := &fakeAgentSport{}
	svc := &AIAgentService{ai: &fakeAgentAI{}, health: &fakeAgentHealth{}, sport: sport}

	out, err := svc.Chat(context.Background(), 17, &request.AgentChatReq{Message: "帮我生成一个运动建议", HealthDataConsent: true})
	if err != nil {
		t.Fatalf("Chat returned error: %v", err)
	}
	if sport.calls != 1 || !sport.last.HealthDataConsent {
		t.Fatalf("agent did not forward consent: calls=%d consent=%v", sport.calls, sport.last.HealthDataConsent)
	}
	if out.SportDraft == nil || out.ConsentRequired {
		t.Fatalf("agent did not keep sport draft: %+v", out)
	}
}
