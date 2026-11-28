package router

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"ai_health/internal/config"
	"ai_health/internal/consts"
	"ai_health/internal/dto/request"
	"ai_health/internal/handler"
	"ai_health/internal/model/entity"
	jwtmgr "ai_health/internal/pkg/jwt"
	"ai_health/internal/repository"
	"ai_health/internal/service"
)

type sportRecommendationHTTPData struct {
	ID                   *string `json:"id"`
	DraftID              *string `json:"draftId"`
	Status               string  `json:"status"`
	ExpiresAt            string  `json:"expiresAt"`
	ConfigID             *string `json:"configId"`
	Goal                 string  `json:"goal"`
	Experience           string  `json:"experience"`
	WeeklyTarget         uint8   `json:"weeklyTarget"`
	SessionMinutes       uint16  `json:"sessionMinutes"`
	RiskLevel            string  `json:"riskLevel"`
	SeekMedicalAttention bool    `json:"seekMedicalAttention"`
	Summary              string  `json:"summary"`
	Plan                 []struct {
		TypeCode        string   `json:"typeCode"`
		DurationMinutes uint16   `json:"durationMinutes"`
		WeeklyFrequency uint8    `json:"weeklyFrequency"`
		Intensity       string   `json:"intensity"`
		Precautions     []string `json:"precautions"`
	} `json:"plan"`
	Warnings []struct {
		Code    string `json:"code"`
		Level   string `json:"level"`
		Message string `json:"message"`
	} `json:"warnings"`
	SymptomFlags   []string `json:"symptomFlags"`
	HealthSnapshot *struct {
		Metrics map[string]struct {
			Metric     string `json:"metric"`
			Value      string `json:"value"`
			MeasuredAt string `json:"measuredAt"`
			Source     string `json:"source"`
		} `json:"metrics"`
		BMI       *string `json:"bmi"`
		BMISource string  `json:"bmiSource"`
	} `json:"healthSnapshot"`
	RuleVersion string `json:"ruleVersion"`
	Saved       bool   `json:"saved"`
	GeneratedAt string `json:"generatedAt"`
}

type sportAdviceHarness struct {
	db      *gorm.DB
	router  http.Handler
	login   func(string) string
	alice   *entity.SysUser
	bob     *entity.SysUser
	charlie *entity.SysUser
}

func adviceDecimal(t *testing.T, raw string) *decimal.Decimal {
	t.Helper()
	d, err := decimal.NewFromString(raw)
	if err != nil {
		t.Fatalf("解析 DECIMAL %q 失败: %v", raw, err)
	}
	return &d
}

func adviceUint16(v uint16) *uint16 { return &v }

func seedAdviceHTTPHealth(t *testing.T, db *gorm.DB, uid uint64) {
	t.Helper()
	if err := db.Create(&entity.HealthProfile{UserID: uid, HeightCm: adviceDecimal(t, "176.00"), WeightKg: adviceDecimal(t, "71.00")}).Error; err != nil {
		t.Fatalf("创建健康档案失败: %v", err)
	}
	if err := db.Create(&entity.HealthRecord{
		UserID:     uid,
		MeasuredAt: time.Now().UTC().Add(-2 * time.Hour),
		Source:     entity.SourceManual,
		HeightCm:   adviceDecimal(t, "176.00"),
		WeightKg:   adviceDecimal(t, "71.00"),
		HeartRate:  adviceUint16(70),
	}).Error; err != nil {
		t.Fatalf("创建健康记录失败: %v", err)
	}
}

func newAdviceHarness(t *testing.T) *sportAdviceHarness {
	t.Helper()
	db := openRouterDB(t)
	resetRouterTables(t, db)
	store := routerStore(t)
	ctx := context.Background()

	userRole := createRole(t, db, consts.RoleUser, "普通用户")
	alice := createUser(t, db, "sport_advice_http_a", userRole)
	bob := createUser(t, db, "sport_advice_http_b", userRole)
	charlie := createUser(t, db, "sport_advice_http_c", userRole)

	walking := &entity.SportType{TypeCode: "walking", TypeName: "步行", Status: consts.StatusEnabled}
	if err := db.Create(walking).Error; err != nil {
		t.Fatalf("创建运动类型失败: %v", err)
	}

	for _, uid := range []uint64{alice.ID, bob.ID} {
		if err := db.Create(&entity.SportUserConfig{
			UserID: uid, Goal: entity.SportGoalGeneralHealth,
			Experience: entity.SportExperienceBeginner, WeeklyTarget: 3, SessionMinutes: 30,
		}).Error; err != nil {
			t.Fatalf("创建运动配置失败: %v", err)
		}
		seedAdviceHTTPHealth(t, db, uid)
	}
	if err := db.Create(&entity.HealthRecord{
		UserID: charlie.ID, MeasuredAt: time.Now().UTC().Add(-time.Hour),
		Source: entity.SourceManual, WeightKg: adviceDecimal(t, "65.00"),
	}).Error; err != nil {
		t.Fatalf("创建 charlie 记录失败: %v", err)
	}

	tokens := jwtmgr.New("0123456789abcdef0123456789abcdef", "ai_health_test", time.Minute, time.Hour)
	authSvc := service.NewAuthService(repository.NewUserRepo(db), repository.NewRoleRepo(db), repository.NewMenuRepo(db), store, tokens)
	sportRepo := repository.NewSportRepo(db)
	sportSvc := service.NewSportService(sportRepo, store, service.NewSportRiskService(sportRepo, repository.NewHealthRepo(db)))
	h := handler.New(
		handler.NewAuthHandler(authSvc),
		handler.NewUserHandler(nil),
		handler.NewRoleHandler(nil),
		handler.NewMenuHandler(nil),
		handler.NewHealthHandler(nil),
		handler.NewSportHandler(sportSvc),
		handler.NewAIHandler(nil),
		nil,
	)
	cfg := &config.Config{}
	cfg.Server.Mode = "test"
	cfg.JWT.Secret = "0123456789abcdef0123456789abcdef"
	cfg.JWT.Issuer = "ai_health_test"
	cfg.JWT.AccessTTL = time.Minute
	cfg.JWT.RefreshTTL = time.Hour

	login := func(account string) string {
		out, err := authSvc.Login(ctx, &request.LoginReq{Account: account, Password: "Passw0rd!23"}, "10.10.0.1")
		if err != nil {
			t.Fatalf("%s 登录失败: %v", account, err)
		}
		return out.AccessToken
	}
	return &sportAdviceHarness{db: db, router: New(cfg, h, tokens, store, authSvc), login: login, alice: alice, bob: bob, charlie: charlie}
}

func adviceRecordCountHTTP(t *testing.T, db *gorm.DB, uid uint64) int64 {
	t.Helper()
	var count int64
	if err := db.Model(&entity.SportRecommendation{}).Where("user_id = ?", uid).Count(&count).Error; err != nil {
		t.Fatalf("统计失败: %v", err)
	}
	return count
}

func TestHTTPSportRecommendationGenerateAndHistory(t *testing.T) {
	hs := newAdviceHarness(t)
	aliceToken := hs.login("sport_advice_http_a")
	bobToken := hs.login("sport_advice_http_b")
	var page struct {
		List     []json.RawMessage `json:"list"`
		Total    int64             `json:"total"`
		Page     int               `json:"page"`
		PageSize int               `json:"pageSize"`
	}

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/sport/recommendations"},
		{http.MethodGet, "/api/v1/sport/recommendation-drafts/1"},
		{http.MethodPost, "/api/v1/sport/recommendation-drafts/1/confirm"},
		{http.MethodPost, "/api/v1/sport/recommendation-drafts/1/discard"},
		{http.MethodGet, "/api/v1/sport/recommendations"},
		{http.MethodGet, "/api/v1/sport/recommendations/1"},
	} {
		w, env := doHealthJSON(t, hs.router, tc.method, tc.path, "", map[string]any{})
		if w.Code != http.StatusUnauthorized || env.Code != 20001 {
			t.Fatalf("%s %s 未登录 = HTTP %d / %d, want 401/20001", tc.method, tc.path, w.Code, env.Code)
		}
	}
	w, env := doHealthJSON(t, hs.router, http.MethodPost, "/api/v1/sport/recommendations", "bad-token", map[string]any{})
	if w.Code != http.StatusUnauthorized || env.Code != 20002 {
		t.Fatalf("无效令牌 = HTTP %d / %d, want 401/20002", w.Code, env.Code)
	}

	w, env = doHealthJSON(t, hs.router, http.MethodPost, "/api/v1/sport/recommendations", aliceToken, map[string]any{"healthDataConsent": true})
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("生成 = HTTP %d / code %d, body=%s", w.Code, env.Code, string(env.Data))
	}
	var created sportRecommendationHTTPData
	if err := json.Unmarshal(env.Data, &created); err != nil {
		t.Fatalf("解析生成结果失败: %v", err)
	}
	if created.ID != nil || created.DraftID == nil || created.Status != entity.SportDraftPending || created.ExpiresAt == "" || created.Saved || created.RiskLevel != "low" {
		t.Fatalf("生成结果应为待确认草稿: id=%v draftId=%v status=%q saved=%v risk=%q", created.ID, created.DraftID, created.Status, created.Saved, created.RiskLevel)
	}
	if len(created.Plan) != 1 || created.Plan[0].TypeCode != "walking" {
		t.Fatalf("计划异常: %+v", created.Plan)
	}
	if created.HealthSnapshot == nil || len(created.HealthSnapshot.Metrics) == 0 || created.HealthSnapshot.BMI == nil {
		t.Fatalf("快照异常: %+v", created.HealthSnapshot)
	}
	if len(created.Warnings) == 0 || created.RuleVersion != "sport-risk-v1+sport-plan-v1" {
		t.Fatalf("warnings/版本异常: %+v", created)
	}
	if strings.Contains(string(env.Data), "\"userId\"") || strings.Contains(string(env.Data), "\"user_id\"") {
		t.Fatalf("生成响应泄露用户归属字段: %s", string(env.Data))
	}
	if adviceRecordCountHTTP(t, hs.db, hs.alice.ID) != 0 {
		t.Fatalf("用户确认前不应写入建议历史")
	}
	draftPath := "/api/v1/sport/recommendation-drafts/" + *created.DraftID
	w, env = doHealthJSON(t, hs.router, http.MethodGet, draftPath, aliceToken, nil)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("草稿查询 = HTTP %d / code %d", w.Code, env.Code)
	}
	var draft sportRecommendationHTTPData
	if err := json.Unmarshal(env.Data, &draft); err != nil || draft.DraftID == nil || *draft.DraftID != *created.DraftID || draft.Status != entity.SportDraftPending {
		t.Fatalf("草稿查询结果异常: draft=%+v err=%v", draft, err)
	}
	if _, env = doHealthJSON(t, hs.router, http.MethodGet, draftPath, bobToken, nil); env.Code != 50002 {
		t.Fatalf("跨用户读取草稿 code = %d, want 50002", env.Code)
	}
	w, env = doHealthJSON(t, hs.router, http.MethodPost, draftPath+"/confirm", bobToken, nil)
	if env.Code != 50002 {
		t.Fatalf("跨用户确认草稿 code = %d, want 50002", env.Code)
	}
	w, env = doHealthJSON(t, hs.router, http.MethodGet, "/api/v1/sport/recommendations?page=1&pageSize=10", aliceToken, nil)
	if err := json.Unmarshal(env.Data, &page); err != nil || page.Total != 0 || len(page.List) != 0 {
		t.Fatalf("未确认草稿不应出现在历史: page=%+v err=%v", page, err)
	}
	w, env = doHealthJSON(t, hs.router, http.MethodPost, draftPath+"/confirm", aliceToken, nil)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("确认草稿 = HTTP %d / code %d", w.Code, env.Code)
	}
	var confirmed sportRecommendationHTTPData
	if err := json.Unmarshal(env.Data, &confirmed); err != nil {
		t.Fatalf("解析确认结果失败: %v", err)
	}
	if confirmed.ID == nil || !confirmed.Saved || *confirmed.ID == "" || adviceRecordCountHTTP(t, hs.db, hs.alice.ID) != 1 {
		t.Fatalf("确认后建议未持久化: %+v", confirmed)
	}
	// 重复确认应幂等返回同一条历史记录。
	w, env = doHealthJSON(t, hs.router, http.MethodPost, draftPath+"/confirm", aliceToken, nil)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("重复确认 = HTTP %d / code %d", w.Code, env.Code)
	}
	var confirmedAgain sportRecommendationHTTPData
	if err := json.Unmarshal(env.Data, &confirmedAgain); err != nil || confirmedAgain.ID == nil || *confirmedAgain.ID != *confirmed.ID || adviceRecordCountHTTP(t, hs.db, hs.alice.ID) != 1 {
		t.Fatalf("重复确认未保持幂等: result=%+v err=%v", confirmedAgain, err)
	}
	w, env = doHealthJSON(t, hs.router, http.MethodPost, "/api/v1/sport/recommendations", aliceToken, map[string]any{"healthDataConsent": true})
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("生成第二份草稿 = HTTP %d / code %d", w.Code, env.Code)
	}
	var discardCandidate sportRecommendationHTTPData
	if err := json.Unmarshal(env.Data, &discardCandidate); err != nil || discardCandidate.DraftID == nil {
		t.Fatalf("第二份草稿响应异常: %+v err=%v", discardCandidate, err)
	}
	discardPath := "/api/v1/sport/recommendation-drafts/" + *discardCandidate.DraftID + "/discard"
	w, env = doHealthJSON(t, hs.router, http.MethodPost, discardPath, aliceToken, nil)
	var discarded sportRecommendationHTTPData
	if w.Code != http.StatusOK || env.Code != 0 || json.Unmarshal(env.Data, &discarded) != nil || discarded.Status != entity.SportDraftDiscarded {
		t.Fatalf("丢弃草稿异常: HTTP %d / code %d / body=%s", w.Code, env.Code, string(env.Data))
	}
	if adviceRecordCountHTTP(t, hs.db, hs.alice.ID) != 1 {
		t.Fatalf("丢弃草稿不应新增建议历史")
	}

	w, env = doHealthJSON(t, hs.router, http.MethodGet, "/api/v1/sport/recommendations?page=1&pageSize=10", aliceToken, nil)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("列表 = HTTP %d / code %d", w.Code, env.Code)
	}
	if err := json.Unmarshal(env.Data, &page); err != nil {
		t.Fatalf("解析列表失败: %v", err)
	}
	if page.Total != 1 || len(page.List) != 1 || page.Page != 1 || page.PageSize != 10 {
		t.Fatalf("列表分页异常: %+v", page)
	}
	var summary map[string]json.RawMessage
	if err := json.Unmarshal(page.List[0], &summary); err != nil {
		t.Fatalf("解析摘要失败: %v", err)
	}
	if _, ok := summary["plan"]; ok {
		t.Fatalf("列表不应返回 plan")
	}
	if _, ok := summary["healthSnapshot"]; ok {
		t.Fatalf("列表不应返回 healthSnapshot")
	}
	var summaryID string
	if err := json.Unmarshal(summary["id"], &summaryID); err != nil || summaryID != *confirmed.ID {
		t.Fatalf("列表 id = %q, want %q", summaryID, *confirmed.ID)
	}

	detailPath := "/api/v1/sport/recommendations/" + *confirmed.ID
	w, env = doHealthJSON(t, hs.router, http.MethodGet, detailPath, aliceToken, nil)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("详情 = HTTP %d / code %d", w.Code, env.Code)
	}
	var detail sportRecommendationHTTPData
	if err := json.Unmarshal(env.Data, &detail); err != nil {
		t.Fatalf("解析详情失败: %v", err)
	}
	if detail.ID == nil || *detail.ID != *confirmed.ID || len(detail.Plan) != 1 || detail.Plan[0].WeeklyFrequency != created.Plan[0].WeeklyFrequency {
		t.Fatalf("详情与生成不一致: %+v", detail)
	}
	if detail.HealthSnapshot == nil || len(detail.HealthSnapshot.Metrics) == 0 {
		t.Fatalf("详情缺少快照")
	}

	if _, env = doHealthJSON(t, hs.router, http.MethodGet, detailPath, bobToken, nil); env.Code != 50002 {
		t.Fatalf("跨用户详情 code = %d, want 50002", env.Code)
	}
	w, env = doHealthJSON(t, hs.router, http.MethodGet, "/api/v1/sport/recommendations", bobToken, nil)
	if err := json.Unmarshal(env.Data, &page); err != nil {
		t.Fatalf("解析 bob 列表失败: %v", err)
	}
	if page.Total != 0 || len(page.List) != 0 {
		t.Fatalf("bob 看到他人建议: %+v", page)
	}
	if adviceRecordCountHTTP(t, hs.db, hs.bob.ID) != 0 {
		t.Fatalf("alice 的生成写到了 bob 名下")
	}
}

func TestHTTPSportRecommendationRiskBranchesAndValidation(t *testing.T) {
	hs := newAdviceHarness(t)
	aliceToken := hs.login("sport_advice_http_a")
	charlieToken := hs.login("sport_advice_http_c")

	w, env := doHealthJSON(t, hs.router, http.MethodPost, "/api/v1/sport/recommendations", aliceToken,
		map[string]any{"healthDataConsent": true, "symptomFlags": []string{"chest_pain"}})
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("高风险生成 = HTTP %d / code %d", w.Code, env.Code)
	}
	var high sportRecommendationHTTPData
	if err := json.Unmarshal(env.Data, &high); err != nil {
		t.Fatalf("解析高风险结果失败: %v", err)
	}
	if high.RiskLevel != "high" || !high.SeekMedicalAttention || len(high.Plan) != 0 {
		t.Fatalf("高风险结果异常: %+v", high)
	}
	if len(high.SymptomFlags) != 1 || high.SymptomFlags[0] != "chest_pain" {
		t.Fatalf("症状标记未回显: %+v", high.SymptomFlags)
	}
	foundCritical := false
	for _, warn := range high.Warnings {
		if warn.Code == "symptom_high_risk" && warn.Level == "critical" {
			foundCritical = true
		}
	}
	if !foundCritical {
		t.Fatalf("缺少 critical 安全提示: %+v", high.Warnings)
	}

	w, env = doHealthJSON(t, hs.router, http.MethodPost, "/api/v1/sport/recommendations", charlieToken, map[string]any{"healthDataConsent": true})
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("charlie 生成 = HTTP %d / code %d", w.Code, env.Code)
	}
	var unknown sportRecommendationHTTPData
	if err := json.Unmarshal(env.Data, &unknown); err != nil {
		t.Fatalf("解析 unknown 失败: %v", err)
	}
	if unknown.RiskLevel != "unknown" || len(unknown.Plan) != 0 || unknown.Saved || unknown.ID != nil {
		t.Fatalf("无配置结果异常: %+v", unknown)
	}
	if adviceRecordCountHTTP(t, hs.db, hs.charlie.ID) != 0 {
		t.Fatalf("无配置请求写入了建议")
	}

	if !strings.Contains(string(env.Data), "\"symptomFlags\":null") {
		t.Fatalf("省略症状应返回 null: %s", string(env.Data))
	}
	w, env = doHealthJSON(t, hs.router, http.MethodPost, "/api/v1/sport/recommendations", aliceToken, map[string]any{"healthDataConsent": true, "symptomFlags": []string{}})
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("显式空症状 = HTTP %d / code %d", w.Code, env.Code)
	}
	if !strings.Contains(string(env.Data), "\"symptomFlags\":[]") {
		t.Fatalf("显式空数组应返回 []: %s", string(env.Data))
	}

	before := adviceRecordCountHTTP(t, hs.db, hs.alice.ID)
	for _, body := range []map[string]any{
		{"healthDataConsent": true, "symptomFlags": []string{"cancer"}},
		{"healthDataConsent": true, "symptomFlags": []string{""}},
	} {
		_, env = doHealthJSON(t, hs.router, http.MethodPost, "/api/v1/sport/recommendations", aliceToken, body)
		if env.Code != 10001 {
			t.Fatalf("非法症状 code = %d, want 10001", env.Code)
		}
	}
	if after := adviceRecordCountHTTP(t, hs.db, hs.alice.ID); after != before {
		t.Fatalf("非法症状写入了建议: before=%d after=%d", before, after)
	}

	for _, field := range []string{"id", "userId", "user_id", "generatedAt", "generated_at", "riskLevel", "healthSnapshot"} {
		body := map[string]any{"healthDataConsent": true, "symptomFlags": []string{}, field: "999999"}
		w, env = doHealthJSON(t, hs.router, http.MethodPost, "/api/v1/sport/recommendations", aliceToken, body)
		if w.Code != http.StatusOK || env.Code != 10001 {
			t.Fatalf("保护字段 %s = HTTP %d / code %d, want 200/10001", field, w.Code, env.Code)
		}
	}
	if adviceRecordCountHTTP(t, hs.db, hs.alice.ID) != before {
		t.Fatalf("保护字段请求写入了建议")
	}

	if _, env = doHealthJSON(t, hs.router, http.MethodGet, "/api/v1/sport/recommendations/999999", aliceToken, nil); env.Code != 50002 {
		t.Fatalf("不存在详情 code = %d, want 50002", env.Code)
	}
	if _, env = doHealthJSON(t, hs.router, http.MethodGet, "/api/v1/sport/recommendations/abc", aliceToken, nil); env.Code != 10001 {
		t.Fatalf("非法 id code = %d, want 10001", env.Code)
	}
}

func TestHTTPSportRecommendationSaveFailureNoLeak(t *testing.T) {
	hs := newAdviceHarness(t)
	aliceToken := hs.login("sport_advice_http_a")

	callbackName := "test:fail_http_recommendation_insert"
	if err := hs.db.Callback().Create().Before("gorm:create").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement != nil && tx.Statement.Table == "sport_recommendation" {
			tx.AddError(errors.New("forced insert failure at 127.0.0.1"))
		}
	}); err != nil {
		t.Fatalf("注册回调失败: %v", err)
	}
	defer func() { _ = hs.db.Callback().Create().Remove(callbackName) }()

	w, env := doHealthJSON(t, hs.router, http.MethodPost, "/api/v1/sport/recommendations", aliceToken, map[string]any{"healthDataConsent": true})
	if w.Code != http.StatusOK || env.Code != 10004 {
		t.Fatalf("保存失败 = HTTP %d / code %d, want 200/10004", w.Code, env.Code)
	}
	if env.Message != "服务器内部错误" {
		t.Fatalf("错误文案泄露内部信息: %q", env.Message)
	}
	body := strings.ToLower(string(w.Body.Bytes()))
	for _, leak := range []string{"insert", "sport_recommendation", "sql", "127.0.0.1", "forced"} {
		if strings.Contains(body, leak) {
			t.Fatalf("错误响应泄露 %q: %s", leak, body)
		}
	}
	if adviceRecordCountHTTP(t, hs.db, hs.alice.ID) != 0 {
		t.Fatalf("保存失败仍写入记录")
	}
}
