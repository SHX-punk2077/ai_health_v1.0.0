package router

import (
	"github.com/gin-gonic/gin"

	"ai_health/internal/handler"
	"ai_health/internal/middleware"
)

// registerSport 运动模块：字典、个人配置与个人运动建议需登录，字典维护需额外权限位。
// 建议接口只操作 JWT 当前用户数据，不挂管理员权限位。
func registerSport(v1 *gin.RouterGroup, h *handler.SportHandler, auth gin.HandlerFunc) {
	g := v1.Group(prefixSport, auth)
	{
		g.GET("/types", h.ListTypes)
		g.GET("/infos", h.ListInfos)
		g.GET("/diseases", h.ListDiseases)
		g.GET("/config", h.GetConfig)
		g.PUT("/config", h.SaveConfig)
		g.POST("/recommendations", h.GenerateRecommendation)
		g.POST("/recommendation-drafts", h.GenerateRecommendation)
		g.GET("/recommendation-drafts/:id", h.GetRecommendationDraft)
		g.POST("/recommendation-drafts/:id/confirm", h.ConfirmRecommendationDraft)
		g.POST("/recommendation-drafts/:id/discard", h.DiscardRecommendationDraft)
		g.GET("/recommendations", h.ListRecommendations)
		g.GET("/recommendations/:id", h.GetRecommendation)
		g.POST("/infos", middleware.RequirePerm("sport:create"), h.CreateInfo)
		g.PUT("/infos/:id", middleware.RequirePerm("sport:update"), h.UpdateInfo)
	}
}
