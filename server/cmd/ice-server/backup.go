package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nightlume/icedot/server/internal/backup"
	"github.com/nightlume/icedot/server/internal/config"
	"github.com/nightlume/icedot/server/internal/store"
)

func backupConfig(cfg config.Config) backup.Config {
	return backup.Config{DataDir: cfg.DataDir, Dir: cfg.BackupDir, Keep: cfg.BackupKeep}
}

const backupUsage = `用法：
  ice-server backup         立即备份一次（服务运行中也可以）
  ice-server backup list    列出已有备份
备份位置取 BACKUP_DIR（默认 <数据目录>/backups）。恢复：停掉服务，把某个备份里的
ice.db、secret.key、files/ 复制回数据目录，删掉旧的 ice.db-wal 和 ice.db-shm，再启动。`

func backupCmd(args []string) int {
	cfg := config.FromEnv()
	bc := backupConfig(cfg)
	if len(args) > 0 {
		if args[0] != "list" {
			fmt.Fprintln(os.Stderr, backupUsage)
			return 2
		}
		snaps, err := backup.List(bc.Dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		for _, s := range snaps {
			fmt.Println(s.At.Format("2006-01-02 15:04:05"), s.Path)
		}
		return 0
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, "ice.db"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer st.Close()
	path, err := backup.Run(context.Background(), st, bc)
	if err != nil {
		fmt.Fprintln(os.Stderr, "备份失败：", err)
		return 1
	}
	fmt.Println("已备份到", path)
	return 0
}
