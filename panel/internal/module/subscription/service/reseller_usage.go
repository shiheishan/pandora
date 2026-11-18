package service

import (
	"context"
	"github.com/aegispanel/aegis/internal/pkg/errs"
	"github.com/google/uuid"
	"time"
)

type ResellerChoice struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Kind string    `json:"kind"`
}
type ResellerUsageDay struct {
	Day   string    `json:"day"`
	Count int       `json:"count"`
	First time.Time `json:"first"`
	Last  time.Time `json:"last"`
}
type UsageDigest struct {
	Online   *int               `json:"online"`
	Limit    *int               `json:"limit"`
	FirstUse *time.Time         `json:"first_use"`
	LastPull *time.Time         `json:"last_pull"`
	Today    string             `json:"today"`
	Days     []ResellerUsageDay `json:"days"`
}

func (s *Service) ResellerPlanChoices(ctx context.Context, owner uuid.UUID) ([]ResellerChoice, error) {
	ids, e := s.repo.OwnedPlanIDs(ctx, owner)
	if e != nil {
		return nil, subErr(e)
	}
	plans, e := s.catalog.PlansByIDs(ctx, ids)
	if e != nil {
		return nil, e
	}
	out := make([]ResellerChoice, 0, len(ids))
	for _, id := range ids {
		if p, ok := plans[id]; ok {
			out = append(out, ResellerChoice{id, p.Name, p.Kind})
		}
	}
	return out, nil
}
func (s *Service) ResellerUsage(ctx context.Context, owner, id uuid.UUID) (UsageDigest, error) {
	h, ok, e := s.repo.DigestHead(ctx, owner, id)
	if e != nil {
		return UsageDigest{}, subErr(e)
	}
	if !ok {
		return UsageDigest{}, errs.New(errs.NotFound)
	}
	now := s.clock().In(time.FixedZone("CST", 8*3600))
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -29)
	out := UsageDigest{FirstUse: h.FirstUse, LastPull: h.LastPull, Today: now.Format(time.DateOnly), Days: []ResellerUsageDay{}, Limit: h.DeviceLimit}
	if out.Limit == nil {
		vs, e := s.catalog.VersionsByIDs(ctx, []uuid.UUID{h.Version})
		if e != nil {
			return UsageDigest{}, e
		}
		v, ok := vs[h.Version]
		if !ok {
			return UsageDigest{}, errs.New(errs.Internal)
		}
		out.Limit = v.MaxDevices
	}
	if s.online != nil {
		if counts, e := s.online.OnlineDeviceCounts(ctx, []uuid.UUID{id}); e == nil {
			n := counts[id]
			out.Online = &n
		}
	}
	days, e := s.repo.DigestDays(ctx, owner, id, start, now)
	if e != nil {
		return UsageDigest{}, subErr(e)
	}
	for _, d := range days {
		out.Days = append(out.Days, ResellerUsageDay{d.Day, d.N, d.First, d.Last})
	}
	return out, nil
}
