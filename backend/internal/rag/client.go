// Package rag 是 Python RAG Sidecar 的内部 HTTP 客户端。
//
// 只封装 Go → Sidecar 的受控调用（混合检索、Cross-Encoder 重排序、重排序状态），
// 不包含业务排序或降级策略：降级由 service.KnowledgeRetrievalService 决定。
// 这里只负责把网络异常归一成哨兵错误，便于上层按 errors.Is 分类。
package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// 客户端错误哨兵，调用方用 errors.Is 判定。
var (
	// ErrUnavailable Sidecar 不可达 / 连接失败 / 请求被取消。
	ErrUnavailable = errors.New("rag: 检索服务不可用")
	// ErrTimeout 请求超时（客户端超时或 context deadline）。
	ErrTimeout = errors.New("rag: 检索服务超时")
	// ErrBadResponse Sidecar 返回了非法或形状不符的响应。
	ErrBadResponse = errors.New("rag: 检索服务响应非法")
)

// maxResponseBytes 单次响应体上限，防止异常 Sidecar 打爆内存。
const maxResponseBytes = 8 << 20

const (
	pathHybrid = "/internal/v1/retrieval/hybrid"
	pathRerank = "/internal/v1/retrieval/rerank"
	pathStatus = "/internal/v1/rerank/status"
)

// APIError Sidecar 的业务错误（非 2xx 响应）。
// 契约：{"code":"AUTH_FAILED|INVALID_PARAM|RERANK_UNAVAILABLE|RERANK_TIMEOUT|RERANK_FAILED|INDEX_UNAVAILABLE","message":"..."}
type APIError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("rag: sidecar 返回 HTTP %d [%s] %s", e.StatusCode, e.Code, e.Message)
}

// IsCode 判断 err 是否为指定业务码的 APIError。
func IsCode(err error, code string) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Code == code
}

// Client Python RAG Sidecar 内部接口客户端（非并发安全状态全部只读，可复用）。
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewClient 构造客户端；baseURL 末尾斜杠会被去掉，timeout 为单请求总超时。
func NewClient(baseURL, token string, timeout time.Duration) *Client {
	return &Client{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		token:   token,
		http:    &http.Client{Timeout: timeout},
	}
}

// HybridRequest 混合检索请求体。
type HybridRequest struct {
	Query string `json:"query"`
	TopK  int    `json:"topK"`
}

// HybridHit 混合检索命中的单个切片（chunkId/documentId 在 JSON 中是字符串）。
type HybridHit struct {
	ChunkID         string   `json:"chunkId"`
	DocumentID      string   `json:"documentId"`
	DocumentVersion uint32   `json:"documentVersion"`
	ChunkIndex      uint32   `json:"chunkIndex"`
	ContentHash     string   `json:"contentHash"`
	FaissRank       *int     `json:"faissRank"`
	FaissScore      *float64 `json:"faissScore"`
	Bm25Rank        *int     `json:"bm25Rank"`
	Bm25Score       *float64 `json:"bm25Score"`
	RRFScore        float64  `json:"rrfScore"`
	Content         string   `json:"content"`
}

// HybridResponse 混合检索响应。
type HybridResponse struct {
	Scope             string      `json:"scope"`
	IndexVersionID    string      `json:"indexVersionId"`
	EmbeddingModel    string      `json:"embeddingModel"`
	Dimension         int         `json:"dimension"`
	IndexKind         string      `json:"indexKind"`
	FingerprintStatus string      `json:"fingerprintStatus"`
	Query             string      `json:"query"`
	TopK              int         `json:"topK"`
	RRFK              int         `json:"rrfK"`
	FAISSTopN         int         `json:"faissTopN"`
	BM25TopN          int         `json:"bm25TopN"`
	CandidateCount    int         `json:"candidateCount"`
	Returned          int         `json:"returned"`
	RejectedCount     int         `json:"rejectedCount"`
	Hits              []HybridHit `json:"hits"`
}

// RerankCandidate 送往重排序的候选切片。
type RerankCandidate struct {
	ChunkID    string   `json:"chunkId"`
	Content    string   `json:"content"`
	RRFRank    int      `json:"rrfRank"`
	RRFScore   float64  `json:"rrfScore"`
	FaissRank  *int     `json:"faissRank"`
	FaissScore *float64 `json:"faissScore"`
	Bm25Rank   *int     `json:"bm25Rank"`
	Bm25Score  *float64 `json:"bm25Score"`
}

// RerankRequest 重排序请求体。
type RerankRequest struct {
	Query      string            `json:"query"`
	Candidates []RerankCandidate `json:"candidates"`
	TopK       int               `json:"topK"`
}

// RerankItem 重排序结果条目。
type RerankItem struct {
	ChunkID    string   `json:"chunkId"`
	Content    string   `json:"content"`
	RRFRank    int      `json:"rrfRank"`
	RRFScore   float64  `json:"rrfScore"`
	FaissRank  *int     `json:"faissRank"`
	FaissScore *float64 `json:"faissScore"`
	Bm25Rank   *int     `json:"bm25Rank"`
	Bm25Score  *float64 `json:"bm25Score"`
	RerankRank int      `json:"rerankRank"`
	// RerankScore Cross-Encoder 打分；分数越高越相关，与 RRF 分数不可比。
	RerankScore float64 `json:"rerankScore"`
}

// RerankResponse 重排序响应。
type RerankResponse struct {
	Items          []RerankItem `json:"items"`
	Model          string       `json:"model"`
	CandidateCount int          `json:"candidateCount"`
	ReturnedCount  int          `json:"returnedCount"`
	RerankMS       float64      `json:"rerankMs"`
	TruncatedCount int          `json:"truncatedCount"`
	ScoringMode    string       `json:"scoringMode"`
}

// StatusResponse 重排序模型状态。
type StatusResponse struct {
	Enabled     bool    `json:"enabled"`
	Model       string  `json:"model"`
	State       string  `json:"state"`
	Ready       bool    `json:"ready"`
	LoadSeconds float64 `json:"loadSeconds"`
	Device      string  `json:"device"`
	LastError   *string `json:"lastError"`
}

// Hybrid 调用 Sidecar 混合检索（FAISS + BM25 → RRF）。
// 响应形状校验：hits 数量不得超过请求的 topK，否则视为坏响应。
func (c *Client) Hybrid(ctx context.Context, query string, topK int) (*HybridResponse, error) {
	var out HybridResponse
	if err := c.do(ctx, http.MethodPost, pathHybrid, HybridRequest{Query: query, TopK: topK}, &out); err != nil {
		return nil, err
	}
	if len(out.Hits) > topK {
		return nil, fmt.Errorf("%w: hybrid hits 数量 %d 超过 topK %d", ErrBadResponse, len(out.Hits), topK)
	}
	return &out, nil
}

// Rerank 调用 Sidecar Cross-Encoder 重排序。
// 响应形状校验：returnedCount 必须等于 items 数量，且 items 数量不得超过请求的 topK。
func (c *Client) Rerank(ctx context.Context, req RerankRequest) (*RerankResponse, error) {
	var out RerankResponse
	if err := c.do(ctx, http.MethodPost, pathRerank, req, &out); err != nil {
		return nil, err
	}
	if out.ReturnedCount != len(out.Items) {
		return nil, fmt.Errorf("%w: returnedCount=%d 与 items 数量 %d 不一致", ErrBadResponse, out.ReturnedCount, len(out.Items))
	}
	if len(out.Items) > req.TopK {
		return nil, fmt.Errorf("%w: rerank items 数量 %d 超过 topK %d", ErrBadResponse, len(out.Items), req.TopK)
	}
	return &out, nil
}

// Status 查询重排序模型是否就绪；只读接口，不改变任何索引状态。
func (c *Client) Status(ctx context.Context) (*StatusResponse, error) {
	var out StatusResponse
	if err := c.do(ctx, http.MethodGet, pathStatus, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// do 统一处理认证头、请求体编码、响应体上限、非 2xx 业务错误与网络错误分类。
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("rag: 序列化请求体失败: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("rag: 构造请求失败: %v", err)
	}
	req.Header.Set("X-Internal-Token", c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return classifyTransportError(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return classifyTransportError(ctx, err)
	}
	if len(raw) > maxResponseBytes {
		return fmt.Errorf("%w: 响应体超过 %d 字节", ErrBadResponse, maxResponseBytes)
	}

	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		if out == nil {
			return nil
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("%w: 解析响应 JSON 失败: %v", ErrBadResponse, err)
		}
		return nil
	}

	apiErr := &APIError{StatusCode: resp.StatusCode}
	var payload struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &payload); err == nil {
		apiErr.Code = payload.Code
		apiErr.Message = payload.Message
	}
	if apiErr.Message == "" {
		apiErr.Message = http.StatusText(resp.StatusCode)
	}
	return apiErr
}

// classifyTransportError 把网络层错误归一为 ErrTimeout / ErrUnavailable。
// 顺序很重要：客户端超时在 url.Error 上同时表现为 Timeout()==true，必须先判超时。
func classifyTransportError(ctx context.Context, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%w: %v", ErrTimeout, err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("%w: %v", ErrTimeout, err)
	}
	if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
		return fmt.Errorf("%w: 请求已取消: %v", ErrUnavailable, err)
	}
	return fmt.Errorf("%w: %v", ErrUnavailable, err)
}
