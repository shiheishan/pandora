package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	nodesvc "github.com/aegispanel/aegis/internal/module/node/service"
	"github.com/aegispanel/aegis/internal/pkg/authn"
	"github.com/aegispanel/aegis/internal/pkg/errs"
)

// errNodeImportDryRun 让演练的事务回滚；它不是失败。
var errNodeImportDryRun = errors.New("import-xboard-nodes: 演练，回滚")

// nodeImportPage 是读现有节点时每页条数。
const nodeImportPage = 100

func newImportXboardNodesCmd(configPath *string) *cobra.Command {
	var file, groupMap string
	var skipRelay []string
	var apply bool
	cmd := &cobra.Command{
		Use:   "import-xboard-nodes",
		Short: "把 Xboard 的节点排序、倍率、标签、权限组搬进面板，缺的建成草稿（默认只演练：全部做完再回滚；--apply 才提交）",
		RunE: func(c *cobra.Command, _ []string) error {
			if file == "" || groupMap == "" {
				return errors.New("--file 与 --group-map 必填")
			}
			nodes, err := readXbNodes(file)
			if err != nil {
				return err
			}
			groups, err := readGroupMap(groupMap)
			if err != nil {
				return err
			}
			return withServicesFor(c.Context(), *configPath, importTimeout, func(ctx context.Context, svc *services) error {
				ctx, err := importAdminContext(ctx, svc)
				if err != nil {
					return err
				}
				rep, err := runXbNodeImport(ctx, svc, nodes, groups, lowerAll(skipRelay), apply)
				printNodeImportReport(c.OutOrStdout(), rep, apply)
				return err
			})
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "节点导出文件（NDJSON，必填）")
	cmd.Flags().StringVar(&groupMap, "group-map", "", "Xboard 组 id → 面板权限组代码的 JSON 文件（必填）")
	cmd.Flags().StringSliceVar(&skipRelay, "skip-relay-host", nil, "这些入口地址不建中转（可重复给；用于要靠订阅网关改写的占位域名）")
	cmd.Flags().BoolVar(&apply, "apply", false, "提交；不带则演练后回滚")
	return cmd
}

func lowerAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(strings.TrimSpace(s))
	}
	return out
}

func readXbNodes(path string) ([]xbNode, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []xbNode
	r := bufio.NewReaderSize(f, 1<<20)
	for n := 1; ; n++ {
		line, err := r.ReadBytes('\n')
		if len(line) > 1 {
			var x xbNode
			if jerr := json.Unmarshal(line, &x); jerr != nil {
				return nil, fmt.Errorf("第 %d 行不是合法 JSON", n)
			}
			out = append(out, x)
		}
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// readGroupMap 读 {"1":"low","2":"enterprise"} 这样的映射：键是 Xboard 组 id，值是面板权限组代码。
func readGroupMap(path string) (map[int64]string, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	var m map[int64]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("权限组映射文件: %w", err)
	}
	return m, nil
}

// nodeImportReport 是一次节点迁入（或演练）的汇总，不含地址等现场信息。
type nodeImportReport struct {
	Total                              int
	Updated, Drafts, Skipped           int
	SortSet, RateSet, TagsSet, PoolAdd int
	Relays                             int
	Failures                           []string // 单个节点失败的原因（不含地址）
	Skips                              map[string]int
	// SkipNames 是不迁的原因对应的节点名（隐藏的、蜜罐的不列，数量太多且没有信息量）
	SkipNames map[string][]string
	// DraftLines 是要建的草稿明细（名称、协议、排序、国家、Xboard 组、入口、同名服务器），演练时给人过目
	DraftLines []string
	NoServer   int // 草稿里没有同名服务器的
	ExtraPools int
}

type nodeImportRefs struct {
	pools   map[int64]uuid.UUID
	servers map[string]string
}

// importAdminContext 给命令行里的写操作配上第一个管理员的身份（审计要有操作者）。
func importAdminContext(ctx context.Context, svc *services) (context.Context, error) {
	admins, err := svc.auth.AdminIDs(ctx)
	if err != nil {
		return ctx, err
	}
	if len(admins) == 0 {
		return ctx, errors.New("面板里没有管理员，写审计需要管理员身份")
	}
	return authn.With(ctx, authn.Principal{UserID: admins[0], SessionID: "import-xboard-nodes", Audience: authn.AudienceAdmin}), nil
}

// runXbNodeImport 在一个事务里做完全部节点迁入；apply 为假时最后回滚。ctx 里要已有管理员身份。
func runXbNodeImport(ctx context.Context, svc *services, nodes []xbNode, groups map[int64]string, skipRelay []string, apply bool) (nodeImportReport, error) {
	rep := nodeImportReport{Total: len(nodes), Skips: map[string]int{}, SkipNames: map[string][]string{}}
	refs, err := loadNodeImportRefs(ctx, svc, groups)
	if err != nil {
		return rep, err
	}
	existing, err := loadExistingNodes(ctx, svc)
	if err != nil {
		return rep, err
	}
	actions := planXbNodes(xbNodePlanIn{XB: nodes, Existing: existing, Pools: refs.pools, Servers: refs.servers, SkipRelayHosts: skipRelay})

	err = svc.tx.Do(ctx, func(ctx context.Context) error {
		if err := applyNodeActions(ctx, svc, actions, existing, &rep); err != nil {
			return err
		}
		if !apply {
			return errNodeImportDryRun
		}
		return nil
	})
	if errors.Is(err, errNodeImportDryRun) {
		err = nil
	}
	return rep, err
}

func loadNodeImportRefs(ctx context.Context, svc *services, groups map[int64]string) (nodeImportRefs, error) {
	refs := nodeImportRefs{pools: map[int64]uuid.UUID{}, servers: map[string]string{}}
	pools, err := svc.node.ListPools(ctx)
	if err != nil {
		return refs, err
	}
	byCode := map[string]uuid.UUID{}
	for _, p := range pools {
		byCode[p.Code] = p.ID
	}
	for gid, code := range groups {
		id, ok := byCode[code]
		if !ok {
			return refs, fmt.Errorf("权限组映射里 Xboard 组 %d 的代码 %q 在面板里不存在", gid, code)
		}
		refs.pools[gid] = id
	}
	servers, err := svc.node.ListServers(ctx, nodesvc.ServerFilter{})
	if err != nil {
		return refs, err
	}
	for _, s := range servers {
		refs.servers[normNodeName(s.Name)] = s.Name
	}
	return refs, nil
}

// loadExistingNodes 读面板里现有的全部节点（含已退役），倍率、标签、权限组用单取接口补齐。
func loadExistingNodes(ctx context.Context, svc *services) ([]pdNode, error) {
	var out []pdNode
	for off := 0; ; off += nodeImportPage {
		rows, total, err := svc.node.QueryNodes(ctx, nodesvc.NodeQuery{IncludeRetired: true, Limit: nodeImportPage, Offset: off})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			n, err := svc.node.GetAdminNode(ctx, r.ID)
			if err != nil {
				return nil, err
			}
			display := ""
			if n.DisplayName != nil {
				display = *n.DisplayName
			}
			out = append(out, pdNode{ID: n.ID, RowVersion: n.RowVersion, Name: n.Name, Display: display, Status: n.ServingStatus,
				Sort: n.SortOrder, Rate: n.TrafficRate, Tags: n.Tags, PoolIDs: n.PoolIDs})
		}
		if int64(off+len(rows)) >= total || len(rows) == 0 {
			return out, nil
		}
	}
}

// applyNodeActions 把规划写进当前事务：先改已有节点的倍率、标签、权限组，再建草稿与中转，最后统一排序。
// 单个节点的校验失败记进报告并继续；其余错误（数据库等）整体失败。
func applyNodeActions(ctx context.Context, svc *services, actions []xbNodeAction, existing []pdNode, rep *nodeImportReport) error {
	versions := map[uuid.UUID]int64{}
	for _, e := range existing {
		versions[e.ID] = e.RowVersion
	}
	var order []nodesvc.NodeOrderItem
	for _, a := range actions {
		switch a.Kind {
		case xbnSkip:
			rep.Skipped++
			rep.Skips[a.Reason]++
			if a.XB.Show == 1 && a.XB.MachineID != nil {
				rep.SkipNames[a.Reason] = append(rep.SkipNames[a.Reason], a.XB.Name)
			}
		case xbnUpdate:
			rep.Updated++
			if err := patchExistingNode(ctx, svc, a, versions, rep); err != nil {
				return err
			}
			if a.SetSort != nil {
				order = append(order, nodesvc.NodeOrderItem{ID: a.Existing.ID, SortOrder: *a.SetSort})
				rep.SortSet++
			}
			rep.ExtraPools += len(a.Extra)
		case xbnDraft:
			id, err := createDraftNode(ctx, svc, a, rep)
			if err != nil {
				return err
			}
			if id != uuid.Nil {
				rep.Drafts++
				rep.DraftLines = append(rep.DraftLines, draftLine(a))
			}
		}
	}
	return reorderImported(ctx, svc, order, versions)
}

// validationFailure 判断错误是不是单个节点的校验或冲突类错误（可以记下来继续）。
func validationFailure(err error) (string, bool) {
	var e *errs.Error
	if errors.As(err, &e) && (e.Code == errs.ValidationFailed || e.Code == errs.Conflict) {
		msg := e.Message
		for k, v := range e.Fields {
			msg += fmt.Sprintf("；%s：%s", k, v)
		}
		return msg, true
	}
	return "", false
}

func patchExistingNode(ctx context.Context, svc *services, a xbNodeAction, versions map[uuid.UUID]int64, rep *nodeImportReport) error {
	if a.SetRate == nil && a.SetTags == nil && len(a.AddPools) == 0 {
		return nil
	}
	patch := nodesvc.NodePatch{RowVersion: versions[a.Existing.ID], TrafficRate: a.SetRate, Tags: a.SetTags}
	if len(a.AddPools) > 0 {
		pools := append(append([]uuid.UUID{}, a.Existing.PoolIDs...), a.AddPools...)
		patch.PoolIDs = &pools
	}
	n, err := svc.node.PatchNode(ctx, a.Existing.ID, patch)
	if err != nil {
		if msg, ok := validationFailure(err); ok {
			rep.Failures = append(rep.Failures, fmt.Sprintf("改 %s：%s", a.XB.Name, msg))
			return nil
		}
		return fmt.Errorf("改节点 %s: %w", a.XB.Name, err)
	}
	versions[n.ID] = n.RowVersion
	if a.SetRate != nil {
		rep.RateSet++
	}
	if a.SetTags != nil {
		rep.TagsSet++
	}
	rep.PoolAdd += len(a.AddPools)
	return nil
}

func createDraftNode(ctx context.Context, svc *services, a xbNodeAction, rep *nodeImportReport) (uuid.UUID, error) {
	rate := a.Rate
	n, err := svc.node.CreateNode(ctx, nodesvc.NodeInput{
		Name: a.Name, PoolIDs: a.PoolIDs, NodeType: a.XB.Type, TrafficRate: &rate, CountryCode: a.Country,
		ServerPort: a.XB.ServerPort, ProtocolConfig: a.Config, SortOrder: a.XB.Sort, Tags: a.Tags,
	})
	if err != nil {
		if msg, ok := validationFailure(err); ok {
			rep.Failures = append(rep.Failures, fmt.Sprintf("建草稿 %s：%s", a.Name, msg))
			return uuid.Nil, nil
		}
		return uuid.Nil, fmt.Errorf("建草稿 %s: %w", a.Name, err)
	}
	if a.ServerName == "" {
		rep.NoServer++
	}
	if a.RelayHost == "" {
		return n.ID, nil
	}
	if _, err := svc.node.CreateNodeRelay(ctx, n.ID, nodesvc.NodeRelayInput{Name: "七七云入口", ServerHost: a.RelayHost, ServerPort: a.RelayPort}); err != nil {
		if msg, ok := validationFailure(err); ok {
			rep.Failures = append(rep.Failures, fmt.Sprintf("建中转 %s：%s", a.Name, msg))
			return n.ID, nil
		}
		return uuid.Nil, fmt.Errorf("建中转 %s: %w", a.Name, err)
	}
	rep.Relays++
	return n.ID, nil
}

// reorderImported 分批写排序（一次最多 200 个）；版本用前面改过之后的最新值。
func reorderImported(ctx context.Context, svc *services, order []nodesvc.NodeOrderItem, versions map[uuid.UUID]int64) error {
	for i := range order {
		order[i].RowVersion = versions[order[i].ID]
	}
	const batch = 200
	for i := 0; i < len(order); i += batch {
		end := min(i+batch, len(order))
		if err := svc.node.ReorderNodes(ctx, order[i:end]); err != nil {
			return fmt.Errorf("写排序: %w", err)
		}
	}
	return nil
}

func printNodeImportReport(w io.Writer, r nodeImportReport, applied bool) {
	mode := "演练（已回滚，库里没有任何改动）"
	if applied {
		mode = "已提交"
	}
	fmt.Fprintf(w, "模式：%s\nXboard 节点 %d：已有节点更新 %d，建草稿 %d，不迁 %d\n", mode, r.Total, r.Updated, r.Drafts, r.Skipped)
	fmt.Fprintf(w, "已有节点：排序 %d，倍率 %d，标签 %d，补权限组 %d（面板里多出 Xboard 没有的权限组 %d 处，只报告不删）\n", r.SortSet, r.RateSet, r.TagsSet, r.PoolAdd, r.ExtraPools)
	fmt.Fprintf(w, "草稿：其中没有同名服务器 %d；入口中转 %d\n", r.NoServer, r.Relays)
	reasons := make([]string, 0, len(r.Skips))
	for k := range r.Skips {
		reasons = append(reasons, k)
	}
	sort.Strings(reasons)
	for _, k := range reasons {
		fmt.Fprintf(w, "不迁：%s × %d\n", k, r.Skips[k])
		for _, n := range r.SkipNames[k] {
			fmt.Fprintf(w, "    %s\n", n)
		}
	}
	if len(r.DraftLines) > 0 {
		fmt.Fprintf(w, "草稿明细 %d 个：\n", len(r.DraftLines))
		for _, l := range r.DraftLines {
			fmt.Fprintf(w, "  %s\n", l)
		}
	}
	if len(r.Failures) > 0 {
		fmt.Fprintf(w, "单个节点失败 %d 个：\n  %s\n", len(r.Failures), strings.Join(r.Failures, "\n  "))
	}
}

// draftLine 是一个草稿的一行明细（不含密钥）。
func draftLine(a xbNodeAction) string {
	server := "无同名服务器"
	if a.ServerName != "" {
		server = "服务器:" + a.ServerName
	}
	return fmt.Sprintf("[%d] %s | %s | %s | Xboard组%v | 入口 %s:%d | %s", a.XB.Sort, a.Name, a.XB.Type, a.Country, a.XB.GroupIDs, a.RelayHost, a.RelayPort, server)
}
