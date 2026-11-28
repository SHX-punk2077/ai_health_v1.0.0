package service

import (
	"context"
	"testing"
)

// 步骤 2 当前没有产生 medium 的规则。本测试直接验证：一旦分析结果为 medium，
// 建议层必须走保守分支——空计划、明确说明、绝不编造阈值或普通运动安排。
func TestSportAdviceBuildContentMediumNoPlan(t *testing.T) {
	svc := &SportService{}
	plan, summary, warnings, err := svc.buildAdviceContent(context.Background(), &SportAnalysis{RiskLevel: SportRiskMedium})
	if err != nil {
		t.Fatalf("medium 不应返回错误: %v", err)
	}
	if len(plan) != 0 {
		t.Fatalf("medium 不得生成普通计划: %+v", plan)
	}
	if summary == "" {
		t.Fatalf("medium 必须返回风险说明")
	}
	found := false
	for _, w := range warnings {
		if w.Code == "risk_medium" {
			found = true
		}
	}
	if !found {
		t.Fatalf("medium 缺少风险提示: %+v", warnings)
	}
}

func TestSportAdviceRiskLevelCodeRoundTrip(t *testing.T) {
	for _, level := range []SportRiskLevel{SportRiskUnknown, SportRiskLow, SportRiskMedium, SportRiskHigh} {
		if got := riskLevelFromCode(riskLevelCode(level)); got != level {
			t.Fatalf("风险等级 %q 经 tinyint 往返变成 %q", level, got)
		}
	}
}
