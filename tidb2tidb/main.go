package main

import (
	"github.com/alecthomas/kingpin"
	_ "github.com/go-sql-driver/mysql"
	"github.com/sirupsen/logrus"
	"os"
	"strings"
	"tidb2tidb/tidb"
)

func main() {

	var err error
	default_db := "information_schema"

	debug := kingpin.Flag("debug", "Enable debug mode.").Bool()
	s_host := kingpin.Arg("s_host", "源ip:port <host>:4000").Required().String()
	s_pd_host := kingpin.Arg("s_pd_host", "源头ip:port <host>:2379").Required().String()
	db_name := kingpin.Arg("db_name", "*|db_name").Required().String()
	d_host := kingpin.Arg("d_host", "目标ip:port <host>:4000").Required().String()
	bucket_folder := kingpin.Arg("bucket_folder", "test03:tmp").Default("test03:tmp").String()
	ctl_version := kingpin.Arg("ctl_version", "ctl:v5.0.5|ctl:v5.2.3").Default("ctl:v5.2.3").String()
	user_pwd := kingpin.Arg("user_pwd", "repl:xxx").Default("repl:a0d196ebf12968f065cdgzs103").String()
	s3_host := kingpin.Arg("s3_host", "<host>:6060").Default("<host>:6060").String()
	s3_secret := kingpin.Arg("s3_secret", "minio:xxx").Default("minio:oUe3UuQqYPaaeqBrT6Mm").String()
	rate_limit := kingpin.Arg("rate_limit", "1024").Default("1024").Int()

	kingpin.Parse()
	// 对指针进行取值操作
	if *debug {
		logrus.SetLevel(logrus.TraceLevel)
	} else {
		logrus.SetLevel(logrus.InfoLevel)
	}
	s3_end_point := *s3_host
	accessKeyID := strings.Split(*s3_secret, ":")[0]
	secretAccessKey := strings.Split(*s3_secret, ":")[1]
	host_user := strings.Split(*user_pwd, ":")[0]
	host_pwd := strings.Split(*user_pwd, ":")[1]
	bucket_name := strings.Split(*bucket_folder, ":")[0]
	folder_name := strings.Split(*bucket_folder, ":")[1]
	useSSL := false

	s3 := &tidb.S3{}
	s3.Folder = folder_name
	s3.Bucket = bucket_name
	s3.EndPoint = s3_end_point
	s3.AccessKeyID = accessKeyID
	s3.AccessKey = secretAccessKey
	s3.Rate = *rate_limit
	s3.UseSSL = useSSL

	if err = s3.RunS3(); err != nil {
		logrus.Error(err.Error())
		os.Exit(1)
	}

	// connect to source
	b := &tidb.Backup{}
	b.S3 = s3
	b.HostUser = host_user
	b.HostPwd = host_pwd
	b.SHost = *s_host
	b.DefaultDB = default_db
	b.BackupDB = *db_name

	if err = b.Run(); err != nil {
		logrus.Error(err.Error())
		os.Exit(1)
	}

	r := &tidb.Restore{}
	r.S3 = s3
	r.HostUser = host_user
	r.HostPwd = host_pwd
	r.DHost = *d_host
	r.DefaultDB = default_db
	r.BackupDB = *db_name

	if err = r.Run(); err != nil {
		logrus.Error(err.Error())
		os.Exit(1)
	}
	// S3 S3, BackupTS int, BackupDB string, d_host string, HostUser string, HostPwd string, s_pd_host string, ctl_version string
	cf := &tidb.ChangeFeed{}
	cf.S3 = s3
	cf.Backup = b
	cf.Restore = r
	cf.SPdHost = *s_pd_host
	cf.CtlVersion = *ctl_version

	if err = cf.Run(); err != nil {
		logrus.Error(err.Error())
		os.Exit(1)
	}
	// go run main.go "<host>:4000" "<host>:2379"  "*" "<host>:4000" --debug
	// ./sync_tidb "<host>:4000" "<host>:2379" "*" "<host>:4000"
}
