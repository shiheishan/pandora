package handler

// 服务器组的后台接口：组、成员（服务器放进或移出组）。

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
)

type serverGroupMemberResponse struct {
	ID              uuid.UUID  `json:"id"`
	Name            string     `json:"name"`
	Status          string     `json:"status"`
	PublicIPv4      *string    `json:"public_ipv4"`
	LastHeartbeatAt *time.Time `json:"last_heartbeat_at"`
	Online          bool       `json:"online"`
}

type serverGroupResponse struct {
	ID          uuid.UUID                   `json:"id"`
	Name        string                      `json:"name"`
	Domain      *string                     `json:"domain"`
	RowVersion  int64                       `json:"row_version"`
	OnlineCount int                         `json:"online_count"`
	Members     []serverGroupMemberResponse `json:"members"`
	CreatedAt   time.Time                   `json:"created_at"`
	UpdatedAt   time.Time                   `json:"updated_at"`
}

type serverGroupsResponse struct {
	Groups []serverGroupResponse `json:"groups"`
}

type serverGroupCreateRequest struct {
	Name   string  `json:"name"`
	Domain *string `json:"domain"`
}

type serverGroupPatchRequest struct {
	RowVersion int64         `json:"row_version"`
	Name       *string       `json:"name"`
	Domain     nodeOptString `json:"domain"`
}

type serverGroupSetRequest struct {
	GroupID *uuid.UUID `json:"group_id"`
}

func serverGroupFrom(g service.ServerGroup) serverGroupResponse {
	out := serverGroupResponse{
		ID: g.ID, Name: g.Name, Domain: g.Domain, RowVersion: g.RowVersion, OnlineCount: g.OnlineCount,
		CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt, Members: make([]serverGroupMemberResponse, len(g.Members)),
	}
	for i, m := range g.Members {
		out.Members[i] = serverGroupMemberResponse{ID: m.ID, Name: m.Name, Status: m.Status, PublicIPv4: m.PublicIPv4,
			LastHeartbeatAt: m.LastHeartbeatAt, Online: m.Online}
	}
	return out
}

func (h *Handler) listServerGroups(c *gin.Context) {
	groups, err := h.svc.ServerGroups(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out := serverGroupsResponse{Groups: make([]serverGroupResponse, len(groups))}
	for i, g := range groups {
		out.Groups[i] = serverGroupFrom(g)
	}
	httpx.OK(c, out)
}

func (h *Handler) createServerGroup(c *gin.Context) {
	var req serverGroupCreateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	g, err := h.svc.CreateServerGroup(c.Request.Context(), service.ServerGroupInput{Name: req.Name, Domain: req.Domain})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.Created(c, serverGroupFrom(g))
}

func (h *Handler) patchServerGroup(c *gin.Context) {
	id, err := inventoryPathID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req serverGroupPatchRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	in := service.ServerGroupPatch{RowVersion: req.RowVersion, Name: req.Name}
	if req.Domain.Set {
		in.Domain = &req.Domain.Value
	}
	g, err := h.svc.PatchServerGroup(c.Request.Context(), id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, serverGroupFrom(g))
}

func (h *Handler) deleteServerGroup(c *gin.Context) {
	id, err := inventoryPathID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.DeleteServerGroup(c.Request.Context(), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nodeDeletedResponse{Deleted: true})
}

func (h *Handler) setServerGroup(c *gin.Context) {
	id, err := inventoryPathID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var req serverGroupSetRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := h.svc.SetServerGroup(c.Request.Context(), id, req.GroupID); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, nodeOKResponse{OK: true})
}
