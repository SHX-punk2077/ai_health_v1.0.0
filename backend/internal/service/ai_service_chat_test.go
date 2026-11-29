package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"ai_health/internal/ai/callcounter"
	"ai_health/internal/ai/llm"
	"ai_health/internal/config"
	"ai_health/internal/dto/request"
	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
)

type offlineAIChatRepo struct {
	getCalls, recentCalls, appendCalls, touchCalls int
}

func (r *offlineAIChatRepo) GetConversation(context.Context, uint64, uint64) (*entity.AIConversation, error) {
	r.getCalls++
	return nil, nil
}
func (r *offlineAIChatRepo) RecentMessages(context.Context, uint64, int) ([]entity.AIMessage, error) {
	r.recentCalls++
	return nil, nil
}
func (r *offlineAIChatRepo) AppendTurn(context.Context, *entity.AIConversation, *entity.AIMessage, *entity.AIMessage, bool) error {
	r.appendCalls++
	return nil
}
func (r *offlineAIChatRepo) TouchConversation(context.Context, uint64, string) error {
	r.touchCalls++
	return nil
}

type offlineKnowledgeChatRepo struct {
	docs  []entity.KnowledgeDocument
	calls int
}

func (r *offlineKnowledgeChatRepo) ListPublicDocumentsByIDs(context.Context, []uint64) ([]entity.KnowledgeDocument, error) {
	r.calls++
	return r.docs, nil
}

type offlineChatRetriever struct {
	result *RetrievalResult
	calls  int
}

func (r *offlineChatRetriever) Retrieve(context.Context, string, int) (*RetrievalResult, error) {
	r.calls++
	return r.result, nil
}

type quotaChatCounter struct {
	err          error
	reserveCall  int
	completeCall int
}

func (c *quotaChatCounter) ReserveWithMeta(string, string, callcounter.Meta) (*callcounter.Reservation, error) {
	c.reserveCall++
	return nil, c.err
}
func (c *quotaChatCounter) Complete(*callcounter.Reservation, callcounter.Result) error {
	c.completeCall++
	return nil
}

type offlineChatProvider struct{ calls int }

func (p *offlineChatProvider) Name() string { return "offline-test" }
func (p *offlineChatProvider) Generate(context.Context, *llm.Request) (*llm.Response, error) {
	p.calls++
	return nil, errors.New("provider must not be reached")
}

// TestAIServiceChat_QuotaExceeded_ReturnsPublic429Contract（P2-10-R5-E）：
// 非急症问题在额度用尽时，Chat 必须返回公开的 60007/HTTP 429 业务错误，
// Provider 不得被调用，Reserve 恰好一次（被拒），Complete 不被调用；
// 同时错误链仍能被识别为 KindQuota 与 QuotaError（供日志/上层分类使用）。
func TestAIServiceChat_QuotaExceeded_ReturnsPublic429Contract(t *testing.T) {
	const uid uint64 = 73
	question := "高血压的日常管理原则有哪些？"
	if assessSafety(question).Emergency {
		t.Fatal("test question must NOT be an emergency")
	}

	quotaErr := &callcounter.QuotaError{Dim: callcounter.DimLifetime, Used: callcounter.DefaultLifetimeLimit, Limit: callcounter.DefaultLifetimeLimit}
	counter := &quotaChatCounter{err: quotaErr}
	provider := &offlineChatProvider{}
	guarded, err := llm.NewGuardedClient(provider, counter, "offline-test")
	if err != nil {
		t.Fatal(err)
	}

	repo := &offlineAIChatRepo{}
	knowledge := &offlineKnowledgeChatRepo{docs: []entity.KnowledgeDocument{{
		ID: 5, Title: "高血压管理", Status: entity.KnowledgeDocumentStatusActive,
		ReviewStatus: entity.KnowledgeReviewApproved, Visibility: entity.KnowledgeVisibilityPublic,
	}}}
	retriever := &offlineChatRetriever{result: &RetrievalResult{Items: []RetrievalItem{{
		ChunkID: 9, DocumentID: 5, DocumentVersion: 1, ChunkIndex: 0,
		ContentHash: "offline-hash", Content: "高血压日常管理包括规律作息与饮食控制。",
	}}}}
	enabled := true
	svc := &AIService{
		chatRepo:      repo,
		chatKnowledge: knowledge,
		retriever:     retriever,
		client:        guarded,
		cfg: &config.Config{AI: config.AIConfig{
			Enabled: &enabled, MaxMessageChars: 100, RetrievalTopK: 3,
			MaxChunkChars: 500, MaxContextChars: 1000, MaxRetries: 1,
			Timeout: time.Second,
		}},
	}

	_, err = svc.Chat(context.Background(), uid, &request.ChatReq{Message: question})
	if err == nil {
		t.Fatal("Chat must return the quota error")
	}
	var publicErr *errcode.Error
	if !errors.As(err, &publicErr) {
		t.Fatalf("quota must surface as *errcode.Error, got %T: %v", err, err)
	}
	if publicErr.Code != 60007 || publicErr.HTTPStatus != 429 {
		t.Fatalf("quota contract code=%d http=%d, want 60007/429", publicErr.Code, publicErr.HTTPStatus)
	}
	if got := llm.KindOf(err); got != llm.KindQuota {
		t.Fatalf("error kind=%q, want %q (chain must keep *llm.Error)", got, llm.KindQuota)
	}
	var gotQuota *callcounter.QuotaError
	if !errors.As(err, &gotQuota) || gotQuota.Dim != callcounter.DimLifetime {
		t.Fatalf("error chain lost QuotaError: %v", err)
	}
	if llm.IsRetryable(err) {
		t.Fatal("quota error must not be retryable")
	}
	if counter.reserveCall != 1 || counter.completeCall != 0 {
		t.Fatalf("counter reserve/complete=%d/%d, want 1/0", counter.reserveCall, counter.completeCall)
	}
	if provider.calls != 0 {
		t.Fatalf("Provider calls=%d, want 0 (fail-closed before provider)", provider.calls)
	}
	// 失败请求不得落库为正常回答。
	if repo.appendCalls != 0 {
		t.Fatalf("failed turn must not be persisted, appendCalls=%d", repo.appendCalls)
	}
}

func TestAIServiceChat_EmergencyInput_QuotaErrorDoesNotTriggerSafetyFallback(t *testing.T) {
	const uid uint64 = 72
	question := "突然胸痛怎么办？"
	if !assessSafety(question).Emergency {
		t.Fatal("test question must match the existing emergency rule")
	}

	quotaErr := &callcounter.QuotaError{Dim: callcounter.DimUserDaily, Used: 10, Limit: 10}
	counter := &quotaChatCounter{err: quotaErr}
	provider := &offlineChatProvider{}
	guarded, err := llm.NewGuardedClient(provider, counter, "offline-test")
	if err != nil {
		t.Fatal(err)
	}

	repo := &offlineAIChatRepo{}
	knowledge := &offlineKnowledgeChatRepo{docs: []entity.KnowledgeDocument{{
		ID: 5, Title: "胸痛急救", Status: entity.KnowledgeDocumentStatusActive,
		ReviewStatus: entity.KnowledgeReviewApproved, Visibility: entity.KnowledgeVisibilityPublic,
	}}}
	retriever := &offlineChatRetriever{result: &RetrievalResult{Items: []RetrievalItem{{
		ChunkID: 9, DocumentID: 5, DocumentVersion: 1, ChunkIndex: 0,
		ContentHash: "offline-hash", Content: "胸痛时及时寻求急救帮助。",
	}}}}
	enabled := true
	svc := &AIService{
		chatRepo:      repo,
		chatKnowledge: knowledge,
		retriever:     retriever,
		client:        guarded,
		cfg: &config.Config{AI: config.AIConfig{
			Enabled: &enabled, MaxMessageChars: 100, RetrievalTopK: 3,
			MaxChunkChars: 500, MaxContextChars: 1000, MaxRetries: 0,
			Timeout: time.Second,
		}},
	}

	_, err = svc.Chat(context.Background(), uid, &request.ChatReq{Message: question})
	if err == nil {
		t.Fatal("Chat must return the quota error")
	}
	if got := llm.KindOf(err); got != llm.KindQuota {
		t.Fatalf("Chat error kind=%q, want %q: %v", got, llm.KindQuota, err)
	}
	var gotQuota *callcounter.QuotaError
	if !errors.As(err, &gotQuota) || gotQuota.Dim != callcounter.DimUserDaily {
		t.Fatalf("Chat error chain lost QuotaError: %v", err)
	}
	if counter.reserveCall != 1 || counter.completeCall != 0 {
		t.Fatalf("counter reserve/complete=%d/%d, want 1/0", counter.reserveCall, counter.completeCall)
	}
	if provider.calls != 0 {
		t.Fatalf("Provider calls=%d, want 0", provider.calls)
	}
	if retriever.calls != 1 || knowledge.calls != 1 {
		t.Fatalf("retriever/knowledge calls=%d/%d, want 1/1", retriever.calls, knowledge.calls)
	}
	if repo.getCalls != 0 || repo.recentCalls != 0 {
		t.Fatalf("new conversation unexpectedly read repository: Get=%d Recent=%d", repo.getCalls, repo.recentCalls)
	}
	if repo.appendCalls != 0 || repo.touchCalls != 0 {
		t.Fatalf("quota error caused persistence: AppendTurn=%d TouchConversation=%d", repo.appendCalls, repo.touchCalls)
	}
}

func TestNewAIService_NilRepositoriesRemainUnavailable(t *testing.T) {
	enabled := true
	svc := NewAIService(nil, nil, &offlineChatRetriever{}, &offlineChatProvider{}, &config.Config{
		AI: config.AIConfig{Enabled: &enabled, MaxMessageChars: 100},
	})
	_, err := svc.Chat(context.Background(), 72, &request.ChatReq{Message: "你好"})
	if !errors.Is(err, errcode.ErrAINotConfigured) {
		t.Fatalf("Chat with nil repositories error=%v, want ErrAINotConfigured", err)
	}
}
