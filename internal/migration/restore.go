// 文件功能：执行从共享 S3 备份到目标 TiDB 的恢复流程。
package migration

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/go-sql-driver/mysql"
	"tidb2tidb/internal/backup"
	"tidb2tidb/internal/retry"
)

// Restore 保存目标 TiDB 和本次备份的恢复配置。
type Restore struct {
	S3         *backup.S3
	HostUser   string
	HostPwd    string
	DHost      string
	DefaultDB  string
	BackupDB   string
	RestoreSQL string
}

// Run 在目标 TiDB 执行恢复；仅连接检查重试，RESTORE 失败后由调用方核对远端状态。
func (r *Restore) Run(ctx context.Context) error {
	if r.S3 == nil {
		return fmt.Errorf("恢复存储未初始化")
	}
	dsn := (&mysql.Config{
		User: r.HostUser, Passwd: r.HostPwd, Net: "tcp", Addr: r.DHost,
		DBName: r.DefaultDB, ParseTime: true,
	}).FormatDSN()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return fmt.Errorf("打开目标 TiDB 连接失败: %w", err)
	}
	defer db.Close()
	if err := retry.Do(ctx, func() error { return db.PingContext(ctx) }); err != nil {
		return fmt.Errorf("连接目标 TiDB 失败: %w", err)
	}
	r.RestoreSQL = fmt.Sprintf("RESTORE DATABASE %s FROM '%s';", backup.QuoteDatabase(r.BackupDB), r.S3.URI())
	if _, err := db.ExecContext(ctx, r.RestoreSQL); err != nil {
		return fmt.Errorf("TiDB RESTORE 结果未确认；请先核对目标 TiDB 恢复任务，再决定是否重试: %w", err)
	}
	return nil
}
