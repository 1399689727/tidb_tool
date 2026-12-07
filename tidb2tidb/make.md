
export GOOS=linux
export GOARCH=amd64

go build main.go
mv main tidb2tidb
scp tidb2tidb root@<host>:/root/
scp tidb2tidb root@<host>:/data0/scripts/
