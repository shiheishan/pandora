package service

import (
	"testing"

	"github.com/google/uuid"
)

func TestPlanUpgradeWaves15ServersCanaryAndSpread(t *testing.T) {
	// 15 台机器：2 台链式入口（HK）、1 台落地挂内部 chain_link（JP），其余普通机器分布在 HK / JP / SG 三个地区。
	mk := func(region string, entry, link bool, nodes int) UpgradeServer {
		return UpgradeServer{
			ID:           uuid.Must(uuid.NewV7()),
			Ready:        true,
			RegionCode:   region,
			IsChainEntry: entry,
			HasChainLink: link,
			ActiveNodes:  nodes,
		}
	}
	servers := []UpgradeServer{
		mk("HK", true, false, 1),  // 0: 链式入口，节点虽少也绝不选作金丝雀
		mk("HK", true, false, 2),  // 1: 链式入口
		mk("JP", false, true, 1),  // 2: 挂有 chain_link
		mk("HK", false, false, 4), // 3
		mk("HK", false, false, 3), // 4
		mk("HK", false, false, 5), // 5
		mk("HK", false, false, 6), // 6
		mk("JP", false, false, 3), // 7
		mk("JP", false, false, 4), // 8
		mk("JP", false, false, 5), // 9
		mk("JP", false, false, 6), // 10
		mk("SG", false, false, 2), // 11: 无链路且节点最少（2），应选为 Wave 0 金丝雀
		mk("SG", false, false, 4), // 12
		mk("SG", false, false, 5), // 13
		mk("SG", false, false, 6), // 14
	}

	batchID, waves := planUpgradeWaves(servers, UpgradeStrategyRolling)
	if batchID == nil || *batchID == uuid.Nil {
		t.Fatal("15 台滚动升级应生成 batch_id")
	}
	if len(waves) != len(servers) {
		t.Fatalf("waves 长度 %d want %d", len(waves), len(servers))
	}

	byID := make(map[uuid.UUID]UpgradeServer, len(servers))
	for _, s := range servers {
		byID[s.ID] = s
	}

	waveCount := make(map[int16]int)
	regionWaves := make(map[string]map[int16]int)
	var canary UpgradeServer
	for id, w := range waves {
		s := byID[id]
		waveCount[w]++
		if w == 0 {
			canary = s
			continue
		}
		if regionWaves[s.RegionCode] == nil {
			regionWaves[s.RegionCode] = make(map[int16]int)
		}
		regionWaves[s.RegionCode][w]++
	}

	if waveCount[0] != 1 {
		t.Fatalf("Wave 0 金丝雀只能有 1 台，得到 %d", waveCount[0])
	}
	if canary.IsChainEntry || canary.HasChainLink {
		t.Fatalf("Wave 0 金丝雀不应选中链式入口或挂有 chain_link 的服务器：%+v", canary)
	}
	if canary.ID != servers[11].ID {
		t.Fatalf("Wave 0 应选普通机器里节点最少的那台，得到 %s want %s", canary.ID, servers[11].ID)
	}

	for w, n := range waveCount {
		if w > 0 && n > WaveMaxServers {
			t.Fatalf("Wave %d 有 %d 台，超过每波上限 %d", w, n, WaveMaxServers)
		}
	}

	// 同地区不集中在同一波：HK(6台剩余)、JP(5台剩余)、SG(3台剩余) 都应分散在多个波次
	for _, reg := range []string{"HK", "JP", "SG"} {
		if len(regionWaves[reg]) < 3 {
			t.Fatalf("地区 %s 未被打散到多波：%v", reg, regionWaves[reg])
		}
	}
	// 两台链式入口也不应挤在同一波同时重启
	if waves[servers[0].ID] == waves[servers[1].ID] {
		t.Fatalf("两台链式入口不应落在同一波：wave=%d", waves[servers[0].ID])
	}
}

func TestPlanUpgradeWavesSmallOrImmediate(t *testing.T) {
	two := []UpgradeServer{{ID: uuid.New(), Ready: true}, {ID: uuid.New(), Ready: true}}
	if batchID, waves := planUpgradeWaves(two, UpgradeStrategyRolling); batchID != nil || waves[two[0].ID] != 0 || waves[two[1].ID] != 0 {
		t.Fatalf("2 台应即刻全发：batch=%v waves=%v", batchID, waves)
	}
	five := make([]UpgradeServer, 5)
	for i := range five {
		five[i] = UpgradeServer{ID: uuid.New(), Ready: true}
	}
	if batchID, waves := planUpgradeWaves(five, UpgradeStrategyImmediate); batchID != nil || len(waves) != 5 {
		t.Fatalf("immediate 策略不应拆波：batch=%v waves=%v", batchID, waves)
	}
}
