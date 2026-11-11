package app

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/shopspring/decimal"
	"github.com/spf13/cobra"

	commissionsvc "github.com/aegispanel/aegis/internal/module/commission/service"
	identitysvc "github.com/aegispanel/aegis/internal/module/identity/service"
	"github.com/aegispanel/aegis/internal/pkg/authn"
)

// commissionReport 是一次期初佣金迁入（或演练）的汇总，不含邮箱。
type commissionReport struct {
	WithCommission, Moved, AlreadyDone, NoAccount int
	Cents                                         int64
}

func newImportXboardCommissionCmd(configPath *string) *cobra.Command {
	var file string
	var apply bool
	cmd := &cobra.Command{
		Use:   "import-xboard-commission",
		Short: "把已迁入账号的旧站佣金从余额搬回可提现佣金（默认只演练：全部做完再回滚；--apply 才提交）",
		RunE: func(c *cobra.Command, _ []string) error {
			if file == "" {
				return errors.New("--file 必填（用户导出文件）")
			}
			users, err := readXbUsers(file)
			if err != nil {
				return err
			}
			return withServicesFor(c.Context(), *configPath, importTimeout, func(ctx context.Context, svc *services) error {
				rep, err := runXbCommission(ctx, svc, users, apply)
				printCommissionReport(c.OutOrStdout(), rep, apply)
				return err
			})
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "用户导出文件（NDJSON，必填，与 import-xboard 用的同一份）")
	cmd.Flags().BoolVar(&apply, "apply", false, "提交；不带则演练后回滚")
	return cmd
}

// runXbCommission 在一个事务里给每个有旧站佣金余额、且已迁入的账号记期初可提现佣金；重跑安全（已记过的跳过）。
func runXbCommission(ctx context.Context, svc *services, users []xbUser, apply bool) (commissionReport, error) {
	var rep commissionReport
	admins, err := svc.auth.AdminIDs(ctx)
	if err != nil {
		return rep, err
	}
	if len(admins) == 0 {
		return rep, errors.New("面板里没有管理员，迁入需要管理员身份")
	}
	ctx = authn.With(ctx, authn.Principal{UserID: admins[0], SessionID: "import-xboard-commission", Audience: authn.AudienceAdmin})

	err = svc.tx.Do(ctx, func(ctx context.Context) error {
		for _, u := range users {
			if u.IsAdmin != 0 || u.IsStaff != 0 || u.CommissionBalance <= 0 || !identitysvc.ValidEmail(u.Email) {
				continue
			}
			rep.WithCommission++
			ex, err := svc.identity.FindByEmail(ctx, u.Email)
			if err != nil {
				if isNotFound(err) {
					rep.NoAccount++
					continue
				}
				return err
			}
			moved, err := svc.commission.ImportOpening(ctx, ex.ID, decimal.New(u.CommissionBalance, -2), commissionsvc.OpeningSourceXboard)
			if err != nil {
				return fmt.Errorf("导入 Xboard 用户 %d: %w", u.ID, err)
			}
			if !moved {
				rep.AlreadyDone++
				continue
			}
			rep.Moved++
			rep.Cents += u.CommissionBalance
		}
		if !apply {
			return errImportDryRun
		}
		return nil
	})
	if errors.Is(err, errImportDryRun) {
		err = nil
	}
	return rep, err
}

func printCommissionReport(w io.Writer, r commissionReport, applied bool) {
	mode := "演练（已回滚，库里没有任何改动）"
	if applied {
		mode = "已提交"
	}
	fmt.Fprintf(w, "模式：%s\n有旧站佣金余额 %d 人；搬回可提现佣金 %d 人，合计 %d 分；此前已搬过 %d 人；找不到账号 %d 人\n",
		mode, r.WithCommission, r.Moved, r.Cents, r.AlreadyDone, r.NoAccount)
}
