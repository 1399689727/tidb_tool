# TiDB 备份与迁移工具

本仓库提供两个共用备份和 MinIO 实现的命令：

- `tidb-backup`：单次备份、上传备份摘要，可选发送飞书通知。
- `tidb2tidb`：在目标 TiDB 恢复全量备份，并以备份时间戳创建 TiCDC changefeed。

## 目录结构

```text
cmd/                    参数解析、日志、依赖组装和进程入口
internal/app/           备份与 TiDB 迁移用例编排
internal/adapters/      本地元数据和飞书通知适配器
internal/backup/        MinIO 存储和 TiDB BACKUP 实现
internal/migration/     TiDB RESTORE 与 TiCDC 操作
internal/config/        凭据格式解析
internal/retry/         统一远程调用重试
configs/                TiCDC 配置模板
Documents/              设计与维护文档
Logs/                   运行时日志和本地备份摘要（自动生成）
```

## 构建

在仓库根目录执行：

```sh
go build ./cmd/...
```

交叉编译 Linux amd64：

```sh
GOOS=linux GOARCH=amd64 go build -o bin/tidb-backup ./cmd/tidb-backup
GOOS=linux GOARCH=amd64 go build -o bin/tidb2tidb ./cmd/tidb2tidb
```

## 配置凭据

数据库和 S3 凭据可通过原有位置参数提供，也可使用环境变量：

```sh
export TIDB_USER_PWD='用户名:密码'
export TIDB_S3_SECRET='S3访问键:密钥'
export TIDB_S3_ENDPOINT='MinIO地址:端口'
export TIDB_BACKUP_BUCKET='bucket:prefix'
export FEISHU_WEBHOOK='飞书机器人 webhook' # 可选，仅 tidb-backup 使用
```

凭据值中可以包含额外冒号。不要把真实凭据写进仓库或日志。

## 运行

单次备份，保留原位置参数顺序：

```sh
go run ./cmd/tidb-backup <源TiDB地址> <数据库名或*> <bucket:prefix>
```

迁移并开启 TiCDC：

```sh
go run ./cmd/tidb2tidb <源TiDB地址> <源PD地址> <数据库名或*> <目标TiDB地址> <bucket:prefix>
```

两条命令仍可在后续位置参数中覆盖凭据、S3 endpoint、限速和 TiUP ctl 版本。`tidb-backup` 默认限速为 512 MB/s，`tidb2tidb` 为 1024 MB/s。

## 存储行为

每次运行会在 S3 bucket 已存在时清空指定 prefix 后再备份。请为任务指定专用 prefix，并确认其中没有需要保留的对象。定时备份命令将运行日志和本地 `backup_ts` 写入 `Logs/`，同时上传摘要到 `<prefix>/backup_ts`。

项目规范与设计文档见 [SDD 文档导航](Documents/SDD/README.md)。
