package service

import (
	"strings"
	"testing"

	"ai_health/internal/ai/prompt"
)

func TestOfflineExerciseAnswerFiltersConflictingPercentages(t *testing.T) {
	s := &AIService{}
	chunks := []prompt.Chunk{{
		ChunkID: 1, DocumentID: 2, DocumentKey: "public-exercise-heart-rate", ChunkIndex: 0,
		Title: "运动强度与心率", SourceName: "全民健身指南",
		Content: "中等强度为最大心率的50%-70%。运动前应做好热身。出现胸闷应立即停止运动并就医。",
	}}
	answer, citations := s.composeOfflineAnswer("运动强度怎么判断", chunks, safetyAssessment{})
	if strings.Contains(answer, "50%") || strings.Contains(answer, "70%") {
		t.Fatalf("离线运动答案不得输出冲突百分比: %s", answer)
	}
	if !strings.Contains(answer, "口径存在差异") {
		t.Fatalf("缺少冲突提示: %s", answer)
	}
	if len(citations) != 1 {
		t.Fatalf("citations = %d", len(citations))
	}
	if strings.Contains(citations[0].Snippet, "50%") {
		t.Fatalf("引用摘要不得包含冲突百分比: %s", citations[0].Snippet)
	}
}

func TestOfflineTopicSelection(t *testing.T) {
	cases := map[string]offlineTopic{
		"高血压患者饮食注意什么": offlineTopicHypertension,
		"空腹血糖多少正常":    offlineTopicGlucose,
		"低密度脂蛋白偏高":    offlineTopicLipid,
		"运动时心率多少合适":   offlineTopicExercise,
		"健康生活方式有哪些":   offlineTopicGeneral,
	}
	for q, want := range cases {
		if got := offlineTopicOf(q); got != want {
			t.Errorf("offlineTopicOf(%q) = %q, want %q", q, got, want)
		}
	}
}
