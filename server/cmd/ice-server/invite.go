package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"text/tabwriter"
	"time"

	"github.com/nightlume/icedot/server/internal/config"
	"github.com/nightlume/icedot/server/internal/store"
)

const inviteUsage = `用法：
  ice-server invite new [-uses N] [-days D] [-note 备注]   生成邀请码（默认只能用 1 次、不过期）
  ice-server invite list                                   列出邀请码
  ice-server invite revoke <邀请码>                        作废邀请码
数据目录取 ICE_DATA_DIR（或 .env），服务运行中也可以使用。`

// inviteCmd manages registration invite codes from the command line.
func inviteCmd(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, inviteUsage)
		return 2
	}
	cfg := config.FromEnv()
	st, err := store.Open(filepath.Join(cfg.DataDir, "ice.db"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer st.Close()
	ctx := context.Background()
	switch args[0] {
	case "new":
		fs := flag.NewFlagSet("invite new", flag.ContinueOnError)
		uses := fs.Int("uses", 1, "可以注册几个账号")
		days := fs.Int("days", 0, "几天后过期，0 表示不过期")
		note := fs.String("note", "", "备注，例如给谁的")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		inv, err := st.CreateInvite(ctx, *uses, time.Duration(*days)*24*time.Hour, *note)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println(inv.Display())
		fmt.Fprintf(os.Stderr, "可用 %d 次，%s\n", inv.MaxUses, expiry(inv))
	case "list":
		list, err := st.Invites(ctx)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if len(list) == 0 {
			fmt.Println("还没有邀请码。用 icedot-server invite new 生成。")
			return 0
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "邀请码\t已用/可用\t状态\t过期\t备注\t创建")
		now := time.Now()
		for _, inv := range list {
			state := "可用"
			switch {
			case inv.Revoked:
				state = "已作废"
			case inv.Uses >= inv.MaxUses:
				state = "已用完"
			case !inv.Usable(now):
				state = "已过期"
			}
			fmt.Fprintf(tw, "%s\t%d/%d\t%s\t%s\t%s\t%s\n", inv.Display(), inv.Uses, inv.MaxUses, state, expiry(inv), inv.Note, inv.CreatedAt.Local().Format("2006-01-02 15:04"))
		}
		tw.Flush()
	case "revoke":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, inviteUsage)
			return 2
		}
		if err := st.RevokeInvite(ctx, args[1]); errors.Is(err, store.ErrNotFound) {
			fmt.Fprintln(os.Stderr, "没有这个邀请码")
			return 1
		} else if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println("已作废")
	default:
		fmt.Fprintln(os.Stderr, inviteUsage)
		return 2
	}
	return 0
}

func expiry(inv *store.Invite) string {
	if inv.ExpiresAt == nil {
		return "不过期"
	}
	return inv.ExpiresAt.Local().Format("2006-01-02 15:04") + " 过期"
}
