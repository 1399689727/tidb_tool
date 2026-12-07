# Constitution：项目工程约束

本文件参考 Kafka Topic 项目的 `Documents/SDD/constitution.md` 组织方式，并按本仓库实际情况制定。通用规则见[Go 项目通用规范](../go/go-project-standard.md)。

## 1. 项目边界

- 仓库是一个 Go module，提供 `tidb-backup` 与 `tidb2tidb` 两个命令。
- 两个命令共用 `internal/backup`；通知、恢复和 CDC 编排保持各自职责。
- 不保留 `tidb2tidb/`、`tidbBackup/` 双项目嵌套结构。
- 不为追求分层创建空包或无实际隔离价值的接口。

## 2. 目录和代码

- `cmd/<app>/` 负责参数解析、依赖组装和进程退出；`internal/` 放仓库私有实现；`configs/` 放非机密模板；`Documents/` 放规范和设计；`Logs/` 是运行数据目录。
- Go 版本遵循根 `go.mod`，当前目标为 Go 1.17。
- 每个 Go 文件用中文说明文件功能，每个函数用中文说明用途；源码经 `gofmt` 格式化。

## 3. 远程调用和重试

- 远程调用首次失败后等待 3 秒重试一次，第二次失败返回错误；context 取消时停止等待。
- 仅对调用方确认幂等或结果可核验的操作自动重试。
- TiDB `BACKUP`、`RESTORE` 和 TiUP changefeed 创建可能已在服务端生效，不得在客户端错误后自动重放。错误应提示先查询远端任务、目标库或 changefeed，再决定后续操作。
- 飞书通知最多重试一次；响应丢失可能造成重复通知。

## 4. 数据安全和破坏性操作

- 数据库、S3 和 Webhook 凭据不得写入源码、模板或普通日志。错误输出也不得泄漏连接串或密钥。
- bucket 已存在时初始化会删除指定 prefix 下的对象。必须使用专用 prefix，并在运行说明中明确告知该破坏性行为。
- 普通本地验证不得连接真实集群或执行真实数据变更。外部验收单独记录环境与结果。

## 5. 文档与依赖

- 命令、默认值、配置、副作用或失败语义改变时，同步更新 `design.md` 和 `specs/system-baseline.md`。
- 构建、`go vet`、测试和真实环境验收分别记录，不得把未执行项写成通过。
- `go.mod` 和 `go.sum` 由 Go 工具维护，不手工伪造校验和。
