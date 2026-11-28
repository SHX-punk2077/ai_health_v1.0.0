package entity

import (
	"encoding/json"
	"time"
)

const (
	SportDraftPending   = "PENDING"
	SportDraftConfirmed = "CONFIRMED"
	SportDraftDiscarded = "DISCARDED"
	SportDraftExpired   = "EXPIRED"
)

type SportRecommendationDraft struct {
	ID                   uint64          `gorm:"column:id;type:bigint unsigned;primaryKey;autoIncrement;index:idx_sport_recommendation_draft_user_id,priority:2" json:"id,string"`
	UserID               uint64          `gorm:"column:user_id;type:bigint unsigned;not null;index:idx_sport_recommendation_draft_user_id,priority:1;index:idx_sport_recommendation_draft_user_status_expiry,priority:1" json:"-"`
	ConfigID             *uint64         `gorm:"column:config_id;type:bigint unsigned" json:"configId,string,omitempty"`
	Goal                 string          `gorm:"column:goal;type:varchar(30);not null" json:"goal"`
	Experience           string          `gorm:"column:experience;type:varchar(20);not null" json:"experience"`
	WeeklyTarget         uint8           `gorm:"column:weekly_target;type:tinyint unsigned;not null" json:"weeklyTarget"`
	SessionMinutes       uint16          `gorm:"column:session_minutes;type:smallint unsigned;not null" json:"sessionMinutes"`
	RiskLevel            uint8           `gorm:"column:risk_level;type:tinyint unsigned;not null" json:"riskLevel"`
	SeekMedicalAttention bool            `gorm:"column:seek_medical_attention;type:tinyint(1);not null" json:"seekMedicalAttention"`
	Summary              string          `gorm:"column:summary;type:varchar(500);not null" json:"summary"`
	Plan                 json.RawMessage `gorm:"column:plan;type:json;serializer:json;not null" json:"plan"`
	Warnings             json.RawMessage `gorm:"column:warnings;type:json;serializer:json" json:"warnings,omitempty"`
	SymptomFlags         json.RawMessage `gorm:"column:symptom_flags;type:json;serializer:json" json:"symptomFlags,omitempty"`
	HealthSnapshot       json.RawMessage `gorm:"column:health_snapshot;type:json;serializer:json" json:"-"`
	RuleVersion          string          `gorm:"column:rule_version;type:varchar(30);not null" json:"ruleVersion"`
	Status               string          `gorm:"column:status;type:varchar(20);not null;index:idx_sport_recommendation_draft_user_status_expiry,priority:2" json:"status"`
	CreatedAt            time.Time       `gorm:"column:created_at;type:datetime(3);not null;autoCreateTime:milli" json:"createdAt"`
	ExpiresAt            time.Time       `gorm:"column:expires_at;type:datetime(3);not null;index:idx_sport_recommendation_draft_user_status_expiry,priority:3" json:"expiresAt"`
	ConfirmedAt          *time.Time      `gorm:"column:confirmed_at;type:datetime(3)" json:"confirmedAt,omitempty"`
	DiscardedAt          *time.Time      `gorm:"column:discarded_at;type:datetime(3)" json:"discardedAt,omitempty"`
	User                 *SysUser        `gorm:"foreignKey:UserID;references:ID;constraint:fk_sport_recommendation_draft_user,OnDelete:CASCADE,OnUpdate:CASCADE" json:"-"`
}

func (SportRecommendationDraft) TableName() string { return "sport_recommendation_draft" }