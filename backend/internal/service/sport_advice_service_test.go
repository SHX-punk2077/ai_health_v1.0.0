package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"ai_health/internal/dto/request"
	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/repository"
	"ai_health/internal/service"
)

func newSportAdviceService(db *gorm.DB) *service.SportService {
	return service.NewSportService(
		repository.NewSportRepo(db),
		nil,
		service.NewSportRiskService(repository.NewSportRepo(db), repository.NewHealthRepo(db)),
	)
}

// seedAdviceReadyUser 创建可用于生成 low 建议的用户：配置 + 近期完整身高体重与心率。
func seedAdviceReadyUser(t *testing.T, db *gorm.DB, name string, limitations *string) *entity.SysUser {
	t.Helper()
	u := seedHealthUser(t, db, name)
	seedRiskConfig(t, db, u.ID, limitations)
	seedRiskRecord(t, db, u.ID, time.Now().UTC().Add(-2*time.Hour), func(r *entity.HealthRecord) {
		r.HeightCm = riskDecimal(t, "175.00")
		r.WeightKg = riskDecimal(t, "70.00")
		r.HeartRate = riskUint16(72)
	})
	return u
}

func adviceRecCount(t *testing.T, db *gorm.DB, uid uint64) int64 {
	t.Helper()
	var count int64
	if err := db.Model(&entity.SportRecommendation{}).Where("user_id = ?", uid).Count(&count).Error; err != nil {
		t.Fatalf("统计运动建议失败: %v", err)
	}
	return count
}

func flagsPtr(v []string) *[]string { return &v }

// 1. 正常用户生成 low 建议并保存，计划不超出配置。
func TestSportRecommendationGenerateAndSave(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedAdviceReadyUser(t, db, "advice_normal", nil)
	running := mustSportType(t, db, "running", "跑步", 1)
	svc := newSportAdviceService(db)
	ctx := context.Background()

	out, err := svc.GenerateRecommendation(ctx, alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true})
	if err != nil {
		t.Fatalf("生成建议失败: %v", err)
	}
	if out.RiskLevel != string(service.SportRiskLow) {
		t.Fatalf("风险等级 = %q, want low", out.RiskLevel)
	}
	if out.ID == nil || !out.Saved {
		t.Fatalf("正常路径应保存并返回 id: id=%v saved=%v", out.ID, out.Saved)
	}
	if len(out.Plan) != 1 {
		t.Fatalf("low 应生成 1 条计划，实际 %d", len(out.Plan))
	}
	item := out.Plan[0]
	if item.TypeID != running.ID || item.DurationMinutes > out.SessionMinutes || item.WeeklyFrequency > out.WeeklyTarget {
		t.Fatalf("计划超出配置: %+v cfg=%d/%d", item, out.SessionMinutes, out.WeeklyTarget)
	}
	if item.Content == "" || item.Intensity == "" || len(item.Precautions) == 0 {
		t.Fatalf("计划字段不完整: %+v", item)
	}
	if out.Summary == "" || out.RuleVersion != "sport-risk-v1+sport-plan-v1" {
		t.Fatalf("摘要/版本不符: %+v", out)
	}
	if adviceRecCount(t, db, alice.ID) != 1 {
		t.Fatalf("建议未保存")
	}
	var saved entity.SportRecommendation
	if err := db.Where("id = ? AND user_id = ?", *out.ID, alice.ID).First(&saved).Error; err != nil {
		t.Fatalf("读取已保存建议失败: %v", err)
	}
	if saved.RiskLevel != 1 {
		t.Fatalf("保存的风险等级 = %d, want 1(low)", saved.RiskLevel)
	}
	if saved.Goal != out.Goal || saved.WeeklyTarget != out.WeeklyTarget || saved.SessionMinutes != out.SessionMinutes {
		t.Fatalf("配置快照未保存: %+v", saved)
	}
}

// 2. 无运动配置：unknown、空计划、不落库（表 NOT NULL 禁止编造配置快照）。
func TestSportRecommendationWithoutConfigUnknown(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedHealthUser(t, db, "advice_no_config")
	seedRiskRecord(t, db, alice.ID, time.Now().UTC().Add(-time.Hour), func(r *entity.HealthRecord) {
		r.WeightKg = riskDecimal(t, "70.00")
	})
	svc := newSportAdviceService(db)

	out, err := svc.GenerateRecommendation(context.Background(), alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	if out.RiskLevel != string(service.SportRiskUnknown) || len(out.Plan) != 0 {
		t.Fatalf("无配置应 unknown + 空计划: %+v", out)
	}
	if out.Saved || out.ID != nil {
		t.Fatalf("无配置不应落库: saved=%v id=%v", out.Saved, out.ID)
	}
	if adviceRecCount(t, db, alice.ID) != 0 {
		t.Fatalf("无配置写入了建议记录")
	}
	found := false
	for _, w := range out.Warnings {
		if w.Code == "data_insufficient" {
			found = true
		}
	}
	if !found {
		t.Fatalf("应返回数据不足提示: %+v", out.Warnings)
	}
}

// 3. 有配置但无健康数据：unknown、空计划、可保存。
func TestSportRecommendationWithoutHealthDataUnknown(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedHealthUser(t, db, "advice_no_health")
	seedRiskConfig(t, db, alice.ID, nil)
	svc := newSportAdviceService(db)

	out, err := svc.GenerateRecommendation(context.Background(), alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	if out.RiskLevel != string(service.SportRiskUnknown) || len(out.Plan) != 0 {
		t.Fatalf("无健康数据应 unknown + 空计划: %+v", out)
	}
	if !out.Saved || out.ID == nil {
		t.Fatalf("有配置时 unknown 分析结果应可保存: saved=%v", out.Saved)
	}
	var saved entity.SportRecommendation
	if err := db.First(&saved, *out.ID).Error; err != nil {
		t.Fatalf("读取保存结果失败: %v", err)
	}
	if saved.RiskLevel != 0 {
		t.Fatalf("保存的风险等级 = %d, want 0(unknown)", saved.RiskLevel)
	}
}

// 4. 用户明确报告高风险症状：high、空计划、必须就医、可保存。
func TestSportRecommendationHighRiskSymptom(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedAdviceReadyUser(t, db, "advice_high", nil)
	svc := newSportAdviceService(db)
	flags := []string{"chest_pain"}

	out, err := svc.GenerateRecommendation(context.Background(), alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true, SymptomFlags: &flags})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	if out.RiskLevel != string(service.SportRiskHigh) || !out.SeekMedicalAttention {
		t.Fatalf("高风险症状应 high + seekMedicalAttention: %+v", out)
	}
	if len(out.Plan) != 0 {
		t.Fatalf("high 不得生成普通计划: %+v", out.Plan)
	}
	found := false
	for _, w := range out.Warnings {
		if w.Code == "symptom_high_risk" && w.Level == "critical" {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少高风险安全提示: %+v", out.Warnings)
	}
	if !out.Saved || len(out.SymptomFlags) != 1 || out.SymptomFlags[0] != "chest_pain" {
		t.Fatalf("高风险结果未保存或症状未回显: saved=%v flags=%+v", out.Saved, out.SymptomFlags)
	}
}

// 5. low 计划遵守偏好、单次时长、每周目标与入门强度上限。
func TestSportRecommendationLowPlanRespectsConfig(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedHealthUser(t, db, "advice_limits")
	mustSportType(t, db, "walking", "步行", 1)
	running := mustSportType(t, db, "running", "跑步", 1)
	cfg := &entity.SportUserConfig{
		UserID:           alice.ID,
		Goal:             entity.SportGoalLoseWeight,
		Experience:       entity.SportExperienceBeginner,
		WeeklyTarget:     6,
		SessionMinutes:   90,
		PreferredTypeIDs: []uint64{running.ID},
	}
	if err := db.Create(cfg).Error; err != nil {
		t.Fatalf("创建配置失败: %v", err)
	}
	seedRiskRecord(t, db, alice.ID, time.Now().UTC().Add(-time.Hour), func(r *entity.HealthRecord) {
		r.HeightCm = riskDecimal(t, "175.00")
		r.WeightKg = riskDecimal(t, "70.00")
		r.HeartRate = riskUint16(72)
	})
	svc := newSportAdviceService(db)

	out, err := svc.GenerateRecommendation(context.Background(), alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	if len(out.Plan) != 1 {
		t.Fatalf("计划数量 = %d, want 1", len(out.Plan))
	}
	item := out.Plan[0]
	if item.TypeCode != "running" {
		t.Fatalf("应优先使用偏好类型 running，实际 %q", item.TypeCode)
	}
	if item.DurationMinutes > 30 || item.DurationMinutes > out.SessionMinutes {
		t.Fatalf("beginner 单次时长应 <=30 且不超配置: %d", item.DurationMinutes)
	}
	if item.WeeklyFrequency > 4 || item.WeeklyFrequency > out.WeeklyTarget {
		t.Fatalf("beginner 每周频率应 <=4 且不超目标: %d", item.WeeklyFrequency)
	}
	if !strings.Contains(item.Intensity, "低强度") {
		t.Fatalf("beginner 强度应为低强度: %q", item.Intensity)
	}
}

// 6. 用户填写的运动限制必须进入注意事项。
func TestSportRecommendationLimitationsInPrecautions(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	limitation := "膝部不适时降低强度"
	alice := seedAdviceReadyUser(t, db, "advice_limitation", &limitation)
	mustSportType(t, db, "walking", "步行", 1)
	svc := newSportAdviceService(db)

	out, err := svc.GenerateRecommendation(context.Background(), alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	if len(out.Plan) != 1 {
		t.Fatalf("计划数量 = %d", len(out.Plan))
	}
	found := false
	for _, p := range out.Plan[0].Precautions {
		if strings.Contains(p, limitation) {
			found = true
		}
	}
	if !found {
		t.Fatalf("运动限制未进入注意事项: %+v", out.Plan[0].Precautions)
	}
}

// 7. 非法症状标记返回参数错误，不能静默忽略，也不能落库。
func TestSportRecommendationInvalidSymptomFlags(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedAdviceReadyUser(t, db, "advice_bad_flags", nil)
	mustSportType(t, db, "walking", "步行", 1)
	svc := newSportAdviceService(db)
	ctx := context.Background()

	cases := []struct {
		name  string
		flags *[]string
	}{
		{"未支持标记", flagsPtr([]string{"cancer"})},
		{"空字符串", flagsPtr([]string{""})},
		{"超过数量上限", flagsPtr([]string{"chest_pain", "chest_tightness", "dyspnea", "syncope", "severe_dizziness", "palpitation", "chest_pain", "dyspnea", "syncope", "palpitation", "chest_tightness"})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := svc.GenerateRecommendation(ctx, alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true, SymptomFlags: tc.flags})
			if out != nil {
				t.Fatalf("非法标记不应返回结果: %+v", out)
			}
			if !errors.Is(err, errcode.ErrInvalidParam) {
				t.Fatalf("错误 = %v, want 10001", err)
			}
		})
	}
	if adviceRecCount(t, db, alice.ID) != 0 {
		t.Fatalf("非法请求写入了建议")
	}
}

// 8. 未填写症状与显式空数组必须区分保存。
func TestSportRecommendationSymptomFlagsSemantics(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedAdviceReadyUser(t, db, "advice_flag_semantics", nil)
	mustSportType(t, db, "walking", "步行", 1)
	svc := newSportAdviceService(db)
	ctx := context.Background()

	outNil, err := svc.GenerateRecommendation(ctx, alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true})
	if err != nil {
		t.Fatalf("未填写症状生成失败: %v", err)
	}
	if outNil.SymptomFlags != nil {
		t.Fatalf("未填写症状响应应为 nil，实际 %+v", outNil.SymptomFlags)
	}
	outEmpty, err := svc.GenerateRecommendation(ctx, alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true, SymptomFlags: flagsPtr([]string{})})
	if err != nil {
		t.Fatalf("显式空数组生成失败: %v", err)
	}
	if outEmpty.SymptomFlags == nil {
		t.Fatalf("显式空数组响应不应为 nil")
	}
	if len(outEmpty.SymptomFlags) != 0 {
		t.Fatalf("显式空数组应为空: %+v", outEmpty.SymptomFlags)
	}

	var nilRow, emptyRow entity.SportRecommendation
	if err := db.Select("symptom_flags").First(&nilRow, *outNil.ID).Error; err != nil {
		t.Fatalf("读取 nil 症状记录失败: %v", err)
	}
	if err := db.Select("symptom_flags").First(&emptyRow, *outEmpty.ID).Error; err != nil {
		t.Fatalf("读取空数组症状记录失败: %v", err)
	}
	if len(nilRow.SymptomFlags) != 0 {
		t.Fatalf("未填写症状应保存 NULL，实际 %q", string(nilRow.SymptomFlags))
	}
	if string(emptyRow.SymptomFlags) != "[]" {
		t.Fatalf("显式空数组应保存 []，实际 %q", string(emptyRow.SymptomFlags))
	}
}

// 9. 健康快照只含实际使用指标，不含病史、过敏史、身份信息。
func TestSportRecommendationSnapshotMinimal(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedAdviceReadyUser(t, db, "advice_snapshot", nil)
	mustSportType(t, db, "walking", "步行", 1)
	svc := newSportAdviceService(db)

	out, err := svc.GenerateRecommendation(context.Background(), alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	if out.HealthSnapshot == nil || len(out.HealthSnapshot.Metrics) == 0 {
		t.Fatalf("快照为空: %+v", out.HealthSnapshot)
	}
	var saved entity.SportRecommendation
	if err := db.Select("health_snapshot").First(&saved, *out.ID).Error; err != nil {
		t.Fatalf("读取快照失败: %v", err)
	}
	raw := strings.ToLower(string(saved.HealthSnapshot))
	for _, forbidden := range []string{"medicalhistory", "allergyhistory", "realname", "username", "userid", "password", "birthdate"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("快照含敏感字段 %q: %s", forbidden, raw)
		}
	}
	var snapshot struct {
		Metrics map[string]json.RawMessage `json:"metrics"`
		BMI     *string                    `json:"bmi"`
	}
	if err := json.Unmarshal(saved.HealthSnapshot, &snapshot); err != nil {
		t.Fatalf("解析快照失败: %v", err)
	}
	allowed := map[string]bool{
		"heightCm": true, "weightKg": true, "bloodSugarMmol": true,
		"systolicPressure": true, "diastolicPressure": true,
		"heartRate": true, "sleepDurationHours": true,
	}
	for key := range snapshot.Metrics {
		if !allowed[key] {
			t.Fatalf("快照含非预期指标 %q", key)
		}
	}
	if out.HealthSnapshot.BMI == nil || out.HealthSnapshot.BMISource == "" {
		t.Fatalf("快照应包含 BMI 与来源: %+v", out.HealthSnapshot)
	}
}

// 10. 用户隔离：列表、详情、写入均只作用于当前用户。
func TestSportRecommendationUserIsolation(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedAdviceReadyUser(t, db, "advice_iso_a", nil)
	bob := seedAdviceReadyUser(t, db, "advice_iso_b", nil)
	mustSportType(t, db, "walking", "步行", 1)
	svc := newSportAdviceService(db)
	ctx := context.Background()

	aOut, err := svc.GenerateRecommendation(ctx, alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true})
	if err != nil {
		t.Fatalf("alice 生成失败: %v", err)
	}
	bOut, err := svc.GenerateRecommendation(ctx, bob.ID, request.SportRecommendationCreateReq{HealthDataConsent: true})
	if err != nil {
		t.Fatalf("bob 生成失败: %v", err)
	}
	if adviceRecCount(t, db, alice.ID) != 1 || adviceRecCount(t, db, bob.ID) != 1 {
		t.Fatalf("生成结果归属错误")
	}

	aList, aTotal, err := svc.ListRecommendations(ctx, alice.ID, request.SportRecommendationQuery{})
	if err != nil || aTotal != 1 || len(aList) != 1 {
		t.Fatalf("alice 列表 = (%d, %d, %v), want 1 条", len(aList), aTotal, err)
	}
	if aList[0].ID != *aOut.ID {
		t.Fatalf("alice 列表出现他人记录: %+v", aList[0])
	}
	bList, bTotal, err := svc.ListRecommendations(ctx, bob.ID, request.SportRecommendationQuery{})
	if err != nil || bTotal != 1 || len(bList) != 1 || bList[0].ID != *bOut.ID {
		t.Fatalf("bob 列表异常: total=%d list=%+v err=%v", bTotal, bList, err)
	}

	if _, err := svc.GetRecommendation(ctx, bob.ID, *aOut.ID); !errors.Is(err, errcode.ErrSportRecommendationNotFound) {
		t.Fatalf("bob 读 alice 详情错误 = %v, want 50002", err)
	}
	if _, err := svc.GetRecommendation(ctx, alice.ID, *bOut.ID); !errors.Is(err, errcode.ErrSportRecommendationNotFound) {
		t.Fatalf("alice 读 bob 详情错误 = %v, want 50002", err)
	}
}

// 11. 历史分页与排序固定 generated_at DESC、id DESC。
func TestSportRecommendationHistoryPagination(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedAdviceReadyUser(t, db, "advice_history", nil)
	mustSportType(t, db, "walking", "步行", 1)
	svc := newSportAdviceService(db)
	ctx := context.Background()

	ids := make([]uint64, 0, 4)
	base := time.Now().UTC().Add(-4 * time.Hour)
	for i := 0; i < 4; i++ {
		out, err := svc.GenerateRecommendation(ctx, alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true})
		if err != nil {
			t.Fatalf("生成第 %d 条失败: %v", i, err)
		}
		ids = append(ids, *out.ID)
		if err := db.Model(&entity.SportRecommendation{}).Where("id = ?", *out.ID).
			Update("generated_at", base.Add(time.Duration(i)*time.Minute)).Error; err != nil {
			t.Fatalf("调整生成时间失败: %v", err)
		}
	}

	page1, total, err := svc.ListRecommendations(ctx, alice.ID, request.SportRecommendationQuery{PageQuery: request.PageQuery{Page: 1, PageSize: 2}})
	if err != nil || total != 4 || len(page1) != 2 {
		t.Fatalf("第一页 = (len %d, total %d, %v), want 2/4", len(page1), total, err)
	}
	if page1[0].ID != ids[3] || page1[1].ID != ids[2] {
		t.Fatalf("第一页排序错误: %+v", []uint64{page1[0].ID, page1[1].ID})
	}
	page2, _, err := svc.ListRecommendations(ctx, alice.ID, request.SportRecommendationQuery{PageQuery: request.PageQuery{Page: 2, PageSize: 2}})
	if err != nil || len(page2) != 2 || page2[0].ID != ids[1] || page2[1].ID != ids[0] {
		t.Fatalf("第二页排序错误: %+v err=%v", page2, err)
	}
}

// 12. 历史详情与生成时内容一致。
func TestSportRecommendationHistorySnapshotConsistent(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	limitation := "腰部旧伤"
	alice := seedAdviceReadyUser(t, db, "advice_detail", &limitation)
	mustSportType(t, db, "walking", "步行", 1)
	svc := newSportAdviceService(db)
	ctx := context.Background()

	created, err := svc.GenerateRecommendation(ctx, alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	detail, err := svc.GetRecommendation(ctx, alice.ID, *created.ID)
	if err != nil {
		t.Fatalf("读取详情失败: %v", err)
	}
	if detail.RiskLevel != created.RiskLevel || detail.Summary != created.Summary || detail.RuleVersion != created.RuleVersion {
		t.Fatalf("详情摘要与生成不一致: created=%+v detail=%+v", created, detail)
	}
	if len(detail.Plan) != len(created.Plan) || detail.Plan[0].TypeCode != created.Plan[0].TypeCode ||
		detail.Plan[0].DurationMinutes != created.Plan[0].DurationMinutes ||
		detail.Plan[0].WeeklyFrequency != created.Plan[0].WeeklyFrequency {
		t.Fatalf("详情计划与生成不一致: %+v vs %+v", detail.Plan, created.Plan)
	}
	if len(detail.Warnings) == 0 || detail.HealthSnapshot == nil || len(detail.HealthSnapshot.Metrics) == 0 {
		t.Fatalf("详情缺少 warnings/快照: %+v", detail)
	}
}

// 13. 不存在的建议返回 50002。
func TestSportRecommendationNotFound(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedHealthUser(t, db, "advice_missing")
	svc := newSportAdviceService(db)
	ctx := context.Background()

	if _, err := svc.GetRecommendation(ctx, alice.ID, 999999); !errors.Is(err, errcode.ErrSportRecommendationNotFound) {
		t.Fatalf("不存在记录错误 = %v, want 50002", err)
	}
	if _, err := svc.GetRecommendation(ctx, alice.ID, 0); !errors.Is(err, errcode.ErrSportRecommendationNotFound) {
		t.Fatalf("id=0 错误 = %v, want 50002", err)
	}
}

// 14. 保存失败时返回内部错误，不能返回成功结果。
func TestSportRecommendationSaveFailureNotSuccess(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedAdviceReadyUser(t, db, "advice_save_fail", nil)
	mustSportType(t, db, "walking", "步行", 1)
	svc := newSportAdviceService(db)
	ctx := context.Background()

	callbackName := "test:fail_sport_recommendation_insert"
	if err := db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "sport_recommendation" {
			tx.AddError(errors.New("forced insert failure"))
		}
	}); err != nil {
		t.Fatalf("注册失败注入回调失败: %v", err)
	}
	defer func() { _ = db.Callback().Create().Remove(callbackName) }()

	out, err := svc.GenerateRecommendation(ctx, alice.ID, request.SportRecommendationCreateReq{HealthDataConsent: true})
	if out != nil {
		t.Fatalf("保存失败不应返回结果: %+v", out)
	}
	if !errors.Is(err, errcode.ErrInternal) {
		t.Fatalf("保存失败错误 = %v, want 10004", err)
	}
	if adviceRecCount(t, db, alice.ID) != 0 {
		t.Fatalf("保存失败仍写入了记录")
	}
}

// 15. 用户 ID 缺失一律拒绝，不能以 0 作为归属。
func TestSportRecommendationRequiresUser(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	svc := newSportAdviceService(db)
	ctx := context.Background()

	if _, err := svc.GenerateRecommendation(ctx, 0, request.SportRecommendationCreateReq{HealthDataConsent: true}); !errors.Is(err, errcode.ErrUnauthorized) {
		t.Fatalf("Generate(0) 错误 = %v, want 20001", err)
	}
	if _, _, err := svc.ListRecommendations(ctx, 0, request.SportRecommendationQuery{}); !errors.Is(err, errcode.ErrUnauthorized) {
		t.Fatalf("List(0) 错误 = %v, want 20001", err)
	}
	if _, err := svc.GetRecommendation(ctx, 0, 1); !errors.Is(err, errcode.ErrUnauthorized) {
		t.Fatalf("Get(0) 错误 = %v, want 20001", err)
	}
}
