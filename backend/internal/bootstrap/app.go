package bootstrap

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"ai_health/internal/ai/callcounter"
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
// 第二个返回值只用于「生产调用计数器无法打开」这类 fail-closed 启动失败。
func New(cfg *config.Config, db *gorm.DB, store *cache.Store) (*App, error) {
	return newWithCallCounterOpener(cfg, db, store, openCallCounter)
}

// newWithCallCounterOpener 保持生产路径固定，并允许 Bootstrap 接线测试注入隔离的严格预算夹具。
func newWithCallCounterOpener(
	cfg *config.Config,
	db *gorm.DB,
	store *cache.Store,
	openCounter func(*config.Config) (*callcounter.Counter, error),
) (*App, error) {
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
	// 生产 Provider 必须套上 GuardedClient：Reserve 成功才允许真实请求，
	// 且 initial/json_fallback/repair/retry 每次 Generate 都独立预登记。
	llmClient := llm.FromConfig(&cfg.AI)
	counter, err := openCounter(cfg)
	if err != nil {
		return nil, err
	}
	if counter != nil {
		guarded, gerr := llm.NewGuardedClient(llmClient, counter, cfg.AI.Provider)
		if gerr != nil {
			return nil, fmt.Errorf("初始化 LLM 调用守卫失败（fail-closed）: %w", gerr)
		}
		llmClient = guarded
	}
	onlineQuotaSvc := service.NewOnlineQuotaService(userRepo)
	aiSvc := service.NewAIService(aiRepo, knowledgeRepo, retrievalSvc, llmClient, cfg)
	aiSvc.SetOnlineQuota(onlineQuotaSvc)
	agentSvc := service.NewAIAgentService(aiSvc, healthSvc, sportSvc)
	agentSvc.SetOnlineQuota(onlineQuotaSvc)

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

// openCallCounter 为生产 Provider 打开严格预算计数器（F001-2-F）。
//
// 规则：
//   - AI 关闭时不启用；
//   - provider=mock 且未显式配置 AIH_AI_CALLCOUNTER_PATH 时不启用
//     （保持离线/演示能力，不写计数器文件）；
//   - provider=mock 但显式配置了账本路径时，视为接入真实预算卷（P2-10-F6），
//     必须经 callcounter.OpenBudget 严格初始化，失败即拒绝启动（fail-closed）；
//   - 其他情况必须经 callcounter.OpenBudget 成功初始化，失败即拒绝启动（fail-closed）；
//   - 生产不再使用 legacy Open，也不存在通过环境变量回到 legacy 的开关；
//   - 账本路径仍可用 AIH_AI_CALLCOUNTER_PATH 指定（仅位置，不含额度）；
//   - AIH_AI_CALLCOUNTER_LIMIT 已停用：出现即拒绝启动（D-B3）；
//   - epoch 路径固定为 callcounter.ProductionEpochPath，不接受任何覆盖。
func openCallCounter(cfg *config.Config) (*callcounter.Counter, error) {
	return openCallCounterAt(cfg, callcounter.ProductionEpochPath)
}

// openCallCounterAt 与 openCallCounter 等价，但允许测试注入 epoch 路径。
// 生产入口只传固定常量，因此运行期不存在可配置的 epoch 路径。
func openCallCounterAt(cfg *config.Config, epochPath string) (*callcounter.Counter, error) {
	if cfg == nil || !cfg.AI.EnabledValue() {
		return nil, nil
	}
	path := strings.TrimSpace(os.Getenv("AIH_AI_CALLCOUNTER_PATH"))
	// Mock 默认不启用预算（离线开发/演示不写文件）；只有显式给出账本路径时
	// 才按真实预算卷接入严格预算，并在 Epoch/账本/anchor 非法时 fail-closed。
	if strings.EqualFold(strings.TrimSpace(cfg.AI.Provider), "mock") && path == "" {
		return nil, nil
	}
	if raw := strings.TrimSpace(os.Getenv("AIH_AI_CALLCOUNTER_LIMIT")); raw != "" {
		return nil, fmt.Errorf("AIH_AI_CALLCOUNTER_LIMIT 已停用（L3/L4 额度固定为 200，不允许环境变量覆盖），当前为 %q", raw)
	}
	if path == "" {
		path = filepath.Join("data", "llm-callcounter.jsonl")
	}
	counter, err := callcounter.OpenBudget(callcounter.BudgetConfig{
		Path:             path,
		EpochPath:        epochPath,
		UserDailyLimit:   callcounter.DefaultUserDailyLimit,
		SystemDailyLimit: callcounter.DefaultSystemDailyLimit,
		LifetimeLimit:    callcounter.DefaultLifetimeLimit,
		Location:         callcounter.BudgetLocation(),
		WriterVersion:    cfg.AI.BudgetFormatVersion,
	})
	if err != nil {
		return nil, fmt.Errorf("严格预算初始化失败（fail-closed）: %w", err)
	}
	return counter, nil
}
