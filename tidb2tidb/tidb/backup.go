package tidb

import (
	"database/sql"
	"fmt"
	"github.com/minio/minio-go/v6"
	"github.com/sirupsen/logrus"
)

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

func (S3 *S3) RunS3() (err error) {

	// 初使化 minio client对象。
	minioClient, err := minio.New(S3.EndPoint, S3.AccessKeyID, S3.AccessKey, S3.UseSSL)
	S3.minioClient = minioClient
	if err != nil {
		logrus.Error(err)
		return
	}
	// 创建bucket name
	err = S3.CheckBucket()
	if err != nil {
		logrus.Error(err)
		return
	}
	return
}

func (S3 *S3) CheckBucket() error {

	location := "us-east-1"
	exists, err := S3.minioClient.BucketExists(S3.Bucket)
	if err != nil {
		logrus.Error(err)
		return err
	}
	logrus.Debug(exists)
	if exists == true {
		err = S3.checkFolder(S3.Bucket, S3.Folder)
		if err != nil {
			logrus.Error(err)
			return err
		}
	} else {
		err = S3.minioClient.MakeBucket(S3.Bucket, location)
		logrus.Info(fmt.Sprintf("create bucket %s", S3.Bucket))
		if err != nil {
			logrus.Error(err)
			return err
		}
	}
	return nil
}

func (S3 *S3) checkFolder(Bucket string, object_name string) (err error) {

	doneCh := make(chan struct{})
	objectCh := S3.minioClient.ListObjects(Bucket, object_name, true, doneCh)
	for object := range objectCh {
		if object.Err != nil {
			logrus.Error(err)
			return err
		}
		logrus.Debug(object.Key)
		err = S3.minioClient.RemoveObject(Bucket, object.Key)
		if err != nil {
			fmt.Println(err)
			return err
		}
	}
	return nil
}

type BackupResult struct {
	Destination   string
	Size          int
	BackupTS      int
	QueueTime     string
	ExecutionTime string
}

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

func (b *Backup) Run() (err error) {

	s_Conn := fmt.Sprintf("<user>:<password>@tcp(<host>)/%s", b.HostUser, b.HostPwd, b.SHost, b.DefaultDB)
	logrus.Info(s_Conn)
	// BACKUP DATABASE test01 TO 'S3:///?access-key=&secret-access-key=&endpoint=http://&force-path-style=true' RATE_LIMIT = 0 MB/SECOND
	// BACKUP DATABASE * TO 'S3://storage?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<host>:6060&force-path-style=true' RATE_LIMIT = 1024 MB/SECOND;
	b.BackupSQL = fmt.Sprintf("BACKUP DATABASE %s TO 'S3://%s/%s?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://%s&force-path-style=true' RATE_LIMIT = %d MB/SECOND;",
		b.BackupDB,
		b.S3.Bucket,
		b.S3.Folder,
		b.S3.AccessKeyID,
		b.S3.AccessKey,
		b.S3.EndPoint,
		b.S3.Rate)
	logrus.Info(b.BackupSQL)

	b.Conn, err = sql.Open("mysql", s_Conn)
	if err != nil {
		logrus.Error(err)
		return
	}
	defer b.Conn.Close()
	// 备份
	err = b.run()
	if err != nil {
		logrus.Error(err)
		return
	}
	return
}

func (b *Backup) run() (err error) {

	var BackResult BackupResult
	err = b.Conn.Ping()
	if err != nil {
		logrus.Error(err)
		return err
	}
	row := b.Conn.QueryRow(b.BackupSQL)
	err = row.Scan(&BackResult.Destination, &BackResult.Size, &BackResult.BackupTS, &BackResult.QueueTime, &BackResult.ExecutionTime)
	if err != nil {
		logrus.Error(err)
		return err
	}
	b.BackResult = &BackResult
	logrus.Info(BackResult)
	return nil
}
