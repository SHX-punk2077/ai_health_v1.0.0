package main

import (
	"crypto/tls"
	"net"
	"net/http"
	"time"

	"ai_health/internal/ai/llm"
)

const (
	dialTimeout           = 10 * time.Second
	tlsHandshakeTimeout   = 10 * time.Second
	responseHeaderTimeout = 15 * time.Second
)

// newProbeHTTPClient 构造探针专用 HTTP Client。
//
// 设计要点（对应 docs/phase6-step5-s3b-preflight-review.md §6.5）：
//   - Proxy 显式为 nil：不读 HTTP_PROXY/HTTPS_PROXY，出网路径可预测；
//   - ForceAttemptHTTP2=false 且 TLSNextProto 为非 nil 空 map：不协商 HTTP/2，
//     避免 Go HTTP/2 传输层在 GOAWAY/REFUSED_STREAM 下自动重试并重放 body；
//   - CheckRedirect 返回 ErrUseLastResponse：3xx 不跟随，避免一次 Reserve 产生两次请求；
//   - DisableKeepAlives=true：每个调用一条新连接，减少连接复用带来的隐式行为；
//   - 连接、TLS 握手、响应头、整体请求四层超时都显式设置。
func newProbeHTTPClient(timeout time.Duration, tlsCfg *tls.Config) *http.Client {
	dialer := &net.Dialer{Timeout: dialTimeout, KeepAlive: -1}
	tr := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     false,
		TLSNextProto:          map[string]func(string, *tls.Conn) http.RoundTripper{},
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		ResponseHeaderTimeout: responseHeaderTimeout,
		ExpectContinueTimeout: time.Second,
		DisableKeepAlives:     true,
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// newProbeClient 通过现有 llm.Client 发起调用，不经过 AIService / Repository / RAG。
func newProbeClient(baseURL, apiKey, model, provider string, timeout time.Duration, tlsCfg *tls.Config) llm.Client {
	return llm.NewOpenAICompatible(llm.OpenAIOptions{
		BaseURL:    baseURL,
		APIKey:     apiKey,
		Model:      model,
		Provider:   provider,
		Timeout:    timeout,
		HTTPClient: newProbeHTTPClient(timeout, tlsCfg),
	})
}
