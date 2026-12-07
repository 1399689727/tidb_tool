package main

import (
	"database/sql"
	"fmt"
	"github.com/alecthomas/kingpin"
	_ "github.com/go-sql-driver/mysql"
	rotatelogs "github.com/lestrrat-go/file-rotatelogs"
	"github.com/minio/minio-go/v6"
	"github.com/rifflock/lfshook"
	"github.com/sirupsen/logrus"
	prefixed "github.com/x-cray/logrus-prefixed-formatter"
	"net/http"
	"os"
	"strings"
)

var err error

type BackupResult struct {
	Destination   string
	Size          int
	BackupTS      int
	QueueTime     string
	ExecutionTime string
}

type Source struct {
	conn          *sql.DB
	backup_sql    string
	backup_result *BackupResult
}

type Backup struct {
	FlyUrl      string
	BucketName  string
	FolderName  string
	minioClient *minio.Client
	source      *Source
}

func writeFile(b *Backup, FileName string, fname string, content string) error {
	// 写文件
	f, err := os.OpenFile(fname, os.O_WRONLY|os.O_TRUNC|os.O_CREATE, 0777)
	if err != nil {
		logrus.Error(err)
		return err
	}
	// offset
	//os.Truncate(filename, 0) //clear
	n, _ := f.Seek(0, os.SEEK_END)
	_, err = f.WriteAt([]byte(content), n)
	logrus.Info(fmt.Sprintf("write %s succeed!", fname))
	defer f.Close()

	// 必须读文件，比较奇怪
	file, err := os.Open(fname)
	fStat, err := file.Stat()
	if err != nil {
		logrus.Error(err)
		return err
	}
	object_name := fmt.Sprintf("%s/%s", b.FolderName, FileName)
	logrus.Info(object_name)
	m, err := b.minioClient.PutObject(b.BucketName, object_name, file, fStat.Size(), minio.PutObjectOptions{
		ContentType: "application/octet-stream",
	})
	if err != nil {
		logrus.Error(err)
		return err
	}
	logrus.Info(m)

	return nil
}

func (b *Backup) dropFolder() error {

	doneCh := make(chan struct{})
	objectCh := b.minioClient.ListObjects(b.BucketName, b.FolderName, true, doneCh)
	for object := range objectCh {
		if object.Err != nil {
			logrus.Error(err)
			return err
		}
		logrus.Info(object.Key)
		err = b.minioClient.RemoveObject(b.BucketName, object.Key)
		if err != nil {
			fmt.Println(err)
			return err
		}
	}
	return nil
}

func (b *Backup) createBucket() error {

	location := "us-east-1"
	exists, err := b.minioClient.BucketExists(b.BucketName)
	if err != nil {
		logrus.Error(err)
		return err
	}
	logrus.Debug(exists)
	if exists == true {
		err = b.dropFolder()
		if err != nil {
			logrus.Error(err)
			return err
		}
	} else {
		err = b.minioClient.MakeBucket(b.BucketName, location)
		logrus.Info(fmt.Sprintf("create bucket %s", b.BucketName))
		if err != nil {
			logrus.Error()
			return err
		}
	}
	return nil
}

func (b *Backup) UpdateBackupTs() error {

	FileName := "backup_ts"
	backup_ts_file := fmt.Sprintf("./%s", FileName)
	content := fmt.Sprintf("ExecutionTime: %s BackupTS: %d Size: %d", b.source.backup_result.ExecutionTime, b.source.backup_result.BackupTS, b.source.backup_result.Size)
	err = writeFile(b, FileName, backup_ts_file, content)
	if err != nil {
		logrus.Error(err)
		return err
	}
	return nil
}

func (s *Source) backup() error {

	var backup_result BackupResult
	err = s.conn.Ping()
	if err != nil {
		logrus.Error(err)
		return err
	}
	row := s.conn.QueryRow(s.backup_sql)
	err = row.Scan(&backup_result.Destination, &backup_result.Size, &backup_result.BackupTS, &backup_result.QueueTime, &backup_result.ExecutionTime)
	if err != nil {
		logrus.Error(err)
		return err
	}
	s.backup_result = &backup_result
	logrus.Info(backup_result)
	return nil
}

func sendMsg(apiUrl, msg string) error {
	// json
	contentType := "application/json"
	// data
	sendData := `{
		"msg_type": "text",
		"content": {"text": "` + "TiDB Backup: " + msg + `"}
	}`
	// request

	result, err := http.Post(apiUrl, contentType, strings.NewReader(sendData))
	if err != nil {
		logrus.Error(result)
		logrus.Error(err)
		return err
	}
	defer result.Body.Close()
	return nil
}

var stdFormatter *prefixed.TextFormatter  // 命令行输出格式
var fileFormatter *prefixed.TextFormatter // 文件输出格式

func init() {

	stdFormatter = &prefixed.TextFormatter{
		FullTimestamp:   true,
		TimestampFormat: "2006-01-02.15:04:05.000000",
		ForceFormatting: true,
		ForceColors:     true,
		DisableColors:   false,
	}
	fileFormatter = &prefixed.TextFormatter{
		FullTimestamp:   true,
		TimestampFormat: "2006-01-02.15:04:05.000000",
		ForceFormatting: true,
		ForceColors:     false,
		DisableColors:   true,
	}
	logrus.SetFormatter(stdFormatter)
	//logrus.SetLevel(logrus.DebugLevel)

}

func main() {

	default_db := "information_schema"

	debug := kingpin.Flag("debug", "Enable debug mode.").Bool()
	s_host := kingpin.Arg("s_host", "源ip:port <host>:4000").Required().String()
	db_name := kingpin.Arg("db_name", "*|db_name").Required().String()
	bucket_folder := kingpin.Arg("bucket_folder", "backup:20221221").Required().String()

	//#DB01群
	//fly_token="b822efda-3641-4469-acb1-f3ec87204143"
	// DB02群
	//fly_token="ed214aed-a865-4e14-9a33-0c939e3f4054"

	fly_url := kingpin.Arg("fly_url", "https://open.feishu.cn/open-apis/bot/v2/hook/b822efda-3641-4469-acb1-f3ec87204143").Default("https://open.feishu.cn/open-apis/bot/v2/hook/b822efda-3641-4469-acb1-f3ec87204143").String()
	user_pwd := kingpin.Arg("user_pwd", "repl:xxx").Default("repl:a0d196ebf12968f065cdgzs103").String()
	s3_host := kingpin.Arg("s3_host", "<host>:6060").Default("<host>:6060").String()
	s3_secret := kingpin.Arg("s3_secret", "minio:xxx").Default("minio:oUe3UuQqYPaaeqBrT6Mm").String()
	rate_limit := kingpin.Arg("rate_limit", "512").Default("512").Int()

	kingpin.Parse()
	// 对指针进行取值操作
	if *debug {
		logrus.SetLevel(logrus.TraceLevel)
	} else {
		logrus.SetLevel(logrus.InfoLevel)
	}

	logPath, _ := os.Getwd() // 后期可以配置
	logName := fmt.Sprintf("%s/access_log.", logPath)
	writer, _ := rotatelogs.New(logName + "%Y%m%d")
	lfHook := lfshook.NewHook(lfshook.WriterMap{
		logrus.InfoLevel:  writer,
		logrus.DebugLevel: writer,
		logrus.ErrorLevel: writer,
	}, fileFormatter)
	logrus.AddHook(lfHook)
	logrus.SetOutput(os.Stdout)

	s3_end_point := *s3_host
	accessKeyID := strings.Split(*s3_secret, ":")[0]
	secretAccessKey := strings.Split(*s3_secret, ":")[1]
	host_user := strings.Split(*user_pwd, ":")[0]
	host_pwd := strings.Split(*user_pwd, ":")[1]
	bucket_name := strings.Split(*bucket_folder, ":")[0]
	folder_name := strings.Split(*bucket_folder, ":")[1]

	logrus.Info(fmt.Sprintf("%s %s", bucket_name, folder_name))

	b := &Backup{}
	s := &Source{}
	logrus.Info(host_pwd, host_user, s, *s_host, *db_name, rate_limit, default_db)

	b.FlyUrl = *fly_url
	useSSL := false
	// 初使化 minio client对象。
	b.minioClient, err = minio.New(s3_end_point, accessKeyID, secretAccessKey, useSSL)
	if err != nil {
		logrus.Error(err)
		sendMsg(b.FlyUrl, fmt.Sprintf("%s: %s", folder_name, err.Error()))
		os.Exit(1)
	}
	// 创建bucket name
	b.BucketName = bucket_name
	b.FolderName = folder_name

	err = b.createBucket()
	if err != nil {
		logrus.Error(err)
		sendMsg(b.FlyUrl, fmt.Sprintf("%s: %s", folder_name, err.Error()))
		os.Exit(1)
	}

	// connect to source
	s_conn := fmt.Sprintf("<user>:<password>@tcp(<host>)/%s", host_user, host_pwd, *s_host, default_db)
	//logrus.Info(s_conn)
	// BACKUP DATABASE * TO 's3://storage?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<host>:6060&force-path-style=true' RATE_LIMIT = 1024 MB/SECOND;
	s.backup_sql = fmt.Sprintf("BACKUP DATABASE %s TO 's3://%s/%s?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://%s&force-path-style=true' RATE_LIMIT = %d MB/SECOND;",
		*db_name,
		b.BucketName,
		b.FolderName,
		accessKeyID,
		secretAccessKey,
		s3_end_point,
		*rate_limit)
	logrus.Info(s.backup_sql)
	b.source = s

	b.source.conn, err = sql.Open("mysql", s_conn)
	if err != nil {
		logrus.Error(err)
		sendMsg(b.FlyUrl, fmt.Sprintf("%s: %s", folder_name, err.Error()))
		os.Exit(1)
	}
	defer b.source.conn.Close()
	// 备份
	err = b.source.backup()
	if err != nil {
		logrus.Error(err)
		sendMsg(b.FlyUrl, fmt.Sprintf("%s: %s", folder_name, err.Error()))
		os.Exit(1)
	}
	// 上传备份ts
	err = b.UpdateBackupTs()
	if err != nil {
		logrus.Error(err)
		sendMsg(b.FlyUrl, fmt.Sprintf("%s: %s", folder_name, err.Error()))
		os.Exit(1)
	}
	sendMsg(b.FlyUrl, fmt.Sprintf("%s: backup succeeded", folder_name))
}
