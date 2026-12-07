# Architecture：模块架构

## 1. 目录结构

```text
cmd/tidb-backup/       参数解析、日志、依赖组装和进程退出
cmd/tidb2tidb/         参数解析、日志、依赖组装和进程退出
internal/app/          单次备份与 TiDB 迁移用例编排
internal/adapters/     本地备份元数据和飞书通知适配器
internal/backup/       TiDB BACKUP、备份结果、S3/MinIO 操作
internal/config/       凭据格式解析
internal/logging/      敏感内容脱敏辅助
internal/migration/    RESTORE 与 TiUP changefeed 创建
internal/retry/        安全重试策略
configs/               TiCDC 配置模板
Documents/             项目规范、设计和维护记录
Logs/                  运行期日志和备份时间戳
```

## 2. 依赖方向

`cmd` 解析输入、配置运行环境并组装依赖，然后调用一个 `internal/app` 用例。应用层编排业务步骤；本地文件和 HTTP 通知由 adapter 实现应用层定义的最小接口。`app` 使用现有 `backup` 与 `migration` 操作包；`backup` 使用 `retry`；各层不反向依赖。

`backup` 仍将 TiDB 备份操作与 MinIO 实现放在同一包，`migration` 仍直接使用 SQL driver 和 `os/exec`。当前没有为这些稳定操作增加额外端口；只有出现替换后端或独立验证的实际需要时才拆分。

## 3. 边界责任

| Package/边界 | 职责 | 主要副作用 |
| --- | --- | --- |
| cmd | 参数与环境变量、日志、依赖组装、用例调用及退出码 | 进程退出、日志初始化 |
| app | 备份与迁移业务流程编排 | 调用备份、恢复、存储和通知端口 |
| adapters | 实现本地元数据写入与飞书通知 | 本地文件写入、HTTP 请求 |
| backup | 备份 SQL/结果及 MinIO 操作 | 清理 prefix、建 bucket、对象读写、BACKUP |
| migration | 目标库恢复、临时 CDC 配置、TiUP 调用 | RESTORE、changefeed 创建 |
| config | 凭据输入解析 | 无远程副作用 |
| logging | 敏感值过滤 | 本地日志 |
| retry | context 感知的单次安全重试 | 可能重放传入操作 |

## 4. struct、interface 与具体实现

下图展示 `tidb-backup` 备份用例中，输入/结果数据、应用服务、接口和 adapter 的关系。实线表示调用或依赖，虚线表示具体类型通过方法集满足接口。

```mermaid
flowchart LR
    CLI["cmd/tidb-backup<br/>解析参数并组装依赖"]
    Request["BackupRequest struct<br/>本次备份输入"]
    Service["BackupService struct<br/>编排备份流程"]

    MetadataAPI["MetadataWriter interface<br/>Write(ctx, content)"]
    NotifierAPI["Notifier interface<br/>Notify(ctx, message)"]

    Writer["localmetadata.Writer struct<br/>写本地元数据"]
    Feishu["feishu.Client struct<br/>发送飞书通知"]

    S3["backup.S3 struct<br/>准备存储、上传元数据"]
    Job["backup.Backup struct<br/>执行 TiDB BACKUP"]
    Result["BackupResult struct<br/>备份结果"]

    CLI -->|"传入"| Request
    CLI -->|"构造并注入"| Service
    Service -->|"接收"| Request
    Service -->|"依赖接口"| MetadataAPI
    Service -->|"可选依赖"| NotifierAPI
    Writer -.->|"实现 Write"| MetadataAPI
    Feishu -.->|"实现 Notify"| NotifierAPI
    Service -->|"创建并调用"| S3
    Service -->|"创建并调用"| Job
    Job -->|"成功时保存"| Result
    Service -->|"经接口写元数据"| MetadataAPI
    Service -->|"经接口发送通知"| NotifierAPI
```

Go 通过方法签名隐式判断接口实现，不需要在 `Writer` 或 `Client` 上声明 `implements`。命令入口选择具体实现并组装 `BackupService`；应用层只依赖 `MetadataWriter`、`Notifier` 所描述的能力。`BackupRequest` 和 `BackupResult` 是流程输入、输出的数据结构，`S3`、`Backup`、`BackupService` 则承载操作和流程编排。

## 5. 审查重点

检查 `cmd` 是否只调用一个应用用例；出现 BACKUP → RESTORE → changefeed 等顺序业务流程时应放入 `internal/app`。同时检查写操作的不确定结果处理、prefix 清理范围、S3 URI/DSN/sink URI 脱敏、context 传播和临时文件清理。
