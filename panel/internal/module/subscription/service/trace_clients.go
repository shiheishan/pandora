package service

import (
	"context"
	"time"

	contract "github.com/aegispanel/aegis/internal/module/subscription/contract"
)

// TraceFetchClients 把时间窗内的拉取日志按客户端家族与返回结果各汇总一次（溯源总览的「客户端」排行）。
func (s *Service) TraceFetchClients(ctx context.Context, since time.Time) (contract.TraceFetchClientSet, error) {
	if since.IsZero() {
		since = s.clock().Add(-24 * time.Hour)
	}
	rows, err := s.repo.TraceClients(ctx, since)
	if err != nil {
		return contract.TraceFetchClientSet{}, subErr(err)
	}
	out := contract.TraceFetchClientSet{Families: []contract.TraceFetchClient{}, Results: []contract.TraceFetchClient{}, Kinds: []contract.TraceFetchClient{}}
	for _, r := range rows {
		row := contract.TraceFetchClient{Key: r.Key, Fetches: r.Fetches, Failures: r.Failures, IPs: r.IPs, Accounts: r.Accounts}
		switch r.Dim {
		case "family":
			out.Families = append(out.Families, row)
		case "kind":
			out.Kinds = append(out.Kinds, row)
		default:
			out.Results = append(out.Results, row)
		}
	}
	return out, nil
}
