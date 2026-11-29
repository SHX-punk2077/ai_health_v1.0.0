package config

// S3-D-101 Gate 3-Pre-B-1 / P-03：验证真实加载链路
// Load → Validate → ApplyDefaults → CheckAuthorizedTarget。
// 全程离线：t.TempDir() 临时 YAML + 显式环境变量清理，不连接 DB/Redis、不发起网络请求、不读取真实 Key。

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	preB1JWTSecret = "s3d101-preb1-jwt-secret-0123456789abcdef"
	preB1MySQLDSN  = "aih_preb1:pw@tcp(127.0.0.1:1)/ai_health_preb1_test?timeout=1s"
)

// preB1EnvKeys 必须在用例前清空：viper.AutomaticEnv 走 os.LookupEnv，
// 空值变量仍算「存在」并把 YAML 值覆盖成空串，因此只能用 Unsetenv，不能用 Setenv("")。
var preB1EnvKeys = []string{
	"AIH_SERVER_MODE", "AIH_MYSQL_DSN", "AIH_REDIS_ADDR", "AIH_REDIS_PASSWORD",
	"AIH_JWT_SECRET", "AIH_AI_API_KEY", "AIH_LLM_API_KEY", "AIH_AI_ENABLED",
	"AIH_AI_PROVIDER", "AIH_AI_MODEL", "AIH_AI_BASE_URL", "AIH_INTERNAL_TOKEN",
	"AIH_RAG_BASE_URL", "AIH_RAG_INTERNAL_TOKEN", "AIH_RAG_RERANK_ENABLED",
}

// isolatePreB1Env 清空并登记恢复，保证用例之间与父进程环境互不污染。
func isolatePreB1Env(t *testing.T) {
	t.Helper()
	for _, key := range preB1EnvKeys {
		prev, existed := os.LookupEnv(key)
		if existed {
			t.Cleanup(func() { _ = os.Setenv(key, prev) })
		} else {
			t.Cleanup(func() { _ = os.Unsetenv(key) })
		}
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("清理环境变量 %s 失败: %v", key, err)
		}
	}
}

// preB1AISection 生成 ai 配置段；model/base_url 留空表示「交给 ApplyDefaults 补」。
func preB1AISection(provider, model, baseURL string) string {
	section := fmt.Sprintf("ai:\n  provider: %q\n", provider)
	if model != "" {
		section += fmt.Sprintf("  model: %q\n", model)
	}
	if baseURL != "" {
		section += fmt.Sprintf("  base_url: %q\n", baseURL)
	}
	return section
}

// writePreB1Config 写入满足 Validate 前置条件（jwt.secret ≥32 字节、mysql.dsn 非空）的临时 YAML。
func writePreB1Config(t *testing.T, aiSection string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := fmt.Sprintf(
		"server:\n  addr: %q\nmysql:\n  dsn: %q\njwt:\n  secret: %q\n%s",
		"127.0.0.1:0", preB1MySQLDSN, preB1JWTSecret, aiSection,
	)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("写临时配置失败: %v", err)
	}
	return path
}

// TestLoadThenCheckAuthorizedTarget 覆盖 P03-01 至 P03-09。
// wantLoadErr 非空表示预期在 Load 阶段（Validate/ApplyDefaults）失败，此时 Guard 不会被调用。
func TestLoadThenCheckAuthorizedTarget(t *testing.T) {
	legal := "https://api.deepseek.com"
	cases := []struct {
		id           string
		ai           string
		env          map[string]string
		wantLoadErr  string
		wantGuardErr string
		wantTriple   string
	}{
		{id: "P03-01 合法 DeepSeek 三元组",
			ai:         preB1AISection("deepseek", "deepseek-flash", legal),
			wantTriple: "deepseek|deepseek-flash|" + legal},
		{id: "P03-02 Base URL 带 /v1",
			ai:           preB1AISection("deepseek", "deepseek-flash", legal+"/v1"),
			wantTriple:   "deepseek|deepseek-flash|" + legal + "/v1",
			wantGuardErr: "AI 生产目标未授权"},
		{id: "P03-03 Model 为 deepseek-chat",
			ai:           preB1AISection("deepseek", "deepseek-chat", legal),
			wantGuardErr: "AI 生产目标未授权"},
		{id: "P03-04 未知 Provider",
			ai:          preB1AISection("ernie", "", ""),
			wantLoadErr: "不支持的 ai.provider"},
		{id: "P03-05 空三元组触发默认值",
			ai:           preB1AISection("", "", ""),
			wantTriple:   "deepseek|deepseek-chat|" + legal + "/v1",
			wantGuardErr: "AI 生产目标未授权"},
		{id: "P03-06 Provider 为 Mock",
			ai:         preB1AISection("mock", "", ""),
			wantTriple: "mock||"},
		{id: "P03-07 YAML 合法、env 覆盖为非法 Base URL",
			ai:           preB1AISection("deepseek", "deepseek-flash", legal),
			env:          map[string]string{"AIH_AI_BASE_URL": legal + "/v1"},
			wantTriple:   "deepseek|deepseek-flash|" + legal + "/v1",
			wantGuardErr: "AI 生产目标未授权"},
		{id: "P03-08 YAML 非法、env 覆盖为合法三元组",
			ai:         preB1AISection("deepseek", "deepseek-chat", legal+"/v1"),
			env:        map[string]string{"AIH_AI_MODEL": "deepseek-flash", "AIH_AI_BASE_URL": legal},
			wantTriple: "deepseek|deepseek-flash|" + legal},
		{id: "P03-09 AI 关闭 + 未知 Provider",
			ai:          preB1AISection("ernie", "", "") + "  enabled: false\n",
			wantLoadErr: "不支持的 ai.provider"},
	}

	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			isolatePreB1Env(t)
			for key, value := range tc.env {
				t.Setenv(key, value)
			}
			cfg, err := Load(writePreB1Config(t, tc.ai))
			if tc.wantLoadErr != "" {
				if err == nil {
					t.Fatalf("%s: 期望 Load 阶段失败（%s），实际通过", tc.id, tc.wantLoadErr)
				}
				if !strings.Contains(err.Error(), tc.wantLoadErr) {
					t.Fatalf("%s: Load 错误不含 %q: %v", tc.id, tc.wantLoadErr, err)
				}
				t.Logf("%s: 实际阶段=Load（Guard 未执行）错误=%v", tc.id, err)
				return
			}
			if err != nil {
				t.Fatalf("%s: 期望 Load 通过，实际失败: %v", tc.id, err)
			}
			gotTriple := cfg.AI.Provider + "|" + cfg.AI.Model + "|" + cfg.AI.BaseURL
			if tc.wantTriple != "" && gotTriple != tc.wantTriple {
				t.Fatalf("%s: Load 后三元组=%q，期望 %q", tc.id, gotTriple, tc.wantTriple)
			}
			guardErr := cfg.AI.CheckAuthorizedTarget()
			if tc.wantGuardErr != "" {
				if guardErr == nil {
					t.Fatalf("%s: 期望 Guard 拒绝，实际通过（三元组=%s）", tc.id, gotTriple)
				}
				if !strings.Contains(guardErr.Error(), tc.wantGuardErr) {
					t.Fatalf("%s: Guard 错误不含 %q: %v", tc.id, tc.wantGuardErr, guardErr)
				}
				t.Logf("%s: 实际阶段=Guard（三元组=%s）错误=%v", tc.id, gotTriple, guardErr)
				return
			}
			if guardErr != nil {
				t.Fatalf("%s: 期望 Guard 通过，实际拒绝: %v（三元组=%s）", tc.id, guardErr, gotTriple)
			}
			t.Logf("%s: Load 与 Guard 均通过（三元组=%s）", tc.id, gotTriple)
		})
	}
}
