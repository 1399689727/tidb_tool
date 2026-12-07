# System baseline：命令行为基线

## 1. 命令

| 命令 | 行为 | 默认限速 |
| --- | --- | ---: |
| `tidb-backup` | 连接源 TiDB、准备 bucket/prefix、执行备份、写本地并上传 `backup_ts`、可选飞书通知 | 512 MB/s |
| `tidb2tidb` | 备份源库、恢复目标库、用备份时间戳创建 TiCDC changefeed | 1024 MB/s |

构建命令为 `go build ./cmd/...`；静态检查为 `go vet ./...`。

## 2. 配置

- 两命令保留旧版位置参数；确切顺序由各自 CLI 定义和 `--help` 输出。
- 已使用环境变量：`TIDB_USER_PWD`、`TIDB_S3_SECRET`、`TIDB_S3_ENDPOINT`、`TIDB_BACKUP_BUCKET`；`FEISHU_WEBHOOK` 是备份命令可选项。
- 凭据分隔解析支持密码部分包含额外冒号。避免把真实凭据放入 shell 历史或进程参数。
- CDC 模板默认路径 `configs/cdc_changefeed.toml`；运行时配置写入系统临时目录。

## 3. 存储副作用

- 目标使用 `bucket:prefix`。bucket 已存在时会删除该 prefix 下对象，再写入本次备份。运行前确认该 prefix 可清空；当前无 dry-run 或保留策略。
- bucket 不存在时会尝试创建。
- `tidb-backup` 将时间戳写入 `Logs/backup_ts` 并上传到 prefix 下的 `backup_ts`。Logs 是运行期数据。

## 4. 错误与重试

幂等或可核验远程操作首次失败后间隔 3 秒重试一次。BACKUP、RESTORE、TiUP changefeed 创建失败不自动重放，因为服务端可能已成功；应按错误提示查询远端状态。命令失败通过非零退出状态返回，日志不得包含连接 DSN、S3 密钥或完整 sink URI。

## 5. 验收范围

源码构建和静态检查不验证真实 TiDB、MinIO、飞书或 TiCDC。版本兼容、权限、备份恢复完整性、prefix 删除范围和 CDC 追平需单独验收。历史环境验证见[历史迁移验证摘要](../../历史迁移验证摘要.md)。
