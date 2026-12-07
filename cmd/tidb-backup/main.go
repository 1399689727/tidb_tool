// 文件功能：提供 TiDB 备份命令入口，负责日志、元数据上传和飞书通知。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alecthomas/kingpin"
	_ "github.com/go-sql-driver/mysql"
	rotatelogs "github.com/lestrrat-go/file-rotatelogs"
	"github.com/rifflock/lfshook"
	"github.com/sirupsen/logrus"
	prefixed "github.com/x-cray/logrus-prefixed-formatter"
	"tidb2tidb/internal/backup"
	"tidb2tidb/internal/config"
	"tidb2tidb/internal/logging"
	"tidb2tidb/internal/retry"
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

// sendMsg 向飞书发送备份通知，网络失败时等待 3 秒重试一次。
func sendMsg(ctx context.Context, apiURL, message string) error {
	data, err := json.Marshal(map[string]interface{}{
		"msg_type": "text",
		"content":  map[string]string{"text": "TiDB Backup: " + message},
	})
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	return retry.Do(ctx, func() error {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(data))
		if err != nil {
			return err
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return fmt.Errorf("飞书接口返回 HTTP %s", response.Status)
		}
		return nil
	})
}

// run 解析配置并执行备份、元数据上传和可选的飞书通知。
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
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	notifyFailure := func(err error) {
		if *flyURL == "" {
			return
		}
		if notifyErr := sendMsg(ctx, *flyURL, fmt.Sprintf("%s: %s", *bucketFolder, err)); notifyErr != nil {
			logrus.Errorf("发送失败通知失败: %v", notifyErr)
		}
	}
	user, password, err := config.ParsePair(*userPassword, "user_pwd")
	if err != nil {
		notifyFailure(err)
		return fmt.Errorf("数据库凭据无效: %w", err)
	}
	accessKey, secretKey, err := config.ParsePair(*s3Secret, "s3_secret")
	if err != nil {
		notifyFailure(err)
		return fmt.Errorf("S3 凭据无效: %w", err)
	}
	bucket, prefix, err := config.ParsePair(*bucketFolder, "bucket_folder")
	if err != nil {
		notifyFailure(err)
		return err
	}
	store := &backup.S3{
		Bucket: bucket, Folder: prefix, EndPoint: *s3Host,
		AccessKeyID: accessKey, AccessKey: secretKey, Rate: *rateLimit,
	}
	if err = store.RunS3(ctx); err != nil {
		notifyFailure(err)
		return fmt.Errorf("准备备份存储失败: %w", err)
	}
	backupJob := &backup.Backup{
		S3: store, HostUser: user, HostPwd: password, SHost: *sourceHost,
		DefaultDB: "information_schema", BackupDB: *databaseName,
	}
	if err = backupJob.Run(ctx); err != nil {
		notifyFailure(err)
		return fmt.Errorf("TiDB 备份失败: %w", err)
	}
	result := backupJob.BackResult
	metadata := fmt.Sprintf("ExecutionTime: %s BackupTS: %d Size: %d", result.ExecutionTime, result.BackupTS, result.Size)
	if err = os.WriteFile(filepath.Join("Logs", "backup_ts"), []byte(metadata), 0640); err != nil {
		notifyFailure(err)
		return fmt.Errorf("写入备份元数据失败: %w", err)
	}
	if err = store.UploadObject(ctx, prefix+"/backup_ts", strings.NewReader(metadata), int64(len(metadata)), "text/plain; charset=utf-8"); err != nil {
		notifyFailure(err)
		return fmt.Errorf("上传备份元数据失败: %w", err)
	}
	if *flyURL != "" {
		if err = sendMsg(ctx, *flyURL, fmt.Sprintf("%s: backup succeeded", prefix)); err != nil {
			return fmt.Errorf("备份已完成，但发送成功通知失败: %w", err)
		}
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
