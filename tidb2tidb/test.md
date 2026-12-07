

omni nz -- warehouse

./tidb2tidb <host>:4000  <host>:2379  test0001 <host>:3380 "test03:tmp" "ctl:v5.0.5"


warehouse

mysql -udba -pa0d196ebf12968f065cdgzs103 -h10.9.11.112 -P3380

source
<host>(暂时不能用)

test01

<host>:4000

set password for 'root'@'%'=password('lhzq@test');
alter user 'root'@'%' password expire never;
flush privileges;

lhzq@test
dest
<host>:4000

test01




<s_host>           源ip:port <host>:4000
<s_pd_host>        源头ip:port <host>:2379
<db_name>          *|db_name
<d_host>           目标ip:port <host>:4000
[<bucket_folder>]  test03:tmp
[<ctl_version>]    ctl:v5.0.5|ctl:v5.2.3
[<user_pwd>]       repl:xxx
[<s3_host>]        <host>:6060
[<s3_secret>]      minio:xxx
[<rate_limit>]     1024


S3-API: http://<host>:6060  http://<host>:6060
RootUser: minio
RootPass: oUe3UuQqYPaaeqBrT6Mm

Console: http://<host>:34047 http://<host>:34047
RootUser: minio
RootPass: oUe3UuQqYPaaeqBrT6Mm



mc config host add minio http://<host>:6060 minio oUe3UuQqYPaaeqBrT6Mm --api s3v4

mc ls minio
mc mb minio/test03


[<bucket_folder>]  test03:tmp
[<ctl_version>]    ctl:v5.0.5|ctl:v5.2.3
[<user_pwd>]       repl:xxx
[<s3_host>]        <host>:6060
[<s3_secret>]      minio:xxx
[<rate_limit>]     1024


tiup ctl:v5.0.4 cdc changefeed remove --pd=http://<host>:2379 --force -c test01-172-30-72-55-4000

./tidb2tidb  "<host>:4000" "<host>:2379" "test01" "<host>:4000" "test03:tmp" "ctl:v5.0.4" "root:lhzq@test" "<host>:6060" "minio:oUe3UuQqYPaaeqBrT6Mm"
