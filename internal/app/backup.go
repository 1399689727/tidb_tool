// 文件功能：编排单次 TiDB 备份用例及其元数据和通知。
package app

import (
	"context"
	"fmt"
	"strings"

	"tidb2tidb/internal/backup"
	"tidb2tidb/internal/logging"
)

// BackupRequest 保存单次备份用例所需的已解析配置。
type BackupRequest struct {
	SourceHost       string
	DatabaseName     string
	Bucket           string
	Prefix           string
	S3Endpoint       string
	DatabaseUser     string
	DatabasePassword string
	S3AccessKeyID    string
	S3Secret         string
	RateLimit        int
}

// MetadataWriter 保存备份元数据到本地等持久化位置。
type MetadataWriter interface {
	Write(ctx context.Context, content []byte) error
}

// Notifier 发送备份流程通知。
type Notifier interface {
	Notify(ctx context.Context, message string) error
}

// BackupService 执行单次 TiDB 备份用例。
type BackupService struct {
	Metadata MetadataWriter
	Notifier Notifier
}

// Run 校验备份配置，准备存储并执行 TiDB 备份；成功后保存并上传时间戳元数据，再发送可选通知。
// 返回备份结果；任一阶段失败时返回对应错误，并在配置通知器时发送失败通知。
func (s BackupService) Run(ctx context.Context, request BackupRequest) (*backup.BackupResult, error) {
	if request.SourceHost == "" || request.DatabaseName == "" || request.Bucket == "" || request.S3Endpoint == "" {
		return nil, fmt.Errorf("备份配置缺少源地址、数据库、bucket 或 S3 endpoint")
	}
	if request.RateLimit <= 0 {
		return nil, fmt.Errorf("rate_limit 必须大于 0")
	}
	if s.Metadata == nil {
		return nil, fmt.Errorf("备份元数据写入器未配置")
	}

	store := &backup.S3{
		Bucket: request.Bucket, Folder: request.Prefix, EndPoint: request.S3Endpoint,
		AccessKeyID: request.S3AccessKeyID, AccessKey: request.S3Secret, Rate: request.RateLimit,
	}
	if err := store.RunS3(ctx); err != nil {
		return nil, s.fail(ctx, request, "准备备份存储失败", err)
	}

	job := &backup.Backup{
		S3: store, HostUser: request.DatabaseUser, HostPwd: request.DatabasePassword,
		SHost: request.SourceHost, DefaultDB: "information_schema", BackupDB: request.DatabaseName,
	}
	if err := job.Run(ctx); err != nil {
		return nil, s.fail(ctx, request, "TiDB 备份失败", err)
	}
	if job.BackResult == nil {
		return nil, s.fail(ctx, request, "TiDB 备份未返回结果", fmt.Errorf("备份结果为空"))
	}

	result := job.BackResult
	metadata := []byte(fmt.Sprintf("ExecutionTime: %s BackupTS: %d Size: %d", result.ExecutionTime, result.BackupTS, result.Size))
	if err := s.Metadata.Write(ctx, metadata); err != nil {
		return nil, s.fail(ctx, request, "写入备份元数据失败", err)
	}
	if err := store.UploadObject(ctx, request.Prefix+"/backup_ts", strings.NewReader(string(metadata)), int64(len(metadata)), "text/plain; charset=utf-8"); err != nil {
		return nil, s.fail(ctx, request, "上传备份元数据失败", err)
	}
	if s.Notifier != nil {
		message := fmt.Sprintf("%s:%s: backup succeeded", request.Bucket, request.Prefix)
		if err := s.Notifier.Notify(ctx, message); err != nil {
			return nil, fmt.Errorf("备份已完成，但发送成功通知失败: %w", err)
		}
	}
	return result, nil
}

// fail 为错误补充失败阶段，并尝试发送可选的失败通知；通知也失败时会一并返回通知错误。
func (s BackupService) fail(ctx context.Context, request BackupRequest, stage string, err error) error {
	wrapped := fmt.Errorf("%s: %w", stage, err)
	if s.Notifier == nil {
		return wrapped
	}
	message := logging.Redact(fmt.Sprintf("%s:%s: %s", request.Bucket, request.Prefix, wrapped.Error()))
	if notifyErr := s.Notifier.Notify(ctx, message); notifyErr != nil {
		return fmt.Errorf("%w；发送失败通知也失败: %v", wrapped, notifyErr)
	}
	return wrapped
}
