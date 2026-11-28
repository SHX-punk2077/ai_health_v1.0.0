package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"ai_health/internal/dto/request"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/pkg/response"
)

// ListBuildChunks 分页拉取可构建公共索引的切片（内部）
// @Summary      列出索引构建切片
// @Tags         internal-knowledge
// @Param        X-Internal-Token header string true "内部访问令牌"
// @Param        scope query string false "索引范围，默认 public"
// @Param        afterId query int false "游标：上一页最后一个 chunk_id"
// @Param        limit query int false "页大小，默认 200，上限 500"
// @Success      200 {object} response.Body{data=response.KnowledgeChunkPage}
// @Router       /internal/v1/knowledge/index/chunks [get]
func (h *KnowledgeInternalHandler) ListBuildChunks(c *gin.Context) {
	afterID, ok := parseUintQuery(c, "afterId")
	if !ok {
		return
	}
	limit, ok := parseUintQuery(c, "limit")
	if !ok {
		return
	}
	page, err := h.indexSvc.ListBuildChunks(c.Request.Context(), c.Query("scope"), afterID, int(limit))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, page)
}

// CreateIndexVersion 创建 building 索引版本（内部）
// @Summary      创建索引版本
// @Tags         internal-knowledge
// @Param        X-Internal-Token header string true "内部访问令牌"
// @Param        body body request.KnowledgeIndexVersionCreateReq true "模型与维度"
// @Success      200 {object} response.Body{data=response.KnowledgeIndexVersionInfo}
// @Router       /internal/v1/knowledge/index/versions [post]
func (h *KnowledgeInternalHandler) CreateIndexVersion(c *gin.Context) {
	var req request.KnowledgeIndexVersionCreateReq
	if !bindJSON(c, &req) {
		return
	}
	info, err := h.indexSvc.CreateVersion(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, info)
}

// ActiveIndexVersion 查询当前 active 索引版本（内部）
// @Summary      查询 active 索引版本
// @Tags         internal-knowledge
// @Param        X-Internal-Token header string true "内部访问令牌"
// @Param        scope query string false "索引范围，默认 public"
// @Success      200 {object} response.Body{data=response.KnowledgeIndexVersionInfo}
// @Router       /internal/v1/knowledge/index/versions/active [get]
func (h *KnowledgeInternalHandler) ActiveIndexVersion(c *gin.Context) {
	info, err := h.indexSvc.GetActiveVersion(c.Request.Context(), c.Query("scope"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, info)
}

// UpdateIndexBuildResult 回写构建产物元数据（内部）
// @Summary      回写索引构建结果
// @Tags         internal-knowledge
// @Param        X-Internal-Token header string true "内部访问令牌"
// @Param        id path int true "索引版本 ID"
// @Param        body body request.KnowledgeIndexBuildResultReq true "产物信息"
// @Success      200 {object} response.Body{data=response.KnowledgeIndexVersionInfo}
// @Router       /internal/v1/knowledge/index/versions/{id}/build-result [post]
func (h *KnowledgeInternalHandler) UpdateIndexBuildResult(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	var req request.KnowledgeIndexBuildResultReq
	if !bindJSON(c, &req) {
		return
	}
	info, err := h.indexSvc.UpdateBuildResult(c.Request.Context(), id, req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, info)
}

// ActivateIndexVersion 激活索引版本（内部）
// @Summary      激活索引版本
// @Tags         internal-knowledge
// @Param        X-Internal-Token header string true "内部访问令牌"
// @Param        id path int true "索引版本 ID"
// @Success      200 {object} response.Body{data=response.KnowledgeIndexVersionInfo}
// @Router       /internal/v1/knowledge/index/versions/{id}/activate [post]
func (h *KnowledgeInternalHandler) ActivateIndexVersion(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	info, err := h.indexSvc.Activate(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, info)
}

// FailIndexVersion 标记索引版本构建失败（内部）
// @Summary      标记索引构建失败
// @Tags         internal-knowledge
// @Param        X-Internal-Token header string true "内部访问令牌"
// @Param        id path int true "索引版本 ID"
// @Success      200 {object} response.Body{data=response.KnowledgeIndexVersionInfo}
// @Router       /internal/v1/knowledge/index/versions/{id}/fail [post]
func (h *KnowledgeInternalHandler) FailIndexVersion(c *gin.Context) {
	id, ok := parseUintParam(c, "id")
	if !ok {
		return
	}
	info, err := h.indexSvc.Fail(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, info)
}

// ValidateChunks 校验检索候选切片是否仍然有效（内部）
// @Summary      校验检索候选切片
// @Tags         internal-knowledge
// @Param        X-Internal-Token header string true "内部访问令牌"
// @Param        body body request.KnowledgeChunkValidateReq true "候选切片"
// @Success      200 {object} response.Body{data=response.KnowledgeChunkValidation}
// @Router       /internal/v1/knowledge/index/chunks/validate [post]
func (h *KnowledgeInternalHandler) ValidateChunks(c *gin.Context) {
	var req request.KnowledgeChunkValidateReq
	if !bindJSON(c, &req) {
		return
	}
	result, err := h.indexSvc.ValidateChunks(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, result)
}

func parseUintParam(c *gin.Context, name string) (uint64, bool) {
	v, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || v == 0 {
		response.Fail(c, errcode.ErrInvalidParam.WithDetail("%s 必须是正整数", name))
		return 0, false
	}
	return v, true
}

func parseUintQuery(c *gin.Context, name string) (uint64, bool) {
	raw := c.Query(name)
	if raw == "" {
		return 0, true
	}
	v, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		response.Fail(c, errcode.ErrInvalidParam.WithDetail("%s 必须是非负整数", name))
		return 0, false
	}
	return v, true
}
