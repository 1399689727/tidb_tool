// 文件功能：提供 TiDB 备份命令入口，负责日志、元数据上传和飞书通知。
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/alecthomas/kingpin"
	_ "github.com/go-sql-driver/mysql"
	rotatelogs "github.com/lestrrat-go/file-rotatelogs"
	"github.com/rifflock/lfshook"
	"github.com/sirupsen/logrus"
	prefixed "github.com/x-cray/logrus-prefixed-formatter"
	"tidb2tidb/internal/adapters/feishu"
	"tidb2tidb/internal/adapters/localmetadata"
	"tidb2tidb/internal/app"
	"tidb2tidb/internal/config"
	"tidb2tidb/internal/logging"
)

var stdFormatter *prefixed.TextFormatter
var fileFormatter *prefixed.TextFormatter

// init 初始化命令行日志格式。
func init() {
	logging.AddRedactionHook()
	stdFormatter = &prefixed.TextFormatter{
		FullTimestamp: true, TimestampFormat: "2006-01-02.15:04:05.000000",
		ForceFormatting: true, ForceColors: true,
	}
	fileFormatter = &prefixed.TextFormatter{
		FullTimestamp: true, TimestampFormat: "2006-01-02.15:04:05.000000",
		ForceFormatting: true, DisableColors: true,
	}
	logrus.SetFormatter(stdFormatter)
}

// configureLogging 将按日轮转的运行日志写入 Logs 目录。
func configureLogging() error {
	if err := os.MkdirAll("Logs", 0750); err != nil {
		return fmt.Errorf("创建日志目录失败: %w", err)
	}
	writer, err := rotatelogs.New(filepath.Join("Logs", "backup-access_log.%Y%m%d"))
	if err != nil {
		return fmt.Errorf("初始化轮转日志失败: %w", err)
	}
	logrus.AddHook(lfshook.NewHook(lfshook.WriterMap{
		logrus.InfoLevel:  writer,
		logrus.DebugLevel: writer,
		logrus.ErrorLevel: writer,
	}, fileFormatter))
	logrus.SetOutput(os.Stdout)
	return nil
}

// run 解析命令参数、组装依赖并调用单次备份用例。
func run() error {
	debug := kingpin.Flag("debug", "Enable debug mode.").Bool()
	sourceHost := kingpin.Arg("s_host", "源 TiDB 地址 ip:port").Required().String()
	databaseName := kingpin.Arg("db_name", "* 或数据库名").Required().String()
	bucketFolder := kingpin.Arg("bucket_folder", "bucket:prefix；也可设 TIDB_BACKUP_BUCKET").Default(os.Getenv("TIDB_BACKUP_BUCKET")).String()
	flyURL := kingpin.Arg("fly_url", "飞书机器人 webhook；也可设 FEISHU_WEBHOOK").Default(os.Getenv("FEISHU_WEBHOOK")).String()
	userPassword := kingpin.Arg("user_pwd", "数据库账号:密码；也可设 TIDB_USER_PWD").Default(os.Getenv("TIDB_USER_PWD")).String()
	s3Host := kingpin.Arg("s3_host", "S3 endpoint；也可设 TIDB_S3_ENDPOINT").Default(os.Getenv("TIDB_S3_ENDPOINT")).String()
	s3Secret := kingpin.Arg("s3_secret", "S3 access key:secret key；也可设 TIDB_S3_SECRET").Default(os.Getenv("TIDB_S3_SECRET")).String()
	rateLimit := kingpin.Arg("rate_limit", "备份限速 MB/s").Default("512").Int()
	kingpin.Parse()
	if *debug {
		logrus.SetLevel(logrus.DebugLevel)
	}
	if *rateLimit <= 0 {
		return fmt.Errorf("rate_limit 必须大于 0")
	}
	if *bucketFolder == "" {
		return fmt.Errorf("必须提供 bucket_folder 或设置 TIDB_BACKUP_BUCKET")
	}
	if *s3Host == "" {
		return fmt.Errorf("必须提供 s3_host 或设置 TIDB_S3_ENDPOINT")
	}
	if err := configureLogging(); err != nil {
		return err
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
	var notifier app.Notifier
	if *flyURL != "" {
		notifier = feishu.Client{Webhook: *flyURL}
	}
	service := app.BackupService{
		Metadata: localmetadata.Writer{Path: filepath.Join("Logs", "backup_ts")},
		Notifier: notifier,
	}
	_, err = service.Run(ctx, app.BackupRequest{
		SourceHost: *sourceHost, DatabaseName: *databaseName,
		Bucket: bucket, Prefix: prefix, S3Endpoint: *s3Host,
		DatabaseUser: user, DatabasePassword: password,
		S3AccessKeyID: accessKey, S3Secret: secretKey, RateLimit: *rateLimit,
	})
	if err != nil {
		return err
	}
	logrus.Info("TiDB 备份完成")
	return nil
}

// main 在命令边界记录错误并返回非零退出码。
func main() {
	if err := run(); err != nil {
		logrus.Error(err)
		os.Exit(1)
	}
}
