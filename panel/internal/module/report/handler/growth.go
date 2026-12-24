package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/aegispanel/aegis/internal/module/report/service"
	"github.com/aegispanel/aegis/internal/pkg/httpx"
)

type sourcesQuery struct {
	Days int    `form:"days"`
	By   string `form:"by" binding:"max=16"`
}

type sourceRowResponse struct {
	// Key 为空是没有这一项的（直接访问、没带标记、没带邀请码）；Other 为真是排在前面之外的合并
	Key        string `json:"key"`
	Other      bool   `json:"other"`
	Signups    int64  `json:"signups"`
	Paid       int64  `json:"paid"`
	Revenue30d int64  `json:"revenue_30d"`
	Visits     int64  `json:"visits"`
}

type signupSourcesResponse struct {
	Days     int                 `json:"days"`
	By       string              `json:"by"`
	Rows     []sourceRowResponse `json:"rows"`
	Total    sourceRowResponse   `json:"total"`
	Maturing int64               `json:"maturing"`
}

type renewalBatchResponse struct {
	WeekStart string `json:"week_start"`
	Periods   int64  `json:"periods"`
	Renewed   int64  `json:"renewed"`
	Observing bool   `json:"observing"`
}

type renewalCohortsResponse struct {
	Batches []renewalBatchResponse `json:"batches"`
}

func sourceRowFrom(r service.SourceRow) (sourceRowResponse, error) {
	n, err := cents(r.Revenue30d)
	if err != nil {
		return sourceRowResponse{}, err
	}
	return sourceRowResponse{Key: r.Key, Other: r.Other, Signups: r.Signups, Paid: r.Paid, Revenue30d: n, Visits: r.Visits}, nil
}

// signupSources 处理 GET v1/dashboard/sources?days=&by=。
func (h *Handler) signupSources(c *gin.Context) {
	var q sourcesQuery
	if err := httpx.BindQuery(c, &q); err != nil {
		httpx.Fail(c, err)
		return
	}
	rep, err := h.svc.SignupSources(c.Request.Context(), q.Days, q.By)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out := signupSourcesResponse{Days: rep.Days, By: rep.By, Rows: make([]sourceRowResponse, 0, len(rep.Rows)), Maturing: rep.Maturing}
	for _, r := range rep.Rows {
		row, err := sourceRowFrom(r)
		if err != nil {
			httpx.Fail(c, err)
			return
		}
		out.Rows = append(out.Rows, row)
	}
	if out.Total, err = sourceRowFrom(rep.Total); err != nil {
		httpx.Fail(c, err)
		return
	}
	httpx.OK(c, out)
}

// renewalCohorts 处理 GET v1/dashboard/renewals。
func (h *Handler) renewalCohorts(c *gin.Context) {
	rep, err := h.svc.RenewalCohorts(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	out := renewalCohortsResponse{Batches: make([]renewalBatchResponse, len(rep.Batches))}
	for i, b := range rep.Batches {
		out.Batches[i] = renewalBatchResponse{WeekStart: b.WeekStart, Periods: b.Periods, Renewed: b.Renewed, Observing: b.Observing}
	}
	httpx.OK(c, out)
}
