# Design：统一备份与迁移

## 1. 目标

`tidb-backup` 与 `tidb2tidb` 共用 TiDB 备份和 S3/MinIO 实现。前者上传 `backup_ts` 并可发送飞书通知；后者恢复目标 TiDB，并使用本次备份返回的 `BackupTS` 创建 TiCDC changefeed。

## 2. 流程

`cmd/tidb-backup` 解析参数并组装 `BackupService`，由 `internal/app` 编排单次备份：准备 MinIO bucket/prefix → 连接源 TiDB 执行 BACKUP → 写本地及 S3 `backup_ts` → 可选通知。

`cmd/tidb2tidb` 解析参数并调用 `MigrationService`，由 `internal/app` 编排迁移：准备 MinIO bucket/prefix → 源库 BACKUP → 目标库 RESTORE → 生成临时 TiCDC 配置 → 调用 TiUP 创建 changefeed。`--start-ts` 使用 BACKUP 返回的 `BackupTS`。

`cmd` 保留参数解析、日志初始化、context 生命周期、adapter 组装和最终退出码。`internal/adapters` 实现本地 `backup_ts` 写入和可选飞书通知；用例决定何时调用这些能力。

## 3. SQL 与存储

- 备份 URI 采用 `s3://<bucket>/<prefix>?...`，其中包含凭据，仅用于 SQL，不得记录。
- SQL 为 `BACKUP DATABASE <db-or-*> TO '<S3 URI>' RATE_LIMIT = <n> MB/SECOND`；数据库名经 `QuoteDatabase` 转义。恢复使用对应 `RESTORE DATABASE ... FROM ...`。
- bucket 不存在时创建；已存在时清理指定 prefix 中的对象，再执行备份。该清理由初始化直接触发。
- `backup_ts` 使用固定对象键上传本次时间戳；迁移命令直接使用内存中的备份结果。

## 4. 配置与兼容性

根目录单一 `go.mod`，入口位于 `cmd/tidb-backup` 和 `cmd/tidb2tidb`。保留历史位置参数；凭据也可由环境变量传入。默认速率分别为 512 MB/s 和 1024 MB/s。TiCDC 模板默认读取 `configs/cdc_changefeed.toml`，并写到系统临时目录供 TiUP 使用，流程结束后移除。参数和环境变量详见[系统基线](specs/system-baseline.md)。

## 5. 重试和不确定结果

`internal/retry.Do` 对确认幂等或结果可核验的操作，在首次失败后等待 3 秒重试一次。连接 Ping、同键同内容上传等可安全使用。对象删除具备幂等性；bucket 创建失败后查询 bucket 状态确认。

TiDB BACKUP、RESTORE 和 TiUP changefeed create 均只提交一次。客户端错误可能发生在服务端成功之后；错误信息要求先核对备份任务、目标恢复任务或 changefeed ID。飞书通知会重试一次，可能重复发送。

## 6. 资源和错误

SQL DSN、S3 URI 和 sink URI 含敏感值，不得输出原文。外部 I/O 传递 context。临时 CDC 文件在流程结束时删除。错误向命令边界传播，由边界转换为非零退出码和用户可读日志。

## 7. 已知限制

当前 prefix 清理没有 dry-run 或确认开关；`backup` 与 MinIO 适配同包；迁移直接依赖 SQL driver 和 TiUP 子进程。TiDB/MinIO/TiCDC 版本兼容与完整数据正确性需要真实隔离环境验收。
