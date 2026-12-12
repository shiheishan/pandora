package handler

// 批量在线升级接口：POST /v1/servers/upgrade。带 instance_ids 时只升这几台机器（按机器升级），不带就升所列服务器下每台能升的。
// 经通道退回上一版：POST /v1/servers/revert，同样的请求与响应。

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/aegispanel/aegis/internal/module/fleet/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
)

type serverUpgradeRequest struct {
	ServerIDs []string `json:"server_ids"`
	// InstanceIDs 可选：只升这几台机器（须在所列服务器下）
	InstanceIDs []string `json:"instance_ids"`
	// Strategy 可选：rolling（默认，≥ 3 台分波滚动）或 immediate（即刻全发）
	Strategy string `json:"strategy"`
}

type serverUpgradeCancelRequest struct {
	BatchID *string `json:"batch_id"`
}

type serverUpgradeCancelResponse struct {
	Cancelled int `json:"cancelled"`
}

type serverUpgradeResultResponse struct {
	ServerID uuid.UUID `json:"server_id"`
	OK       bool      `json:"ok"`
	Reason   *string   `json:"reason"` // 已下发时 null，否则是原因码
}

type serverUpgradeResponse struct {
	BatchID       *uuid.UUID                    `json:"batch_id,omitempty"`
	TargetVersion string                        `json:"target_version"`
	Results       []serverUpgradeResultResponse `json:"results"` // 恒为数组，不为 null
}

func serverUpgradeFrom(b service.UpgradeBatch) serverUpgradeResponse {
	out := make([]serverUpgradeResultResponse, 0, len(b.Results))
	for _, r := range b.Results {
		out = append(out, serverUpgradeResultResponse{
			ServerID: r.ServerID,
			OK:       r.OK,
			Reason:   reasonOrNil(r.Reason),
		})
	}
	return serverUpgradeResponse{BatchID: b.BatchID, TargetVersion: b.TargetVersion, Results: out}
}

// reasonOrNil：已下发时原因码为空，响应里写 null。
func reasonOrNil(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

// bindServerUpgrade 解析升级与退回共用的请求体；出错时已写好响应，ok 为假。
func bindServerUpgrade(c *gin.Context) (ids, instances []uuid.UUID, strategy string, ok bool) {
	var req serverUpgradeRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return nil, nil, "", false
	}
	ids = make([]uuid.UUID, 0, len(req.ServerIDs))
	for _, raw := range req.ServerIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.Fail(c, errs.Invalid(map[string]string{"server_ids": "服务器 ID 格式不正确"}))
			return nil, nil, "", false
		}
		ids = append(ids, id)
	}
	// 显式给了空的机器名单：拒绝，不当成「整台服务器」（那样会重启没选中的机器）
	if req.InstanceIDs != nil && len(req.InstanceIDs) == 0 {
		httpx.Fail(c, errs.Invalid(map[string]string{"instance_ids": "至少选一台机器，或不带这个字段选整台服务器"}))
		return nil, nil, "", false
	}
	instances = make([]uuid.UUID, 0, len(req.InstanceIDs))
	for _, raw := range req.InstanceIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.Fail(c, errs.Invalid(map[string]string{"instance_ids": "机器 ID 格式不正确"}))
			return nil, nil, "", false
		}
		instances = append(instances, id)
	}
	return ids, instances, req.Strategy, true
}

func (h *Handler) upgradeServers(c *gin.Context) {
	ids, instances, strategy, ok := bindServerUpgrade(c)
	if !ok {
		return
	}
	batch, err := h.svc.RequestUpgradesWithStrategy(c.Request.Context(), ids, instances, strategy)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, serverUpgradeFrom(batch))
}

// cancelUpgrades 是 POST /v1/servers/upgrade/cancel：停止尚未下发的后续排队波次（可选带 batch_id，不带则停止全部 queued）。
func (h *Handler) cancelUpgrades(c *gin.Context) {
	var req serverUpgradeCancelRequest
	if c.Request.ContentLength != 0 {
		if err := httpx.BindJSON(c, &req); err != nil {
			httpx.Fail(c, err)
			return
		}
	}
	var batchID *uuid.UUID
	if req.BatchID != nil && *req.BatchID != "" {
		parsed, err := uuid.Parse(*req.BatchID)
		if err != nil {
			httpx.Fail(c, errs.Invalid(map[string]string{"batch_id": "批次 ID 格式不正确"}))
			return
		}
		batchID = &parsed
	}
	n, err := h.svc.CancelQueuedUpgrades(c.Request.Context(), batchID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, serverUpgradeCancelResponse{Cancelled: n})
}

// revertServers 是 POST /v1/servers/revert：经通道让所列服务器（或其中这几台机器）装回上一次在线升级之前的那一版。
// 请求与响应同升级接口；target_version 为空串，原因码另有 no_revert_support、nothing_to_revert（fleet service/reverts.go）。
func (h *Handler) revertServers(c *gin.Context) {
	ids, instances, strategy, ok := bindServerUpgrade(c)
	if !ok {
		return
	}
	if strategy != "" {
		httpx.Fail(c, errs.Invalid(map[string]string{"strategy": "退回接口不支持分波策略"}))
		return
	}
	batch, err := h.svc.RequestReverts(c.Request.Context(), ids, instances)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, serverUpgradeFrom(batch))
}
