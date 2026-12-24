// Package model 是 behavior 模块的 GORM 结构体：只有字段和标签，表结构见迁移 00250_behavior_events.sql。
package model

import (
	"time"

	"github.com/google/uuid"
)

// Event 是 behavior_events 表的一行：浏览器报上来的一个站内行为事件。
// Code、PlanID、SubscriptionID、OrderID、Value 各种类用哪几项由 service 的事件清单定，不用的为空。
type Event struct {
	ID uuid.UUID `gorm:"column:id;type:uuid;primaryKey;default:uuidv7()"`
	At time.Time `gorm:"column:at"`
	// VisitorID 是浏览器里随机生成的访客号；UserID 登录着时由服务端按会话填
	VisitorID      uuid.UUID  `gorm:"column:visitor_id;type:uuid"`
	UserID         *uuid.UUID `gorm:"column:user_id;type:uuid"`
	Kind           string     `gorm:"column:kind"`
	Code           *string    `gorm:"column:code"`
	PlanID         *uuid.UUID `gorm:"column:plan_id;type:uuid"`
	SubscriptionID *uuid.UUID `gorm:"column:subscription_id;type:uuid"`
	OrderID        *uuid.UUID `gorm:"column:order_id;type:uuid"`
	Value          *int       `gorm:"column:value"`
	// Device 是服务端从 UA 归出来的设备类别（系统.浏览器家族，或 bot、none），UA 原文不存
	Device string `gorm:"column:device"`
}

// TableName 固定表名。
func (Event) TableName() string { return "behavior_events" }
