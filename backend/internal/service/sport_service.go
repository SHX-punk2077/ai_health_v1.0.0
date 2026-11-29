package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"ai_health/internal/consts"
	"ai_health/internal/dto/request"
	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/cache"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/repository"
)

// SportService 运动字典、用户运动配置与运动建议。
//
// 建议生成走 SportRiskService 的分析结果，不在此重复健康读取或风险阈值。
// 用户配置与个人运动建议不进入 Redis 缓存，只有公共运动类型字典使用短 TTL 缓存。
type SportService struct {
	repo  *repository.SportRepo
	store *cache.Store
	risk  sportRiskAnalyzer
}

// sportRiskAnalyzer 是运动建议生成所需的健康风险分析入口。
// 抽象为接口后，测试可以用计数替身证明未授权请求不会触发任何健康数据读取。
type sportRiskAnalyzer interface {
	Analyze(context.Context, uint64, SportRiskInput) (*SportAnalysis, error)
}

// NewSportService 注入配置仓库、公共字典缓存与运动风险评估服务。
// risk 为 nil 时配置/字典接口仍可用，但建议生成会明确报内部错误，不会退化成无分析结果的成功响应。
func NewSportService(repo *repository.SportRepo, store *cache.Store, risk sportRiskAnalyzer) *SportService {
	return &SportService{repo: repo, store: store, risk: risk}
}

const sportTypesCacheTTL = time.Hour

var sportGoals = map[string]struct{}{
	entity.SportGoalLoseWeight:         {},
	entity.SportGoalImproveEndurance:   {},
	entity.SportGoalGeneralHealth:      {},
	entity.SportGoalImproveFlexibility: {},
}

var sportExperiences = map[string]struct{}{
	entity.SportExperienceNone:         {},
	entity.SportExperienceBeginner:     {},
	entity.SportExperienceIntermediate: {},
	entity.SportExperienceAdvanced:     {},
}

// ListTypes 公共运动类型字典，只返回启用项；Redis 故障时回源数据库。
func (s *SportService) ListTypes(ctx context.Context) ([]entity.SportType, error) {
	if s.cacheReady() {
		var cached []entity.SportType
		if s.store.GetJSON(ctx, consts.KeySportTypes, &cached) {
			if cached == nil {
				cached = []entity.SportType{}
			}
			return cached, nil
		}
	}

	list, err := s.repo.ListTypes(ctx)
	if err != nil {
		return nil, internalError(err)
	}
	if list == nil {
		list = []entity.SportType{}
	}
	if s.cacheReady() {
		_ = s.store.SetJSON(ctx, consts.KeySportTypes, list, sportTypesCacheTTL)
	}
	return list, nil
}

// ListInfos 公共运动建议字典，可按 typeCode 过滤；只返回启用项。
func (s *SportService) ListInfos(ctx context.Context, q request.SportQuery) ([]entity.SportInfo, int64, error) {
	q.Normalize()
	status := uint8(consts.StatusEnabled)

	var typeID *uint64
	if code := strings.TrimSpace(q.TypeCode); code != "" {
		t, err := s.enabledTypeByCode(ctx, code)
		if err != nil {
			return nil, 0, err
		}
		if t == nil {
			return []entity.SportInfo{}, 0, nil
		}
		typeID = &t.ID
	}

	list, total, err := s.repo.ListInfos(ctx, typeID, &status, q.Offset(), q.PageSize)
	if err != nil {
		return nil, 0, internalError(err)
	}
	if list == nil {
		list = []entity.SportInfo{}
	}
	return list, total, nil
}

// ListDiseases 公共疾病运动禁忌字典，支持疾病名、typeCode、风险等级过滤。
func (s *SportService) ListDiseases(ctx context.Context, q request.DiseaseQuery) ([]entity.SportDiseaseDetail, int64, error) {
	q.Normalize()
	if q.RiskLevel != nil && (*q.RiskLevel < 1 || *q.RiskLevel > 3) {
		return nil, 0, errcode.ErrInvalidParam.WithMsg("风险等级仅支持 1、2、3")
	}

	filter := repository.DiseaseFilter{
		Name:      strings.TrimSpace(q.DiseaseName),
		RiskLevel: q.RiskLevel,
	}
	if code := strings.TrimSpace(q.TypeCode); code != "" {
		t, err := s.enabledTypeByCode(ctx, code)
		if err != nil {
			return nil, 0, err
		}
		if t == nil {
			return []entity.SportDiseaseDetail{}, 0, nil
		}
		filter.TypeID = &t.ID
	}

	list, total, err := s.repo.ListDiseases(ctx, filter, q.Offset(), q.PageSize)
	if err != nil {
		return nil, 0, internalError(err)
	}
	if list == nil {
		list = []entity.SportDiseaseDetail{}
	}
	return list, total, nil
}

// GetConfig 读取当前用户配置；未配置返回 (nil, nil)，由 Handler 输出 data:null。
// 查询条件只有 JWT uid，不存在按 id 查询其他用户配置的入口。
func (s *SportService) GetConfig(ctx context.Context, uid uint64) (*entity.SportUserConfig, error) {
	if uid == 0 {
		return nil, errcode.ErrUnauthorized
	}
	cfg, err := s.repo.GetUserConfig(ctx, uid)
	if err != nil {
		return nil, internalError(err)
	}
	return cfg, nil
}

// SaveConfig 首次创建、之后按 user_id 整体更新。字段白名单在 repository 的
// ON CONFLICT 更新列中固定，user_id / created_at 不会被客户端覆盖。
func (s *SportService) SaveConfig(ctx context.Context, uid uint64, req request.SportConfigReq) (*entity.SportUserConfig, error) {
	if uid == 0 {
		return nil, errcode.ErrUnauthorized
	}

	cfg, err := parseSportConfig(req)
	if err != nil {
		return nil, err
	}
	cfg.UserID = uid

	if len(cfg.PreferredTypeIDs) > 0 {
		types, err := s.repo.ListTypesByIDs(ctx, cfg.PreferredTypeIDs)
		if err != nil {
			return nil, internalError(err)
		}
		if len(types) != len(cfg.PreferredTypeIDs) {
			return nil, errcode.ErrSportPreferenceTypeInvalid
		}
	}

	if err := s.repo.UpsertUserConfig(ctx, cfg); err != nil {
		return nil, internalError(err)
	}
	// 统一以数据库值为准返回，包含数据库生成的 id/created_at/updated_at。
	saved, err := s.repo.GetUserConfig(ctx, uid)
	if err != nil {
		return nil, internalError(err)
	}
	if saved == nil {
		return nil, internalError(nil)
	}
	return saved, nil
}

func (s *SportService) enabledTypeByCode(ctx context.Context, code string) (*entity.SportType, error) {
	t, err := s.repo.GetTypeByCode(ctx, code)
	if err != nil {
		return nil, internalError(err)
	}
	if t == nil || t.Status != consts.StatusEnabled {
		return nil, nil
	}
	return t, nil
}

func (s *SportService) cacheReady() bool {
	return s.store != nil && s.store.Client() != nil
}

func parseSportConfig(req request.SportConfigReq) (*entity.SportUserConfig, error) {
	if req.Goal == nil || strings.TrimSpace(*req.Goal) == "" {
		return nil, errcode.ErrInvalidParam.WithMsg("运动目标不能为空")
	}
	goal := strings.TrimSpace(*req.Goal)
	if _, ok := sportGoals[goal]; !ok {
		return nil, errcode.ErrInvalidParam.WithMsg("运动目标不合法")
	}

	if req.Experience == nil || strings.TrimSpace(*req.Experience) == "" {
		return nil, errcode.ErrInvalidParam.WithMsg("运动经验不能为空")
	}
	experience := strings.TrimSpace(*req.Experience)
	if _, ok := sportExperiences[experience]; !ok {
		return nil, errcode.ErrInvalidParam.WithMsg("运动经验不合法")
	}

	if req.WeeklyTarget == nil {
		return nil, errcode.ErrInvalidParam.WithMsg("每周运动天数不能为空")
	}
	if *req.WeeklyTarget < 1 || *req.WeeklyTarget > 7 {
		return nil, errcode.ErrInvalidParam.WithMsg("每周运动天数必须在 1-7 之间")
	}

	if req.SessionMinutes == nil {
		return nil, errcode.ErrInvalidParam.WithMsg("单次运动时长不能为空")
	}
	if *req.SessionMinutes < 10 || *req.SessionMinutes > 120 {
		return nil, errcode.ErrInvalidParam.WithMsg("单次运动时长必须在 10-120 分钟之间")
	}

	ids, err := normalizePreferredTypeIDs(req.PreferredTypeIDs)
	if err != nil {
		return nil, err
	}

	var limitations *string
	if req.Limitations != nil {
		text := strings.TrimSpace(*req.Limitations)
		if text != "" {
			if utf8.RuneCountInString(text) > 500 {
				return nil, errcode.ErrInvalidParam.WithMsg("运动限制最多 500 个字符")
			}
			limitations = &text
		}
	}

	return &entity.SportUserConfig{
		Goal:             goal,
		Experience:       experience,
		WeeklyTarget:     *req.WeeklyTarget,
		SessionMinutes:   *req.SessionMinutes,
		PreferredTypeIDs: ids,
		Limitations:      limitations,
	}, nil
}

func normalizePreferredTypeIDs(raw []uint64) ([]uint64, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) > 5 {
		return nil, errcode.ErrInvalidParam.WithMsg("运动偏好最多选择 5 项")
	}
	seen := make(map[uint64]struct{}, len(raw))
	ids := make([]uint64, 0, len(raw))
	for _, id := range raw {
		if id == 0 {
			return nil, errcode.ErrInvalidParam.WithMsg("运动偏好类型 ID 不合法")
		}
		if _, ok := seen[id]; ok {
			return nil, errcode.ErrInvalidParam.WithMsg("运动偏好类型不能重复")
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids, nil
}
