// 文件功能：封装 MinIO 存储操作及 TiDB 数据库备份流程。
package backup

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/minio/minio-go/v6"
	"github.com/sirupsen/logrus"

	"tidb2tidb/internal/retry"
)

// S3 保存 S3/MinIO 连接信息和当前 bucket/prefix。
type S3 struct {
	Bucket      string
	Folder      string
	EndPoint    string
	AccessKeyID string
	AccessKey   string
	Rate        int
	UseSSL      bool
	minioClient *minio.Client
}

// RunS3 创建 MinIO 客户端并准备备份存储：bucket 不存在时创建，已存在时清理目标 prefix。
func (s *S3) RunS3(ctx context.Context) (err error) {

	// 初始化 MinIO 客户端。
	minioClient, err := minio.New(s.EndPoint, s.AccessKeyID, s.AccessKey, s.UseSSL)
	s.minioClient = minioClient
	if err != nil {
		return
	}
	// 创建bucket name
	err = s.checkBucket(ctx)
	if err != nil {
		return
	}
	return
}

// checkBucket 检查 bucket；已存在时清理配置的目标 prefix。
func (s *S3) checkBucket(ctx context.Context) error {

	location := "us-east-1"
	var exists bool
	err := retry.Do(ctx, func() error {
		var checkErr error
		exists, checkErr = s.minioClient.BucketExists(s.Bucket)
		return checkErr
	})
	if err != nil {
		return err
	}
	logrus.Debug(exists)
	if exists == true {
		err = s.checkFolder(ctx, s.Bucket, s.Folder)
		if err != nil {
			return err
		}
	} else {
		err = retry.Do(ctx, func() error { return s.minioClient.MakeBucket(s.Bucket, location) })
		if err != nil {
			var existsAfterRetry bool
			checkErr := retry.Do(ctx, func() error {
				var existsErr error
				existsAfterRetry, existsErr = s.minioClient.BucketExists(s.Bucket)
				return existsErr
			})
			if checkErr != nil || !existsAfterRetry {
				return err
			}
		}
		logrus.Infof("create bucket %s", s.Bucket)
	}
	return nil
}

// checkFolder 删除指定 prefix 下的对象。
func (s *S3) checkFolder(ctx context.Context, bucket string, prefix string) error {
	return retry.Do(ctx, func() error { return s.checkFolderOnce(ctx, bucket, prefix) })
}

// checkFolderOnce 遍历并删除指定 prefix 下的对象。
func (s *S3) checkFolderOnce(ctx context.Context, bucket string, prefix string) (err error) {

	doneCh := make(chan struct{})
	defer close(doneCh)
	objectCh := s.minioClient.ListObjects(bucket, prefix, true, doneCh)
	for object := range objectCh {
		if err := ctx.Err(); err != nil {
			return err
		}
		if object.Err != nil {
			return object.Err
		}
		logrus.Debug(object.Key)
		err = retry.Do(ctx, func() error { return s.minioClient.RemoveObject(bucket, object.Key) })
		if err != nil {
			return err
		}
	}
	return nil
}

// UploadObject 将内容上传到当前 bucket 下指定的对象路径。
func (s *S3) UploadObject(ctx context.Context, objectName string, body io.Reader, size int64, contentType string) error {
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	content, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	if int64(len(content)) != size {
		return fmt.Errorf("对象大小不匹配: 参数为 %d 字节，读取到 %d 字节", size, len(content))
	}
	return retry.Do(ctx, func() error {
		_, err := s.minioClient.PutObject(s.Bucket, objectName, bytes.NewReader(content), size, minio.PutObjectOptions{ContentType: contentType})
		return err
	})
}

// URI 返回 TiDB 备份和恢复使用的 S3 URI。
func (s *S3) URI() string {
	query := url.Values{}
	query.Set("access-key", s.AccessKeyID)
	query.Set("secret-access-key", s.AccessKey)
	query.Set("endpoint", "http://"+s.EndPoint)
	query.Set("force-path-style", "true")
	return fmt.Sprintf("s3://%s/%s?%s", s.Bucket, s.Folder, query.Encode())
}

// QuoteDatabase 返回可用于 TiDB DDL 语句的数据库标识符。
func QuoteDatabase(databaseName string) string {
	if databaseName == "*" {
		return "*"
	}
	return "`" + strings.ReplaceAll(databaseName, "`", "``") + "`"
}

// BackupResult 保存 TiDB BACKUP DATABASE 返回的结果。
type BackupResult struct {
	Destination   string
	Size          int
	BackupTS      int
	QueueTime     string
	ExecutionTime string
}

// Backup 保存源 TiDB 连接信息和本次备份结果。
type Backup struct {
	*S3
	HostUser   string
	HostPwd    string
	SHost      string
	DefaultDB  string
	BackupDB   string
	BackupSQL  string
	Conn       *sql.DB
	BackResult *BackupResult
}

// Run 连接源 TiDB 并备份 BackupDB 指定的数据库，成功后将备份信息保存到 BackResult。
// 备份失败时不会自动重试；请先确认 TiDB 和 S3 中的备份状态，再决定是否重试。
func (b *Backup) Run(ctx context.Context) (err error) {
	if b.S3 == nil {
		return fmt.Errorf("备份存储未初始化")
	}
	if b.BackupDB == "" {
		return fmt.Errorf("备份数据库名不能为空")
	}

	connConfig := &mysql.Config{User: b.HostUser, Passwd: b.HostPwd, Net: "tcp", Addr: b.SHost, DBName: b.DefaultDB, ParseTime: true}
	s_Conn := connConfig.FormatDSN()
	// BACKUP DATABASE * TO 's3://test04/test?access-key=minio&secret-access-key=xxx&endpoint=http://10.7.20.xx:6060&force-path-style=true' RATE_LIMIT = 1024 MB/SECOND;
	b.BackupSQL = fmt.Sprintf("BACKUP DATABASE %s TO '%s' RATE_LIMIT = %d MB/SECOND;", QuoteDatabase(b.BackupDB), b.S3.URI(), b.S3.Rate)
	logrus.Info("开始执行 TiDB 备份")

	b.Conn, err = sql.Open("mysql", s_Conn)
	if err != nil {
		return
	}
	defer b.Conn.Close()
	// 备份
	err = b.run(ctx)
	if err != nil {
		return
	}
	return
}

// run 先通过 PingContext 确认源 TiDB 连接可用，再执行一次已构造的备份 SQL，并将返回列扫描到 BackResult。
// 连接检查可安全重试；备份 SQL 只提交一次。若执行或读取结果失败，则返回带有“结果未确认”提示的错误，避免重复提交写操作。
func (b *Backup) run(ctx context.Context) (err error) {

	var BackResult BackupResult
	err = retry.Do(ctx, func() error { return b.Conn.PingContext(ctx) })
	if err != nil {
		return err
	}
	// BACKUP 是非幂等写操作；响应失败时先交由调用方核对远端状态，不自动重复提交。
	err = b.Conn.QueryRowContext(ctx, b.BackupSQL).Scan(&BackResult.Destination, &BackResult.Size, &BackResult.BackupTS, &BackResult.QueueTime, &BackResult.ExecutionTime)
	if err != nil {
		return fmt.Errorf("TiDB 备份结果未确认；请先核对 TiDB 备份任务与 S3 prefix，再决定是否重试: %w", err)
	}
	b.BackResult = &BackResult
	logrus.Info(BackResult)
	return nil
}
