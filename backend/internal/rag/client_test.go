package rag

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const testToken = "test-internal-token"

// newTestClient 指向 httptest.Server 的客户端，超时给足避免慢 CI 抖动。
func newTestClient(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return NewClient(srv.URL+"/", testToken, 2*time.Second), srv
}

// writeJSON 写 200 JSON 响应。
func writeJSON(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if _, err := w.Write([]byte(body)); err != nil {
		t.Fatalf("写响应失败: %v", err)
	}
}

func TestHybridParsesResponseWithNullChannels(t *testing.T) {
	var gotToken, gotPath string
	var gotBody map[string]any
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Internal-Token")
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		writeJSON(t, w, `{
			"scope":"public","indexVersionId":"4","embeddingModel":"BAAI/bge-small-zh-v1.5",
			"dimension":512,"indexKind":"hybrid","fingerprintStatus":"verified",
			"query":"高血压如何运动","topK":20,"rrfK":60,"faissTopN":40,"bm25TopN":40,
			"candidateCount":15,"returned":2,"rejectedCount":0,
			"hits":[
				{"chunkId":"11","documentId":"2","documentVersion":1,"chunkIndex":1,
				 "contentHash":"aaaa","faissRank":1,"faissScore":0.8,
				 "bm25Rank":null,"bm25Score":null,"rrfScore":0.032,"content":"内容A"},
				{"chunkId":"12","documentId":"2","documentVersion":2,"chunkIndex":3,
				 "contentHash":"bbbb","faissRank":null,"faissScore":null,
				 "bm25Rank":2,"bm25Score":3.1,"rrfScore":0.02,"content":"内容B"}
			]
		}`)
	})

	resp, err := client.Hybrid(context.Background(), "高血压如何运动", 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotToken != testToken {
		t.Fatalf("缺少 X-Internal-Token，实际 %q", gotToken)
	}
	if gotPath != "/internal/v1/retrieval/hybrid" {
		t.Fatalf("路径错误: %s", gotPath)
	}
	if gotBody["query"] != "高血压如何运动" || gotBody["topK"].(float64) != 20 {
		t.Fatalf("请求体错误: %+v", gotBody)
	}
	if resp.IndexVersionID != "4" || resp.RRFK != 60 || resp.CandidateCount != 15 {
		t.Fatalf("响应头字段解析错误: %+v", resp)
	}
	if len(resp.Hits) != 2 {
		t.Fatalf("hits 数量期望 2，实际 %d", len(resp.Hits))
	}
	first := resp.Hits[0]
	if first.ChunkID != "11" || first.DocumentID != "2" || first.DocumentVersion != 1 || first.ChunkIndex != 1 {
		t.Fatalf("hit 字段解析错误: %+v", first)
	}
	if first.FaissRank == nil || *first.FaissRank != 1 || first.FaissScore == nil || *first.FaissScore != 0.8 {
		t.Fatalf("faiss 通道解析错误: %+v", first)
	}
	if first.Bm25Rank != nil || first.Bm25Score != nil {
		t.Fatalf("null 通道应保持 nil: %+v", first)
	}
	second := resp.Hits[1]
	if second.FaissRank != nil || second.FaissScore != nil {
		t.Fatalf("null 通道应保持 nil: %+v", second)
	}
	if second.Bm25Rank == nil || *second.Bm25Rank != 2 || second.Bm25Score == nil || *second.Bm25Score != 3.1 {
		t.Fatalf("bm25 通道解析错误: %+v", second)
	}
}

func TestHybridTooManyHitsIsBadResponse(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, `{"hits":[{"chunkId":"1"},{"chunkId":"2"},{"chunkId":"3"}]}`)
	})
	_, err := client.Hybrid(context.Background(), "q", 2)
	if !errors.Is(err, ErrBadResponse) {
		t.Fatalf("hits 超过 topK 应返回 ErrBadResponse，实际 %v", err)
	}
}

func TestAPIErrorOn401And500(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		body       string
		wantCode   string
		wantStatus int
	}{
		{name: "401", status: http.StatusUnauthorized, body: `{"code":"AUTH_FAILED","message":"令牌无效"}`, wantCode: "AUTH_FAILED", wantStatus: 401},
		{name: "503", status: http.StatusServiceUnavailable, body: `{"code":"RERANK_UNAVAILABLE","message":"重排序未就绪"}`, wantCode: "RERANK_UNAVAILABLE", wantStatus: 503},
		{name: "500 非 JSON body", status: http.StatusInternalServerError, body: "boom", wantCode: "", wantStatus: 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			_, err := client.Rerank(context.Background(), RerankRequest{Query: "q", TopK: 5})
			var apiErr *APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("期望 *APIError，实际 %T %v", err, err)
			}
			if apiErr.StatusCode != tc.wantStatus {
				t.Fatalf("status=%d, want %d", apiErr.StatusCode, tc.wantStatus)
			}
			if apiErr.Code != tc.wantCode {
				t.Fatalf("code=%q, want %q", apiErr.Code, tc.wantCode)
			}
			if apiErr.Message == "" {
				t.Fatalf("message 不应为空")
			}
			if tc.wantCode != "" && !IsCode(err, tc.wantCode) {
				t.Fatalf("IsCode(%q) 应为 true", tc.wantCode)
			}
			// 非 2xx 不是网络错误，不能被误判成不可用/超时。
			if errors.Is(err, ErrUnavailable) || errors.Is(err, ErrTimeout) {
				t.Fatalf("APIError 不应同时是 ErrUnavailable/ErrTimeout")
			}
		})
	}
}

func TestTimeoutIsErrTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		writeJSON(t, w, `{"hits":[]}`)
	}))
	t.Cleanup(srv.Close)

	client := NewClient(srv.URL, testToken, 50*time.Millisecond)
	_, err := client.Hybrid(context.Background(), "q", 5)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("期望 ErrTimeout，实际 %v", err)
	}
}

func TestDeadlineContextIsErrTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
	}))
	t.Cleanup(srv.Close)

	client := NewClient(srv.URL, testToken, 2*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err := client.Hybrid(ctx, "q", 5)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("context deadline 期望 ErrTimeout，实际 %v", err)
	}
}

func TestConnectionFailureIsErrUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // 立即关闭，后续请求连接被拒。

	client := NewClient(url, testToken, time.Second)
	_, err := client.Hybrid(context.Background(), "q", 5)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("期望 ErrUnavailable，实际 %v", err)
	}
}

func TestInvalidJSONIsBadResponse(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, "{not-json")
	})
	_, err := client.Hybrid(context.Background(), "q", 5)
	if !errors.Is(err, ErrBadResponse) {
		t.Fatalf("期望 ErrBadResponse，实际 %v", err)
	}
}

func TestRerankParsesResponseAndValidatesCounts(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{
			name: "正常",
			body: `{"items":[
				{"chunkId":"11","content":"高盐饮食会升高血压","rrfRank":2,"rrfScore":0.02,
				 "faissRank":2,"faissScore":0.7,"bm25Rank":null,"bm25Score":null,
				 "rerankRank":1,"rerankScore":5.26}
			],"model":"BAAI/bge-reranker-base","candidateCount":15,"returnedCount":1,
			"rerankMs":123.4,"truncatedCount":0,"scoringMode":"cross-encoder"}`,
			wantErr: false,
		},
		{
			name:    "returnedCount 与 items 不一致",
			body:    `{"items":[{"chunkId":"11"}],"returnedCount":2}`,
			wantErr: true,
		},
		{
			name:    "items 超过 topK",
			body:    `{"items":[{"chunkId":"11"},{"chunkId":"12"}],"returnedCount":2}`,
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				writeJSON(t, w, tc.body)
			})
			resp, err := client.Rerank(context.Background(), RerankRequest{Query: "q", TopK: 1})
			if tc.wantErr {
				if !errors.Is(err, ErrBadResponse) {
					t.Fatalf("期望 ErrBadResponse，实际 %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if resp.ReturnedCount != 1 || resp.ScoringMode != "cross-encoder" || resp.RerankMS != 123.4 {
				t.Fatalf("响应字段解析错误: %+v", resp)
			}
			item := resp.Items[0]
			if item.RerankRank != 1 || item.RerankScore != 5.26 || item.RRFRank != 2 {
				t.Fatalf("item 字段解析错误: %+v", item)
			}
		})
	}
}

func TestStatusParsesLastError(t *testing.T) {
	var mu sync.Mutex
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method != http.MethodGet || r.URL.Path != "/internal/v1/rerank/status" {
			t.Errorf("请求不匹配: %s %s", r.Method, r.URL.Path)
		}
		writeJSON(t, w, `{"enabled":true,"model":"BAAI/bge-reranker-base","state":"failed",
			"ready":false,"loadSeconds":0.0,"device":"cpu","lastError":"模型加载失败"}`)
	})

	status, err := client.Status(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !status.Enabled || status.Ready || status.State != "failed" {
		t.Fatalf("status 解析错误: %+v", status)
	}
	if status.LastError == nil || !strings.Contains(*status.LastError, "模型加载失败") {
		t.Fatalf("lastError 解析错误: %+v", status.LastError)
	}
}

func TestNewClientTrimsTrailingSlash(t *testing.T) {
	client := NewClient("http://127.0.0.1:18082///", "t", time.Second)
	if client.baseURL != "http://127.0.0.1:18082" {
		t.Fatalf("baseURL 未 trim: %q", client.baseURL)
	}
	if client.http.Timeout != time.Second {
		t.Fatalf("timeout 未生效: %v", client.http.Timeout)
	}
}
