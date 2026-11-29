package router

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"ai_health/internal/config"
	"ai_health/internal/consts"
	"ai_health/internal/dto/request"
	"ai_health/internal/handler"
	"ai_health/internal/model/entity"
	jwtmgr "ai_health/internal/pkg/jwt"
	"ai_health/internal/repository"
	"ai_health/internal/service"
)

type sportConfigHTTPData struct {
	ID               string   `json:"id"`
	UserID           string   `json:"userId"`
	Goal             string   `json:"goal"`
	Experience       string   `json:"experience"`
	WeeklyTarget     uint8    `json:"weeklyTarget"`
	SessionMinutes   uint16   `json:"sessionMinutes"`
	PreferredTypeIDs []uint64 `json:"preferredTypeIds"`
	Limitations      *string  `json:"limitations"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        string   `json:"updatedAt"`
}

type sportPageHTTPData struct {
	List     []json.RawMessage `json:"list"`
	Total    int64             `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"pageSize"`
}

func TestHTTPSportConfigAndDictionary(t *testing.T) {
	db := openRouterDB(t)
	resetRouterTables(t, db)
	store := routerStore(t)
	ctx := context.Background()

	userRole := createRole(t, db, consts.RoleUser, "普通用户")
	alice := createUser(t, db, "sport_http_alice", userRole)
	bob := createUser(t, db, "sport_http_bob", userRole)

	running := &entity.SportType{TypeCode: "running", TypeName: "跑步", Status: consts.StatusEnabled}
	if err := db.Create(running).Error; err != nil {
		t.Fatalf("创建运动类型失败: %v", err)
	}
	disabled := &entity.SportType{TypeCode: "disabled_type", TypeName: "停用类型", Status: consts.StatusEnabled}
	if err := db.Create(disabled).Error; err != nil {
		t.Fatalf("创建停用类型失败: %v", err)
	}
	if err := db.Model(disabled).Update("status", consts.StatusDisabled).Error; err != nil {
		t.Fatalf("停用类型失败: %v", err)
	}
	info := &entity.SportInfo{SportTypeID: running.ID, Status: consts.StatusEnabled}
	if err := db.Create(info).Error; err != nil {
		t.Fatalf("创建运动建议字典失败: %v", err)
	}
	risk := uint8(2)
	disease := &entity.SportDiseaseDetail{SportTypeID: running.ID, DiseaseName: "高血压", RiskLevel: &risk}
	if err := db.Create(disease).Error; err != nil {
		t.Fatalf("创建疾病运动字典失败: %v", err)
	}

	tokens := jwtmgr.New("0123456789abcdef0123456789abcdef", "ai_health_test", time.Minute, time.Hour)
	authSvc := service.NewAuthService(
		repository.NewUserRepo(db),
		repository.NewRoleRepo(db),
		repository.NewMenuRepo(db),
		store,
		tokens,
	)
	sportSvc := service.NewSportService(repository.NewSportRepo(db), store, nil)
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
	r := New(cfg, h, tokens, store, authSvc)

	login := func(account string) string {
		out, err := authSvc.Login(ctx, &request.LoginReq{Account: account, Password: "Passw0rd!23"}, "10.9.0.2")
		if err != nil {
			t.Fatalf("%s 登录失败: %v", account, err)
		}
		return out.AccessToken
	}
	aliceToken := login("sport_http_alice")
	bobToken := login("sport_http_bob")

	// 未登录与无效令牌。
	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/v1/sport/config", nil},
		{http.MethodPut, "/api/v1/sport/config", map[string]any{"goal": "general_health", "experience": "beginner", "weeklyTarget": 3, "sessionMinutes": 30}},
		{http.MethodGet, "/api/v1/sport/types", nil},
	} {
		w, env := doHealthJSON(t, r, tc.method, tc.path, "", tc.body)
		if w.Code != http.StatusUnauthorized || env.Code != 20001 {
			t.Fatalf("%s %s 未登录响应 = HTTP %d / code %d, want 401 / 20001", tc.method, tc.path, w.Code, env.Code)
		}
	}
	w, env := doHealthJSON(t, r, http.MethodGet, "/api/v1/sport/config", "not-a-token", nil)
	if w.Code != http.StatusUnauthorized || env.Code != 20002 {
		t.Fatalf("无效 JWT 响应 = HTTP %d / code %d, want 401 / 20002", w.Code, env.Code)
	}

	// 未配置返回 code=0、data=null。
	w, env = doHealthJSON(t, r, http.MethodGet, "/api/v1/sport/config", aliceToken, nil)
	if w.Code != http.StatusOK || env.Code != 0 || string(env.Data) != "null" {
		t.Fatalf("未配置 GET = HTTP %d / code %d / data %s, want 200 / 0 / null", w.Code, env.Code, string(env.Data))
	}

	// 首次 PUT 创建。
	firstBody := map[string]any{
		"goal":             "lose_weight",
		"experience":       "beginner",
		"weeklyTarget":     3,
		"sessionMinutes":   30,
		"preferredTypeIds": []uint64{running.ID},
		"limitations":      "膝盖旧伤",
	}
	w, env = doHealthJSON(t, r, http.MethodPut, "/api/v1/sport/config", aliceToken, firstBody)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("首次 PUT = HTTP %d / code %d, body=%s", w.Code, env.Code, string(env.Data))
	}
	var created sportConfigHTTPData
	if err := json.Unmarshal(env.Data, &created); err != nil {
		t.Fatalf("解析配置失败: %v", err)
	}
	if created.ID == "" || created.UserID != strconv.FormatUint(alice.ID, 10) {
		t.Fatalf("首次 PUT 返回 id=%q userId=%q, want 非空 / %d", created.ID, created.UserID, alice.ID)
	}
	if created.Goal != "lose_weight" || created.Experience != "beginner" || created.WeeklyTarget != 3 || created.SessionMinutes != 30 {
		t.Fatalf("首次 PUT 字段不符: %+v", created)
	}
	if len(created.PreferredTypeIDs) != 1 || created.PreferredTypeIDs[0] != running.ID || created.Limitations == nil || *created.Limitations != "膝盖旧伤" {
		t.Fatalf("首次 PUT 偏好/限制不符: %+v", created)
	}
	createdAt := created.CreatedAt

	// 重复 PUT 更新且保持同一行；省略的可选字段被清空。
	secondBody := map[string]any{
		"goal":           "general_health",
		"experience":     "intermediate",
		"weeklyTarget":   4,
		"sessionMinutes": 45,
	}
	w, env = doHealthJSON(t, r, http.MethodPut, "/api/v1/sport/config", aliceToken, secondBody)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("重复 PUT = HTTP %d / code %d", w.Code, env.Code)
	}
	var updated sportConfigHTTPData
	if err := json.Unmarshal(env.Data, &updated); err != nil {
		t.Fatalf("解析更新配置失败: %v", err)
	}
	if updated.ID != created.ID || updated.CreatedAt != createdAt {
		t.Fatalf("重复 PUT 未保持同一行: first=%+v second=%+v", created, updated)
	}
	if updated.Goal != "general_health" || updated.Experience != "intermediate" || updated.WeeklyTarget != 4 || updated.SessionMinutes != 45 {
		t.Fatalf("重复 PUT 字段不符: %+v", updated)
	}
	if len(updated.PreferredTypeIDs) != 0 || updated.Limitations != nil {
		t.Fatalf("省略的可选字段应清空: %+v", updated)
	}

	// 用户隔离：bob 看不到 alice 的配置，写入不影响 alice。
	w, env = doHealthJSON(t, r, http.MethodGet, "/api/v1/sport/config", bobToken, nil)
	if env.Code != 0 || string(env.Data) != "null" {
		t.Fatalf("bob 未配置 GET = code %d / data %s, want 0 / null", env.Code, string(env.Data))
	}
	bobBody := map[string]any{"goal": "improve_endurance", "experience": "advanced", "weeklyTarget": 5, "sessionMinutes": 60}
	w, env = doHealthJSON(t, r, http.MethodPut, "/api/v1/sport/config", bobToken, bobBody)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("bob PUT = HTTP %d / code %d", w.Code, env.Code)
	}
	var bobConfig sportConfigHTTPData
	_ = json.Unmarshal(env.Data, &bobConfig)
	if bobConfig.UserID != strconv.FormatUint(bob.ID, 10) {
		t.Fatalf("bob 配置 userId=%q, want %d", bobConfig.UserID, bob.ID)
	}
	_, env = doHealthJSON(t, r, http.MethodGet, "/api/v1/sport/config", aliceToken, nil)
	var aliceAfter sportConfigHTTPData
	_ = json.Unmarshal(env.Data, &aliceAfter)
	if aliceAfter.ID != created.ID || aliceAfter.Goal != "general_health" {
		t.Fatalf("bob 写入污染 alice 配置: %+v", aliceAfter)
	}

	// 客户端不能修改保护字段。
	for _, field := range []string{"id", "userId", "user_id", "createdAt", "created_at", "updatedAt", "updated_at"} {
		body := map[string]any{
			"goal": "general_health", "experience": "intermediate",
			"weeklyTarget": 4, "sessionMinutes": 45,
			field: "999999",
		}
		w, env = doHealthJSON(t, r, http.MethodPut, "/api/v1/sport/config", aliceToken, body)
		if w.Code != http.StatusOK || env.Code != 10001 {
			t.Fatalf("保护字段 %s 响应 = HTTP %d / code %d, want 200 / 10001", field, w.Code, env.Code)
		}
	}
	_, env = doHealthJSON(t, r, http.MethodGet, "/api/v1/sport/config", aliceToken, nil)
	var protectedAfter sportConfigHTTPData
	_ = json.Unmarshal(env.Data, &protectedAfter)
	if protectedAfter.ID != created.ID || protectedAfter.Goal != "general_health" {
		t.Fatalf("保护字段请求改变了配置: %+v", protectedAfter)
	}

	// 非法参数。
	invalidCases := []struct {
		name string
		body any
		code int
	}{
		{"非法目标", map[string]any{"goal": "unknown_goal", "experience": "beginner", "weeklyTarget": 3, "sessionMinutes": 30}, 10001},
		{"缺少经验", map[string]any{"goal": "general_health", "weeklyTarget": 3, "sessionMinutes": 30}, 10001},
		{"每周天数超限", map[string]any{"goal": "general_health", "experience": "beginner", "weeklyTarget": 8, "sessionMinutes": 30}, 10001},
		{"单次时长过短", map[string]any{"goal": "general_health", "experience": "beginner", "weeklyTarget": 3, "sessionMinutes": 9}, 10001},
		{"偏好类型不存在", map[string]any{"goal": "general_health", "experience": "beginner", "weeklyTarget": 3, "sessionMinutes": 30, "preferredTypeIds": []uint64{999999}}, 50003},
		{"偏好类型停用", map[string]any{"goal": "general_health", "experience": "beginner", "weeklyTarget": 3, "sessionMinutes": 30, "preferredTypeIds": []uint64{disabled.ID}}, 50003},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			w, env := doHealthJSON(t, r, http.MethodPut, "/api/v1/sport/config", aliceToken, tc.body)
			if w.Code != http.StatusOK || env.Code != tc.code {
				t.Fatalf("响应 = HTTP %d / code %d, want 200 / %d", w.Code, env.Code, tc.code)
			}
		})
	}

	// 公共字典只读接口。
	w, env = doHealthJSON(t, r, http.MethodGet, "/api/v1/sport/types", aliceToken, nil)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("types = HTTP %d / code %d", w.Code, env.Code)
	}
	var types []struct {
		ID       string `json:"id"`
		TypeCode string `json:"typeCode"`
	}
	if err := json.Unmarshal(env.Data, &types); err != nil {
		t.Fatalf("解析 types 失败: %v", err)
	}
	if len(types) != 1 || types[0].TypeCode != "running" {
		t.Fatalf("types = %+v, want 仅启用的 running", types)
	}

	w, env = doHealthJSON(t, r, http.MethodGet, "/api/v1/sport/infos?typeCode=running", aliceToken, nil)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("infos = HTTP %d / code %d", w.Code, env.Code)
	}
	var page sportPageHTTPData
	if err := json.Unmarshal(env.Data, &page); err != nil {
		t.Fatalf("解析 infos 失败: %v", err)
	}
	if page.Total != 1 || len(page.List) != 1 || page.Page != 1 || page.PageSize != 10 {
		t.Fatalf("infos 分页不符: total=%d len=%d page=%d size=%d", page.Total, len(page.List), page.Page, page.PageSize)
	}
	_, env = doHealthJSON(t, r, http.MethodGet, "/api/v1/sport/infos?typeCode=missing", aliceToken, nil)
	if env.Code != 0 {
		t.Fatalf("未知 typeCode code=%d, want 0", env.Code)
	}
	var emptyPage sportPageHTTPData
	if err := json.Unmarshal(env.Data, &emptyPage); err != nil {
		t.Fatalf("解析空 infos 失败: %v", err)
	}
	if emptyPage.Total != 0 || len(emptyPage.List) != 0 {
		t.Fatalf("未知 typeCode 应返回空分页: %+v", emptyPage)
	}

	w, env = doHealthJSON(t, r, http.MethodGet, "/api/v1/sport/diseases?diseaseName=高血压&riskLevel=2", aliceToken, nil)
	if w.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("diseases = HTTP %d / code %d", w.Code, env.Code)
	}
	if err := json.Unmarshal(env.Data, &page); err != nil {
		t.Fatalf("解析 diseases 失败: %v", err)
	}
	if page.Total != 1 || len(page.List) != 1 {
		t.Fatalf("diseases 过滤结果 = total %d / len %d, want 1 / 1", page.Total, len(page.List))
	}
}
