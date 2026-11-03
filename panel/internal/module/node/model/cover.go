package model

import "time"

// NodeCoverHost 是 node_cover_hosts 表的一行（迁移 00084）：入口 IPv4 与订阅里替它出面的伪装域名。
type NodeCoverHost struct {
	Address   string    `gorm:"column:address;primaryKey"`
	CoverHost string    `gorm:"column:cover_host"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime"`
}

// TableName 固定表名。
func (NodeCoverHost) TableName() string { return "node_cover_hosts" }
