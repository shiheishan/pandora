package model

import (
	"time"

	"github.com/google/uuid"
)

// InsiderAccount 是 guard_insider_accounts 的一行：被后台确认为内鬼的账号，只增不删。
type InsiderAccount struct {
	UserID    uuid.UUID  `gorm:"column:user_id;type:uuid;primaryKey"`
	Reason    string     `gorm:"column:reason"`
	CreatedBy *uuid.UUID `gorm:"column:created_by;type:uuid"`
	CreatedAt time.Time  `gorm:"column:created_at;autoCreateTime"`
}

// TableName 固定表名。
func (InsiderAccount) TableName() string { return "guard_insider_accounts" }
