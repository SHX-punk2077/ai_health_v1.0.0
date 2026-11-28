package entity

import (
	"time"
)

// SportUserConfig 用户当前运动配置，一人一份（uk_sport_user_config_user）。
// 配置是生成运动建议的输入快照；生成后的建议会保存独立快照，不随配置变化。
type SportUserConfig struct {
	ID               uint64    `gorm:"column:id;type:bigint unsigned;primaryKey;autoIncrement" json:"id,string"`
	UserID           uint64    `gorm:"column:user_id;type:bigint unsigned;not null;uniqueIndex:uk_sport_user_config_user" json:"userId,string"`
	Goal             string    `gorm:"column:goal;type:varchar(30);not null" json:"goal"`
	Experience       string    `gorm:"column:experience;type:varchar(20);not null" json:"experience"`
	WeeklyTarget     uint8     `gorm:"column:weekly_target;type:tinyint unsigned;not null;default:3" json:"weeklyTarget"`
	SessionMinutes   uint16    `gorm:"column:session_minutes;type:smallint unsigned;not null;default:30" json:"sessionMinutes"`
	PreferredTypeIDs []uint64  `gorm:"column:preferred_type_ids;type:json;serializer:json" json:"preferredTypeIds"`
	Limitations      *string   `gorm:"column:limitations;type:varchar(500)" json:"limitations"`
	CreatedAt        time.Time `gorm:"column:created_at;type:datetime(3);not null;autoCreateTime:milli" json:"createdAt"`
	UpdatedAt        time.Time `gorm:"column:updated_at;type:datetime(3);not null;autoUpdateTime:milli" json:"updatedAt"`

	User *SysUser `gorm:"foreignKey:UserID;references:ID;constraint:fk_sport_user_config_user,OnDelete:CASCADE,OnUpdate:CASCADE" json:"-"`
}

func (SportUserConfig) TableName() string { return "sport_user_config" }

// 运动目标（写入 sport_user_config.goal）。
const (
	SportGoalLoseWeight         = "lose_weight"
	SportGoalImproveEndurance   = "improve_endurance"
	SportGoalGeneralHealth      = "general_health"
	SportGoalImproveFlexibility = "improve_flexibility"
)

// 运动经验（写入 sport_user_config.experience）。
const (
	SportExperienceNone         = "none"
	SportExperienceBeginner     = "beginner"
	SportExperienceIntermediate = "intermediate"
	SportExperienceAdvanced     = "advanced"
)
