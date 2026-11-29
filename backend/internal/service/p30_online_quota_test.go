package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"ai_health/internal/ai/llm"
	"ai_health/internal/ai/prompt"
	"ai_health/internal/config"
	"ai_health/internal/dto/request"
	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
)

type p30FakeQuota struct {
	used     int
	limit    int
	released int
}

func (f *p30FakeQuota) Reserve(context.Context, uint64) (bool, error) {
	if f.used >= f.limit {
		return false, nil
	}
	f.used++
	return true, nil
}

func (f *p30FakeQuota) Release(context.Context, uint64) error {
	if f.used > 0 {
		f.used--
	}
	f.released++
	return nil
}

func (f *p30FakeQuota) Status(context.Context, uint64) (int, int, error) {
	return f.used, f.limit - f.used, nil
}

type p30FakeOnceClient struct {
	calls int
	fn    func(context.Context, *llm.Request) (*llm.Response, error)
}

func (f *p30FakeOnceClient) Name() string { return "p30-fake" }

func (f *p30FakeOnceClient) Generate(ctx context.Context, req *llm.Request) (*llm.Response, error) {
	f.calls++
	return f.fn(ctx, req)
}

func (f *p30FakeOnceClient) GenerateOnce(ctx context.Context, req *llm.Request) (*llm.Response, bool, error) {
	resp, err := f.Generate(ctx, req)
	return resp, true, err
}

func p30AIcfg() *config.Config {
	enabled := true
	return &config.Config{AI: config.AIConfig{
		Enabled:         &enabled,
		Provider:        "mock",
		Model:           "mock-health-qa",
		MaxMessageChars: 1000,
		RetrievalTopK:   3,
		MaxChunkChars:   400,
		MaxContextChars: 2000,
	}}
}

func TestOnlineQuotaStatus(t *testing.T) {
	s := &AIService{cfg: p30AIcfg()}
	s.SetOnlineQuota(&p30FakeQuota{used: 1, limit: 3})
	q, err := s.OnlineQuotaStatus(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if q.Total != 3 || q.Used != 1 || q.Remaining != 2 || !q.Allowed {
		t.Fatalf("quota = %+v", q)
	}
}

func TestAgentRejectsWhenOnlineQuotaExhausted(t *testing.T) {
	a := NewAIAgentService(nil, nil, nil)
	a.SetOnlineQuota(&p30FakeQuota{used: 3, limit: 3})
	_, err := a.Chat(context.Background(), 7, &request.AgentChatReq{Message: "高血压怎么吃？"})
	if !errors.Is(err, errcode.ErrAIOnlineQuotaExhausted) {
		t.Fatalf("err = %v, want 60008", err)
	}
}

func TestGenerateOnlineOnceDoesNotRetryOnBadRequest(t *testing.T) {
	fake := &p30FakeOnceClient{fn: func(context.Context, *llm.Request) (*llm.Response, error) {
		return nil, &llm.Error{Kind: llm.KindBadResponse, StatusCode: 400, Message: "bad json mode"}
	}}
	s := &AIService{cfg: p30AIcfg(), client: fake}
	_, _, sent, err := s.generateOnlineOnce(context.Background(), nil)
	if llm.KindOf(err) != llm.KindBadResponse {
		t.Fatalf("err = %v, want bad_response", err)
	}
	if !sent {
		t.Fatal("HTTP 请求已发出，sent 必须为 true")
	}
	if fake.calls != 1 {
		t.Fatalf("Generate 次数 = %d, want 1（禁止 JSON fallback/重试）", fake.calls)
	}
}

func TestGenerateOnlineOnceParseFailureDoesNotRetry(t *testing.T) {
	fake := &p30FakeOnceClient{fn: func(context.Context, *llm.Request) (*llm.Response, error) {
		return &llm.Response{Content: "not-json", Model: "p30-fake"}, nil
	}}
	s := &AIService{cfg: p30AIcfg(), client: fake}
	_, _, sent, err := s.generateOnlineOnce(context.Background(), nil)
	if llm.KindOf(err) != llm.KindBadResponse || !sent {
		t.Fatalf("err=%v sent=%v", err, sent)
	}
	if fake.calls != 1 {
		t.Fatalf("Generate 次数 = %d, want 1", fake.calls)
	}
}

func TestOfflineExerciseAnswerFiltersConflictingPercentages(t *testing.T) {
	s := &AIService{}
	chunks := []prompt.Chunk{{
		ChunkID: 1, DocumentID: 2, DocumentKey: "public-exercise-heart-rate", ChunkIndex: 0,
		Title: "运动强度与心率", SourceName: "全民健身指南",
		Content: "中等强度为最大心率的50%-70%。运动前应做好热身。出现胸闷应立即停止运动并就医。",
	}}
	answer, citations := s.composeOfflineAnswer("运动强度怎么判断", chunks, safetyAssessment{})
	if strings.Contains(answer, "50%") || strings.Contains(answer, "70%") {
		t.Fatalf("离线运动答案不得输出冲突百分比: %s", answer)
	}
	if !strings.Contains(answer, "口径存在差异") {
		t.Fatalf("缺少冲突提示: %s", answer)
	}
	if len(citations) != 1 {
		t.Fatalf("citations = %d", len(citations))
	}
	if strings.Contains(citations[0].Snippet, "50%") {
		t.Fatalf("引用摘要不得包含冲突百分比: %s", citations[0].Snippet)
	}
}

func TestOfflineTopicSelection(t *testing.T) {
	cases := map[string]offlineTopic{
		"高血压患者饮食注意什么": offlineTopicHypertension,
		"空腹血糖多少正常":    offlineTopicGlucose,
		"低密度脂蛋白偏高":    offlineTopicLipid,
		"运动时心率多少合适":   offlineTopicExercise,
		"健康生活方式有哪些":   offlineTopicGeneral,
	}
	for q, want := range cases {
		if got := offlineTopicOf(q); got != want {
			t.Errorf("offlineTopicOf(%q) = %q, want %q", q, got, want)
		}
	}
}

type p30FakeChatRepo struct {
	appended int
}

func (f *p30FakeChatRepo) GetConversation(context.Context, uint64, uint64) (*entity.AIConversation, error) {
	return nil, nil
}
func (f *p30FakeChatRepo) RecentMessages(context.Context, uint64, int) ([]entity.AIMessage, error) {
	return nil, nil
}
func (f *p30FakeChatRepo) AppendTurn(context.Context, *entity.AIConversation, *entity.AIMessage, *entity.AIMessage, bool) error {
	f.appended++
	return nil
}
func (f *p30FakeChatRepo) TouchConversation(context.Context, uint64, string) error { return nil }

type p30FakeKnowledge struct{}

func (p30FakeKnowledge) ListPublicDocumentsByIDs(context.Context, []uint64) ([]entity.KnowledgeDocument, error) {
	title := "高血压基础认知"
	source := "本地知识库"
	return []entity.KnowledgeDocument{{ID: 1, Title: title, SourceName: &source}}, nil
}

type p30FakeSentClient struct {
	sent bool
	err  error
}

func (f *p30FakeSentClient) Name() string { return "p30-sent" }
func (f *p30FakeSentClient) Generate(context.Context, *llm.Request) (*llm.Response, error) {
	return nil, f.err
}
func (f *p30FakeSentClient) GenerateOnce(context.Context, *llm.Request) (*llm.Response, bool, error) {
	return nil, f.sent, f.err
}

func p30ChatService(quota OnlineQuota, client llm.Client) *AIService {
	cfg := p30AIcfg()
	svc := &AIService{
		cfg:           cfg,
		chatRepo:      &p30FakeChatRepo{},
		chatKnowledge: p30FakeKnowledge{},
		retriever: &p30FakeRetriever{result: &RetrievalResult{Items: []RetrievalItem{{
			ChunkID: 1, DocumentID: 1, DocumentKey: "public-hypertension-basics",
			ChunkIndex: 0, Content: "高血压患者应限制食盐摄入。", RRFScore: 0.03,
		}}}},
		client:      client,
		onlineQuota: quota,
	}
	return svc
}

func TestOnlineQuotaReleasedWhenNotSent(t *testing.T) {
	quota := &p30FakeQuota{limit: 3}
	client := &p30FakeSentClient{sent: false, err: &llm.Error{Kind: llm.KindNotConfigured, Message: "no key"}}
	svc := p30ChatService(quota, client)
	_, err := svc.Chat(context.Background(), 7, &request.ChatReq{Message: "什么是高血压？"})
	if err == nil {
		t.Fatal("未配置 Provider 必须返回错误")
	}
	if quota.used != 0 || quota.released != 1 {
		t.Fatalf("未发出 HTTP 时应释放：used=%d released=%d", quota.used, quota.released)
	}
}

func TestOnlineQuotaKeptWhenSentError(t *testing.T) {
	quota := &p30FakeQuota{limit: 3}
	client := &p30FakeSentClient{sent: true, err: &llm.Error{Kind: llm.KindTimeout, Message: "timeout"}}
	svc := p30ChatService(quota, client)
	_, err := svc.Chat(context.Background(), 7, &request.ChatReq{Message: "什么是高血压？"})
	if err == nil {
		t.Fatal("超时必须返回错误")
	}
	if quota.used != 1 || quota.released != 0 {
		t.Fatalf("已发出 HTTP 时应保留：used=%d released=%d", quota.used, quota.released)
	}
}

type p30FakeRetriever struct{ result *RetrievalResult }

func (f *p30FakeRetriever) Retrieve(context.Context, string, int) (*RetrievalResult, error) {
	return f.result, nil
}
