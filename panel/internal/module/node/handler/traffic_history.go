package handler

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
	"github.com/aegispanel/aegis/internal/pkg/route"
)

// registerTrafficHistory 注册后台看一份订阅流量历史的只读路由。
func (h *Handler) registerTrafficHistory(v1 *gin.RouterGroup, k route.Kit) {
	v1.GET("/subscriptions/:id/traffic", k.RequireAuth, h.subscriptionTraffic)
}

// trafficDayResponse 是按日的一天：day 是北京时间日期。
type trafficDayResponse struct {
	Day      string `json:"day"`
	Upload   int64  `json:"upload"`
	Download int64  `json:"download"`
	Billed   int64  `json:"billed"`
}

// trafficHourResponse 是按小时的一小时：at 是该小时整点（UTC，RFC 3339）。
type trafficHourResponse struct {
	At       time.Time `json:"at"`
	Upload   int64     `json:"upload"`
	Download int64     `json:"download"`
	Billed   int64     `json:"billed"`
}

type subscriptionTrafficResponse struct {
	Daily  []trafficDayResponse  `json:"daily"`
	Hourly []trafficHourResponse `json:"hourly"`
}

func subscriptionTrafficResponseFrom(t service.TrafficHistory) subscriptionTrafficResponse {
	out := subscriptionTrafficResponse{
		Daily:  make([]trafficDayResponse, 0, len(t.Daily)),
		Hourly: make([]trafficHourResponse, 0, len(t.Hourly)),
	}
	for _, p := range t.Daily {
		out.Daily = append(out.Daily, trafficDayResponse{Day: p.At.Format(time.DateOnly), Upload: p.Upload, Download: p.Download, Billed: p.Billed})
	}
	for _, p := range t.Hourly {
		out.Hourly = append(out.Hourly, trafficHourResponse{At: p.At.UTC(), Upload: p.Upload, Download: p.Download, Billed: p.Billed})
	}
	return out
}

func (h *Handler) subscriptionTraffic(c *gin.Context) {
	id, err := poolPathID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	t, err := h.svc.SubscriptionTraffic(c.Request.Context(), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	httpx.OK(c, subscriptionTrafficResponseFrom(t))
}
