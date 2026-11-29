package handler

import (
	"github.com/gin-gonic/gin"

	"ai_health/internal/dto/request"
	dtoresponse "ai_health/internal/dto/response"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/pkg/response"
	"ai_health/internal/service"
)

// SportHandler 运动字典、用户运动配置与运动建议。
//
// 建议生成只返回规则引擎结果，不做医学诊断；管理端字典写接口仍未实现。
type SportHandler struct {
	svc *service.SportService
}

func NewSportHandler(svc *service.SportService) *SportHandler {
	return &SportHandler{svc: svc}
}

// ListTypes 运动类型字典
func (h *SportHandler) ListTypes(c *gin.Context) {
	list, err := h.svc.ListTypes(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, list)
}

// ListInfos 运动建议列表
func (h *SportHandler) ListInfos(c *gin.Context) {
	var q request.SportQuery
	if !bindQuery(c, &q) {
		return
	}
	q.Normalize()

	list, total, err := h.svc.ListInfos(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, q.Page, q.PageSize)
}

// ListDiseases 疾病运动禁忌
func (h *SportHandler) ListDiseases(c *gin.Context) {
	var q request.DiseaseQuery
	if !bindQuery(c, &q) {
		return
	}
	q.Normalize()

	list, total, err := h.svc.ListDiseases(c.Request.Context(), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, q.Page, q.PageSize)
}

// GetConfig 读取当前用户运动配置；未配置时 data 为 null。
func (h *SportHandler) GetConfig(c *gin.Context) {
	cfg, err := h.svc.GetConfig(c.Request.Context(), currentUID(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dtoresponse.NewSportConfig(cfg))
}

// SaveConfig 创建或整体更新当前用户运动配置。
func (h *SportHandler) SaveConfig(c *gin.Context) {
	var req request.SportConfigReq
	if !bindJSON(c, &req) {
		return
	}
	if field := req.ProtectedField(); field != "" {
		response.Fail(c, errcode.ErrInvalidParam.WithMsg("不允许修改字段: "+field))
		return
	}

	cfg, err := h.svc.SaveConfig(c.Request.Context(), currentUID(c), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dtoresponse.NewSportConfig(cfg))
}

// GenerateRecommendation 生成并保存当前用户的运动建议。
func (h *SportHandler) GenerateRecommendation(c *gin.Context) {
	var req request.SportRecommendationCreateReq
	if !bindJSON(c, &req) {
		return
	}
	if field := req.ProtectedField(); field != "" {
		response.Fail(c, errcode.ErrInvalidParam.WithMsg("不允许修改字段: "+field))
		return
	}

	out, err := h.svc.GenerateRecommendation(c.Request.Context(), currentUID(c), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, out)
}

func (h *SportHandler) GetRecommendationDraft(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	out, err := h.svc.GetRecommendationDraft(c.Request.Context(), currentUID(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, out)
}
func (h *SportHandler) ConfirmRecommendationDraft(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	out, err := h.svc.ConfirmRecommendationDraft(c.Request.Context(), currentUID(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, out)
}
func (h *SportHandler) DiscardRecommendationDraft(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	out, err := h.svc.DiscardRecommendationDraft(c.Request.Context(), currentUID(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, out)
}

// ListRecommendations 当前用户运动建议历史（摘要，不含健康快照）。
func (h *SportHandler) ListRecommendations(c *gin.Context) {
	var q request.SportRecommendationQuery
	if !bindQuery(c, &q) {
		return
	}
	q.Normalize()

	list, total, err := h.svc.ListRecommendations(c.Request.Context(), currentUID(c), q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, q.Page, q.PageSize)
}

// GetRecommendation 当前用户单条运动建议详情。
func (h *SportHandler) GetRecommendation(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	out, err := h.svc.GetRecommendation(c.Request.Context(), currentUID(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, out)
}

// CreateInfo 新增运动建议
func (h *SportHandler) CreateInfo(c *gin.Context) {
	response.Fail(c, errcode.ErrNotImpl)
}

// UpdateInfo 更新运动建议
func (h *SportHandler) UpdateInfo(c *gin.Context) {
	response.Fail(c, errcode.ErrNotImpl)
}
