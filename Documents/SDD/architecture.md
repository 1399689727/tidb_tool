# Architecture：模块架构

## 1. 目录结构

```text
cmd/tidb-backup/       单次备份入口、日志和可选通知
cmd/tidb2tidb/         备份、恢复、TiCDC 迁移入口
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

命令入口依赖内部功能包；`migration` 使用 `backup` 的备份结果和存储 URI；`backup` 使用 `retry`；无反向依赖。当前 `backup` 将用例与 MinIO 代码置于同一包，`migration` 直接使用 SQL driver 和 `os/exec`，并未实现 ports/adapters 隔离。只有增加替换后端或独立验证需求时才按调用方需要抽接口、拆适配器。

## 3. 边界责任

| Package/边界 | 职责 | 主要副作用 |
| --- | --- | --- |
| cmd | 配置、日志、流程及退出码 | 进程退出、通知 |
| backup | 备份 SQL/结果及 MinIO 操作 | 清理 prefix、建 bucket、对象读写、BACKUP |
| migration | 目标库恢复、临时 CDC 配置、TiUP 调用 | RESTORE、changefeed 创建 |
| config | 凭据输入解析 | 无远程副作用 |
| logging | 敏感值过滤 | 本地日志 |
| retry | context 感知的单次安全重试 | 可能重放传入操作 |

## 4. 审查重点

检查写操作的不确定结果处理、prefix 清理范围、S3 URI/DSN/sink URI 脱敏、context 传播和临时文件清理。
