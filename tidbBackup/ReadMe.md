## 测试


```

/data1/backup/sql_172-20-64-3_3308_2022-12-18.tar.gz

BACKUP DATABASE * TO 's3://test04/test?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<host>:6060&force-path-style=true' RATE_LIMIT = 1024 MB/SECOND;
BACKUP DATABASE * TO 's3://test04/test?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<host>:6060&force-path-style=true' RATE_LIMIT = 1024 MB/SECOND;


```

## 编译

export GOOS=linux
export GOARCH=amd64

go build main.go

go run main.go

## 备份

备份库a
go run main.go "<host>:4000" "a"

备份所有库
go run main.go "<host>:4000" "*"

go run main.go "<host>:4000" "*" "backup:tidb_10-9-10-126_4000_`date "+%Y-%m-%d"`"

./tidbBackup "<host>:4000" "*" "backup:tidb_10-9-10-126_4000_`date "+%Y-%m-%d"`"

sql_10-7-10-6_3309_2022-12-15

date "+%Y-%m-%d"
sql_10-9-10-9_4000_`date "+%Y-%m-%d"`

mv main tidbBackup
scp tidbBackup root@<host>:/data0/scripts/
