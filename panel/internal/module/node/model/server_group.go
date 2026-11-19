package model

import (
	"time"

	"github.com/google/uuid"
)

// ServerGroup 是 server_groups 表的一行（迁移 00158）：几台入口机共用一个入口名，后台当一组显示。
type ServerGroup struct {
	ID         uuid.UUID `gorm:"column:id;type:uuid;primaryKey;default:uuidv7()"`
	Name       string    `gorm:"column:name"`
	Domain     *string   `gorm:"column:domain"`
	RowVersion int64     `gorm:"column:row_version;default:1"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt  time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

// TableName 固定表名。
func (ServerGroup) TableName() string { return "server_groups" }
