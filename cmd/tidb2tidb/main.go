// 文件功能：提供 TiDB 全量迁移命令入口，串联备份、恢复和 TiCDC 同步。
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/alecthomas/kingpin"
	_ "github.com/go-sql-driver/mysql"
	"github.com/sirupsen/logrus"
	"tidb2tidb/internal/backup"
	"tidb2tidb/internal/config"
	"tidb2tidb/internal/logging"
	"tidb2tidb/internal/migration"
)

// init 注册全局日志脱敏钩子，避免敏感信息写入终端或日志文件。
func init() {
	logging.AddRedactionHook()
}

// run 解析参数并顺序执行备份、恢复和 TiCDC 创建流程。
func run() error {
	debug := kingpin.Flag("debug", "Enable debug mode.").Bool()
	sourceHost := kingpin.Arg("s_host", "源 TiDB 地址 ip:port").Required().String()
	sourcePDHost := kingpin.Arg("s_pd_host", "源 PD 地址 ip:port").Required().String()
	databaseName := kingpin.Arg("db_name", "* 或数据库名").Required().String()
	destinationHost := kingpin.Arg("d_host", "目标 TiDB 地址 ip:port").Required().String()
	bucketFolder := kingpin.Arg("bucket_folder", "bucket:prefix，必填以避免误清理默认路径").Default(os.Getenv("TIDB_BACKUP_BUCKET")).String()
	ctlVersion := kingpin.Arg("ctl_version", "TiUP ctl 版本").Default("ctl:v5.2.3").String()
	userPassword := kingpin.Arg("user_pwd", "数据库账号:密码；也可设 TIDB_USER_PWD").Default(os.Getenv("TIDB_USER_PWD")).String()
	s3Host := kingpin.Arg("s3_host", "S3 endpoint；也可设 TIDB_S3_ENDPOINT").Default(os.Getenv("TIDB_S3_ENDPOINT")).String()
	s3Secret := kingpin.Arg("s3_secret", "S3 access key:secret key；也可设 TIDB_S3_SECRET").Default(os.Getenv("TIDB_S3_SECRET")).String()
	rateLimit := kingpin.Arg("rate_limit", "备份限速 MB/s").Default("1024").Int()
	kingpin.Parse()
	if *debug {
		logrus.SetLevel(logrus.DebugLevel)
	}
	if *bucketFolder == "" {
		return fmt.Errorf("必须提供 bucket_folder 或设置 TIDB_BACKUP_BUCKET")
	}
	if *s3Host == "" {
		return fmt.Errorf("必须提供 s3_host 或设置 TIDB_S3_ENDPOINT")
	}
	if *rateLimit <= 0 {
		return fmt.Errorf("rate_limit 必须大于 0")
	}
	user, password, err := config.ParsePair(*userPassword, "user_pwd")
	if err != nil {
		return fmt.Errorf("数据库凭据无效: %w", err)
	}
	accessKey, secretKey, err := config.ParsePair(*s3Secret, "s3_secret")
	if err != nil {
		return fmt.Errorf("S3 凭据无效: %w", err)
	}
	bucket, prefix, err := config.ParsePair(*bucketFolder, "bucket_folder")
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	store := &backup.S3{
		Bucket: bucket, Folder: prefix, EndPoint: *s3Host,
		AccessKeyID: accessKey, AccessKey: secretKey, Rate: *rateLimit,
	}
	if err := store.RunS3(ctx); err != nil {
		return fmt.Errorf("准备备份存储失败: %w", err)
	}
	backupJob := &backup.Backup{
		S3: store, HostUser: user, HostPwd: password, SHost: *sourceHost,
		DefaultDB: "information_schema", BackupDB: *databaseName,
	}
	if err := backupJob.Run(ctx); err != nil {
		return fmt.Errorf("TiDB 备份失败: %w", err)
	}
	restoreJob := &migration.Restore{
		S3: store, HostUser: user, HostPwd: password, DHost: *destinationHost,
		DefaultDB: "information_schema", BackupDB: *databaseName,
	}
	if err := restoreJob.Run(ctx); err != nil {
		return err
	}
	changefeed := &migration.ChangeFeed{
		Backup: backupJob, Restore: restoreJob, SPdHost: *sourcePDHost,
		CtlVersion: *ctlVersion, ConfigPath: "configs/cdc_changefeed.toml",
	}
	if err := changefeed.Run(ctx); err != nil {
		return err
	}
	logrus.Info("TiDB 备份、恢复与 TiCDC changefeed 创建完成")
	return nil
}

// main 在命令边界记录错误并返回非零退出码。
func main() {
	if err := run(); err != nil {
		logrus.Error(err)
		os.Exit(1)
	}
}
