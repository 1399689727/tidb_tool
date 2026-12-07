## minio sdk

http://docs.minio.org.cn/docs/master/golang-client-quickstart-guide


1，创建s3的bucket;
2，备份；
3，恢复；
4，搞ticdc;

```
"<user>:<password>@tcp(<host>)/mvbox?charset=utf8"
root:lhzq@123qwe@tcp(<host>:4000)/%!s(*string=0xc000246210)%!(EXTRA string=information_schema)

备份集群
BACKUP DATABASE * TO 'local:///mnt/backup/full/';
注意，备份中不包含系统表（mysql.*、INFORMATION_SCHEMA.*、PERFORMANCE_SCHEMA.* 等）。
BACKUP DATABASE discovery TO 's3://test03:tmp?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<host>:6060&force-path-style=true' RATE_LIMIT = 1024 MB/SECOND;

BACKUP DATABASE * TO 's3://storage?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<host>:6060&force-path-style=true' RATE_LIMIT = 1024 MB/SECOND;
BACKUP DATABASE * TO 's3://test04?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<host>:6060&force-path-style=true' RATE_LIMIT = 1024 MB/SECOND;
+--------------+-------------+--------------------+---------------------+---------------------+
| Destination  | Size        | BackupTS           | Queue Time          | Execution Time      |
+--------------+-------------+--------------------+---------------------+---------------------+
| s3://storage | 10778546533 | 437841848048812033 | 2022-12-05 17:55:00 | 2022-12-05 17:55:00 |
```

## restore

mysql -uroot -p -h10.9.10.125 -P4000

RESTORE DATABASE * FROM 's3://storage?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<host>:6060&force-path-style=true';
RESTORE DATABASE * FROM 's3://test04?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<host>:6060&force-path-style=true';
+--------------+-------------+--------------------+---------------------+---------------------+
| Destination  | Size        | BackupTS           | Queue Time          | Execution Time      |
+--------------+-------------+--------------------+---------------------+---------------------+
| s3://storage | 10778546533 | 437842411574263810 | 2022-12-05 18:30:49 | 2022-12-05 18:30:49 |
+--------------+-------------+--------------------+---------------------+---------------------+


mysql -uroot -plhzq@123qwe -h10.9.10.126 -P4000
mysql -uroot -plhzq@123qwe -h10.9.10.127 -P4000

tiup ctl:v5.2.3 cdc changefeed list --all --pd=http://<host>:2379

查看任务列表

tiup ctl:v5.2.3 cdc changefeed list --pd=http://<host>:2379

查看任务

tiup ctl:v5.2.3 cdc changefeed query --pd=http://<host>:2379 --changefeed-id=task-test03 -s

创建任务

tiup ctl:v5.2.3 cdc changefeed --pd=http://<host>:2379 --sink-uri="mysql://<user>:<password>@<host>:4000" \
--changefeed-id="sync-test-10.9" --start-ts="438196922285555713" --config /root/cdc_changefeed.toml create


删除任务

tiup ctl:v5.2.3 cdc changefeed remove  --pd=http://<host>:2379 --force -c full-10-9-10-127-4000

```

## 编译


go run main.go  "<host>:4000" "<host>:2379" "*" "<host>:4000"

./tidb2tidb "<host>:4000" "<host>:2379" "*" "<host>:4000"
strace ./main  "<host>:4000" "<host>:2379" "*" "<host>:4000"

./main  "<host>:4000" "<host>:2379" "alha" "<host>:4000"

/usr/local/mysql-5.7.21-linux-glibc2.12-x86_64/bin/mysql -uroot -p'lhzq@test' -P4000 -h172.30.73.199

./tidb2tidb  "<host>:4000" "<host>:2379" "test01" "<host>:4000"


## 对比脚本和os的环境变量

env
// 增加环境变量
logrus.Info(os.Environ())

## golang执行命令

方式1

	var out []byte
	out, err = exec.Command("sh","./a.sh").Output()
	if err != nil {
		logrus.Error(err)
		logrus.Error(string(out))
		os.Exit(1)
	}
	logrus.Info(string(out))

方式2

	var out []byte
	out, err = exec.Command("tiup",
		"ctl:v5.2.3",
		"cdc",
		"changefeed",
		fmt.Sprintf("--pd=http://%s", *s_pd_host),
		fmt.Sprintf("--sink-uri=mysql://<user>:<password>@%s", dest_user, dest_pwd, *d_host),
		fmt.Sprintf("--changefeed-id=%s", task_name),
		fmt.Sprintf("--start-ts=%d", b.source.backup_result.BackupTS),
		"--config",
		cdc_changefeed,
		"create",
		).Output()
	if err != nil {
		logrus.Error(string(out))
		logrus.Error(err)
		os.Exit(1)
	}
	logrus.Info(string(out))

## tidb to tidb

注意支持：同步单库、同步全库

[root@hk_jja_10_126 ~]# ./tidb2tidb --help
usage: tidb2tidb [<flags>] <s_host> <s_pd_host> <db_name> <d_host> [<user_pwd>] [<s3_host>] [<s3_secret>]

Flags:
--help   Show context-sensitive help (also try --help-long and --help-man).
--debug  Enable debug mode.

Args:
<s_host>       源ip:port <host>:4000
<s_pd_host>    源头ip:port <host>:2379
<db_name>      *|db_name
<d_host>       目标ip:port <host>:4000
[<user_pwd>]   repl:xxx
[<s3_host>]    <host>:6060
[<s3_secret>]  minio:xxx


[root@hk_jja_10_126 ~]# ./tidb2tidb  "<host>:4000" "<host>:2379" "a" "<host>:4000"
INFO[0000] s_host = <host>:4000 db_name = a d_host = <host>:4000
INFO[0000] remove old bucket test03
INFO[0000] create bucket test03
INFO[0000] <user>:<password>@tcp(<host>)/information_schema
INFO[0000] BACKUP DATABASE a TO 's3://test03?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<host>:6060&force-path-style=true' RATE_LIMIT = 1024 MB/SECOND;
INFO[0000] <user>:<password>@tcp(<host>)/information_schema
INFO[0000] RESTORE DATABASE a FROM 's3://test03?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<host>:6060&force-path-style=true';
INFO[0001] write succeed!
INFO[0001] a
INFO[0001] a-10-9-10-127-4000
INFO[0001] tiup ctl:v5.2.3 cdc changefeed --pd=http://<host>:2379 --sink-uri=mysql://<user>:<password>@<host>:4000 --changefeed-id=a-10-9-10-127-4000 --start-ts=438202856570355715 --config ./cdc_changefeed.toml create
INFO[0002] Create changefeed successfully!
ID: a-10-9-10-127-4000

./tidb2tidb  "<host>:4000" "<host>:2379" "a" "<host>:4000"

| alpha_ledger       |
| alpha_report       |
| alpha_task         |

./tidb2tidb "<host>:4000" "<host>:2379" "alpha_task" "<host>:4000"
./tidb2tidb "<host>:4000" "<host>:2379" "alpha_report" "<host>:4000"


tiup ctl:v5.2.3 cdc changefeed list --pd=http://<host>:2379
tiup ctl:v5.0.5 cdc changefeed list --pd=http://<host>:2379

问题1： 版本问题：ctl:v5.0.5
问题2：库名带- alpha-task

低版本ctl:v5.0.5：

./tidb2tidb "<host>:4000" "<host>:2379" "alpha_report" "<host>:4000" "ctl:v5.0.5"

tiup ctl:v5.0.5 cdc changefeed --pd=http://<host>:2379 --sink-uri=mysql://<user>:<password>@<host>:4000 --changefeed-id=alpha-task-10-9-11-103-4000 --start-ts=438221131118542849 --config ./cdc_changefeed.toml create

[CDC:ErrVersionIncompatible]version is incompatible: TiKV 5.0.5 is not supported, the minimal compatible version is 5.1.0-alpha
Error: exit status 1
Error: run `/root/.tiup/components/ctl/v5.2.3/ctl` (wd:/root/.tiup/data/TQiL5QD) failed: exit status 1

tiup ctl:v5.0.5 cdc changefeed --pd=http://<host>:2379 --sink-uri=mysql://<user>:<password>@<host>:4000 --changefeed-id=alpha-report-10-9-11-103-4000 --start-ts=438221436608053263 --config ./cdc_changefeed.toml create
