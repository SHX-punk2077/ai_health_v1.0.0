package llm

import "ai_health/internal/config"

// FromConfig 固定返回本地 Mock。产品问答由 OfflineChat 使用本地 RAG 与模板生成；
// 此处不再按配置选择远程模型 Provider。
func FromConfig(cfg *config.AIConfig) Client {
	return NewMock()
}
