package service

import (
	"context"

	"github.com/google/uuid"
)

// UpgradeServer 是判断一台服务器能不能在线升级以及分波次打散要的服务器事实（node 的 servers 行）；各台机器的事实在会话里（UpgradeSessions）。
type UpgradeServer struct {
	ID uuid.UUID
	// Ready：服务器处于就绪状态（node 的 ServerReady）
	Ready bool
	// RegionCode：两位地区代码（空串 = 未填），用于分波次按地区尽力打散
	RegionCode string
	// IsChainEntry：链式组前置入口服务器（role = 'entry' 或挂有 chain_groups.entry_node_id），金丝雀首波避开它
	IsChainEntry bool
	// HasChainLink：服务器上挂有内部链路节点（chain_members.link_node_id），金丝雀优先选无链路普通机器
	HasChainLink bool
	// ActiveNodes：服务器名下在役节点数，同级时金丝雀优先选关联节点数最少的机器
	ActiveNodes int
}

// Servers 是 fleet 要 node 提供的东西；*nodesvc.Service 实现它（app 里 UseServers 装配）。
type Servers interface {
	// UpgradeServers 按 id 批量读未删除的服务器（一条 SQL；在调用方事务里时加入它）；不存在的不在结果里
	UpgradeServers(ctx context.Context, ids []uuid.UUID) ([]UpgradeServer, error)
	// RetiredInstances 是这些机器里已下线的（吊销、换机：有被吊销的身份、没有有效或待生效的）；没有身份记录的不算下线。
	// 一条 SQL，在调用方事务里时加入它
	RetiredInstances(ctx context.Context, instanceIDs []uuid.UUID) (map[uuid.UUID]bool, error)
	// UpgradeSessions 是这台服务器每台连着的机器的升级事实（主实例在前，其余按实例 id）；没有在途会话（或节点通道没装配）时为空
	UpgradeSessions(serverID uuid.UUID) []SessionUpgradeInfo
	// CanDispatchUpgrade 报告当前进程是否装配了节点控制会话（serve 为真，worker 为假）；没装配时不抢跑放行 queued 波次
	CanDispatchUpgrade() bool
	// SendUpgrade 给这台服务器的这台机器的在途会话排一条 Command.upgrade；排不上返回 false
	SendUpgrade(serverID, instanceID uuid.UUID, cmd UpgradeCommand) bool
	// ServerChanged 推一条服务器行变更（后台服务器列表跟着刷新）
	ServerChanged(ctx context.Context, serverID uuid.UUID)
	// InstallBaseURL 是安装与在线升级的下载地址：设了通信域名就是它，否则是装配节点通道时的安装目标；都没有为空
	InstallBaseURL(ctx context.Context) string
}

// UseServers 只在启动装配时调用。
func (s *Service) UseServers(p Servers) { s.servers = p }
