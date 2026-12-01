package bootstrap

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"ai_health/internal/ai/llm"
	"ai_health/internal/config"
	"ai_health/internal/handler"
	"ai_health/internal/pkg/cache"
	jwtmgr "ai_health/internal/pkg/jwt"
	"ai_health/internal/rag"
	"ai_health/internal/repository"
	"ai_health/internal/router"
	"ai_health/internal/service"
)

// App 聚合运行期依赖，main 只关心启动与关闭。
type App struct {
	Router *gin.Engine
}

// New 依赖装配入口：repo → service → handler → router，顺序不可颠倒。
func New(cfg *config.Config, db *gorm.DB, store *cache.Store) (*App, error) {
	tokens := jwtmgr.New(cfg.JWT.Secret, cfg.JWT.Issuer, cfg.JWT.AccessTTL, cfg.JWT.RefreshTTL)

	userRepo := repository.NewUserRepo(db)
	roleRepo := repository.NewRoleRepo(db)
	menuRepo := repository.NewMenuRepo(db)
	healthRepo := repository.NewHealthRepo(db)
	sportRepo := repository.NewSportRepo(db)
	aiRepo := repository.NewAIRepo(db)
	knowledgeRepo := repository.NewKnowledgeRepo(db)

	authSvc := service.NewAuthService(userRepo, roleRepo, menuRepo, store, tokens)
	userSvc := service.NewUserService(authSvc, userRepo, roleRepo, store)
	roleSvc := service.NewRoleService(roleRepo, menuRepo, userRepo, store)
	menuSvc := service.NewMenuService(menuRepo, roleRepo, userRepo, store)
	healthSvc := service.NewHealthService(healthRepo)
	sportRiskSvc := service.NewSportRiskService(sportRepo, healthRepo)
	sportSvc := service.NewSportService(sportRepo, store, sportRiskSvc)
	knowledgeImportSvc := service.NewKnowledgeImportService(knowledgeRepo)
	knowledgeIndexSvc := service.NewKnowledgeIndexService(knowledgeRepo)

	// RAG 检索链路：Sidecar 客户端同时充当混合检索器与重排序器；
	// 令牌优先用 rag.internal_token，未配置时沿用 internal.token（同一调用链）。
	ragToken := cfg.RAG.InternalToken
	if ragToken == "" {
		ragToken = cfg.Internal.Token
	}
	ragClient := rag.NewClient(cfg.RAG.BaseURL, ragToken, cfg.RAG.Timeout)
	retrievalSvc := service.NewKnowledgeRetrievalService(knowledgeRepo, ragClient, ragClient, service.RetrievalConfig{
		Enabled:       cfg.RAG.RerankEnabledValue(),
		MaxCandidates: cfg.RAG.RerankMaxCandidates,
		DefaultTopK:   cfg.RAG.RerankTopK,
		MaxTopK:       cfg.RAG.RerankMaxTopK,
		MaxQueryChars: cfg.RAG.MaxQueryChars,
		MinFaissScore: cfg.RAG.MinFaissScore,
	})

	// LLM 客户端在检索链路装配完成后构造：问答 Service 同时依赖检索器与 LLM。
	// Provider 工厂固定返回本地 Mock；不再套调用预算护栏。
	llmClient := llm.FromConfig(&cfg.AI)
	aiSvc := service.NewAIService(aiRepo, knowledgeRepo, retrievalSvc, llmClient, cfg)
	agentSvc := service.NewAIAgentService(aiSvc, healthSvc, sportSvc)

	h := handler.New(
		handler.NewAuthHandler(authSvc),
		handler.NewUserHandler(userSvc),
		handler.NewRoleHandler(roleSvc),
		handler.NewMenuHandler(menuSvc),
		handler.NewHealthHandler(healthSvc),
		handler.NewSportHandler(sportSvc),
		handler.NewAIHandler(aiSvc, agentSvc),
		handler.NewKnowledgeInternalHandler(knowledgeImportSvc, knowledgeIndexSvc),
	)
	h.KnowledgeRetrieval = handler.NewKnowledgeRetrievalHandler(retrievalSvc)

	return &App{Router: router.New(cfg, h, tokens, store, authSvc)}, nil
}
