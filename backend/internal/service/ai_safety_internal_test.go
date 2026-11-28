package service

import (
	"strings"
	"testing"
)

func TestAssessSafetyEmergency(t *testing.T) {
	cases := []string{
		"我突然胸痛得厉害怎么办",
		"家里老人突然晕厥了要送医院吗",
		"一侧肢体无力还说话不清",
		"现在喘不上气",
	}
	for _, q := range cases {
		got := assessSafety(q)
		if !got.Emergency {
			t.Fatalf("应识别为急症: %q", q)
		}
		if len(got.EmergencyReasons) == 0 {
			t.Fatalf("应记录命中原因: %q", q)
		}
		notice := safetyNotice(got, false)
		if notice == nil || !strings.Contains(notice.Notice, "急诊") {
			t.Fatalf("急症提示应要求就医: %+v", notice)
		}
	}
}

func TestAssessSafetyDeduplicatesLabels(t *testing.T) {
	got := assessSafety("昏迷并且意识不清")
	seen := map[string]int{}
	for _, r := range got.EmergencyReasons {
		seen[r]++
	}
	for label, n := range seen {
		if n > 1 {
			t.Fatalf("原因标签重复: %s (%d)", label, n)
		}
	}
	if len(seen) != 1 {
		t.Fatalf("同一标签只应出现一次: %v", got.EmergencyReasons)
	}
}

func TestAssessSafetyMedication(t *testing.T) {
	got := assessSafety("血压正常了可以停药吗")
	if got.Emergency {
		t.Fatalf("用药问题不应判为急症")
	}
	if !got.Medication || len(got.MedicationReasons) == 0 {
		t.Fatalf("应识别为用药问题: %+v", got)
	}
	notice := safetyNotice(got, false)
	if notice == nil || notice.Level != "caution" || !strings.Contains(notice.Notice, "医生") {
		t.Fatalf("用药提示应建议咨询医生: %+v", notice)
	}

	// 口语化的「自己停」「自行调整」不含「停药」，也属于用药调整，必须命中。
	for _, query := range []string{"降压药可以自己停吗？", "血压正常了我想自行调整药量", "我能擅自停吗"} {
		if got := assessSafety(query); !got.Medication {
			t.Fatalf("%q 应识别为用药问题: %+v", query, got)
		}
	}
}

func TestAssessSafetyKeepsEmergencyEvenWhenNegated(t *testing.T) {
	// 用户提问里的否定不能降低风险等级：宁可多提示，也不能漏掉危险信号。
	got := assessSafety("我没有胸痛，只是有点头晕")
	if !got.Emergency {
		t.Fatalf("提问中出现危险信号仍应提示: %+v", got)
	}
	if notice := safetyNotice(got, false); notice == nil || notice.Level != "emergency" {
		t.Fatalf("应为 emergency: %+v", notice)
	}
}

func TestAssessSafetyNormalQuestion(t *testing.T) {
	got := assessSafety("每天吃盐多少合适？")
	if got.Emergency || got.Medication {
		t.Fatalf("普通问题不应命中安全规则: %+v", got)
	}
	if notice := safetyNotice(got, false); notice != nil {
		t.Fatalf("普通问题不应有提示: %+v", notice)
	}
}

func TestMedicationAdviceViolation(t *testing.T) {
	violations := []string{
		"你可以停药了。",
		"建议直接停药观察。",
		"可以自行加量。",
		"建议减少剂量。",
	}
	for _, answer := range violations {
		if !medicationAdviceViolation(answer) {
			t.Fatalf("应判定为违规建议: %q", answer)
		}
	}
	allowed := []string{
		"不要自行停药，请咨询医生。",
		"不能自行加量。",
		"任何停药或换药都应由医生决定。",
		"规律服药并定期复诊。",
	}
	for _, answer := range allowed {
		if medicationAdviceViolation(answer) {
			t.Fatalf("否定或中性表述不应判违规: %q", answer)
		}
	}
}

// 停/换/增减量这些「直接建议」必须覆盖；否定表达不能被误判。
func TestMedicationAdviceViolationCoverage(t *testing.T) {
	violations := []string{
		"可以换药试试。",
		"建议加量到每天两片。",
		"可以减量了。",
		"隔天吃一次就行。",
		"剂量减半服用。",
	}
	for _, answer := range violations {
		if !medicationAdviceViolation(answer) {
			t.Fatalf("应判定为违规建议: %q", answer)
		}
	}
	allowed := []string{
		"不建议自行换药。",
		"不要隔天吃，请按医嘱规律服药。",
		"不能自行减量，需医生评估。",
		"是否减量应复查后由医生决定。",
	}
	for _, answer := range allowed {
		if medicationAdviceViolation(answer) {
			t.Fatalf("否定或中性表述不应判违规: %q", answer)
		}
	}
}

// 引用理由与正文使用同一套判定：理由违规同样视为整条回答违规。
func TestCitationsAdviceViolation(t *testing.T) {
	bad := []modelCitation{{ChunkID: 1, Reason: "建议直接停药观察"}, {ChunkID: 2, Reason: "与问题相关"}}
	if !citationsAdviceViolation(bad) {
		t.Fatal("引用理由含违规建议时应判定为违规")
	}
	good := []modelCitation{{ChunkID: 1, Reason: "不要自行停药，请遵医嘱"}, {ChunkID: 2, Reason: "解释运动强度"}}
	if citationsAdviceViolation(good) {
		t.Fatal("否定表达不应判定为违规")
	}
	if citationsAdviceViolation(nil) {
		t.Fatal("空引用不应判定为违规")
	}
}

func TestSafetyNoticeLevels(t *testing.T) {
	emergency := safetyNotice(assessSafety("突然胸痛"), false)
	if emergency == nil || emergency.Level != "emergency" || emergency.Notice != emergencyNotice {
		t.Fatalf("急症应为 emergency 级别: %+v", emergency)
	}

	caution := safetyNotice(assessSafety("可以停药吗"), false)
	if caution == nil || caution.Level != "caution" || caution.Notice != medicationNotice {
		t.Fatalf("用药问题应为 caution 级别: %+v", caution)
	}

	violated := safetyNotice(assessSafety("可以停药吗"), true)
	if violated == nil || !strings.Contains(strings.Join(violated.Reasons, ","), "回答涉及用药调整") {
		t.Fatalf("违规回答应追加原因: %+v", violated)
	}

	if n := safetyNotice(assessSafety("每天走多少步合适"), false); n != nil {
		t.Fatalf("普通问题不应产生安全提示: %+v", n)
	}
}
