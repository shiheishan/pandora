package contract

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Owner 是订阅拉取所需的账号视图。
type Owner struct {
	ID          uuid.UUID
	Email       string
	Status      string
	CreatedAt   time.Time
	UserGroupID *uuid.UUID
}

// SubFilter 是交给 subscription 的订阅条件（用户筛选里 sub_state、套餐、到期区间这几项；列表与批量运营共用）。
type SubFilter struct {
	// State 是 ""、active、expired、none
	State string
	// PlanID 是当前订阅的套餐
	PlanID *uuid.UUID
	// ExpireFrom / ExpireTo 限定当前订阅的到期时间区间 [ExpireFrom, ExpireTo)，哪端为 nil 就不限那端
	ExpireFrom, ExpireTo *time.Time
}

// TrafficFilter 是交给 subscription 的流量条件：说的是用户「当前订阅」的主流量配额行；nil 的项不限。
type TrafficFilter struct {
	// UsedMin / UsedMax 是已用字节的闭区间
	UsedMin, UsedMax *int64
	// PctMin 是已用占总量（上限加送的量）的百分比下限；不限量的不满足
	PctMin *int
}

// Empty 报告是否没有任何流量条件。
func (f TrafficFilter) Empty() bool {
	return f.UsedMin == nil && f.UsedMax == nil && f.PctMin == nil
}

// Empty 报告是否没有任何订阅条件。
func (f SubFilter) Empty() bool {
	return f.State == "" && f.PlanID == nil && f.ExpireFrom == nil && f.ExpireTo == nil
}

// CurrentSub 是一个用户的「当前订阅」摘要，口径与 subscription 的 UserSubscriptions.Current 相同
// （生效的优先，再到期晚的优先，再创建晚的优先）。
type CurrentSub struct {
	PlanName  string
	PeriodEnd time.Time
	// Permanent 是订阅上的永久标记：期末是远期哨兵，页面不写天数
	Permanent bool
	// Live 是当前订阅是否生效
	Live bool
	// LiveCount 是名下生效订阅的份数
	LiveCount int
}

// FetchQuery 是访问明细里订阅拉取的筛选。
type FetchQuery struct {
	// IP 非空时按来源 IP 精确匹配（subscription 自己算哈希）
	IP string
	// FilterUsers 为 true 时只看 UserIDs 这些用户的订阅（UserIDs 为空即一条都不要）
	FilterUsers bool
	UserIDs     []uuid.UUID
	// Outcome 是 ""（全部）、success（只要 ok）、error（只要非 ok）
	Outcome string
	// Limit 是最多取几条（按拉取时间倒序）
	Limit int
}

// FetchRecord 是一次订阅拉取；IP、UA 是解封后的明文（解不开为空串）。未认证失败的拉取没有 UserID。
type FetchRecord struct {
	UserID    *uuid.UUID
	RequestID *string
	IP        string
	UserAgent string
	Family    string
	Result    string
	Format    string
	At        time.Time
	// Ops 为真是我们自己的运维拉取
	Ops bool
	// 下面三项只有用户详情「订阅记录」填：下发了几条线路（只有成功的拉取有）、回包字节数（成功与过期提示有）、
	// 用的是哪条订阅链接（令牌前缀）
	NodeCount   *int
	Bytes       *int64
	TokenPrefix string
}

// OpsSubscriptions 由 subscription 实现（subscription/service/ops_reads.go），启动装配时经 UseOpsSubscriptions 注入。
type OpsSubscriptions interface {
	// UserIDsBySubFilter 按订阅条件给出用户 id：exclude 为 false 时只保留 ids 里的用户，为 true 时排除 ids 里的用户。
	// 调用方只在 f 非空时调用。
	UserIDsBySubFilter(ctx context.Context, f SubFilter) (ids []uuid.UUID, exclude bool, err error)
	// UserIDsByTraffic 按当前订阅主流量配额行的已用量圈人，只保留 ids 里的用户（没有订阅的人不满足任何流量条件）。调用方只在 f 非空时调用。
	UserIDsByTraffic(ctx context.Context, f TrafficFilter) ([]uuid.UUID, error)
	// TrafficUsed 批量取用户当前订阅主流量配额行的已用字节；没有订阅或没有流量配额行的不在结果里（按流量排序用）。
	TrafficUsed(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]int64, error)
	// OnlineDevices 批量取用户名下生效订阅（不含分销）的在线设备数之和；没有在线设备的不在结果里（按在线设备排序用）。
	OnlineDevices(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]int, error)
	// TrialUserIDs 是领过注册试用的全部用户 id（后台用户列表的「领过试用」筛选）。
	TrialUserIDs(ctx context.Context) ([]uuid.UUID, error)
	// CurrentSubs 批量取用户的当前订阅；没有订阅的用户不在结果里。
	CurrentSubs(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]CurrentSub, error)
	// Fetches 是访问明细里的订阅拉取，按拉取时间倒序。
	Fetches(ctx context.Context, q FetchQuery) ([]FetchRecord, error)
	// UserFetches 是画像里一个用户最近 50 次拉取，与近 7 天成功拉取的不同来源数。
	UserFetches(ctx context.Context, userID uuid.UUID) ([]FetchRecord, int, error)
	// UserFetchHistory 是用户详情「订阅记录」：一个用户在 [from, to) 内经他的订阅链接发生的拉取（倒序翻页）与总条数。
	UserFetchHistory(ctx context.Context, userID uuid.UUID, from, to time.Time, limit, offset int) ([]FetchRecord, int64, error)
	// AdminSubs 批量取用户的全部订阅（后台用户列表、详情）；每个入参用户都在结果里（没有订阅的是空列表）。
	// 查询条数与用户数无关。
	AdminSubs(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]AdminUserSubs, error)
	// NodeUIDsByUser 是用户全部订阅（含已到期、停用的）的节点用户号，节点访问留证按它对应到账号。
	NodeUIDsByUser(ctx context.Context, userID uuid.UUID) ([]int64, error)
	// PurgeHoldings 是 AdminSubs 不含、但挡着彻底删除的持有：他名下还在生效的分销订阅（卖给客户的）份数，
	// 与还有效的付费节点授权（有购买单的）条数。
	PurgeHoldings(ctx context.Context, userID uuid.UUID) (PurgeHoldings, error)
	// UserIDBySubToken 按搜索框里贴的订阅令牌或整条订阅链接找订阅主人（含已换掉的旧链接）：
	// 只按令牌哈希精确匹配，前缀、错一位都找不到；认不出的回 false。令牌不进日志与错误。
	UserIDBySubToken(ctx context.Context, q string) (uuid.UUID, bool, error)
}

// PurgeHoldings 见 OpsSubscriptions.PurgeHoldings。
type PurgeHoldings struct {
	ResellerSubscriptions int
	PaidNodeGrants        int
}

// TraceFetches 由 subscription 实现（subscription/service/trace_reads.go），启动装配时经 UseTraceFetches 注入。
// 两个方法各是一条 SQL：对时间窗内的拉取日志做一次扫描，先按排序取头部，再把 Extra* 指定的 IP / 用户一并带回；
// TraceFetchUsers 在 Limit = 0 时只补查 UserIDs（按凭据过滤的窄 SQL）。
type TraceFetches interface {
	TraceFetchIPs(ctx context.Context, q TraceFetchIPQuery) (TraceFetchIPSet, error)
	TraceFetchUsers(ctx context.Context, q TraceFetchUserQuery) ([]TraceFetchUser, error)
	// TraceFetchClients 按客户端家族、按返回结果各汇总一次（一条 SQL）
	TraceFetchClients(ctx context.Context, since time.Time) (TraceFetchClientSet, error)
}

// TraceFetchClient 是按客户端家族（Key = ua_family）或返回结果（Key = result）汇总的一行；IPs、Accounts 在行内去重。
type TraceFetchClient struct {
	Key      string
	Fetches  int
	Failures int
	IPs      int
	Accounts int
}

// TraceFetchClientSet 是三张汇总，各按次数降序；Kinds 的 Key 是 reseller（分销订阅）或 retail（零售订阅）。
type TraceFetchClientSet struct {
	Kinds    []TraceFetchClient
	Families []TraceFetchClient
	Results  []TraceFetchClient
}

// TraceFetchIPQuery 是按来源 IP 聚合拉取日志的条件。
type TraceFetchIPQuery struct {
	// Since 是时间窗起点（不含）
	Since time.Time
	// Limit 是按拉取次数降序取的头部 IP 数（0 = 只要 ExtraIPs）
	Limit int
	// ExtraIPs 是不论排名都要带回的明文 IP（subscription 自己算哈希；窗内没有拉取的不在结果里）
	ExtraIPs []string
}

// TraceFetchIPSet 是按来源 IP 聚合的拉取日志。三个总数是整个时间窗的（不受 Limit 影响），
// 只在结果至少有一行时可信（窗内没有拉取时为 0）。
type TraceFetchIPSet struct {
	// DistinctIPs 是窗内不同来源 IP 数（按哈希，含未认证失败的采样行）
	DistinctIPs int
	// Fetches 是窗内拉取总行数；Failures 是其中 result 不是 ok 的
	Fetches  int
	Failures int
	// Rows 先是头部（次数降序、最近出现降序），再是只因 ExtraIPs 带回的
	Rows []TraceFetchIP
}

// TraceFetchIP 是一个来源 IP 在窗内的拉取统计。
type TraceFetchIP struct {
	// IP 是解封后的明文（解不开为空串）
	IP      string
	Fetches int
	// UAKinds 是不同 UA 原文数（按 ua_hash）
	UAKinds int
	// Accounts 是经凭据认出的不同用户数（未认证失败不算）；AccountIDs 最多 TraceIPAccounts 个
	Accounts   int
	AccountIDs []uuid.UUID
	Last       time.Time
}

// TraceFetchUserQuery 是按用户聚合拉取日志的条件（只算认出凭据的拉取）。
type TraceFetchUserQuery struct {
	Since time.Time
	// Sort 是 fetches / ips / ua_kinds / failures / last / shared_ips，都按降序；不认识的按 fetches
	Sort string
	// Limit 是按 Sort 取的头部用户数（0 = 只要 UserIDs）
	Limit int
	// UserIDs 是不论排名都要带回的用户（窗内没有拉取的不在结果里）
	UserIDs []uuid.UUID
}

// TraceFetchUser 是一个用户在窗内的拉取统计。
type TraceFetchUser struct {
	UserID   uuid.UUID
	Fetches  int
	Failures int
	// DistinctIPs 是不同来源 IP 数；UAKinds 是不同 UA 原文数；Families 是客户端家族（升序去重）
	DistinctIPs int
	UAKinds     int
	Families    []string
	// SharedIPs 是窗内也被别的用户的订阅拉取过的来源 IP 数
	SharedIPs int
	Last      time.Time
	// IPs 是最多 TraceUserIPs 个来源（次数降序），IP 为明文
	IPs []TraceIPCount
}

// TraceIPCount 是一个用户在一个来源 IP 上的次数；Shared 为 true 表示窗内同一路里别的账号也用过这个 IP。
type TraceIPCount struct {
	IP     string
	Count  int
	Shared bool
}

// AdminQuota 是一行配额（与用户端「我的套餐」同口径）；Limit 为 nil 表示不限，Remaining 同理。
type AdminQuota struct {
	Metric string
	// Period 配额周期 total / cycle / day / month；后台改上限要按指标 + 周期定位一行
	Period    string
	Limit     *int64
	Consumed  int64
	Remaining *int64
}

// AdminSub 是后台看到的一份订阅。
type AdminSub struct {
	ID uuid.UUID
	// PlanID 是这一份现在的套餐（后台换套餐选目标时排除它、按它的类型筛候选）
	PlanID      uuid.UUID
	Label       *string
	PlanName    string
	PlanVersion int
	// Status 是库里的 status（active / expired）
	Status string
	// Live 是此刻是否生效（subscription 的状态口径 live）
	Live        bool
	PeriodStart time.Time
	PeriodEnd   time.Time
	// Permanent 是订阅上的永久标记（subscription 的 `permanent` 列）：期末是远期哨兵，后台不写天数
	Permanent bool
	// Amount 是订阅上的价格快照
	Amount decimal.Decimal
	// Quotas 按 metric 升序、同一指标内周期起点倒序；永不为 nil
	Quotas []AdminQuota
	// DeviceLimitOverride 是管理员覆盖（nil 沿用套餐版本，0 不限）；PlanMaxDevices 是锁定版本的设备数（nil 不限）
	DeviceLimitOverride *int
	PlanMaxDevices      *int
	// TrafficOverride 是每期流量的长期覆盖方式：plan（跟随套餐）/ limit / unlimited；TrafficOverrideBytes 只在 limit 时有值。
	// PlanTrafficBytes 是锁定版本的每期流量（nil 不限）。ThrottleOverrideKbps 是限速覆盖（nil 跟随套餐，0 不限），PlanThrottleKbps 是版本限速（nil 不限）
	TrafficOverride      string
	TrafficOverrideBytes *int64
	PlanTrafficBytes     *int64
	ThrottleOverrideKbps *int
	PlanThrottleKbps     *int
	// OnlineDevices 是在线设备数（计数口读失败时按 0）
	OnlineDevices int
	// IsTrial 是注册试用发的那一份（subscription_trials 里有它；续过费仍算）
	IsTrial bool
	// PausedAt、PausedBy 是订阅链接暂停（不活跃巡检 system、分销商 reseller、后台 admin），没暂停为 nil；InactivityExempt 是不活跃豁免
	PausedAt         *time.Time
	PausedBy         *string
	InactivityExempt bool
}

// AdminUserSubs 是一个用户的全部订阅。
type AdminUserSubs struct {
	// Subscriptions 按创建时间倒序；永不为 nil
	Subscriptions []AdminSub
	// Current 是「当前订阅」（生效的优先，再到期晚的，再创建晚的），是 Subscriptions 里那一项的副本；没有订阅为 nil
	Current *AdminSub
}
