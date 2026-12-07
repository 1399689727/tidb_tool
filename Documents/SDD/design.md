# Design：统一备份与迁移

## 1. 目标

`tidb-backup` 与 `tidb2tidb` 共用 TiDB 备份和 S3/MinIO 实现。前者上传 `backup_ts` 并可发送飞书通知；后者恢复目标 TiDB，并使用本次备份返回的 `BackupTS` 创建 TiCDC changefeed。

## 2. 流程

`cmd/tidb-backup` 解析参数并组装 `BackupService`，由 `internal/app` 编排单次备份：准备 MinIO bucket/prefix → 连接源 TiDB 执行 BACKUP → 写本地及 S3 `backup_ts` → 可选通知。

`cmd/tidb2tidb` 解析参数并调用 `MigrationService`；TiDB2TiDB 的备份、RESTORE、MinIO 和 TiCDC 完整流程统一见第 3 节。

`cmd` 保留参数解析、日志初始化、context 生命周期、adapter 组装和最终退出码。`internal/adapters` 实现本地 `backup_ts` 写入和可选飞书通知；用例决定何时调用这些能力。

## 3. TiDB2TiDB 全流程

### MinIO 与 MinIO SDK

旧项目 README 中记录的 MinIO Go SDK 参考：[MinIO Go SDK 快速入门](http://docs.minio.org.cn/docs/master/golang-client-quickstart-guide)。该链接沿用旧文档；具体 API 用法应以本项目使用的 `minio-go/v6` 版本为准。

本项目通过 MinIO SDK 创建客户端并管理 bucket 和对象：bucket 不存在时创建；已存在时清理指定 prefix；备份完成后上传 `backup_ts` 元数据。bucket 已存在时清理 prefix 是破坏性操作，运行前请确认目标 prefix 可删除，并为任务使用专用 prefix。

TiDB 的 `BACKUP` 和 `RESTORE` SQL 通过 S3 URI 访问备份数据；MinIO SDK 负责存储管理，不直接执行 TiDB 数据库备份。S3 URI 中包含访问凭据，只能用于 SQL 请求，不得写入日志或提交到代码仓库。

### 备份指定的数据库

在源 TiDB 执行备份。将 `<database>` 替换为数据库名；使用 `*` 表示备份所有用户数据库。旧 README 记录全库备份不包含系统表（如 `mysql`、`INFORMATION_SCHEMA` 和 `PERFORMANCE_SCHEMA`）。

```sql
BACKUP DATABASE <database> TO 's3://<bucket>/<prefix>?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<minio-host>:<port>&force-path-style=true' RATE_LIMIT = 1024 MB/SECOND;
```

命令完成后，TiDB 会返回目标位置、数据大小、`BackupTS`、排队时间和执行时间。实际环境地址、bucket、数据库名和凭据已用占位符替代，不保留旧环境的输出数据。

### 恢复指定的数据库

连接目标 TiDB，再从与备份相同的 bucket 和 prefix 恢复。将 `<database>` 替换为本次备份的数据库名；全库迁移时使用 `*`。

```sh
mysql -h <target-tidb-host> -P <port> -u <user> -p
```

```sql
RESTORE DATABASE <database> FROM 's3://<bucket>/<prefix>?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<minio-host>:<port>&force-path-style=true';
```

全库恢复示例：

```sql
RESTORE DATABASE * FROM 's3://<bucket>/<prefix>?access-key=<access-key>&secret-access-key=<secret-key>&endpoint=http://<minio-host>:<port>&force-path-style=true';
```

### 创建、查询和删除 TiCDC 任务

以下命令展示 TiCDC changefeed 的常用操作。`<pd-endpoints>`、`<target-tidb-host>`、`<user>`、`<password>`、`<changefeed-id>` 和 `<backup-ts>` 都是占位符；不要将真实凭据放进命令历史或项目文档。

```sh
# 列出所有 changefeed
tiup ctl:v5.2.3 cdc changefeed list --all --pd=http://<pd-endpoints>

# 查询指定 changefeed
tiup ctl:v5.2.3 cdc changefeed query --pd=http://<pd-endpoints> --changefeed-id=<changefeed-id> -s

# 从全量备份时间点开始创建 changefeed
tiup ctl:v5.2.3 cdc changefeed create \
  --pd=http://<pd-endpoints> \
  --sink-uri="mysql://<user>:<password>@<target-tidb-host>:<port>" \
  --changefeed-id=<changefeed-id> \
  --start-ts=<backup-ts> \
  --config <changefeed-config.toml>

# 删除 changefeed（执行前确认任务 ID）
tiup ctl:v5.2.3 cdc changefeed remove --pd=http://<pd-endpoints> --force -c <changefeed-id>
```

自动迁移流程从本次 TiDB BACKUP 结果读取 `BackupTS`，将其作为 `--start-ts`，并根据 `configs/cdc_changefeed.toml` 生成临时配置后调用 TiUP。`internal/migration/changefeed.go` 使用 `exec.CommandContext` 直接传递可执行文件和参数，不经过 shell。当前默认 ctl 版本为 `ctl:v5.2.3`，可由迁移配置覆盖；配置文件参数指向运行时生成的临时 TOML 文件。

程序创建 changefeed 时执行的完整命令形式如下：

```sh
tiup <ctl-version> cdc changefeed create \
  --pd=http://<pd-endpoints> \
  --sink-uri="mysql://<user>:<password>@<target-tidb-host>:<port>" \
  --changefeed-id=<changefeed-id> \
  --start-ts=<backup-ts> \
  --config <temporary-config-file>
```

其中 `<ctl-version>` 默认是 `ctl:v5.2.3`；PD 地址、目标 TiDB 地址和账号来自迁移参数/凭据；changefeed ID 由数据库名和目标地址生成；`backup-ts` 来自本次备份结果；配置路径由程序创建临时文件后传入。

## 4. 配置与兼容性

根目录单一 `go.mod`，入口位于 `cmd/tidb-backup` 和 `cmd/tidb2tidb`。保留历史位置参数；凭据也可由环境变量传入。默认速率分别为 512 MB/s 和 1024 MB/s。TiCDC 模板默认读取 `configs/cdc_changefeed.toml`，并写到系统临时目录供 TiUP 使用，流程结束后移除。参数和环境变量详见[系统基线](specs/system-baseline.md)。

## 5. 重试和不确定结果

`internal/retry.Do` 对确认幂等或结果可核验的操作，在首次失败后等待 3 秒重试一次。连接 Ping、同键同内容上传等可安全使用。对象删除具备幂等性；bucket 创建失败后查询 bucket 状态确认。

TiDB BACKUP、RESTORE 和 TiUP changefeed create 均只提交一次。客户端错误可能发生在服务端成功之后；错误信息要求先核对备份任务、目标恢复任务或 changefeed ID。飞书通知会重试一次，可能重复发送。

## 6. 资源和错误

SQL DSN、S3 URI 和 sink URI 含敏感值，不得输出原文。外部 I/O 传递 context。临时 CDC 文件在流程结束时删除。错误向命令边界传播，由边界转换为非零退出码和用户可读日志。

## 7. 已知限制

当前 prefix 清理没有 dry-run 或确认开关；`backup` 与 MinIO 适配同包；迁移直接依赖 SQL driver 和 TiUP 子进程。TiDB/MinIO/TiCDC 版本兼容与完整数据正确性需要真实隔离环境验收。
