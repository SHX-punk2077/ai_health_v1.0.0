package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"ai_health/internal/dto/request"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/pkg/response"
	"ai_health/internal/service"
)

// retrievalService 检索服务的窄接口：handler 只依赖「一次检索」能力，
// 便于单测注入 fake，也避免 handler 层渗入重排序/降级细节。
type retrievalService interface {
	Retrieve(ctx context.Context, query string, topK int) (*service.RetrievalResult, error)
}

// KnowledgeRetrievalHandler 受控内部检索入口，调用方是 RAG Sidecar；不暴露给普通用户。
type KnowledgeRetrievalHandler struct {
	svc retrievalService
}

// NewKnowledgeRetrievalHandler 生产环境传 *service.KnowledgeRetrievalService。
func NewKnowledgeRetrievalHandler(svc retrievalService) *KnowledgeRetrievalHandler {
	return &KnowledgeRetrievalHandler{svc: svc}
}

// SearchRetrieval 执行一次公共知识检索（内部）
// @Summary      公共知识检索（混合检索 + Cross-Encoder 重排序 + 降级）
// @Tags         internal-knowledge
// @Param        X-Internal-Token header string true "内部访问令牌"
// @Param        body body request.KnowledgeRetrievalReq true "检索词与 topK"
// @Success      200 {object} response.Body{data=service.RetrievalResult}
// @Failure      400 {object} response.Body "参数错误"
// @Failure      401 {object} response.Body "内部令牌无效"
// @Failure      503 {object} response.Body "RAG 检索服务不可用"
// @Failure      504 {object} response.Body "RAG 检索服务超时"
// @Router       /internal/v1/knowledge/retrieval/search [post]
func (h *KnowledgeRetrievalHandler) SearchRetrieval(c *gin.Context) {
	var req request.KnowledgeRetrievalReq
	// 检索接口的入参错误统一用 HTTP 400（与 Sidecar 契约的 400 语义对齐），
	// 不再沿用「HTTP 200 + body.code」的普通业务接口约定。
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errcode.ErrInvalidParam.WithHTTPStatus(http.StatusBadRequest).WithDetail("请求体不合法: %v", err))
		return
	}
	if h.svc == nil {
		response.Fail(c, errcode.ErrNotImpl)
		return
	}
	result, err := h.svc.Retrieve(c.Request.Context(), req.Query, req.TopK)
	if err != nil {
		response.Fail(c, retrievalFailure(err))
		return
	}
	response.OK(c, result)
}

// retrievalFailure 把 service 错误规整成 HTTP 语义：参数错误 400，其余沿用 errcode 自带映射。
func retrievalFailure(err error) error {
	var e *errcode.Error
	if errors.As(err, &e) {
		if e.Code == errcode.ErrInvalidParam.Code && e.HTTPStatus == 0 {
			return e.WithHTTPStatus(http.StatusBadRequest)
		}
		return e
	}
	return err
}
