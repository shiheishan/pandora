package service

// 服务器组：几台入口机共用一个入口名，后台当一组显示。成员关系只有 servers.group_id，
// 在线与否取服务器心跳（节点端自己上报，HeartbeatFreshWindow 内算在线），组不存状态。

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	"github.com/aegispanel/aegis/internal/module/node/model"
	"github.com/aegispanel/aegis/internal/module/node/repo"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// ServerGroupMember 是组内一台服务器。
type ServerGroupMember struct {
	ID              uuid.UUID
	Name            string
	Status          string
	PublicIPv4      *string
	LastHeartbeatAt *time.Time
	Online          bool
}

// ServerGroup 是服务器组与它的成员。
type ServerGroup struct {
	model.ServerGroup
	Members []ServerGroupMember
	// OnlineCount 是在线成员数
	OnlineCount int
}

// ServerGroupInput 是新建服务器组的输入。
type ServerGroupInput struct {
	Name   string
	Domain *string
}

// ServerGroupPatch 是改服务器组的输入；Domain 的外层 nil 表示不改，内层 nil 表示清空。
type ServerGroupPatch struct {
	RowVersion int64
	Name       *string
	Domain     **string
}

func serverGroupMapDBErr(err error) error {
	switch {
	case errors.Is(err, repo.ErrServerGroupNameTaken):
		return errs.Newf(errs.Conflict, "服务器组名称已存在")
	case errors.Is(err, repo.ErrServerGroupCheck):
		return errs.Newf(errs.ValidationFailed, "服务器组数据不合法")
	}
	return err
}

func serverGroupDomain(d *string) (*string, error) {
	if d == nil {
		return nil, nil
	}
	v := strings.ToLower(strings.TrimSpace(*d))
	if v == "" {
		return nil, nil
	}
	if len(v) > 253 || strings.ContainsAny(v, " /:") {
		return nil, inventoryInvalid("domain", "只填域名，不带协议、端口和路径")
	}
	return &v, nil
}

// ServerGroups 列出全部服务器组与成员（两条 SQL，与组数无关）。
func (s *Service) ServerGroups(ctx context.Context) ([]ServerGroup, error) {
	groups, err := s.repo.ServerGroups(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(groups))
	for i, g := range groups {
		ids[i] = g.ID
	}
	rows, err := s.repo.ServerGroupMembers(ctx, ids)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]ServerGroup, len(groups))
	index := make(map[uuid.UUID]int, len(groups))
	for i, g := range groups {
		out[i] = ServerGroup{ServerGroup: g, Members: []ServerGroupMember{}}
		index[g.ID] = i
	}
	for _, r := range rows {
		i := index[r.GroupID]
		m := ServerGroupMember{ID: r.ID, Name: r.Name, Status: r.Status, PublicIPv4: r.PublicIPv4, LastHeartbeatAt: r.LastHeartbeatAt}
		m.Online = r.Status != NodeRetired && r.LastHeartbeatAt != nil && now.Sub(*r.LastHeartbeatAt) <= HeartbeatFreshWindow
		if m.Online {
			out[i].OnlineCount++
		}
		out[i].Members = append(out[i].Members, m)
	}
	return out, nil
}

// ServerGroupByID 读单个服务器组。
func (s *Service) ServerGroupByID(ctx context.Context, id uuid.UUID) (ServerGroup, error) {
	all, err := s.ServerGroups(ctx)
	if err != nil {
		return ServerGroup{}, err
	}
	for _, g := range all {
		if g.ID == id {
			return g, nil
		}
	}
	return ServerGroup{}, errs.New(errs.NotFound)
}

// CreateServerGroup 新建服务器组。
func (s *Service) CreateServerGroup(ctx context.Context, in ServerGroupInput) (ServerGroup, error) {
	name, err := nodeValidateName(in.Name)
	if err != nil {
		return ServerGroup{}, err
	}
	domain, err := serverGroupDomain(in.Domain)
	if err != nil {
		return ServerGroup{}, err
	}
	var created model.ServerGroup
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		g := model.ServerGroup{Name: name, Domain: domain}
		if err := s.repo.InsertServerGroup(ctx, &g); err != nil {
			return serverGroupMapDBErr(err)
		}
		created = g
		return s.audit.Write(ctx, auditsvc.Event{Action: "node.server_group_create", ResourceType: "server_group", ResourceID: &g.ID,
			Data: map[string]any{"name": name}})
	})
	if err != nil {
		return ServerGroup{}, err
	}
	return ServerGroup{ServerGroup: created, Members: []ServerGroupMember{}}, nil
}

// PatchServerGroup 改名称与域名。
func (s *Service) PatchServerGroup(ctx context.Context, id uuid.UUID, in ServerGroupPatch) (ServerGroup, error) {
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		g, found, err := s.repo.ServerGroupByID(ctx, id)
		if err != nil {
			return err
		}
		if !found {
			return errs.New(errs.NotFound)
		}
		if in.Name != nil {
			if g.Name, err = nodeValidateName(*in.Name); err != nil {
				return err
			}
		}
		if in.Domain != nil {
			if g.Domain, err = serverGroupDomain(*in.Domain); err != nil {
				return err
			}
		}
		ok, err := s.repo.UpdateServerGroup(ctx, g, in.RowVersion)
		if err != nil {
			return serverGroupMapDBErr(err)
		}
		if !ok {
			return errs.Newf(errs.Conflict, "别人刚改过，请载入最新")
		}
		return s.audit.Write(ctx, auditsvc.Event{Action: "node.server_group_update", ResourceType: "server_group", ResourceID: &id})
	})
	if err != nil {
		return ServerGroup{}, err
	}
	return s.ServerGroupByID(ctx, id)
}

// DeleteServerGroup 删组；成员服务器只是移出，不受影响。
func (s *Service) DeleteServerGroup(ctx context.Context, id uuid.UUID) error {
	return s.tx.Do(ctx, func(ctx context.Context) error {
		ok, err := s.repo.DeleteServerGroup(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return errs.New(errs.NotFound)
		}
		return s.audit.Write(ctx, auditsvc.Event{Action: "node.server_group_delete", ResourceType: "server_group", ResourceID: &id})
	})
}

// SetServerGroup 把服务器放进组；groupID 为 nil 是移出。
func (s *Service) SetServerGroup(ctx context.Context, serverID uuid.UUID, groupID *uuid.UUID) error {
	return s.tx.Do(ctx, func(ctx context.Context) error {
		if _, found, err := s.repo.ServerByID(ctx, serverID, true); err != nil {
			return err
		} else if !found {
			return errs.New(errs.NotFound)
		}
		if groupID != nil {
			if _, found, err := s.repo.ServerGroupByID(ctx, *groupID); err != nil {
				return err
			} else if !found {
				return inventoryInvalid("group_id", "服务器组不存在")
			}
		}
		if err := s.repo.SetServerGroup(ctx, serverID, groupID); err != nil {
			return serverGroupMapDBErr(err)
		}
		data := map[string]any{}
		if groupID != nil {
			data["group_id"] = groupID.String()
		}
		return s.audit.Write(ctx, auditsvc.Event{Action: "node.server_group_member", ResourceType: "server", ResourceID: &serverID, Data: data})
	})
}
