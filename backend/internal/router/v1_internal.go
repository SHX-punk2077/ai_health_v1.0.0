package router

import (
	"github.com/gin-gonic/gin"

	"ai_health/internal/handler"
	"ai_health/internal/middleware"
)

// registerInternalKnowledge 受控内部知识接口，只允许持有内部令牌的 RAG Sidecar 调用。
// 不挂 JWT、不挂用户权限中间件，也不进入 /api/v1 对外命名空间。
func registerInternalKnowledge(r *gin.Engine, h *handler.KnowledgeInternalHandler, hRetrieval *handler.KnowledgeRetrievalHandler, token string) {
	if h != nil {
		g := r.Group(prefixInternalKnowledge, middleware.InternalAuth(token), middleware.BodyLimit(32<<20))
		{
			g.POST("/documents/import", h.ImportDocument)
			g.GET("/documents/status", h.DocumentStatus)

			// 索引构建与版本管理（Step 3A）：Sidecar 拉切片 → 建版本 → 回写产物 → 激活。
			g.GET("/index/chunks", h.ListBuildChunks)
			g.POST("/index/chunks/validate", h.ValidateChunks)
			g.POST("/index/versions", h.CreateIndexVersion)
			g.GET("/index/versions/active", h.ActiveIndexVersion)
			g.POST("/index/versions/:id/build-result", h.UpdateIndexBuildResult)
			g.POST("/index/versions/:id/activate", h.ActivateIndexVersion)
			g.POST("/index/versions/:id/fail", h.FailIndexVersion)
		}
	}
	// 检索接口（Step 3C）单独一组：请求体只有 query/topK，1MB 上限足够，
	// 没必要跟导入接口共用 32MB 的宽松限制。
	if hRetrieval != nil {
		rg := r.Group(prefixInternalKnowledge, middleware.InternalAuth(token), middleware.BodyLimit(1<<20))
		rg.POST("/retrieval/search", hRetrieval.SearchRetrieval)
	}
}
