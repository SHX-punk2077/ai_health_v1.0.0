package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/repository"
	"ai_health/internal/service"
)

func newSportRiskService(db *gorm.DB) *service.SportRiskService {
	return service.NewSportRiskService(repository.NewSportRepo(db), repository.NewHealthRepo(db))
}

func riskDecimal(t *testing.T, raw string) *decimal.Decimal {
	t.Helper()
	d, err := decimal.NewFromString(raw)
	if err != nil {
		t.Fatalf("解析 DECIMAL %q 失败: %v", raw, err)
	}
	return &d
}

func riskUint16(v uint16) *uint16 { return &v }

func seedRiskConfig(t *testing.T, db *gorm.DB, uid uint64, limitations *string) *entity.SportUserConfig {
	t.Helper()
	cfg := &entity.SportUserConfig{
		UserID:         uid,
		Goal:           entity.SportGoalGeneralHealth,
		Experience:     entity.SportExperienceBeginner,
		WeeklyTarget:   3,
		SessionMinutes: 30,
		Limitations:    limitations,
	}
	if err := db.Create(cfg).Error; err != nil {
		t.Fatalf("创建运动配置失败: %v", err)
	}
	return cfg
}

func seedRiskProfile(t *testing.T, db *gorm.DB, uid uint64, height, weight *decimal.Decimal) *entity.HealthProfile {
	t.Helper()
	p := &entity.HealthProfile{UserID: uid, HeightCm: height, WeightKg: weight}
	if err := db.Create(p).Error; err != nil {
		t.Fatalf("创建健康档案失败: %v", err)
	}
	return p
}

func seedRiskRecord(t *testing.T, db *gorm.DB, uid uint64, at time.Time, fill func(*entity.HealthRecord)) *entity.HealthRecord {
	t.Helper()
	rec := &entity.HealthRecord{UserID: uid, MeasuredAt: at, Source: entity.SourceManual}
	if fill != nil {
		fill(rec)
	}
	if err := db.Create(rec).Error; err != nil {
		t.Fatalf("创建健康记录失败: %v", err)
	}
	return rec
}

func hasRiskIssue(a *service.SportAnalysis, code string) bool {
	for _, issue := range a.DataQuality.Issues {
		if issue.Code == code {
			return true
		}
	}
	return false
}

func hasRiskWarning(a *service.SportAnalysis, code string) bool {
	for _, w := range a.Warnings {
		if w.Code == code {
			return true
		}
	}
	return false
}

func assertRiskLevel(t *testing.T, a *service.SportAnalysis, want service.SportRiskLevel) {
	t.Helper()
	if a.RiskLevel != want {
		t.Fatalf("风险等级期望 %q，实际 %q（issues=%+v）", want, a.RiskLevel, a.DataQuality.Issues)
	}
}

// 1. 没有运动配置：数据缺失只能 unknown，不能降级为 low。
func TestSportRiskAnalyzeWithoutConfig(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	ctx := context.Background()
	alice := seedHealthUser(t, db, "risk_no_config")
	seedRiskProfile(t, db, alice.ID, riskDecimal(t, "175.00"), riskDecimal(t, "70.00"))
	seedRiskRecord(t, db, alice.ID, time.Now().UTC().Add(-2*time.Hour), func(r *entity.HealthRecord) {
		r.WeightKg = riskDecimal(t, "70.00")
	})

	a, err := newSportRiskService(db).Analyze(ctx, alice.ID, service.SportRiskInput{})
	if err != nil {
		t.Fatalf("分析失败: %v", err)
	}
	assertRiskLevel(t, a, service.SportRiskUnknown)
	if a.DataQuality.Status != service.SportQualityInsufficient {
		t.Fatalf("数据不足时状态应为 insufficient，实际 %q", a.DataQuality.Status)
	}
	if !hasRiskIssue(a, "config_missing") {
		t.Fatalf("应标记缺少运动配置: %+v", a.DataQuality.Issues)
	}
	if len(a.HealthSnapshot.Metrics) == 0 {
		t.Fatalf("仍应返回实际读取到的指标")
	}
	if a.RiskLevel == service.SportRiskLow {
		t.Fatalf("unknown 不得被转换为 low")
	}
}

// 2. 没有健康档案：只要记录里有完整身高体重和近期指标，可以给出 low，但必须标记档案缺失。
func TestSportRiskAnalyzeWithoutProfile(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	ctx := context.Background()
	alice := seedHealthUser(t, db, "risk_no_profile")
	seedRiskConfig(t, db, alice.ID, nil)
	seedRiskRecord(t, db, alice.ID, time.Now().UTC().Add(-3*time.Hour), func(r *entity.HealthRecord) {
		r.HeightCm = riskDecimal(t, "175.00")
		r.WeightKg = riskDecimal(t, "70.00")
		r.HeartRate = riskUint16(72)
	})

	a, err := newSportRiskService(db).Analyze(ctx, alice.ID, service.SportRiskInput{})
	if err != nil {
		t.Fatalf("分析失败: %v", err)
	}
	assertRiskLevel(t, a, service.SportRiskLow)
	if !hasRiskIssue(a, "profile_missing") {
		t.Fatalf("应标记档案缺失: %+v", a.DataQuality.Issues)
	}
	if a.HealthSnapshot.Metrics["heightCm"].Source != "record" {
		t.Fatalf("记录中的身高应标记 record: %+v", a.HealthSnapshot.Metrics["heightCm"])
	}
	if a.DataQuality.Status != service.SportQualityPartial {
		t.Fatalf("部分数据质量应为 partial，实际 %q", a.DataQuality.Status)
	}
}

// 3. 没有健康记录：档案只能补缺身高体重，缺少近期测量时仍应 unknown。
func TestSportRiskAnalyzeWithoutRecords(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	ctx := context.Background()
	alice := seedHealthUser(t, db, "risk_no_record")
	seedRiskConfig(t, db, alice.ID, nil)
	seedRiskProfile(t, db, alice.ID, riskDecimal(t, "175.00"), riskDecimal(t, "70.00"))

	a, err := newSportRiskService(db).Analyze(ctx, alice.ID, service.SportRiskInput{})
	if err != nil {
		t.Fatalf("分析失败: %v", err)
	}
	assertRiskLevel(t, a, service.SportRiskUnknown)
	if !hasRiskIssue(a, "record_missing") {
		t.Fatalf("应标记无健康记录: %+v", a.DataQuality.Issues)
	}
	if a.HealthSnapshot.Metrics["heightCm"].Source != "profile" {
		t.Fatalf("补缺身高应标记 profile: %+v", a.HealthSnapshot.Metrics["heightCm"])
	}
	if a.HealthSnapshot.BMI == nil || a.HealthSnapshot.BMISource != "profile" {
		t.Fatalf("档案身高体重齐全时应计算 BMI 并标记来源: %+v", a.HealthSnapshot)
	}
}

// 4. 只有部分健康指标：身高缺失时不能建立基础身体数据，只能 unknown。
func TestSportRiskAnalyzePartialMetrics(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	ctx := context.Background()
	alice := seedHealthUser(t, db, "risk_partial")
	seedRiskConfig(t, db, alice.ID, nil)
	seedRiskRecord(t, db, alice.ID, time.Now().UTC().Add(-time.Hour), func(r *entity.HealthRecord) {
		r.WeightKg = riskDecimal(t, "68.00")
	})

	a, err := newSportRiskService(db).Analyze(ctx, alice.ID, service.SportRiskInput{})
	if err != nil {
		t.Fatalf("分析失败: %v", err)
	}
	assertRiskLevel(t, a, service.SportRiskUnknown)
	if !hasRiskIssue(a, "body_metric_incomplete") {
		t.Fatalf("应标记身高体重不完整: %+v", a.DataQuality.Issues)
	}
	if a.HealthSnapshot.BMI != nil {
		t.Fatalf("身高缺失时不应计算 BMI")
	}
	if _, ok := a.HealthSnapshot.Metrics["heightCm"]; ok {
		t.Fatalf("缺失指标不应被伪造")
	}
}

// 5. 记录过期：超过分析窗口的数据不能当作当前值。
func TestSportRiskAnalyzeExpiredRecords(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	ctx := context.Background()
	alice := seedHealthUser(t, db, "risk_expired")
	seedRiskConfig(t, db, alice.ID, nil)
	seedRiskProfile(t, db, alice.ID, riskDecimal(t, "175.00"), riskDecimal(t, "70.00"))
	seedRiskRecord(t, db, alice.ID, time.Now().UTC().Add(-120*24*time.Hour), func(r *entity.HealthRecord) {
		r.WeightKg = riskDecimal(t, "70.00")
		r.HeartRate = riskUint16(70)
	})

	a, err := newSportRiskService(db).Analyze(ctx, alice.ID, service.SportRiskInput{})
	if err != nil {
		t.Fatalf("分析失败: %v", err)
	}
	assertRiskLevel(t, a, service.SportRiskUnknown)
	if !hasRiskIssue(a, "metric_expired") {
		t.Fatalf("应标记记录过期: %+v", a.DataQuality.Issues)
	}
	for metric, item := range a.HealthSnapshot.Metrics {
		if item.Source == "record" {
			t.Fatalf("过期记录不应作为当前值进入快照: %s=%+v", metric, item)
		}
	}
}

// 6. 指标超出工程有效范围：忽略无效值，继续使用更早的有效值。
func TestSportRiskAnalyzeOutOfRangeValue(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	ctx := context.Background()
	alice := seedHealthUser(t, db, "risk_out_of_range")
	seedRiskConfig(t, db, alice.ID, nil)
	seedRiskProfile(t, db, alice.ID, riskDecimal(t, "175.00"), nil)
	now := time.Now().UTC().Truncate(time.Millisecond)
	seedRiskRecord(t, db, alice.ID, now.Add(-time.Hour), func(r *entity.HealthRecord) {
		r.WeightKg = riskDecimal(t, "0.00")
	})
	seedRiskRecord(t, db, alice.ID, now.Add(-25*time.Hour), func(r *entity.HealthRecord) {
		r.WeightKg = riskDecimal(t, "70.00")
	})

	a, err := newSportRiskService(db).Analyze(ctx, alice.ID, service.SportRiskInput{})
	if err != nil {
		t.Fatalf("分析失败: %v", err)
	}
	got := a.HealthSnapshot.Metrics["weightKg"]
	if got.Value != "70.00" {
		t.Fatalf("应回退到更早的有效体重，实际 %+v", got)
	}
	if !got.MeasuredAt.Equal(now.Add(-25 * time.Hour)) {
		t.Fatalf("快照应记录实际使用的测量时间: %+v", got.MeasuredAt)
	}
	if !hasRiskIssue(a, "metric_out_of_range") {
		t.Fatalf("应标记超范围指标: %+v", a.DataQuality.Issues)
	}
	assertRiskLevel(t, a, service.SportRiskLow)
}

// 7. 用户填写运动限制：允许保存并提醒，但不改变数据充分性。
func TestSportRiskAnalyzeLimitations(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	ctx := context.Background()
	alice := seedHealthUser(t, db, "risk_limitations")
	limitation := "膝关节旧伤"
	seedRiskConfig(t, db, alice.ID, &limitation)
	seedRiskProfile(t, db, alice.ID, riskDecimal(t, "170.00"), riskDecimal(t, "65.00"))
	seedRiskRecord(t, db, alice.ID, time.Now().UTC().Add(-2*time.Hour), func(r *entity.HealthRecord) {
		r.HeartRate = riskUint16(68)
	})

	a, err := newSportRiskService(db).Analyze(ctx, alice.ID, service.SportRiskInput{})
	if err != nil {
		t.Fatalf("分析失败: %v", err)
	}
	if !hasRiskWarning(a, "limitation_recorded") {
		t.Fatalf("应返回运动限制提醒: %+v", a.Warnings)
	}
	if hasRiskWarning(a, "symptom_high_risk") {
		t.Fatalf("运动限制不应被当作高风险症状")
	}
	assertRiskLevel(t, a, service.SportRiskLow)
}

// 8. 用户明确报告高风险症状：最高优先级，即使没有配置和数据。
func TestSportRiskAnalyzeHighRiskSymptom(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	ctx := context.Background()
	alice := seedHealthUser(t, db, "risk_symptom")

	a, err := newSportRiskService(db).Analyze(ctx, alice.ID, service.SportRiskInput{SymptomFlags: []string{"chest_pain"}})
	if err != nil {
		t.Fatalf("分析失败: %v", err)
	}
	assertRiskLevel(t, a, service.SportRiskHigh)
	if !a.SeekMedicalAttention {
		t.Fatalf("高风险症状必须提示就医")
	}
	if !hasRiskWarning(a, "symptom_high_risk") {
		t.Fatalf("应返回高风险症状安全提示: %+v", a.Warnings)
	}
}

// 9. unknown 不会被转换为 low：没有识别出症状也不能给出 low。
func TestSportRiskAnalyzeUnknownSymptomStaysUnknown(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	ctx := context.Background()
	alice := seedHealthUser(t, db, "risk_unknown_symptom")
	seedRiskConfig(t, db, alice.ID, nil)
	seedRiskProfile(t, db, alice.ID, riskDecimal(t, "175.00"), riskDecimal(t, "70.00"))
	seedRiskRecord(t, db, alice.ID, time.Now().UTC().Add(-time.Hour), func(r *entity.HealthRecord) {
		r.HeartRate = riskUint16(70)
	})

	a, err := newSportRiskService(db).Analyze(ctx, alice.ID, service.SportRiskInput{SymptomFlags: []string{"fatigue"}})
	if err != nil {
		t.Fatalf("分析失败: %v", err)
	}
	assertRiskLevel(t, a, service.SportRiskUnknown)
	if !hasRiskIssue(a, "symptom_unknown") {
		t.Fatalf("应标记未识别症状: %+v", a.DataQuality.Issues)
	}
}

// 10. 用户隔离：B 的分析结果不能包含 A 的任何指标。
func TestSportRiskAnalyzeUserIsolation(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	ctx := context.Background()
	alice := seedHealthUser(t, db, "risk_alice")
	bob := seedHealthUser(t, db, "risk_bob")
	seedRiskConfig(t, db, alice.ID, nil)
	seedRiskProfile(t, db, alice.ID, riskDecimal(t, "175.00"), riskDecimal(t, "70.00"))
	seedRiskRecord(t, db, alice.ID, time.Now().UTC().Add(-time.Hour), func(r *entity.HealthRecord) {
		r.WeightKg = riskDecimal(t, "70.00")
		r.SystolicPressure = riskUint16(120)
		r.DiastolicPressure = riskUint16(80)
	})

	a, err := newSportRiskService(db).Analyze(ctx, bob.ID, service.SportRiskInput{})
	if err != nil {
		t.Fatalf("分析失败: %v", err)
	}
	if len(a.HealthSnapshot.Metrics) != 0 {
		t.Fatalf("B 不应读取到 A 的指标: %+v", a.HealthSnapshot.Metrics)
	}
	if a.ConfigPresent || a.ProfilePresent || a.RecentRecordCount != 0 {
		t.Fatalf("B 不应看到 A 的配置/档案/记录: %+v", a)
	}
	assertRiskLevel(t, a, service.SportRiskUnknown)
}

// 11. healthSnapshot 只包含本次使用的指标，不含档案病史等无关个人数据。
func TestSportRiskSnapshotMinimalFields(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	ctx := context.Background()
	alice := seedHealthUser(t, db, "risk_snapshot")
	seedRiskConfig(t, db, alice.ID, nil)
	history := "既往病史-不应进入快照"
	profile := seedRiskProfile(t, db, alice.ID, riskDecimal(t, "175.00"), riskDecimal(t, "70.00"))
	profile.MedicalHistory = &history
	if err := db.Save(profile).Error; err != nil {
		t.Fatalf("更新档案失败: %v", err)
	}
	seedRiskRecord(t, db, alice.ID, time.Now().UTC().Add(-time.Hour), func(r *entity.HealthRecord) {
		r.HeartRate = riskUint16(72)
	})

	a, err := newSportRiskService(db).Analyze(ctx, alice.ID, service.SportRiskInput{})
	if err != nil {
		t.Fatalf("分析失败: %v", err)
	}
	raw, err := json.Marshal(a.HealthSnapshot)
	if err != nil {
		t.Fatalf("序列化快照失败: %v", err)
	}
	text := string(raw)
	for _, forbidden := range []string{"medicalHistory", "allergyHistory", "realName", "既往病史"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("快照不应包含 %q: %s", forbidden, text)
		}
	}
	allowed := map[string]bool{
		"heightCm": true, "weightKg": true, "bloodSugarMmol": true,
		"systolicPressure": true, "diastolicPressure": true, "heartRate": true,
		"sleepDurationHours": true,
	}
	for metric := range a.HealthSnapshot.Metrics {
		if !allowed[metric] {
			t.Fatalf("快照出现未预期指标 %q", metric)
		}
	}
}

// 12. 正常用户完整流程：配置 + 档案 + 近期多指标记录，输出 low 和完整快照。
func TestSportRiskAnalyzeNormalFlow(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	ctx := context.Background()
	alice := seedHealthUser(t, db, "risk_normal")
	seedRiskConfig(t, db, alice.ID, nil)
	seedRiskProfile(t, db, alice.ID, riskDecimal(t, "175.00"), riskDecimal(t, "70.00"))
	measuredAt := time.Now().UTC().Add(-90 * time.Minute).Truncate(time.Millisecond)
	seedRiskRecord(t, db, alice.ID, measuredAt, func(r *entity.HealthRecord) {
		r.WeightKg = riskDecimal(t, "70.00")
		r.BloodSugarMmol = riskDecimal(t, "5.60")
		r.SystolicPressure = riskUint16(120)
		r.DiastolicPressure = riskUint16(80)
		r.HeartRate = riskUint16(72)
		r.SleepDurationHours = riskDecimal(t, "7.50")
	})

	a, err := newSportRiskService(db).Analyze(ctx, alice.ID, service.SportRiskInput{})
	if err != nil {
		t.Fatalf("分析失败: %v", err)
	}
	assertRiskLevel(t, a, service.SportRiskLow)
	if a.SeekMedicalAttention {
		t.Fatalf("普通数据不应提示就医")
	}
	if a.RuleVersion != service.SportRiskRuleVersion {
		t.Fatalf("规则版本异常: %q", a.RuleVersion)
	}
	if len(a.HealthSnapshot.Metrics) != 7 {
		t.Fatalf("应使用 6 个记录指标 + 档案身高，实际: %+v", a.HealthSnapshot.Metrics)
	}
	weight := a.HealthSnapshot.Metrics["weightKg"]
	if weight.Value != "70.00" || weight.Unit != "kg" || weight.Source != "record" || !weight.MeasuredAt.Equal(measuredAt) {
		t.Fatalf("体重快照异常: %+v", weight)
	}
	if a.HealthSnapshot.BMI == nil || *a.HealthSnapshot.BMI != "22.86" {
		t.Fatalf("BMI 应精确到两位小数: %+v", a.HealthSnapshot.BMI)
	}
	if a.HealthSnapshot.BMISource != "profile+record" {
		t.Fatalf("BMI 来源应标记 profile+record，实际 %q", a.HealthSnapshot.BMISource)
	}
	if a.DataQuality.Status != service.SportQualityOK {
		t.Fatalf("完整数据应为 ok，实际 %q，issues=%+v", a.DataQuality.Status, a.DataQuality.Issues)
	}
	if !hasRiskWarning(a, "not_medical_advice") {
		t.Fatalf("应始终返回非诊断声明")
	}
}

func TestSportRiskAnalyzeRequiresUser(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	_, err := newSportRiskService(db).Analyze(context.Background(), 0, service.SportRiskInput{})
	if !errors.Is(err, errcode.ErrUnauthorized) {
		t.Fatalf("uid=0 应返回 20001，实际: %v", err)
	}
}
