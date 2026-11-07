package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"text/tabwriter"
	"time"

	"icedot.local/server/internal/config"
	"icedot.local/server/internal/store"
)

// usageCmd prints every user's consumption over the last N days.
func usageCmd(args []string) int {
	fs := flag.NewFlagSet("usage", flag.ContinueOnError)
	days := fs.Int("days", 7, "统计最近几天（含今天）")
	fs.Usage = func() { fmt.Fprintln(os.Stderr, "用法：icedot-server usage [-days N]   各用户最近 N 天的模型用量") }
	if fs.Parse(args) != nil {
		return 2
	}
	cfg := config.FromEnv()
	st, err := store.Open(filepath.Join(cfg.DataDir, "icedot.db"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer st.Close()
	since := time.Now().AddDate(0, 0, -(*days - 1)).Format(time.DateOnly)
	rows, err := st.UsageByUser(context.Background(), since)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintf(tw, "用户\t调用\t输入\t其中缓存\t输出\t计入额度\t图片\t视频\t\n")
	for _, u := range rows {
		fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t\n", u.UserID, u.Calls, u.PromptTokens, u.CachedTokens, u.CompletionTokens, u.Billable(), u.Images, u.Videos)
	}
	tw.Flush()
	fmt.Printf("（%s 起；计入额度 = 输入 − 缓存命中 + 输出）\n", since)
	return 0
}
