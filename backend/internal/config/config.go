package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config 对应 configs/config.yaml，敏感项允许用 AIH_ 前缀的环境变量覆盖。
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

const (
	// DefaultAPIKeyEnv 是密钥环境变量的唯一推荐名（README / compose / 文档统一使用）。
	DefaultAPIKeyEnv = "AIH_AI_API_KEY"
	// LegacyAPIKeyEnv 仅为兼容旧部署保留；命中时会打印弃用告警，不得写入文档示例。
	LegacyAPIKeyEnv = "AIH_LLM_API_KEY"
	// apiKeySourceConfig 表示 key 来自配置文件（兼容旧部署的读取能力，启动时告警）。
	apiKeySourceConfig = "config"
)

// MaxRetriesLimit 是 ai.max_retries 的硬上限（D-P5：只允许 0~2）。
const MaxRetriesLimit = 2

// MaxGenerateOverhead 是超出 max_retries 的额外 Generate 次数：
// 首次调用 + JSON 降级各一次，因此 maxGenerate = MaxRetries + MaxGenerateOverhead。
const MaxGenerateOverhead = 2

// AIConfig 大模型接入配置。国内服务商全部提供 OpenAI 兼容的 /chat/completions 协议，
// 因此切换厂商只需要换 provider（决定 base_url 与 model 默认值）+ 填 api_key。
type AIConfig struct {
	// Enabled 是否对外提供 AI 问答能力。用指针区分「未配置」与「显式关闭」：
	// 未配置时默认启用，yaml 里写 enabled: false 才真正停用。
	Enabled *bool `mapstructure:"enabled"`
	// Provider 决定 base_url / model 的预置值（deepseek/qwen/glm/moonshot/openai/mock）。
	Provider string `mapstructure:"provider"`
	BaseURL  string `mapstructure:"base_url"`
	// APIKey 只允许来自环境变量注入，禁止写入配置文件与仓库。
	APIKey string `mapstructure:"api_key"`
	// APIKeyEnv 存放 API Key 的环境变量名；api_key 为空时按此变量名读取。
	APIKeyEnv string `mapstructure:"api_key_env"`
	// APIKeySource 记录 key 的来源（config / env:NAME / legacy:NAME），只用于启动日志，
	// 不保存 key 本身，也不允许从 yaml 注入。
	APIKeySource string        `mapstructure:"-"`
	Model        string        `mapstructure:"model"`
	Timeout      time.Duration `mapstructure:"timeout"`
	MaxTokens    int           `mapstructure:"max_tokens"`
	Temperature  float32       `mapstructure:"temperature"`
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
	// BudgetFormatVersion 是预算账本写入版本（1=v1 兼容，2=v2 含 userId/day）。
	// 必须与 epoch.writerVersion 相等，否则严格预算初始化拒绝启动（S-4）。
	BudgetFormatVersion int `mapstructure:"budget_format_version"`

	// apiKeyFromConfigFile 记录配置文件里是否写了非空 ai.api_key（与最终生效来源无关）。
	// 只用于启动告警：配置文件可能被提交到版本库，命中即提示改用环境变量。不保存 key 内容。
	apiKeyFromConfigFile bool
}

type aiPreset struct {
	BaseURL string
	Model   string
}

// aiPresets 国内主流大模型的 OpenAI 兼容端点与默认模型（openai 仅作备用）。
//
//	deepseek  DeepSeek 开放平台   platform.deepseek.com
//	qwen      阿里云百炼/通义千问  bailian.console.aliyun.com
//	glm       智谱 BigModel       open.bigmodel.cn
//	moonshot  月之暗面 Kimi       platform.moonshot.cn
var aiPresets = map[string]aiPreset{
	"deepseek": {BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-chat"},
	"qwen":     {BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", Model: "qwen-plus"},
	"glm":      {BaseURL: "https://open.bigmodel.cn/api/paas/v4", Model: "glm-4-flash"},
	"moonshot": {BaseURL: "https://api.moonshot.cn/v1", Model: "moonshot-v1-8k"},
	"openai":   {BaseURL: "https://api.openai.com/v1", Model: "gpt-4o-mini"},
	"mock":     {},
}

// EnabledValue 返回 AI 问答开关的生效值，未配置时默认启用。
func (a *AIConfig) EnabledValue() bool {
	if a.Enabled == nil {
		return true
	}
	return *a.Enabled
}

// resolveAPIKey 按「ai.api_key_env → 旧变量名 AIH_LLM_API_KEY」的顺序回填密钥。
// 只在 Load 末尾调用：yaml / AIH_AI_API_KEY 已经填过值时保留原值，并记录来源用于启动日志。
func (a *AIConfig) resolveAPIKey() {
	if a.APIKey != "" {
		if a.APIKeySource == "" {
			a.APIKeySource = apiKeySourceConfig
		}
		return
	}
	if a.APIKeyEnv != "" {
		if s := os.Getenv(a.APIKeyEnv); s != "" {
			a.APIKey = s
			a.APIKeySource = "env:" + a.APIKeyEnv
			return
		}
	}
	// 旧部署仍用 AIH_LLM_API_KEY：继续可用，但启动日志会提示迁移。
	if a.APIKeyEnv != LegacyAPIKeyEnv {
		if s := os.Getenv(LegacyAPIKeyEnv); s != "" {
			a.APIKey = s
			a.APIKeySource = "legacy:" + LegacyAPIKeyEnv
		}
	}
}

// DeprecatedAPIKeyEnv 返回命中的旧变量名；未命中返回空串，仅用于启动告警。
func (a *AIConfig) DeprecatedAPIKeyEnv() string {
	if name, ok := strings.CutPrefix(a.APIKeySource, "legacy:"); ok {
		return name
	}
	return ""
}

// KeyState 返回启动日志用的密钥状态描述，只输出是否配置，绝不输出密钥内容。
func (a *AIConfig) KeyState() string {
	if a.APIKey != "" {
		return "已配置"
	}
	return "未配置"
}

// APIKeyFromConfigFile 报告配置文件里是否写了非空 ai.api_key（与最终生效来源无关）。
// 只供启动告警使用：配置文件可能被提交到版本库，命中即提示改用环境变量；不返回 key 内容。
func (a *AIConfig) APIKeyFromConfigFile() bool {
	return a.apiKeyFromConfigFile
}

// CheckStartupKey 启动期密钥校验：AI 启用且 provider 不是 mock 时必须能拿到 key。
// allowNoKey 供无密钥环境显式豁免（AIH_AI_ALLOW_NO_KEY=1），避免离线开发被硬卡。
func (a *AIConfig) CheckStartupKey(allowNoKey bool) error {
	if !a.EnabledValue() || a.Provider == "mock" || a.APIKey != "" || allowNoKey {
		return nil
	}
	return fmt.Errorf("config: ai.provider=%q 需要 API Key，但环境变量 %s 未配置；确需无密钥启动请设 AIH_AI_ALLOW_NO_KEY=1", a.Provider, a.APIKeyEnv)
}

// 生产真实 Provider 唯一授权目标（白名单单源）。
// 冻结：provider/model/base_url 任一不一致都必须启动失败。
// 扩展必须修改代码、通过新的安全审查并重新授权，不允许经 env/配置/请求参数覆盖。
const (
	AuthorizedAIProvider = "deepseek"
	AuthorizedAIModel    = "deepseek-flash"
	AuthorizedAIBaseURL  = "https://api.deepseek.com"
)

// CheckAuthorizedTarget 校验生产真实 Provider 是否落在唯一授权三元组内。
// 豁免：AI 显式关闭；provider=mock（单元/集成测试与本地离线开发）。
// 错误文案只包含配置目标与允许值，不包含 API Key，也不读取环境变量。
func (a *AIConfig) CheckAuthorizedTarget() error {
	if a == nil || !a.EnabledValue() {
		return nil
	}
	if strings.EqualFold(strings.TrimSpace(a.Provider), "mock") {
		return nil
	}
	provider := strings.ToLower(strings.TrimSpace(a.Provider))
	model := strings.TrimSpace(a.Model)
	baseURL := strings.TrimRight(strings.TrimSpace(a.BaseURL), "/")
	if provider == AuthorizedAIProvider &&
		model == AuthorizedAIModel &&
		baseURL == AuthorizedAIBaseURL {
		return nil
	}
	return fmt.Errorf(
		"config: AI 生产目标未授权：provider=%q model=%q base_url=%q；只允许 provider=%s model=%s base_url=%s"+
			"（扩展须修改代码并通过新的安全审查）",
		provider, model, baseURL,
		AuthorizedAIProvider, AuthorizedAIModel, AuthorizedAIBaseURL,
	)
}

// ApplyDefaults 归一化 provider，并在 base_url / model 留空时按 provider 预置。
// 参数越界属于配置错误：启动期直接失败，避免带病运行。
func (a *AIConfig) ApplyDefaults() error {
	a.Provider = strings.ToLower(strings.TrimSpace(a.Provider))
	if a.Provider == "" {
		a.Provider = "deepseek"
	}
	preset, ok := aiPresets[a.Provider]
	if !ok {
		return fmt.Errorf("config: 不支持的 ai.provider=%q（可选 deepseek/qwen/glm/moonshot/openai/mock）", a.Provider)
	}
	if a.BaseURL == "" {
		a.BaseURL = preset.BaseURL
	}
	if a.Model == "" {
		a.Model = preset.Model
	}
	if a.APIKeyEnv == "" {
		a.APIKeyEnv = DefaultAPIKeyEnv
	}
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
	// budget_format_version 的 1 是安全默认（v1 兼容写），2 只能在 epoch 同步切换后启用。
	v.SetDefault("ai.budget_format_version", 1)
	// PHASE16-R1 证据相关性门控默认阈值（向量余弦）；语料/模型变化后需重新校准。
	v.SetDefault("rag.min_faiss_score", 0.55)

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config %s: %w", file, err)
	}

	cfg := &Config{}
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	// 在环境变量覆盖之前记录「配置文件里是否写了 key」：即使 env 最终胜出，
	// 配置文件本身仍可能被提交，需要启动告警（只报存在性，不打印内容）。
	yamlKeySet := cfg.AI.APIKey != ""

	override := func(env string, dst *string) {
		if s := os.Getenv(env); s != "" {
			*dst = s
		}
	}
	override("AIH_SERVER_MODE", &cfg.Server.Mode)
	override("AIH_REDIS_ADDR", &cfg.Redis.Addr)
	override("AIH_AI_BASE_URL", &cfg.AI.BaseURL)
	override("AIH_AI_PROVIDER", &cfg.AI.Provider)
	override("AIH_AI_MODEL", &cfg.AI.Model)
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

	// AI Key：显式 mock 模式下不读取任何 Key（含 _FILE），
	// 避免 Mock 部署被迫准备密钥文件；真实 Provider 才要求注入。
	explicitMockProvider := strings.EqualFold(strings.TrimSpace(os.Getenv("AIH_AI_PROVIDER")), "mock")
	if !explicitMockProvider {
		keyValue, keySource, err := resolveSecret(DefaultAPIKeyEnv)
		if err != nil {
			return nil, err
		}
		if keyValue != "" {
			cfg.AI.APIKey = keyValue
			if keySource == secretSourceFile {
				cfg.AI.APIKeySource = "file:" + DefaultAPIKeyEnv + SecretFileSuffix
			} else {
				cfg.AI.APIKeySource = "env:" + DefaultAPIKeyEnv
			}
		}
	}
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
	// 优先使用已注入的配置值，其次 api_key_env，最后兼容旧变量名。
	cfg.AI.resolveAPIKey()
	// P2-10-F8：普通部署通过 AIH_AI_PROVIDER=mock 显式锁定 Mock 时，配置层同时
	// 清空真实 Provider 物料，避免历史 YAML/env 残留让 Mock 运行态携带 model/
	// base_url/api_key。真实 Provider 必须显式提供非 mock 的 provider 才可进入
	// 既有授权三元组校验路径；本规则不改变授权三元组与预算协议。
	if explicitMockProvider {
		cfg.AI.BaseURL = ""
		cfg.AI.Model = ""
		cfg.AI.APIKey = ""
		cfg.AI.APIKeySource = ""
	}
	cfg.AI.apiKeyFromConfigFile = yamlKeySet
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
	// ai.api_key 故意不做启动硬校验：AI 模块默认不启用，缺 Key 时只应在调用大模型时报错。
	// 启动期由 main 打一条告警，避免本地/CI 因为没配第三方 Key 而完全起不来。
	if c.Server.Addr == "" {
		c.Server.Addr = ":8080"
	}
	return nil
}
