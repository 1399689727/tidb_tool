package tidb

import (
	"database/sql"
	"fmt"
	"github.com/sirupsen/logrus"
)

type Restore struct {
	*S3
	HostUser   string
	HostPwd    string
	DHost      string
	DefaultDB  string
	BackupDB   string
	RestoreSQL string
	Conn       *sql.DB
}

func (r *Restore) run() (err error) {

	err = r.Conn.Ping()
	if err != nil {
		logrus.Error(err)
		return err
	}
	_, err = r.Conn.Exec(r.RestoreSQL)
	if err != nil {
		logrus.Error(err.Error())
		return
	}

	return nil
}

func (r *Restore) Run() (err error) {

	// Connect to destination
	d_Conn := fmt.Sprintf("<user>:<password>@tcp(<host>)/%s", r.HostUser, r.HostPwd, r.DHost, r.DefaultDB)
	logrus.Info(d_Conn)
	// RESTORE DATABASE * FROM 's3://storage?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<host>:6060&force-path-style=true';
	r.RestoreSQL = fmt.Sprintf("RESTORE DATABASE %s FROM 's3://%s/%s?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://%s&force-path-style=true';",
		r.BackupDB,
		r.S3.Bucket,
		r.S3.Folder,
		r.S3.AccessKeyID,
		r.S3.AccessKey,
		r.S3.EndPoint,
	)
	logrus.Info(r.RestoreSQL)

	r.Conn, err = sql.Open("mysql", d_Conn)
	if err != nil {
		logrus.Error(err)
		return
	}
	defer r.Conn.Close()
	// 恢复
	err = r.run()
	if err != nil {
		logrus.Error(err)
		return
	}
	return
}
