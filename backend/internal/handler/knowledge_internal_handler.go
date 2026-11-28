package handler

import (
	"github.com/gin-gonic/gin"

	"ai_health/internal/dto/request"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/pkg/response"
	"ai_health/internal/service"
)

// KnowledgeInternalHandler 只注册在受控内部路由组，调用方是 RAG Sidecar。
// 它不读取 JWT、不暴露普通用户，身份由 X-Internal-Token 中间件保证。
type KnowledgeInternalHandler struct {
	svc      *service.KnowledgeImportService
	indexSvc *service.KnowledgeIndexService
}

func NewKnowledgeInternalHandler(svc *service.KnowledgeImportService, indexSvc *service.KnowledgeIndexService) *KnowledgeInternalHandler {
	return &KnowledgeInternalHandler{svc: svc, indexSvc: indexSvc}
}

// ImportDocument 导入/更新公共知识文档（内部）
// @Summary      导入公共知识文档
// @Tags         internal-knowledge
// @Param        X-Internal-Token header string true "内部访问令牌"
// @Param        body body request.KnowledgeImportReq true "文档元数据与切片"
// @Success      200 {object} response.Body{data=response.KnowledgeImportResult}
// @Router       /internal/v1/knowledge/documents/import [post]
func (h *KnowledgeInternalHandler) ImportDocument(c *gin.Context) {
	var req request.KnowledgeImportReq
	if !bindJSON(c, &req) {
		return
	}
	result, err := h.svc.ImportPublicDocument(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

// DocumentStatus 查询公共知识文档当前版本（内部）
// @Summary      查询公共知识文档状态
// @Tags         internal-knowledge
// @Param        X-Internal-Token header string true "内部访问令牌"
// @Param        doc_key query string true "文档业务键"
// @Success      200 {object} response.Body{data=response.KnowledgeDocumentStatus}
// @Router       /internal/v1/knowledge/documents/status [get]
func (h *KnowledgeInternalHandler) DocumentStatus(c *gin.Context) {
	docKey := c.Query("doc_key")
	if docKey == "" {
		response.Fail(c, errcode.ErrInvalidParam.WithDetail("缺少 doc_key"))
		return
	}
	status, err := h.svc.GetPublicDocumentStatus(c.Request.Context(), docKey)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, status)
}
