package entity

import (
	"encoding/json"
	"time"
)

// SportRecommendation 一次运动建议的历史快照，一人多条。
// 配置字段保存生成时的快照；config_id 只用于追溯，配置删除后置 NULL。
type SportRecommendation struct {
	ID                   uint64          `gorm:"column:id;type:bigint unsigned;primaryKey;autoIncrement;index:idx_sport_recommendation_user_generated,priority:3,sort:desc" json:"id,string"`
	UserID               uint64          `gorm:"column:user_id;type:bigint unsigned;not null;index:idx_sport_recommendation_user_generated,priority:1" json:"userId,string"`
	ConfigID             *uint64         `gorm:"column:config_id;type:bigint unsigned;index:idx_sport_recommendation_config" json:"configId,string,omitempty"`
	Goal                 string          `gorm:"column:goal;type:varchar(30);not null" json:"goal"`
	Experience           string          `gorm:"column:experience;type:varchar(20);not null" json:"experience"`
	WeeklyTarget         uint8           `gorm:"column:weekly_target;type:tinyint unsigned;not null" json:"weeklyTarget"`
	SessionMinutes       uint16          `gorm:"column:session_minutes;type:smallint unsigned;not null" json:"sessionMinutes"`
	RiskLevel            uint8           `gorm:"column:risk_level;type:tinyint unsigned;not null;default:0" json:"riskLevel"`
	SeekMedicalAttention bool            `gorm:"column:seek_medical_attention;type:tinyint(1);not null;default:0" json:"seekMedicalAttention"`
	Summary              string          `gorm:"column:summary;type:varchar(500);not null" json:"summary"`
	Plan                 json.RawMessage `gorm:"column:plan;type:json;serializer:json;not null" json:"plan"`
	Warnings             json.RawMessage `gorm:"column:warnings;type:json;serializer:json" json:"warnings,omitempty"`
	SymptomFlags         json.RawMessage `gorm:"column:symptom_flags;type:json;serializer:json" json:"symptomFlags,omitempty"`
	HealthSnapshot       json.RawMessage `gorm:"column:health_snapshot;type:json;serializer:json" json:"-"`
	RuleVersion          string          `gorm:"column:rule_version;type:varchar(30);not null" json:"ruleVersion"`
	GeneratedAt          time.Time       `gorm:"column:generated_at;type:datetime(3);not null;index:idx_sport_recommendation_user_generated,priority:2,sort:desc" json:"generatedAt"`
	CreatedAt            time.Time       `gorm:"column:created_at;type:datetime(3);not null;autoCreateTime:milli" json:"createdAt"`
	// SourceDraftID 由 migration 000006 通过 ALTER TABLE 追加，列顺序位于 created_at 之后。
	SourceDraftID *uint64 `gorm:"column:source_draft_id;type:bigint unsigned;uniqueIndex:uk_sport_recommendation_source_draft" json:"-"`

	User        *SysUser                  `gorm:"foreignKey:UserID;references:ID;constraint:fk_sport_recommendation_user,OnDelete:CASCADE,OnUpdate:CASCADE" json:"-"`
	Config      *SportUserConfig          `gorm:"foreignKey:ConfigID;references:ID;constraint:fk_sport_recommendation_config,OnDelete:SET NULL,OnUpdate:CASCADE" json:"-"`
	SourceDraft *SportRecommendationDraft `gorm:"foreignKey:SourceDraftID;references:ID;constraint:fk_sport_recommendation_source_draft,OnDelete:RESTRICT,OnUpdate:CASCADE" json:"-"`
}

func (SportRecommendation) TableName() string { return "sport_recommendation" }
