package service

// 节点在线升级的分波次滚动编排、金丝雀观察烘烤窗、失败自动熔断与手动停止后续波次。

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	auditsvc "github.com/aegispanel/aegis/internal/module/audit/service"
	"github.com/aegispanel/aegis/internal/module/fleet/model"
	plog "github.com/aegispanel/aegis/internal/pkg/log"
	"github.com/aegispanel/aegis/internal/pkg/tx"
)

// canaryTier 给金丝雀候选机器分级：0 = 普通非链路机器（最优先），1 = 挂有落地内部链路但非前置入口，2 = 链式组前置入口（最后才兜底选）。
func canaryTier(s UpgradeServer) int {
	switch {
	case !s.IsChainEntry && !s.HasChainLink:
		return 0
	case !s.IsChainEntry:
		return 1
	default:
		return 2
	}
}

// planUpgradeWaves 为本次通过前置检查的服务器分配 batch_id 与 wave_index：
//   - 服务器数 < RollingWaveMinServers（3 台）或显式指定 immediate 时：不拆波次，batch_id 为 nil，全部 wave_index = 0 即刻下发；
//   - 服务器数 ≥ 3（默认 rolling）时：
//     Wave 0（金丝雀波，仅 1 台服务器）：优先挑选非链式前置入口、无内部链路节点且在役节点数最少的服务器；
//     Wave 1..K（常规滚动波，每波最多 WaveMaxServers = 4 台服务器）：按地区分组（同地区内把链式入口排在末尾相邻位置）后轮转均匀发牌到各波次，
//     尽力打散同地区与链式入口机器，避免同一地区或核心入口在同一波同时重启。
func planUpgradeWaves(servers []UpgradeServer, strategy string) (*uuid.UUID, map[uuid.UUID]int16) {
	waves := make(map[uuid.UUID]int16, len(servers))
	if strategy == UpgradeStrategyImmediate || len(servers) < RollingWaveMinServers {
		for _, s := range servers {
			waves[s.ID] = 0
		}
		return nil, waves
	}

	batchID := uuid.Must(uuid.NewV7())
	type indexedServer struct {
		srv   UpgradeServer
		order int
	}

	bestIdx := 0
	for i := 1; i < len(servers); i++ {
		cur, best := servers[i], servers[bestIdx]
		if c := cmp.Compare(canaryTier(cur), canaryTier(best)); c < 0 ||
			(c == 0 && cur.ActiveNodes < best.ActiveNodes) {
			bestIdx = i
		}
	}
	waves[servers[bestIdx].ID] = 0

	rest := make([]indexedServer, 0, len(servers)-1)
	for i, s := range servers {
		if i == bestIdx {
			continue
		}
		rest = append(rest, indexedServer{srv: s, order: i})
	}

	byRegion := make(map[string][]indexedServer)
	for _, item := range rest {
		reg := strings.ToUpper(strings.TrimSpace(item.srv.RegionCode))
		byRegion[reg] = append(byRegion[reg], item)
	}
	type regionBucket struct {
		region string
		items  []indexedServer
	}
	buckets := make([]regionBucket, 0, len(byRegion))
	for reg, items := range byRegion {
		// 金丝雀已单独抽出；同地区剩余机器把链式入口排在前面优先发牌，趁各波次都有空位时分散到不同波次
		slices.SortFunc(items, func(a, b indexedServer) int {
			if c := cmp.Compare(canaryTier(b.srv), canaryTier(a.srv)); c != 0 {
				return c
			}
			if c := cmp.Compare(a.srv.ActiveNodes, b.srv.ActiveNodes); c != 0 {
				return c
			}
			return cmp.Compare(a.order, b.order)
		})
		buckets = append(buckets, regionBucket{region: reg, items: items})
	}
	slices.SortFunc(buckets, func(a, b regionBucket) int {
		if c := cmp.Compare(len(b.items), len(a.items)); c != 0 {
			return c
		}
		return cmp.Compare(a.region, b.region)
	})

	numWaves := (len(rest) + WaveMaxServers - 1) / WaveMaxServers
	waveCap := make([]int, numWaves)
	rem := len(rest)
	for w := 0; w < numWaves; w++ {
		c := WaveMaxServers
		if rem < c {
			c = rem
		}
		waveCap[w] = c
		rem -= c
	}
	waveUsed := make([]int, numWaves)
	cursor := 0
	for _, b := range buckets {
		for _, item := range b.items {
			for waveUsed[cursor] >= waveCap[cursor] {
				cursor = (cursor + 1) % numWaves
			}
			w := min(1+cursor, math.MaxInt16)
			waves[item.srv.ID] = int16(w) //nolint:gosec // w 已限定在 [1, MaxInt16] 内
			waveUsed[cursor]++
			cursor = (cursor + 1) % numWaves
		}
	}
	return &batchID, waves
}

// abortFailedBatches 检查并自动熔断前序波次出现失败（不含 not_connected）、回退或超时的批次。
func (s *Service) abortFailedBatches(ctx context.Context, now time.Time) (int, error) {
	ids, err := s.repo.AbortFailedUpgradeBatches(ctx, now)
	if err != nil {
		return 0, err
	}
	if len(ids) > 0 {
		plog.From(ctx).Warn("分批升级前序波次未通过，已自动熔断停止后续排队波次", zap.Int("cancelled_instances", len(ids)))
		s.notifyServersChanged(ctx, ids)
	}
	return len(ids), nil
}

func (s *Service) notifyServersChanged(ctx context.Context, ids []uuid.UUID) {
	if s.servers == nil || len(ids) == 0 {
		return
	}
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		s.servers.ServerChanged(ctx, id)
	}
}

// AdvanceUpgradeWaves 根据数据库状态执行熔断检查、金丝雀断线替补换选，并在至少有 1 台成功且满足观察烘烤窗后放行下一波 queued 任务。
// 面板重启后无内存状态依赖，WatchUpgrades 或 serve 周期协程均可直接续跑。
func (s *Service) AdvanceUpgradeWaves(ctx context.Context) (int, error) {
	now := s.now()
	if _, err := s.abortFailedBatches(ctx, now); err != nil {
		return 0, err
	}
	if s.servers == nil || !s.servers.CanDispatchUpgrade() || s.pdnd.origin == "" {
		return 0, nil
	}
	t := s.PdndTarget(ctx)
	if !t.Available {
		return 0, nil
	}

	canaryPromoted, err := s.replaceUnverifiedCanaries(ctx, t)
	if err != nil {
		return 0, err
	}

	var promoted []model.ServerUpgrade
	err = s.tx.Do(ctx, func(ctx context.Context) error {
		at := s.now()
		rows, err := s.repo.PromoteNextUpgradeWaves(
			ctx,
			at.Add(-CanaryBakeDuration),
			at.Add(-WaveBakeDuration),
			at.Add(UpgradeDeadline),
		)
		if err != nil {
			return err
		}
		promoted = rows
		if len(rows) == 0 {
			return nil
		}
		tx.AfterCommit(ctx, "node:upgrade_wave_dispatch", func(ctx context.Context) {
			_ = s.dispatchPromotedWave(ctx, t, rows)
		})
		return nil
	})
	if err != nil {
		return canaryPromoted, err
	}
	return canaryPromoted + len(promoted), nil
}

// replaceUnverifiedCanaries 处理金丝雀（Wave 0）因下发断线（not_connected）落空、尚无任何机器 succeeded 的批次：
// 按金丝雀选优规则（避开链式入口、优先无链路且在役节点最少）从后续波次在线机器中抽 1 台提前到 wave_index = 0 下发；
// 若后续波次已无可用的在线金丝雀候选，将整批剩余 queued 任务终结为 cancelled（reason_code = 'no_canary_available'，detail = '无可用金丝雀'），严禁零验证放行全网。
func (s *Service) replaceUnverifiedCanaries(ctx context.Context, t PdndTarget) (int, error) {
	cands, err := s.repo.UnverifiedCanaryCandidates(ctx)
	if err != nil || len(cands) == 0 {
		return 0, err
	}

	allServerIDs := make([]uuid.UUID, 0, len(cands))
	var batchOrder []uuid.UUID
	byBatch := make(map[uuid.UUID][]struct {
		serverID uuid.UUID
		minWave  int16
	})
	for _, c := range cands {
		allServerIDs = append(allServerIDs, c.ServerID)
		if _, seen := byBatch[c.BatchID]; !seen {
			batchOrder = append(batchOrder, c.BatchID)
		}
		byBatch[c.BatchID] = append(byBatch[c.BatchID], struct {
			serverID uuid.UUID
			minWave  int16
		}{serverID: c.ServerID, minWave: c.MinWave})
	}

	srvRows, err := s.servers.UpgradeServers(ctx, uniqueUUIDsInOrder(allServerIDs))
	if err != nil {
		return 0, err
	}
	srvByID := make(map[uuid.UUID]UpgradeServer, len(srvRows))
	for _, m := range srvRows {
		srvByID[m.ID] = m
	}

	totalSent := 0
	for _, batchID := range batchOrder {
		type ranked struct {
			srv     UpgradeServer
			minWave int16
		}
		var eligible []ranked
		for _, item := range byBatch[batchID] {
			srv, ok := srvByID[item.serverID]
			if !ok || !srv.Ready || srv.IsChainEntry {
				continue
			}
			if len(s.servers.UpgradeSessions(srv.ID)) == 0 {
				continue
			}
			eligible = append(eligible, ranked{srv: srv, minWave: item.minWave})
		}
		slices.SortFunc(eligible, func(a, b ranked) int {
			if c := cmp.Compare(canaryTier(a.srv), canaryTier(b.srv)); c != 0 {
				return c
			}
			if c := cmp.Compare(a.srv.ActiveNodes, b.srv.ActiveNodes); c != 0 {
				return c
			}
			if c := cmp.Compare(a.minWave, b.minWave); c != 0 {
				return c
			}
			return strings.Compare(a.srv.ID.String(), b.srv.ID.String())
		})

		sentForBatch := false
		for _, cand := range eligible {
			var promoted []model.ServerUpgrade
			if err := s.tx.Do(ctx, func(ctx context.Context) error {
				at := s.now()
				rows, err := s.repo.PromoteReplacementCanary(ctx, batchID, cand.srv.ID, at.Add(UpgradeDeadline))
				if err != nil {
					return err
				}
				promoted = rows
				return nil
			}); err != nil {
				return totalSent, err
			}
			if len(promoted) == 0 {
				continue
			}
			if n := s.dispatchPromotedWave(ctx, t, promoted); n > 0 {
				totalSent += n
				sentForBatch = true
				break
			}
		}

		if !sentForBatch {
			cancelledIDs, err := s.repo.CancelBatchNoCanary(ctx, batchID, UpgradeReasonNoCanary, "无可用金丝雀", s.now())
			if err != nil {
				return totalSent, err
			}
			if len(cancelledIDs) > 0 {
				plog.From(ctx).Warn("分批升级无可用金丝雀，已停止整批后续排队",
					zap.String("batch_id", batchID.String()), zap.Int("cancelled_instances", len(cancelledIDs)))
				s.notifyServersChanged(ctx, cancelledIDs)
			}
		}
	}
	return totalSent, nil
}

func (s *Service) dispatchPromotedWave(ctx context.Context, t PdndTarget, rows []model.ServerUpgrade) int {
	log := plog.From(ctx)
	base := s.pdndDownloadBase(ctx)
	fileBySHA := make(map[string]string, len(t.Artifacts))
	for _, art := range t.Artifacts {
		if art.Available && art.SHA256 != "" && art.File != "" {
			fileBySHA[art.SHA256] = art.File
		}
	}
	sentCount := 0
	touched := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		touched = append(touched, row.ServerID)
		fields := []zap.Field{
			zap.String("server_id", row.ServerID.String()),
			zap.String("instance_id", row.InstanceID.String()),
			zap.String("job_id", row.ID.String()),
			zap.Int16("wave_index", row.WaveIndex),
		}
		file := fileBySHA[row.TargetSHA256]
		if file == "" {
			reason := UpgradeBlockBinaryMismatch
			if _, _, err := s.repo.FinishServerUpgrade(ctx, row.ID, row.ServerID, row.InstanceID, []string{UpgradeSent}, UpgradeFailed, &reason, nil, s.now()); err != nil {
				log.Warn("目标产物变更时结束升级任务失败", append(fields, zap.Error(err))...)
			}
			_, _ = s.abortFailedBatches(ctx, s.now())
			continue
		}
		cmd := UpgradeCommand{
			JobID:            row.ID,
			Manifest:         t.Manifest,
			Signature:        t.Signature,
			BinaryURL:        base + "/pdnd/bin/" + file,
			ConfirmWithinSec: UpgradeConfirmWithinSec,
		}
		if s.servers.SendUpgrade(row.ServerID, row.InstanceID, cmd) {
			sentCount++
			if err := s.repo.MarkServerUpgradeSent(ctx, row.ID, s.now()); err != nil {
				log.Warn("标记分波升级任务已下发失败", append(fields, zap.Error(err))...)
			}
			continue
		}
		// 下发时目标断线：仅该台标 not_connected，不触发批次熔断（其余波次照常）
		reason := UpgradeBlockNotConnected
		if _, _, err := s.repo.FinishServerUpgrade(ctx, row.ID, row.ServerID, row.InstanceID, []string{UpgradeSent}, UpgradeFailed, &reason, nil, s.now()); err != nil {
			log.Warn("分波下发断线时结束升级任务失败", append(fields, zap.Error(err))...)
		}
	}
	s.notifyServersChanged(ctx, touched)
	return sentCount
}

// RunUpgradeWaves 在装配了节点会话的进程（pandora-serve）内周期巡检推进排队中的分波升级。
func (s *Service) RunUpgradeWaves(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		has, err := s.repo.HasQueuedUpgrades(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			plog.From(ctx).Warn("检查排队升级批次失败", zap.Error(err))
			continue
		}
		if !has {
			continue
		}
		if _, err := s.AdvanceUpgradeWaves(ctx); err != nil && ctx.Err() == nil {
			plog.From(ctx).Warn("推进分波升级批次失败", zap.Error(err))
		}
	}
}

// CancelQueuedUpgrades 手动停止尚未发出的后续排队波次（batchID 为 nil 时停止全部 queued 升级任务），返回停止的实例任务数。
func (s *Service) CancelQueuedUpgrades(ctx context.Context, batchID *uuid.UUID) (int, error) {
	var cancelled int
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		ids, err := s.repo.CancelQueuedUpgrades(ctx, batchID, UpgradeReasonCancelledByAdmin, s.now())
		if err != nil {
			return err
		}
		cancelled = len(ids)
		uniqueServers := uniqueUUIDsInOrder(ids)
		srvStrs := make([]string, len(uniqueServers))
		for i, id := range uniqueServers {
			srvStrs[i] = id.String()
		}
		data := map[string]any{
			"cancelled_instances": cancelled,
			"server_ids":          srvStrs,
		}
		if batchID != nil {
			data["batch_id"] = batchID.String()
		}
		if err := s.audit.Write(ctx, auditsvc.Event{
			Action:       "server.upgrade_cancelled",
			ResourceType: "server_set",
			Data:         data,
		}); err != nil {
			return err
		}
		if len(uniqueServers) > 0 {
			tx.AfterCommit(ctx, "node:upgrade_cancelled_notify", func(ctx context.Context) {
				s.notifyServersChanged(ctx, uniqueServers)
			})
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return cancelled, nil
}
