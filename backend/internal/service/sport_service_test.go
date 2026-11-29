package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"gorm.io/gorm"

	"ai_health/internal/consts"
	"ai_health/internal/dto/request"
	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/repository"
	"ai_health/internal/service"
)

func TestSportConfigCreateUpdateAndIsolation(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedHealthUser(t, db, "sport_alice")
	bob := seedHealthUser(t, db, "sport_bob")
	walking := mustSportType(t, db, "walking", "步行", 1)
	running := mustSportType(t, db, "running", "跑步", 1)

	svc := service.NewSportService(repository.NewSportRepo(db), nil, nil)
	ctx := context.Background()

	cfg, err := svc.GetConfig(ctx, alice.ID)
	if err != nil || cfg != nil {
		t.Fatalf("未配置时 GetConfig = (%+v, %v), want (nil, nil)", cfg, err)
	}

	limitations := "膝部不适时降低强度"
	req := request.SportConfigReq{
		Goal:             sportString(entity.SportGoalGeneralHealth),
		Experience:       sportString(entity.SportExperienceBeginner),
		WeeklyTarget:     sportUint8(3),
		SessionMinutes:   sportUint16(30),
		PreferredTypeIDs: []uint64{walking.ID, running.ID},
		Limitations:      &limitations,
	}
	saved, err := svc.SaveConfig(ctx, alice.ID, req)
	if err != nil {
		t.Fatalf("首次创建配置失败: %v", err)
	}
	if saved.ID == 0 || saved.UserID != alice.ID {
		t.Fatalf("首次创建配置归属错误: %+v", saved)
	}
	if saved.Goal != entity.SportGoalGeneralHealth || saved.Experience != entity.SportExperienceBeginner {
		t.Fatalf("配置枚举未保存: %+v", saved)
	}
	if saved.WeeklyTarget != 3 || saved.SessionMinutes != 30 {
		t.Fatalf("配置数值未保存: %+v", saved)
	}
	if len(saved.PreferredTypeIDs) != 2 || saved.PreferredTypeIDs[0] != walking.ID {
		t.Fatalf("偏好类型未按顺序保存: %+v", saved.PreferredTypeIDs)
	}
	if saved.Limitations == nil || *saved.Limitations != limitations {
		t.Fatalf("运动限制未保存: %+v", saved.Limitations)
	}

	// 重复 PUT 是整体替换：省略的可选字段被清空，不能用零值猜字段。
	update := request.SportConfigReq{
		Goal:           sportString(entity.SportGoalLoseWeight),
		Experience:     sportString(entity.SportExperienceIntermediate),
		WeeklyTarget:   sportUint8(5),
		SessionMinutes: sportUint16(45),
	}
	updated, err := svc.SaveConfig(ctx, alice.ID, update)
	if err != nil {
		t.Fatalf("更新配置失败: %v", err)
	}
	if updated.ID != saved.ID {
		t.Fatalf("更新配置不应新建记录: old=%d new=%d", saved.ID, updated.ID)
	}
	if updated.Goal != entity.SportGoalLoseWeight || updated.WeeklyTarget != 5 || updated.SessionMinutes != 45 {
		t.Fatalf("更新配置未生效: %+v", updated)
	}
	if updated.PreferredTypeIDs != nil || updated.Limitations != nil {
		t.Fatalf("更新时省略可选字段应清空: preferred=%v limitations=%v", updated.PreferredTypeIDs, updated.Limitations)
	}
	if updated.CreatedAt.IsZero() || updated.UpdatedAt.IsZero() {
		t.Fatalf("配置时间字段为空: %+v", updated)
	}

	// 另一个用户独立创建，不影响 alice。
	bobSaved, err := svc.SaveConfig(ctx, bob.ID, req)
	if err != nil {
		t.Fatalf("bob 创建配置失败: %v", err)
	}
	if bobSaved.ID == saved.ID || bobSaved.UserID != bob.ID {
		t.Fatalf("跨用户配置复用了记录: %+v", bobSaved)
	}
	aliceAgain, err := svc.GetConfig(ctx, alice.ID)
	if err != nil || aliceAgain == nil || aliceAgain.ID != saved.ID || aliceAgain.Goal != entity.SportGoalLoseWeight {
		t.Fatalf("bob 写入影响了 alice: (%+v, %v)", aliceAgain, err)
	}
	bobAgain, err := svc.GetConfig(ctx, bob.ID)
	if err != nil || bobAgain == nil || bobAgain.ID != bobSaved.ID {
		t.Fatalf("bob 配置读取错误: (%+v, %v)", bobAgain, err)
	}

	// 数据库层唯一约束：一人只能有一条当前配置。
	dup := &entity.SportUserConfig{
		UserID:         alice.ID,
		Goal:           entity.SportGoalGeneralHealth,
		Experience:     entity.SportExperienceNone,
		WeeklyTarget:   1,
		SessionMinutes: 10,
	}
	if err := db.Create(dup).Error; err == nil {
		t.Fatalf("同一用户创建第二条配置应被唯一索引拒绝")
	}
}

func TestSportConfigValidation(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	alice := seedHealthUser(t, db, "sport_validation")
	walking := mustSportType(t, db, "walking", "步行", 1)
	running := mustSportType(t, db, "running", "跑步", 1)
	svc := service.NewSportService(repository.NewSportRepo(db), nil, nil)
	ctx := context.Background()

	valid := request.SportConfigReq{
		Goal:             sportString(entity.SportGoalGeneralHealth),
		Experience:       sportString(entity.SportExperienceBeginner),
		WeeklyTarget:     sportUint8(3),
		SessionMinutes:   sportUint16(30),
		PreferredTypeIDs: []uint64{walking.ID},
	}

	if _, err := svc.GetConfig(ctx, 0); !errors.Is(err, errcode.ErrUnauthorized) {
		t.Fatalf("GetConfig(0) 错误 = %v, want 20001", err)
	}
	if _, err := svc.SaveConfig(ctx, 0, valid); !errors.Is(err, errcode.ErrUnauthorized) {
		t.Fatalf("SaveConfig(0) 错误 = %v, want 20001", err)
	}

	tooMany := make([]uint64, 0, 6)
	for i := 0; i < 6; i++ {
		tooMany = append(tooMany, uint64(100+i))
	}
	cases := []struct {
		name string
		req  request.SportConfigReq
		want *errcode.Error
	}{
		{"缺少目标", withSportGoal(valid, nil), errcode.ErrInvalidParam},
		{"目标为空", withSportGoal(valid, sportString("  ")), errcode.ErrInvalidParam},
		{"目标不合法", withSportGoal(valid, sportString("build_muscle")), errcode.ErrInvalidParam},
		{"缺少经验", withSportExperience(valid, nil), errcode.ErrInvalidParam},
		{"经验不合法", withSportExperience(valid, sportString("expert")), errcode.ErrInvalidParam},
		{"缺少每周天数", withSportWeekly(valid, nil), errcode.ErrInvalidParam},
		{"每周天数为0", withSportWeekly(valid, sportUint8(0)), errcode.ErrInvalidParam},
		{"每周天数超限", withSportWeekly(valid, sportUint8(8)), errcode.ErrInvalidParam},
		{"缺少时长", withSportMinutes(valid, nil), errcode.ErrInvalidParam},
		{"时长过短", withSportMinutes(valid, sportUint16(9)), errcode.ErrInvalidParam},
		{"时长过长", withSportMinutes(valid, sportUint16(121)), errcode.ErrInvalidParam},
		{"偏好过多", withSportPreferred(valid, tooMany), errcode.ErrInvalidParam},
		{"偏好ID为0", withSportPreferred(valid, []uint64{0}), errcode.ErrInvalidParam},
		{"偏好重复", withSportPreferred(valid, []uint64{walking.ID, walking.ID}), errcode.ErrInvalidParam},
		{"限制过长", withSportLimitations(valid, strings.Repeat("a", 501)), errcode.ErrInvalidParam},
		{"偏好类型不存在", withSportPreferred(valid, []uint64{999999}), errcode.ErrSportPreferenceTypeInvalid},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.SaveConfig(ctx, alice.ID, tc.req); !errors.Is(err, tc.want) {
				t.Fatalf("错误 = %v, want %d", err, tc.want.Code)
			}
		})
	}

	// 已存在配置时，非法更新不能改动旧值。
	if _, err := svc.SaveConfig(ctx, alice.ID, valid); err != nil {
		t.Fatalf("写入基础配置失败: %v", err)
	}
	if _, err := svc.SaveConfig(ctx, alice.ID, withSportPreferred(valid, []uint64{running.ID, 999999})); !errors.Is(err, errcode.ErrSportPreferenceTypeInvalid) {
		t.Fatalf("非法偏好错误 = %v, want 50003", err)
	}
	again, err := svc.GetConfig(ctx, alice.ID)
	if err != nil || again == nil || len(again.PreferredTypeIDs) != 1 || again.PreferredTypeIDs[0] != walking.ID {
		t.Fatalf("非法更新改动了旧配置: (%+v, %v)", again, err)
	}
}

func TestSportDictionaryReadsAndCache(t *testing.T) {
	db := openSvcDB(t)
	resetSvcTables(t, db)
	walking := mustSportType(t, db, "walking", "步行", 1)
	running := mustSportType(t, db, "running", "跑步", 1)
	mustSportType(t, db, "disabled", "停用类型", 0)

	mustCreateSportInfo(t, db, walking.ID, "早晨", 1)
	mustCreateSportInfo(t, db, running.ID, "傍晚", 1)
	mustCreateSportInfo(t, db, walking.ID, "停用建议", 0)
	mustCreateSportDisease(t, db, running.ID, "高血压", 2)
	mustCreateSportDisease(t, db, walking.ID, "膝关节损伤", 3)

	svc := service.NewSportService(repository.NewSportRepo(db), nil, nil)
	ctx := context.Background()

	types, err := svc.ListTypes(ctx)
	if err != nil || len(types) != 2 {
		t.Fatalf("ListTypes = (%d, %v), want 2 个启用类型", len(types), err)
	}
	for _, item := range types {
		if item.Status != consts.StatusEnabled {
			t.Fatalf("ListTypes 返回停用类型: %+v", item)
		}
	}

	infos, total, err := svc.ListInfos(ctx, request.SportQuery{TypeCode: "walking"})
	if err != nil || total != 1 || len(infos) != 1 {
		t.Fatalf("ListInfos(walking) = (%d/%d, %v), want 1/1", len(infos), total, err)
	}
	if infos[0].SportTypeID != walking.ID {
		t.Fatalf("ListInfos 类型错误: %+v", infos[0])
	}
	infos, total, err = svc.ListInfos(ctx, request.SportQuery{TypeCode: "disabled"})
	if err != nil || total != 0 || len(infos) != 0 {
		t.Fatalf("停用类型不应返回建议: (%d/%d, %v)", len(infos), total, err)
	}
	infos, total, err = svc.ListInfos(ctx, request.SportQuery{TypeCode: "unknown"})
	if err != nil || total != 0 || len(infos) != 0 {
		t.Fatalf("未知类型不应报错: (%d/%d, %v)", len(infos), total, err)
	}

	diseases, total, err := svc.ListDiseases(ctx, request.DiseaseQuery{DiseaseName: "血压"})
	if err != nil || total != 1 || len(diseases) != 1 || diseases[0].DiseaseName != "高血压" {
		t.Fatalf("ListDiseases(name) = (%+v/%d, %v)", diseases, total, err)
	}
	diseases, total, err = svc.ListDiseases(ctx, request.DiseaseQuery{RiskLevel: sportUint8(3)})
	if err != nil || total != 1 || len(diseases) != 1 || diseases[0].DiseaseName != "膝关节损伤" {
		t.Fatalf("ListDiseases(risk) = (%+v/%d, %v)", diseases, total, err)
	}
	if _, _, err := svc.ListDiseases(ctx, request.DiseaseQuery{RiskLevel: sportUint8(4)}); !errors.Is(err, errcode.ErrInvalidParam) {
		t.Fatalf("非法风险等级错误 = %v, want 10001", err)
	}

	// 公共字典缓存：新写入不会立即出现在缓存中，删除 key 后回源。
	store := newStore(t)
	cachedSvc := service.NewSportService(repository.NewSportRepo(db), store, nil)
	first, err := cachedSvc.ListTypes(ctx)
	if err != nil || len(first) != 2 {
		t.Fatalf("缓存服务首次 ListTypes = (%d, %v)", len(first), err)
	}
	mustSportType(t, db, "swimming", "游泳", 1)
	second, err := cachedSvc.ListTypes(ctx)
	if err != nil || len(second) != 2 {
		t.Fatalf("缓存命中应返回旧值: (%d, %v)", len(second), err)
	}
	if err := store.Del(ctx, consts.KeySportTypes); err != nil {
		t.Fatalf("删除运动类型缓存失败: %v", err)
	}
	third, err := cachedSvc.ListTypes(ctx)
	if err != nil || len(third) != 3 {
		t.Fatalf("缓存失效后应回源: (%d, %v)", len(third), err)
	}
}

func mustSportType(t *testing.T, db *gorm.DB, code, name string, status uint8) *entity.SportType {
	t.Helper()
	item := &entity.SportType{TypeCode: code, TypeName: name, Status: status}
	if err := db.Create(item).Error; err != nil {
		t.Fatalf("创建运动类型 %s 失败: %v", code, err)
	}
	// GORM 对带 default:1 的零值字段会写默认值，显式回写停用状态。
	if item.Status != status {
		if err := db.Model(item).Update("status", status).Error; err != nil {
			t.Fatalf("更新运动类型状态失败: %v", err)
		}
		item.Status = status
	}
	return item
}

func mustCreateSportInfo(t *testing.T, db *gorm.DB, typeID uint64, suitableTime string, status uint8) {
	t.Helper()
	item := &entity.SportInfo{SportTypeID: typeID, SuitableTime: &suitableTime, Status: status}
	if err := db.Create(item).Error; err != nil {
		t.Fatalf("创建运动建议失败: %v", err)
	}
	if item.Status != status {
		if err := db.Model(item).Update("status", status).Error; err != nil {
			t.Fatalf("更新运动建议状态失败: %v", err)
		}
		item.Status = status
	}
}

func mustCreateSportDisease(t *testing.T, db *gorm.DB, typeID uint64, name string, risk uint8) {
	t.Helper()
	item := &entity.SportDiseaseDetail{SportTypeID: typeID, DiseaseName: name, RiskLevel: &risk}
	if err := db.Create(item).Error; err != nil {
		t.Fatalf("创建疾病禁忌失败: %v", err)
	}
}

func sportString(v string) *string { return &v }
func sportUint8(v uint8) *uint8    { return &v }
func sportUint16(v uint16) *uint16 { return &v }

func withSportGoal(req request.SportConfigReq, v *string) request.SportConfigReq {
	req.Goal = v
	return req
}

func withSportExperience(req request.SportConfigReq, v *string) request.SportConfigReq {
	req.Experience = v
	return req
}

func withSportWeekly(req request.SportConfigReq, v *uint8) request.SportConfigReq {
	req.WeeklyTarget = v
	return req
}

func withSportMinutes(req request.SportConfigReq, v *uint16) request.SportConfigReq {
	req.SessionMinutes = v
	return req
}

func withSportPreferred(req request.SportConfigReq, v []uint64) request.SportConfigReq {
	req.PreferredTypeIDs = v
	return req
}

func withSportLimitations(req request.SportConfigReq, v string) request.SportConfigReq {
	req.Limitations = &v
	return req
}
