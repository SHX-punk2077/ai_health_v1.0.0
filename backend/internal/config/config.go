package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config 对应 configs/config.yaml，敏感项允许用 AIH_ 前缀环境变量或 *_FILE 注入。
type Config struct {
	Server   ServerConfig   `mapstructure:"server"`
	MySQL    MySQLConfig    `mapstructure:"mysql"`
	Redis    RedisConfig    `mapstructure:"redis"`
	JWT      JWTConfig      `mapstructure:"jwt"`
	AI       AIConfig       `mapstructure:"ai"`
	Internal InternalConfig `mapstructure:"internal"`
	RAG      RAGConfig      `mapstructure:"rag"`
	CORS     CORSConfig     `mapstructure:"cors"`
	Log      LogConfig      `mapstructure:"log"`
}

type ServerConfig struct {
	Addr            string        `mapstructure:"addr"`
	Mode            string        `mapstructure:"mode"`
	ReadTimeout     time.Duration `mapstructure:"read_timeout"`
	WriteTimeout    time.Duration `mapstructure:"write_timeout"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
}

type MySQLConfig struct {
	DSN           string        `mapstructure:"dsn"`
	MaxOpen       int           `mapstructure:"max_open"`
	MaxIdle       int           `mapstructure:"max_idle"`
	SlowThreshold time.Duration `mapstructure:"slow_threshold"`
}

type RedisConfig struct {
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
	PoolSize int    `mapstructure:"pool_size"`
}

type JWTConfig struct {
	Secret     string        `mapstructure:"secret"`
	Issuer     string        `mapstructure:"issuer"`
	AccessTTL  time.Duration `mapstructure:"access_ttl"`
	RefreshTTL time.Duration `mapstructure:"refresh_ttl"`
}

// MaxRetriesLimit 是 ai.max_retries 的硬上限（D-P5：只允许 0~2）。
const MaxRetriesLimit = 2

// MaxGenerateOverhead 是超出 max_retries 的额外 Generate 次数：
// 首次调用 + JSON 降级各一次，因此 maxGenerate = MaxRetries + MaxGenerateOverhead。
const MaxGenerateOverhead = 2

// AIConfig 保留问安离线问答运行参数；Provider 固定 Mock，不配置远程服务或密钥。
type AIConfig struct {
	// Enabled 是否对外提供 AI 问答能力。用指针区分「未配置」与「显式关闭」：
	// 未配置时默认启用，yaml 里写 enabled: false 才真正停用。
	Enabled *bool `mapstructure:"enabled"`
	// Provider 固定为 mock，保留供调用计数兼容层使用。
	Provider    string        `mapstructure:"provider"`
	Timeout     time.Duration `mapstructure:"timeout"`
	MaxTokens   int           `mapstructure:"max_tokens"`
	Temperature float32       `mapstructure:"temperature"`
	// HistoryLimit 允许带上的历史消息条数上限（Step 4 只用于多轮上下文预留）。
	HistoryLimit int `mapstructure:"history_limit"`

	// MaxMessageChars 单条提问的字符上限（按 rune 计）。
	MaxMessageChars int `mapstructure:"max_message_chars"`
	// RetrievalTopK 送入 Prompt 的知识片段条数上限。
	RetrievalTopK int `mapstructure:"retrieval_top_k"`
	// MaxContextChars 知识上下文总字符预算。
	MaxContextChars int `mapstructure:"max_context_chars"`
	// MaxChunkChars 单个知识片段的字符上限。
	MaxChunkChars int `mapstructure:"max_chunk_chars"`
	// MaxRetries 结构化输出解析失败后的重试次数（不含首次），上限 2。
	MaxRetries int `mapstructure:"max_retries"`
}

// EnabledValue 返回 AI 问答开关的生效值，未配置时默认启用。
func (a *AIConfig) EnabledValue() bool {
	if a.Enabled == nil {
		return true
	}
	return *a.Enabled
}

// ApplyDefaults 固定本地 Mock Provider，并校验问答运行参数。
// 参数越界属于配置错误：启动期直接失败，避免带病运行。
func (a *AIConfig) ApplyDefaults() error {
	a.Provider = "mock"
	if a.Timeout <= 0 {
		a.Timeout = 30 * time.Second
	}
	if a.Timeout > 120*time.Second {
		return fmt.Errorf("config: ai.timeout 不能超过 120s，当前 %s", a.Timeout)
	}
	if a.MaxTokens <= 0 {
		a.MaxTokens = 1200
	}
	if a.MaxTokens < 64 || a.MaxTokens > 8000 {
		return fmt.Errorf("config: ai.max_tokens 必须在 64~8000 之间，当前 %d", a.MaxTokens)
	}
	// temperature=0 是合法值（确定性输出），无法用零值判断「是否配置」；
	// 未显式配置时的默认值由 Load 的 viper.SetDefault("ai.temperature", 0.3) 提供。
	if a.Temperature < 0 || a.Temperature > 2 {
		return fmt.Errorf("config: ai.temperature 必须在 0~2 之间，当前 %v", a.Temperature)
	}
	if a.HistoryLimit < 0 {
		return fmt.Errorf("config: ai.history_limit 不能为负数")
	}
	if a.HistoryLimit == 0 {
		a.HistoryLimit = 10
	}
	if a.MaxMessageChars <= 0 {
		a.MaxMessageChars = 1000
	}
	if a.MaxMessageChars > 8000 {
		return fmt.Errorf("config: ai.max_message_chars 不能超过 8000，当前 %d", a.MaxMessageChars)
	}
	if a.RetrievalTopK <= 0 {
		a.RetrievalTopK = 5
	}
	if a.RetrievalTopK > 10 {
		return fmt.Errorf("config: ai.retrieval_top_k 不能超过 10，当前 %d", a.RetrievalTopK)
	}
	if a.MaxChunkChars <= 0 {
		a.MaxChunkChars = 800
	}
	if a.MaxContextChars <= 0 {
		a.MaxContextChars = 4000
	}
	if a.MaxContextChars < a.MaxChunkChars {
		// 总预算小于单片段上限时以总预算为准，避免单个片段吃掉全部上下文。
		a.MaxChunkChars = a.MaxContextChars
	}
	if a.MaxRetries < 0 || a.MaxRetries > MaxRetriesLimit {
		return fmt.Errorf("ai.max_retries 必须在 0~%d 之间，实际 %d", MaxRetriesLimit, a.MaxRetries)
	}
	return nil
}

// InternalConfig 受控内部接口（RAG Sidecar → Go）的共享令牌。
// 留空时内部接口 fail-closed，开发/生产必须通过 AIH_INTERNAL_TOKEN 注入。
type InternalConfig struct {
	Token string `mapstructure:"token"`
}

// RAGConfig Python RAG Sidecar（检索 + Cross-Encoder 重排序）的接入配置。
// Sidecar 是独立进程，Go 侧只通过内部 HTTP 接口访问；任何不可用都必须能降级到 RRF，
// 因此这里不把 Sidecar 当成启动硬依赖（base_url/timeout 有默认值即可启动）。
type RAGConfig struct {
	BaseURL       string        `mapstructure:"base_url"`
	InternalToken string        `mapstructure:"internal_token"`
	Timeout       time.Duration `mapstructure:"timeout"`
	// RerankEnabled 用指针区分「未配置」与「显式 false」：
	// 零值 false 不能被当成「用户关闭了重排序」，否则 yaml 漏写该键就会静默退化。
	RerankEnabled       *bool `mapstructure:"rerank_enabled"`
	RerankMaxCandidates int   `mapstructure:"rerank_max_candidates"`
	RerankTopK          int   `mapstructure:"rerank_top_k"`
	RerankMaxTopK       int   `mapstructure:"rerank_max_top_k"`
	MaxQueryChars       int   `mapstructure:"max_query_chars"`
	// MinFaissScore 是证据相关性门控阈值（向量余弦相似度，PHASE16-R1）。
	// 默认 0.55：在本项目 4 篇真实知识文档/12 切片上实测，相关问题 Top-1 ≥0.61、
	// 域外问题 ≤0.41；语料或 embedding 模型变化后必须重新校准。
	// 0 表示关闭门控（仅排障）；配置范围 [0,1]。
	MinFaissScore float64 `mapstructure:"min_faiss_score"`
}

// RerankEnabledValue 返回重排序开关的生效值。
// Step 4 起默认关闭：Cross-Encoder 在 CPU 上约 1.1s/请求（Step 3C 实测），
// 默认走 FAISS+BM25+RRF 已能满足问答召回，重排序保留为可选实验能力。
func (r *RAGConfig) RerankEnabledValue() bool {
	if r.RerankEnabled == nil {
		return false
	}
	return *r.RerankEnabled
}

// ApplyDefaults 补齐 RAG 段默认值；取值越界属于配置错误，直接返回 error。
func (r *RAGConfig) ApplyDefaults() error {
	if r.BaseURL == "" {
		r.BaseURL = "http://127.0.0.1:18082"
	}
	if r.Timeout <= 0 {
		r.Timeout = 10 * time.Second
	}
	if r.RerankEnabled == nil {
		enabled := false
		r.RerankEnabled = &enabled
	}
	if r.RerankMaxTopK == 0 {
		r.RerankMaxTopK = 10
	}
	if r.RerankMaxTopK < 1 || r.RerankMaxTopK > 50 {
		return fmt.Errorf("config: rag.rerank_max_top_k 必须在 1~50 之间，当前 %d", r.RerankMaxTopK)
	}
	if r.RerankTopK == 0 {
		r.RerankTopK = 5
	}
	if r.RerankTopK < 1 || r.RerankTopK > r.RerankMaxTopK {
		return fmt.Errorf("config: rag.rerank_top_k 必须在 1~%d 之间，当前 %d", r.RerankMaxTopK, r.RerankTopK)
	}
	if r.RerankMaxCandidates == 0 {
		r.RerankMaxCandidates = 20
	}
	if r.RerankMaxCandidates < 1 || r.RerankMaxCandidates > 50 {
		return fmt.Errorf("config: rag.rerank_max_candidates 必须在 1~50 之间，当前 %d", r.RerankMaxCandidates)
	}
	if r.MinFaissScore < 0 {
		return fmt.Errorf("config: rag.min_faiss_score 必须 >= 0，当前 %v", r.MinFaissScore)
	}
	if r.MinFaissScore > 1 {
		return fmt.Errorf("config: rag.min_faiss_score 必须 <= 1，当前 %v", r.MinFaissScore)
	}
	if r.MaxQueryChars == 0 {
		r.MaxQueryChars = 500
	}
	if r.MaxQueryChars < 1 {
		return fmt.Errorf("config: rag.max_query_chars 必须大于 0")
	}
	return nil
}

type CORSConfig struct {
	AllowOrigins []string `mapstructure:"allow_origins"`
}

type LogConfig struct {
	Level  string `mapstructure:"level"`
	Format string `mapstructure:"format"`
}

// Load 读取 YAML，并用 AIH_* 环境变量覆盖敏感项。
func Load(file string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(file)
	v.SetEnvPrefix("AIH")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	// temperature / max_retries 的 0 都是合法值（0=确定性输出、0=不重试），
	// 无法在 ApplyDefaults 里用零值补齐，因此默认值放在读取层。
	v.SetDefault("ai.temperature", 0.3)
	v.SetDefault("ai.max_retries", 1)
	// PHASE16-R1 证据相关性门控默认阈值（向量余弦）；语料/模型变化后需重新校准。
	v.SetDefault("rag.min_faiss_score", 0.55)

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config %s: %w", file, err)
	}

	cfg := &Config{}
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	override := func(env string, dst *string) {
		if s := os.Getenv(env); s != "" {
			*dst = s
		}
	}
	override("AIH_SERVER_MODE", &cfg.Server.Mode)
	override("AIH_REDIS_ADDR", &cfg.Redis.Addr)
	override("AIH_RAG_BASE_URL", &cfg.RAG.BaseURL)

	// P2-10-R6-D：敏感项统一支持 NAME 与 NAME_FILE 两种来源。
	// _FILE 优先且 fail-closed；两者同时设置直接报错，禁止静默回退造成误配置。
	// 解析失败（文件缺失/为空/冲突）一律拒绝启动，错误文案不含密钥内容。
	for _, sec := range []struct {
		env string
		dst *string
	}{
		{"AIH_MYSQL_DSN", &cfg.MySQL.DSN},
		{"AIH_REDIS_PASSWORD", &cfg.Redis.Password},
		{"AIH_JWT_SECRET", &cfg.JWT.Secret},
		{"AIH_INTERNAL_TOKEN", &cfg.Internal.Token},
		{"AIH_RAG_INTERNAL_TOKEN", &cfg.RAG.InternalToken},
	} {
		value, _, err := resolveSecret(sec.env)
		if err != nil {
			return nil, err
		}
		if value != "" {
			*sec.dst = value
		}
	}

	// 远程 Provider 已移除：配置和宿主机环境都不能切换模型客户端。
	cfg.AI.Provider = "mock"
	if s := os.Getenv("AIH_RAG_MIN_FAISS_SCORE"); s != "" {
		score, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, fmt.Errorf("config: AIH_RAG_MIN_FAISS_SCORE=%q 不是合法数字", s)
		}
		cfg.RAG.MinFaissScore = score
	}
	if s := os.Getenv("AIH_RAG_RERANK_ENABLED"); s != "" {
		enabled, err := strconv.ParseBool(s)
		if err != nil {
			return nil, fmt.Errorf("config: AIH_RAG_RERANK_ENABLED=%q 不是合法布尔值", s)
		}
		cfg.RAG.RerankEnabled = &enabled
	}
	if s := os.Getenv("AIH_AI_ENABLED"); s != "" {
		enabled, err := strconv.ParseBool(s)
		if err != nil {
			return nil, fmt.Errorf("config: AIH_AI_ENABLED=%q 不是合法布尔值", s)
		}
		cfg.AI.Enabled = &enabled
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Validate 负责启动期兜底：敏感配置缺失直接失败，避免带病上线。
func (c *Config) Validate() error {
	if len(c.JWT.Secret) < 32 {
		return fmt.Errorf("config: jwt.secret 必须至少 32 字节（用 AIH_JWT_SECRET 或 AIH_JWT_SECRET_FILE 注入）")
	}
	if c.MySQL.DSN == "" {
		return fmt.Errorf("config: mysql.dsn 不能为空")
	}
	if err := c.AI.ApplyDefaults(); err != nil {
		return err
	}
	if err := c.RAG.ApplyDefaults(); err != nil {
		return err
	}
	// RAG 内部令牌留空时沿用 internal.token：两者是同一 Sidecar 调用链，
	// 没配 rag.internal_token 不应该导致检索接口整体 401。
	if c.RAG.InternalToken == "" {
		c.RAG.InternalToken = c.Internal.Token
	}
	if c.Server.Addr == "" {
		c.Server.Addr = ":8080"
	}
	return nil
}
