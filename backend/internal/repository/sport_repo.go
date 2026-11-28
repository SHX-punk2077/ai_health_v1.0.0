package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"ai_health/internal/model/entity"
)

var (
	ErrSportDraftNotFound      = errors.New("sport recommendation draft not found")
	ErrSportDraftNotActionable = errors.New("sport recommendation draft is not actionable")
)

// DiseaseFilter 疾病注意事项查询条件。
type DiseaseFilter struct {
	Name      string
	TypeID    *uint64
	RiskLevel *uint8
}

// SportRepo 运动类型、运动建议、疾病禁忌。
type SportRepo struct {
	db *gorm.DB
}

func NewSportRepo(db *gorm.DB) *SportRepo { return &SportRepo{db: db} }

func (r *SportRepo) DB() *gorm.DB { return r.db }

// ListTypes 运动类型字典，数据量小可直接缓存全量。
func (r *SportRepo) ListTypes(ctx context.Context) ([]entity.SportType, error) {
	var list []entity.SportType
	err := r.db.WithContext(ctx).Where("status = 1").Order("id ASC").Find(&list).Error
	return list, err
}

// GetTypeByCode 供 AI 模块把用户诉求映射到运动类型。
func (r *SportRepo) GetTypeByCode(ctx context.Context, code string) (*entity.SportType, error) {
	var t entity.SportType
	err := r.db.WithContext(ctx).Where("type_code = ?", code).Limit(1).Find(&t).Error
	if err != nil || t.ID == 0 {
		return nil, err
	}
	return &t, nil
}

// ListInfos 运动建议列表，预加载类型。status 由调用方显式指定，公开接口只读启用项。
func (r *SportRepo) ListInfos(ctx context.Context, typeID *uint64, status *uint8, offset, limit int) ([]entity.SportInfo, int64, error) {
	q := r.db.WithContext(ctx).Model(&entity.SportInfo{})
	if typeID != nil {
		q = q.Where("sport_type_id = ?", *typeID)
	}
	if status != nil {
		q = q.Where("status = ?", *status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []entity.SportInfo
	err := q.Preload("SportType").Order("id DESC").Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}

// GetInfo 运动建议详情，未找到返回 (nil, nil)。
func (r *SportRepo) GetInfo(ctx context.Context, id uint64) (*entity.SportInfo, error) {
	var info entity.SportInfo
	err := r.db.WithContext(ctx).Preload("SportType").Where("id = ?", id).Limit(1).Find(&info).Error
	if err != nil || info.ID == 0 {
		return nil, err
	}
	return &info, nil
}

// ListTypesByIDs 查询存在且启用的运动类型，用于校验用户偏好。
func (r *SportRepo) ListTypesByIDs(ctx context.Context, ids []uint64) ([]entity.SportType, error) {
	if len(ids) == 0 {
		return []entity.SportType{}, nil
	}
	var list []entity.SportType
	err := r.db.WithContext(ctx).Where("id IN ? AND status = 1", ids).Order("id ASC").Find(&list).Error
	return list, err
}

// GetUserConfig 读取当前用户运动配置，未配置返回 (nil, nil)。
func (r *SportRepo) GetUserConfig(ctx context.Context, uid uint64) (*entity.SportUserConfig, error) {
	var cfg entity.SportUserConfig
	err := r.db.WithContext(ctx).Where("user_id = ?", uid).Limit(1).Find(&cfg).Error
	if err != nil || cfg.ID == 0 {
		return nil, err
	}
	return &cfg, nil
}

// UpsertUserConfig 按 user_id 唯一键创建或整体更新；created_at 与 user_id 不在更新列中。
func (r *SportRepo) UpsertUserConfig(ctx context.Context, cfg *entity.SportUserConfig) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"goal", "experience", "weekly_target", "session_minutes",
			"preferred_type_ids", "limitations", "updated_at",
		}),
	}).Create(cfg).Error
}

func (r *SportRepo) CreateRecommendationDraft(ctx context.Context, d *entity.SportRecommendationDraft) error {
	return r.db.WithContext(ctx).Create(d).Error
}

func (r *SportRepo) GetRecommendationDraft(ctx context.Context, uid, id uint64) (*entity.SportRecommendationDraft, error) {
	var d entity.SportRecommendationDraft
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", id, uid).First(&d).Error; err != nil {
			return err
		}
		if d.Status == entity.SportDraftPending && !time.Now().UTC().Before(d.ExpiresAt) {
			res := tx.Model(&d).Where("status = ?", entity.SportDraftPending).Update("status", entity.SportDraftExpired)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return ErrSportDraftNotActionable
			}
			d.Status = entity.SportDraftExpired
		}
		return nil
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSportDraftNotFound
	}
	return &d, err
}

func (r *SportRepo) DiscardRecommendationDraft(ctx context.Context, uid, id uint64, now time.Time) (*entity.SportRecommendationDraft, error) {
	var out *entity.SportRecommendationDraft
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var d entity.SportRecommendationDraft
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", id, uid).First(&d).Error; err != nil {
			return err
		}
		if d.Status == entity.SportDraftDiscarded {
			out = &d
			return nil
		}
		if d.Status != entity.SportDraftPending {
			return ErrSportDraftNotActionable
		}
		if !now.Before(d.ExpiresAt) {
			res := tx.Model(&d).Where("status = ?", entity.SportDraftPending).Updates(map[string]any{"status": entity.SportDraftExpired})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return ErrSportDraftNotActionable
			}
			d.Status = entity.SportDraftExpired
			out = &d
			return nil
		}
		res := tx.Model(&d).Where("status = ?", entity.SportDraftPending).Updates(map[string]any{"status": entity.SportDraftDiscarded, "discarded_at": now})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrSportDraftNotActionable
		}
		d.Status, d.DiscardedAt = entity.SportDraftDiscarded, &now
		out = &d
		return nil
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSportDraftNotFound
	}
	return out, err
}

func (r *SportRepo) ConfirmRecommendationDraft(ctx context.Context, uid, id uint64, now time.Time) (*entity.SportRecommendation, error) {
	var result entity.SportRecommendation
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var d entity.SportRecommendationDraft
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", id, uid).First(&d).Error; err != nil {
			return err
		}
		if d.Status == entity.SportDraftConfirmed {
			return tx.Where("source_draft_id = ? AND user_id = ?", id, uid).First(&result).Error
		}
		if d.Status != entity.SportDraftPending {
			return ErrSportDraftNotActionable
		}
		if !now.Before(d.ExpiresAt) {
			res := tx.Model(&d).Where("status = ?", entity.SportDraftPending).Update("status", entity.SportDraftExpired)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return ErrSportDraftNotActionable
			}
			return nil
		}
		if d.RiskLevel != 1 || d.SeekMedicalAttention {
			return ErrSportDraftNotActionable
		}
		result = entity.SportRecommendation{UserID: uid, ConfigID: d.ConfigID, SourceDraftID: &d.ID, Goal: d.Goal, Experience: d.Experience, WeeklyTarget: d.WeeklyTarget, SessionMinutes: d.SessionMinutes, RiskLevel: d.RiskLevel, SeekMedicalAttention: d.SeekMedicalAttention, Summary: d.Summary, Plan: d.Plan, Warnings: d.Warnings, SymptomFlags: d.SymptomFlags, HealthSnapshot: d.HealthSnapshot, RuleVersion: d.RuleVersion, GeneratedAt: d.CreatedAt}
		if err := tx.Create(&result).Error; err != nil {
			var existing entity.SportRecommendation
			if readErr := tx.Where("source_draft_id = ? AND user_id = ?", id, uid).First(&existing).Error; readErr == nil {
				result = existing
			} else {
				return err
			}
		}
		res := tx.Model(&d).Where("status = ?", entity.SportDraftPending).Updates(map[string]any{"status": entity.SportDraftConfirmed, "confirmed_at": now})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errors.New("draft state changed")
		}
		return nil
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSportDraftNotFound
	}
	return &result, err
}

// ListRecommendations 当前用户的历史摘要：不查询 plan 与 health_snapshot，
// 避免列表默认传输完整敏感快照。排序固定为 generated_at DESC、id DESC。
func (r *SportRepo) ListRecommendations(ctx context.Context, uid uint64, offset, limit int) ([]entity.SportRecommendation, int64, error) {
	base := func() *gorm.DB {
		return r.db.WithContext(ctx).Model(&entity.SportRecommendation{}).Where("user_id = ?", uid)
	}
	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []entity.SportRecommendation
	err := base().
		Select("id, user_id, config_id, goal, experience, weekly_target, session_minutes, risk_level, seek_medical_attention, summary, rule_version, generated_at, created_at").
		Order("generated_at DESC, id DESC").
		Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}

// GetRecommendation 详情必须同时匹配 id 与当前 user_id，未找到返回 (nil, nil)。
func (r *SportRepo) GetRecommendation(ctx context.Context, uid, id uint64) (*entity.SportRecommendation, error) {
	var rec entity.SportRecommendation
	err := r.db.WithContext(ctx).Where("id = ? AND user_id = ?", id, uid).Limit(1).Find(&rec).Error
	if err != nil || rec.ID == 0 {
		return nil, err
	}
	return &rec, nil
}

// ListDiseases 按疾病名 / 运动类型 / 风险等级筛选，risk_level 高的优先展示。
func (r *SportRepo) ListDiseases(ctx context.Context, f DiseaseFilter, offset, limit int) ([]entity.SportDiseaseDetail, int64, error) {
	q := r.db.WithContext(ctx).Model(&entity.SportDiseaseDetail{})
	if f.Name != "" {
		q = q.Where("disease_name LIKE ?", "%"+f.Name+"%")
	}
	if f.TypeID != nil {
		q = q.Where("sport_type_id = ?", *f.TypeID)
	}
	if f.RiskLevel != nil {
		q = q.Where("risk_level = ?", *f.RiskLevel)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var list []entity.SportDiseaseDetail
	err := q.Preload("SportType").
		Order("risk_level DESC, id ASC").
		Offset(offset).Limit(limit).Find(&list).Error
	return list, total, err
}
