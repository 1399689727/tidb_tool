// 文件功能：编排 TiDB 全量备份、目标恢复和 TiCDC changefeed 创建用例。
package app

import (
	"context"
	"fmt"

	"tidb2tidb/internal/backup"
	"tidb2tidb/internal/migration"
)

// MigrationRequest 保存 TiDB 迁移用例所需的已解析配置。
type MigrationRequest struct {
	SourceHost       string
	SourcePDHost     string
	DestinationHost  string
	DatabaseName     string
	Bucket           string
	Prefix           string
	S3Endpoint       string
	DatabaseUser     string
	DatabasePassword string
	S3AccessKeyID    string
	S3Secret         string
	RateLimit        int
	CtlVersion       string
	ConfigPath       string
}

// MigrationService 执行 TiDB 备份、恢复和 TiCDC 同步用例。
type MigrationService struct{}

// Run 按顺序准备存储、备份源库、恢复目标库并创建 changefeed。
func (MigrationService) Run(ctx context.Context, request MigrationRequest) error {
	if request.SourceHost == "" || request.SourcePDHost == "" || request.DestinationHost == "" || request.DatabaseName == "" {
		return fmt.Errorf("迁移配置缺少源地址、PD 地址、目标地址或数据库名")
	}
	if request.Bucket == "" || request.S3Endpoint == "" {
		return fmt.Errorf("迁移配置缺少 bucket 或 S3 endpoint")
	}
	if request.RateLimit <= 0 {
		return fmt.Errorf("rate_limit 必须大于 0")
	}
	store := &backup.S3{
		Bucket: request.Bucket, Folder: request.Prefix, EndPoint: request.S3Endpoint,
		AccessKeyID: request.S3AccessKeyID, AccessKey: request.S3Secret, Rate: request.RateLimit,
	}
	if err := store.RunS3(ctx); err != nil {
		return fmt.Errorf("准备备份存储失败: %w", err)
	}

	backupJob := &backup.Backup{
		S3: store, HostUser: request.DatabaseUser, HostPwd: request.DatabasePassword,
		SHost: request.SourceHost, DefaultDB: "information_schema",
		BackupDB: request.DatabaseName,
	}
	if err := backupJob.Run(ctx); err != nil {
		return fmt.Errorf("TiDB 备份失败: %w", err)
	}

	restoreJob := &migration.Restore{
		S3: store, HostUser: request.DatabaseUser, HostPwd: request.DatabasePassword,
		DHost: request.DestinationHost, DefaultDB: "information_schema",
		BackupDB: request.DatabaseName,
	}
	if err := restoreJob.Run(ctx); err != nil {
		return err
	}

	changefeed := &migration.ChangeFeed{
		Backup: backupJob, Restore: restoreJob, SPdHost: request.SourcePDHost,
		CtlVersion: request.CtlVersion, ConfigPath: request.ConfigPath,
	}
	if err := changefeed.Run(ctx); err != nil {
		return err
	}
	return nil
}
