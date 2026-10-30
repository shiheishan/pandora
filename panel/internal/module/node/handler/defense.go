package handler

import (
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/aegispanel/aegis/internal/pkg/route"
)

// registerDefense 注册节点防御层的后台只读路由（要登录；只读，不要重新认证）。
func (h *Handler) registerDefense(v1 *gin.RouterGroup, k route.Kit) {
	v1.GET("/node-defense/overview", k.RequireAuth, h.defenseOverview)
	v1.GET("/node-defense/settings", k.RequireAuth, h.defenseSettings)
	// 改开关影响全部节点：要重新认证，防重试（RecentReauth 在前）。
	v1.PUT("/node-defense/settings", k.RequireAuth, k.RecentReauth, k.Idempotency("node_defense_settings"), h.putDefenseSettings)
}

// 防御总览的响应 DTO，形状照前端 panel/frontend/src/admin/screens/nodes/defense-schemas.ts。

type defenseTotalsDTO struct {
	Events               int64 `json:"events"`
	Sources              int64 `json:"sources"`
	AuthenticatedEvents  int64 `json:"authenticated_events"`
	AuthenticatedSources int64 `json:"authenticated_sources"`
	ObserveOnlyEvents    int64 `json:"observe_only_events"`
	Level1Sources        int64 `json:"level1_sources"`
	Level2Sources        int64 `json:"level2_sources"`
	Level3Sources        int64 `json:"level3_sources"`
}

type defenseScenarioDTO struct {
	Code    int    `json:"code"`
	Name    string `json:"name"`
	Events  int64  `json:"events"`
	Sources int64  `json:"sources"`
}

type defenseHourDTO struct {
	Hour    time.Time `json:"hour"`
	Events  int64     `json:"events"`
	Sources int64     `json:"sources"`
}

type defenseSourceDTO struct {
	Source      string    `json:"source"`
	Events      int64     `json:"events"`
	MaxLevel    int       `json:"max_level"`
	Scenarios   []string  `json:"scenarios"`
	Servers     int64     `json:"servers"`
	FirstSeen   time.Time `json:"first_seen"`
	LastSeen    time.Time `json:"last_seen"`
	ObserveOnly bool      `json:"observe_only"`
}

type defenseServerDTO struct {
	ServerID            string    `json:"server_id"`
	Name                string    `json:"name"`
	ReportedAt          time.Time `json:"reported_at"`
	Mode                string    `json:"mode"`
	Tripped             bool      `json:"tripped"`
	TrackedSources      int64     `json:"tracked_sources"`
	ThrottledHandshakes int64     `json:"throttled_handshakes"`
	RefusedFallbacks    int64     `json:"refused_fallbacks"`
	Tarpitted           int64     `json:"tarpitted"`
	UDPObserved         int64     `json:"udp_observed"`
	WouldDegrade        int64     `json:"would_degrade"`
	WouldTarpit         int64     `json:"would_tarpit"`
	DegradedEvents      int64     `json:"degraded_events"`
	Panics              int64     `json:"panics"`
	DroppedBuckets      int64     `json:"dropped_buckets"`
	EffectiveLevels     string    `json:"effective_levels"`
	AppliedRevision     int64     `json:"applied_revision"`
}

// defenseOverviewResponse 是 GET /v1/node-defense/overview 的响应；列表没有数据时是 []，不是 null。
// top_sources 不含窗口内认证成功过的来源（多半是真用户），它们只以 totals.authenticated_* 的计数出现。
type defenseOverviewResponse struct {
	WindowHours int                  `json:"window_hours"`
	GeneratedAt time.Time            `json:"generated_at"`
	Totals      defenseTotalsDTO     `json:"totals"`
	Scenarios   []defenseScenarioDTO `json:"scenarios"`
	Hours       []defenseHourDTO     `json:"hours"`
	TopSources  []defenseSourceDTO   `json:"top_sources"`
	Servers     []defenseServerDTO   `json:"servers"`
}

// defenseOverview 返回最近 hours 小时的防御总览（GET /v1/node-defense/overview?hours=，缺省 24，上限 720）。
func (h *Handler) defenseOverview(c *gin.Context) {
	hours, err := strconv.Atoi(c.Query("hours"))
	if err != nil {
		hours = 0
	}
	v, err := h.svc.DefenseOverview(c.Request.Context(), hours)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, defenseOverviewFrom(v))
}

func defenseOverviewFrom(v service.DefenseOverviewView) defenseOverviewResponse {
	out := defenseOverviewResponse{
		WindowHours: v.WindowHours,
		GeneratedAt: v.GeneratedAt.UTC(),
		Totals: defenseTotalsDTO{
			Events: v.Totals.Events, Sources: v.Totals.Sources,
			AuthenticatedEvents: v.Totals.AuthenticatedEvents, AuthenticatedSources: v.Totals.AuthenticatedSources,
			ObserveOnlyEvents: v.Totals.ObserveOnlyEvents,
			Level1Sources:     v.Totals.Level1, Level2Sources: v.Totals.Level2, Level3Sources: v.Totals.Level3,
		},
		Scenarios:  make([]defenseScenarioDTO, 0, len(v.Scenarios)),
		Hours:      make([]defenseHourDTO, 0, len(v.Hours)),
		TopSources: make([]defenseSourceDTO, 0, len(v.Sources)),
		Servers:    make([]defenseServerDTO, 0, len(v.Servers)),
	}
	for _, s := range v.Scenarios {
		out.Scenarios = append(out.Scenarios, defenseScenarioDTO{Code: s.Code, Name: s.Name, Events: s.Events, Sources: s.Sources})
	}
	for _, hr := range v.Hours {
		out.Hours = append(out.Hours, defenseHourDTO{Hour: hr.Hour.UTC(), Events: hr.Events, Sources: hr.Sources})
	}
	for _, s := range v.Sources {
		src := s.Source
		if strings.Contains(src, ":") {
			src += "/64" // IPv6 来源按 /64 前缀记（与设备键同口径）
		}
		scenarios := s.Scenarios
		if scenarios == nil {
			scenarios = []string{}
		}
		out.TopSources = append(out.TopSources, defenseSourceDTO{
			Source: src, Events: s.Events, MaxLevel: s.MaxLevel, Scenarios: scenarios, Servers: s.Servers,
			FirstSeen: s.FirstSeen, LastSeen: s.LastSeen, ObserveOnly: s.ObserveOnly,
		})
	}
	for _, sv := range v.Servers {
		out.Servers = append(out.Servers, defenseServerDTO{
			ServerID: sv.ServerID.String(), Name: sv.ServerName, ReportedAt: sv.ReportedAt.UTC(), Mode: sv.Mode, Tripped: sv.Tripped,
			TrackedSources: sv.TrackedSources, ThrottledHandshakes: sv.ThrottledHandshakes, RefusedFallbacks: sv.RefusedFallbacks,
			Tarpitted: sv.Tarpitted, UDPObserved: sv.UDPObserved, WouldDegrade: sv.WouldDegrade, WouldTarpit: sv.WouldTarpit,
			DegradedEvents: sv.DegradedEvents, Panics: sv.Panics, DroppedBuckets: sv.DroppedBuckets,
			EffectiveLevels: sv.EffectiveLevels, AppliedRevision: sv.AppliedRevision,
		})
	}
	return out
}

// defenseSettingsDTO 是防御开关；revision 随每次修改递增，节点回报已应用的修订号（servers[].applied_revision）。
type defenseSettingsDTO struct {
	Mode      string    `json:"mode"`
	Level2    string    `json:"level2"`
	Level3    string    `json:"level3"`
	Level4    string    `json:"level4"`
	Level5    string    `json:"level5"`
	Revision  int64     `json:"revision"`
	UpdatedAt time.Time `json:"updated_at"`
}

// defenseSettingsRequest 是 PUT 的请求体：五项必须都给（整份替换），多余字段 422。
type defenseSettingsRequest struct {
	Mode   string `json:"mode"`
	Level2 string `json:"level2"`
	Level3 string `json:"level3"`
	Level4 string `json:"level4"`
	Level5 string `json:"level5"`
}

func defenseSettingsFrom(s service.DefenseSettings) defenseSettingsDTO {
	return defenseSettingsDTO{Mode: s.Mode, Level2: s.Level2, Level3: s.Level3, Level4: s.Level4, Level5: s.Level5, Revision: s.Revision, UpdatedAt: s.UpdatedAt}
}

// defenseSettings 返回当前防御开关（GET /v1/node-defense/settings）。
func (h *Handler) defenseSettings(c *gin.Context) {
	s, err := h.svc.DefenseSettings(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, defenseSettingsFrom(s))
}

// putDefenseSettings 整份替换防御开关（PUT /v1/node-defense/settings）。
func (h *Handler) putDefenseSettings(c *gin.Context) {
	var req defenseSettingsRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		httpx.Fail(c, err)
		return
	}
	s, err := h.svc.UpdateDefenseSettings(c.Request.Context(), service.DefenseSettingsInput{
		Mode: req.Mode, Level2: req.Level2, Level3: req.Level3, Level4: req.Level4, Level5: req.Level5,
	})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, defenseSettingsFrom(s))
}
