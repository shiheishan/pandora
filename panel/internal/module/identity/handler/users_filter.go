package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"time"

	"github.com/aegispanel/aegis/internal/module/identity/service"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/aegispanel/aegis/internal/pkg/money"
	"github.com/google/uuid"
)

// usersFilterRequest 是 GET /v1/users 的 filter 参数（JSON）：键都可省，省了就是不筛。
// 时间用 RFC 3339，区间是 [from, to)。
type usersFilterRequest struct {
	Q             string   `json:"q"`
	Status        []string `json:"status"`
	GroupID       string   `json:"group_id"` // 用户组 uuid，或 none = 未分组
	SubState      string   `json:"sub_state"`
	EmailVerified *bool    `json:"email_verified"`
	EmailDomain   string   `json:"email_domain"`
	CreatedFrom   string   `json:"created_from"`
	CreatedTo     string   `json:"created_to"`
	LastLoginFrom string   `json:"last_login_from"`
	LastLoginTo   string   `json:"last_login_to"`
	NeverLoggedIn *bool    `json:"never_logged_in"`
	HasReferrer   *bool    `json:"has_referrer"`
	Referrer      string   `json:"referrer"`
	InviteesMin   int      `json:"invitees_min"`
	HasNote       *bool    `json:"has_note"`
	Note          string   `json:"note"`
	PlanID        string   `json:"plan_id"` // 当前订阅的套餐 uuid
	ExpireFrom    string   `json:"expire_from"`
	ExpireTo      string   `json:"expire_to"`
	Trial         *bool    `json:"trial"`       // 是否领过注册试用
	BalanceMin    *int64   `json:"balance_min"` // 可用余额下限，整数分
	BalanceMax    *int64   `json:"balance_max"` // 可用余额上限，整数分
}

// parseUsersFilter 解析 filter 参数；空串是不筛。格式不对回 422 fields.filter，取值不对按字段名标。
func parseUsersFilter(raw string) (service.UserFilter, error) {
	var r usersFilterRequest
	if raw != "" {
		dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&r); err != nil {
			return service.UserFilter{}, errs.Invalid(map[string]string{"filter": "筛选条件格式不正确"})
		}
		// 只收一个 JSON 值，后面不许再跟东西
		if _, err := dec.Token(); err != io.EOF {
			return service.UserFilter{}, errs.Invalid(map[string]string{"filter": "筛选条件格式不正确"})
		}
	}
	return r.toFilter()
}

func (r usersFilterRequest) toFilter() (service.UserFilter, error) {
	fields := map[string]string{}
	f := service.UserFilter{
		Query:         r.Q,
		Statuses:      r.Status,
		SubState:      r.SubState,
		EmailVerified: r.EmailVerified,
		EmailDomain:   r.EmailDomain,
		NeverLoggedIn: r.NeverLoggedIn,
		HasReferrer:   r.HasReferrer,
		Referrer:      r.Referrer,
		InviteesMin:   r.InviteesMin,
		HasNote:       r.HasNote,
		Note:          r.Note,
		Trial:         r.Trial,
	}
	if r.BalanceMin != nil {
		v := money.FromCents(*r.BalanceMin)
		f.BalanceMin = &v
	}
	if r.BalanceMax != nil {
		v := money.FromCents(*r.BalanceMax)
		f.BalanceMax = &v
	}
	if r.PlanID != "" {
		pid, err := uuid.Parse(r.PlanID)
		if err != nil {
			fields["plan_id"] = "套餐必须是 uuid"
		} else {
			f.PlanID = &pid
		}
	}
	switch r.GroupID {
	case "":
	case "none":
		f.NoGroup = true
	default:
		gid, err := uuid.Parse(r.GroupID)
		if err != nil {
			fields["group_id"] = "用户组必须是 uuid 或 none"
		} else {
			f.GroupID = &gid
		}
	}
	for _, t := range []struct {
		key string
		raw string
		dst **time.Time
	}{
		{"created_from", r.CreatedFrom, &f.CreatedFrom},
		{"created_to", r.CreatedTo, &f.CreatedTo},
		{"last_login_from", r.LastLoginFrom, &f.LastLoginFrom},
		{"last_login_to", r.LastLoginTo, &f.LastLoginTo},
		{"expire_from", r.ExpireFrom, &f.ExpireFrom},
		{"expire_to", r.ExpireTo, &f.ExpireTo},
	} {
		if t.raw == "" {
			continue
		}
		v, err := time.Parse(time.RFC3339, t.raw)
		if err != nil {
			fields[t.key] = "时间格式不正确"
			continue
		}
		*t.dst = &v
	}
	if len(fields) > 0 {
		return service.UserFilter{}, errs.Invalid(fields)
	}
	return f, nil
}
