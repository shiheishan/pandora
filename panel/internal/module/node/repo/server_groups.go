package repo

// 服务器组（server_groups、servers.group_id，迁移 00158）的数据访问层。

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/node/model"
	"github.com/aegispanel/aegis/internal/pkg/db"
)

var (
	// ErrServerGroupNameTaken 表示服务器组名称已被占用（server_groups_name_key）。
	ErrServerGroupNameTaken = errors.New("node: 服务器组名称已存在")
	// ErrServerGroupCheck 表示写入不满足服务器组表的 CHECK 约束。
	ErrServerGroupCheck = errors.New("node: 服务器组数据不满足库约束")
)

var serverGroupErrs = db.ConstraintErrors{
	ByCode: map[string]error{db.CodeCheck: ErrServerGroupCheck},
	ByName: map[string]error{"server_groups_name_key": ErrServerGroupNameTaken},
}

func serverGroupErr(err error) error { return serverGroupErrs.Map(err) }

// ServerGroupMemberRow 是组内一台服务器（列表展示用）。
type ServerGroupMemberRow struct {
	GroupID         uuid.UUID  `gorm:"column:group_id"`
	ID              uuid.UUID  `gorm:"column:id"`
	Name            string     `gorm:"column:name"`
	Status          string     `gorm:"column:status"`
	PublicIPv4      *string    `gorm:"column:public_ipv4"`
	LastHeartbeatAt *time.Time `gorm:"column:last_heartbeat_at"`
}

const serverGroupColumns = "id, name, domain, row_version, created_at, updated_at"

// ServerGroups 列出全部服务器组，按创建先后。
func (r *Repo) ServerGroups(ctx context.Context) ([]model.ServerGroup, error) {
	var out []model.ServerGroup
	err := r.d.Conn(ctx).Raw("SELECT " + serverGroupColumns + " FROM server_groups ORDER BY created_at, id").Scan(&out).Error
	return out, err
}

// ServerGroupByID 读一个服务器组。
func (r *Repo) ServerGroupByID(ctx context.Context, id uuid.UUID) (model.ServerGroup, bool, error) {
	var out []model.ServerGroup
	err := r.d.Conn(ctx).Raw("SELECT "+serverGroupColumns+" FROM server_groups WHERE id = ?", id).Scan(&out).Error
	if err != nil || len(out) == 0 {
		return model.ServerGroup{}, false, err
	}
	return out[0], true, nil
}

// ServerGroupMembers 一条 SQL 取这些组下未删除的服务器，按名字排序。
func (r *Repo) ServerGroupMembers(ctx context.Context, groupIDs []uuid.UUID) ([]ServerGroupMemberRow, error) {
	if len(groupIDs) == 0 {
		return nil, nil
	}
	var out []ServerGroupMemberRow
	err := r.d.Conn(ctx).Raw(`SELECT group_id, id, name, status, host(public_ipv4) AS public_ipv4, last_heartbeat_at
		FROM servers WHERE group_id IN ? AND deleted_at IS NULL ORDER BY name, id`, groupIDs).Scan(&out).Error
	return out, err
}

// InsertServerGroup 新建服务器组。
func (r *Repo) InsertServerGroup(ctx context.Context, g *model.ServerGroup) error {
	return serverGroupErr(r.d.Conn(ctx).Raw(`INSERT INTO server_groups (name, domain) VALUES (?, ?)
		RETURNING `+serverGroupColumns, g.Name, g.Domain).Scan(g).Error)
}

// UpdateServerGroup 按 row_version 改名与域名；返回是否命中。
func (r *Repo) UpdateServerGroup(ctx context.Context, g model.ServerGroup, rowVersion int64) (bool, error) {
	res := r.d.Conn(ctx).Exec(`UPDATE server_groups SET name = ?, domain = ?, row_version = row_version + 1, updated_at = now()
		WHERE id = ? AND row_version = ?`, g.Name, g.Domain, g.ID, rowVersion)
	return res.RowsAffected > 0, serverGroupErr(res.Error)
}

// DeleteServerGroup 删组；成员的 group_id 由外键置空。
func (r *Repo) DeleteServerGroup(ctx context.Context, id uuid.UUID) (bool, error) {
	res := r.d.Conn(ctx).Exec("DELETE FROM server_groups WHERE id = ?", id)
	return res.RowsAffected > 0, res.Error
}

// SetServerGroup 把服务器放进组（groupID 为 nil 是移出）并推进 row_version。
func (r *Repo) SetServerGroup(ctx context.Context, serverID uuid.UUID, groupID *uuid.UUID) error {
	res := r.d.Conn(ctx).Exec(`UPDATE servers SET group_id = ?, row_version = row_version + 1, updated_at = now()
		WHERE id = ? AND deleted_at IS NULL`, groupID, serverID)
	return serverGroupErr(res.Error)
}
