# Go 学习：struct、interface 与实现组织

本文使用本项目的单次备份和 TiDB2TiDB 迁移两条流程，说明 Go 中的数据结构、接口、接口实现和依赖组装。

## 1. 先看整体关系

```mermaid
flowchart LR
    CLIBackup["cmd/tidb-backup"]
    BackupRequest["BackupRequest struct"]
    BackupService["BackupService struct"]
    MetadataAPI["MetadataWriter interface"]
    NotifierAPI["Notifier interface"]
    Writer["localmetadata.Writer struct"]
    Feishu["feishu.Client struct"]

    CLIMigration["cmd/tidb2tidb"]
    MigrationRequest["MigrationRequest struct"]
    MigrationService["MigrationService struct"]

    S3["backup.S3 struct<br/>MinIO bucket/prefix"]
    Backup["backup.Backup struct<br/>TiDB BACKUP"]
    Result["BackupResult struct<br/>BackupTS 等结果"]
    Restore["migration.Restore struct<br/>目标 TiDB RESTORE"]
    ChangeFeed["migration.ChangeFeed struct<br/>TiCDC changefeed"]

    CLIBackup -->|"传入"| BackupRequest
    CLIBackup -->|"组装"| BackupService
    BackupService -->|"接收"| BackupRequest
    BackupService -->|"依赖接口"| MetadataAPI
    BackupService -->|"可选依赖"| NotifierAPI
    Writer -.->|"Write 实现"| MetadataAPI
    Feishu -.->|"Notify 实现"| NotifierAPI
    BackupService -->|"创建并调用"| S3
    BackupService -->|"创建并调用"| Backup
    Backup -->|"产生"| Result

    CLIMigration -->|"传入"| MigrationRequest
    CLIMigration -->|"调用"| MigrationService
    MigrationService -->|"接收"| MigrationRequest
    MigrationService -->|"准备存储"| S3
    MigrationService -->|"执行备份"| Backup
    MigrationService -->|"备份完成后恢复"| Restore
    MigrationService -->|"恢复后创建任务"| ChangeFeed
    Restore -->|"作为 Restore 字段传入"| ChangeFeed
    Backup -->|"提供 BackupTS"| ChangeFeed

    Note["当前迁移流程直接使用具体 struct，<br/>没有额外 interface"]
    MigrationService -.-> Note
```

实线表示数据传递、调用或依赖；虚线表示某个具体类型满足接口要求。备份流程通过 `MetadataWriter` 和 `Notifier` 隔离元数据及通知；TiDB2TiDB 流程目前直接组合 `S3`、`Backup`、`Restore` 和 `ChangeFeed` 这些具体 struct。Go 通过方法集判断接口实现，不需要显式声明 `implements`。

## 2. struct：保存数据或流程依赖

### 输入数据 struct

`BackupRequest` 保存一次备份所需的输入：

```go
type BackupRequest struct {
    SourceHost       string
    DatabaseName     string
    Bucket           string
    Prefix           string
    S3Endpoint       string
    DatabaseUser     string
    DatabasePassword string
    S3AccessKeyID    string
    S3Secret         string
    RateLimit        int
}
```

调用方把这些字段作为一个整体传给 `BackupService.Run`。这比给函数传入很多彼此相关的独立参数更容易阅读，也方便以后扩展配置。

### 服务 struct

`BackupService` 保存流程需要调用的依赖：

```go
type BackupService struct {
    Metadata MetadataWriter
    Notifier Notifier
}
```

这里的字段类型是接口，因此 `BackupService` 只依赖“能写元数据”和“能发通知”这两种能力，不绑定具体文件格式或通知服务。

### 结果 struct

`backup.BackupResult` 保存 TiDB BACKUP 返回的数据，例如目标路径、大小、备份时间戳和执行耗时。输入和结果用 struct 表达数据；执行流程由服务的方法完成。

本项目还有 `backup.S3` 和 `backup.Backup` 两个具体 struct：前者保存 MinIO 配置并操作对象存储，后者保存源 TiDB 连接及备份状态。

## 3. interface：描述调用方需要的能力

项目在 `internal/app/backup.go` 中定义了两个小接口：

```go
type MetadataWriter interface {
    Write(ctx context.Context, content []byte) error
}

type Notifier interface {
    Notify(ctx context.Context, message string) error
}
```

`BackupService` 是调用方，所以接口定义在 `app` 包。接口只声明应用流程实际需要的方法，不暴露 adapter 的内部细节。

`Notifier` 是可选依赖：命令没有配置飞书 webhook 时可以传 `nil`；`MetadataWriter` 是必需依赖，服务运行前会检查它是否配置。

## 4. 实现 interface：由具体类型提供方法

本地元数据 adapter：

```go
type Writer struct {
    Path string
}

func (w Writer) Write(ctx context.Context, content []byte) error {
    // 检查 context，并将内容写入 Path。
    return nil
}
```

飞书 adapter：

```go
type Client struct {
    Webhook    string
    HTTPClient *http.Client
}

func (c Client) Notify(ctx context.Context, message string) error {
    // 使用 webhook 发送消息，并返回请求错误。
    return nil
}
```

真实实现分别位于 `internal/adapters/localmetadata/writer.go` 和 `internal/adapters/feishu/client.go`。上面的函数体只展示接口关系，具体错误处理和 I/O 以源文件为准。

Go 会检查方法签名是否匹配：`Writer.Write` 满足 `MetadataWriter.Write`，`Client.Notify` 满足 `Notifier.Notify`。接口和实现之间无需登记或继承关系。

## 5. 在命令入口组装依赖

`cmd/tidb-backup` 知道本次运行选用本地文件和飞书，因此由入口创建具体实现，再交给应用服务：

```go
service := app.BackupService{
    Metadata: localmetadata.Writer{Path: "Logs/backup_ts"},
    Notifier: feishu.Client{Webhook: webhook},
}

result, err := service.Run(ctx, request)
```

这个过程通常称为依赖组装：入口负责选择具体实现；应用服务通过接口调用它们。更换通知方式时，可以新增另一个实现并在入口组装，不需要让应用服务认识新 adapter 的具体类型。

## 6. 本项目当前的边界

备份流程是 `cmd/tidb-backup` → `app.BackupService` → `backup.S3`/`backup.Backup`，之后应用服务通过 `MetadataWriter` 保存元数据，并可通过 `Notifier` 发送通知。

目前 `MetadataWriter` 和 `Notifier` 已隔离文件写入与飞书通知；`BackupService` 则直接创建 `backup.S3` 和 `backup.Backup`。对于当前规模，这种组织方式保持简单。若以后需要替换存储后端，或隔离验证备份编排，再由 `app` 定义最小的存储/备份接口并注入实现即可，不必提前为每个 struct 创建接口。

## 7. 旧项目与新项目的设计变化

对比范围是旧目录 `tidbBackup/`、`tidb2tidb/tidb/` 与当前仓库。旧生产代码没有用于业务解耦的接口；测试代码里的 `interface{}` 只是 SQL 扫描值的通用容器，不是业务 interface。

### 7.1 模块和职责

| 设计点 | 旧项目 | 当前项目 | 变化带来的作用 |
| --- | --- | --- | --- |
| module 和入口 | `tidbBackup/`、`tidb2tidb/` 各有 module 和入口 | 根目录一个 module，两个入口在 `cmd/` | 依赖和构建统一管理 |
| 备份逻辑 | `tidbBackup/main.go` 与 `tidb2tidb/tidb/backup.go` 分别持有备份代码 | 共用 `internal/backup` | 备份实现集中，减少行为分叉 |
| 应用流程 | 命令入口/`tidb` 包直接组装并执行整条流程 | `internal/app` 编排备份和迁移；`internal/backup`、`internal/migration` 实现具体操作 | 命令入口负责输入、依赖组装和退出码 |

### 7.2 struct 新旧对照

先把两版的类型摆在一起看。下面只列字段职责，不展开每个 Go 类型的完整定义。

#### 旧版：业务配置、运行状态和副作用混在操作 struct 里

```text
tidbBackup/main.go
  Backup
  ├─ FlyUrl、BucketName、FolderName       通知与存储配置
  ├─ minioClient                          MinIO 客户端
  └─ source: Source
       ├─ conn                            数据库连接
       ├─ backup_sql                      SQL
       └─ backup_result: BackupResult     运行结果

tidb2tidb/tidb/
  S3                                      bucket、prefix、endpoint、密钥、MinIO 客户端
  Backup
  ├─ *S3                                  匿名嵌入存储配置
  ├─ 源库账号、地址、数据库名              连接配置
  └─ BackupSQL、Conn、BackResult          SQL、连接和结果状态
  Restore
  ├─ *S3                                  匿名嵌入存储配置
  └─ 目标地址、账号、RestoreSQL、Conn     恢复配置和运行状态
  ChangeFeed
  ├─ *S3、*Backup、*Restore               多个匿名嵌入
  └─ PD 地址、ctl 版本、CDCStatement      CDC 配置
```

另外，旧项目在 `tidbBackup/main.go` 和 `tidb2tidb/tidb/backup.go` 各定义了一份 `BackupResult`。两个备份程序因此各自维护一套相似的数据和流程。

#### 新版：输入、用例流程和具体操作分开放

```text
internal/app/
  BackupRequest                         单次备份的输入配置
  BackupService                        单次备份流程
  MigrationRequest                     TiDB2TiDB 迁移的输入配置
  MigrationService                     迁移流程（无状态）

internal/backup/
  S3                                   MinIO 配置和存储操作
  Backup                               源库连接配置及备份执行状态
  BackupResult                         唯一的备份结果类型

internal/migration/
  Restore
  ├─ S3 *backup.S3                     明确的存储依赖
  └─ 目标库配置和 RestoreSQL           恢复所需数据
  ChangeFeed
  ├─ Backup *backup.Backup             读取本次备份结果/BackupTS
  ├─ Restore *Restore                  读取目标库配置
  └─ PD 地址、ctl 版本、配置路径        CDC 配置

internal/adapters/
  localmetadata.Writer                  本地元数据文件实现
  feishu.Client                         飞书通知实现
```

#### 具体有哪些变化

| 变化点 | 旧版 | 新版 | 看代码时的意义 |
| --- | --- | --- | --- |
| `Backup` 有几份 | 两个项目各自定义备份 struct 和结果 struct | 共用 `backup.Backup` 与 `backup.BackupResult` | 公共模型有单一来源 |
| 配置放在哪里 | 地址、bucket、通知等配置混在执行 struct 中 | `BackupRequest`、`MigrationRequest` 集中表示一次用例输入 | 容易看出一次流程需要什么参数 |
| 状态放在哪里 | `Source` 等对象保存连接和备份结果，多个 struct 还保存 `Conn` | 部分执行状态仍在 `backup.Backup`；`Restore` 的 DB 连接在 `Run` 内创建和关闭 | 连接生命周期更局部；备份状态仍由备份对象持有 |
| struct 如何组合 | `ChangeFeed` 匿名嵌入 `S3`、`Backup`、`Restore` | `ChangeFeed` 用命名字段 `Backup` 和 `Restore` | 新版可以直接看出依赖来源，避免通过字段提升隐藏关系 |
| 本地文件和通知 | 由备份代码直接处理 | 由 `BackupService` 调用 adapter 接口 | 业务流程不直接依赖文件路径或飞书 HTTP 细节 |

“匿名嵌入”会把内层类型的方法和字段提升到外层，使用时看起来像外层自己的成员。它适合明确的类型复用，但多个业务对象一起嵌入时，依赖关系会不明显。新版 `ChangeFeed` 改用命名字段组合；`backup.Backup` 目前仍嵌入 `*S3`，所以新版并非所有地方都取消了嵌入。

因此新版主要改进是**重复模型合并、用例输入集中、流程与 adapter 分开、业务对象依赖更显式**；它不是把所有 struct 改造成 interface，也没有把所有运行状态都移走。
### 7.3 interface 与实现的变化

| interface / 实现 | 旧版 | 当前版 | 设计影响 |
| --- | --- | --- | --- |
| 元数据写入 | `tidbBackup.Backup` 自己处理本地文件和对象存储，没有接口边界 | `app.MetadataWriter` 定义 `Write`；`localmetadata.Writer` 实现本地文件写入 | app 不需要知道路径和文件权限细节 |
| 通知 | `sendMsg` 作为具体函数直接发送飞书请求 | `app.Notifier` 定义 `Notify`；`feishu.Client` 实现 webhook 调用 | app 可以替换通知器或注入 fake |
| 备份、恢复、CDC | 直接持有并调用具体类型 | 目前仍使用 `backup.Backup`、`migration.Restore`、`migration.ChangeFeed` 具体类型 | 这些流程尚未通过 interface 隔离；结构更集中，但测试时仍会碰到具体 I/O 边界 |

当前新增的 interface 都由使用它们的 `internal/app` 包定义。Go 根据方法签名隐式确认实现：`localmetadata.Writer.Write` 满足 `MetadataWriter`，`feishu.Client.Notify` 满足 `Notifier`，不需要继承或显式注册。

### 7.4 两条用例的对象关系

备份命令：

```text
cmd/tidb-backup
  └─ BackupRequest + BackupService
       ├─ backup.S3 + backup.Backup → backup.BackupResult
       ├─ MetadataWriter ← localmetadata.Writer
       └─ Notifier       ← feishu.Client（可选）
```

TiDB2TiDB 迁移命令：

```text
cmd/tidb2tidb
  └─ MigrationRequest + MigrationService
       ├─ backup.S3
       ├─ backup.Backup → BackupResult.BackupTS
       ├─ migration.Restore
       └─ migration.ChangeFeed（引用 Backup 与 Restore）
```

迁移用例目前没有新增 interface；`MigrationService` 直接创建并调用具体 struct。这样保留了直接、易读的控制流。若以后要隔离集群 I/O 测试迁移编排，可以由 `app` 定义所需的最小操作接口，再从 `cmd` 注入实现；不必把每个 struct 都改成接口。

### 7.5 从对比中总结的组织方式

1. 用 request struct 把一次用例的输入集中起来，用 result struct 表达输出。
2. 用 service struct 保存流程需要的依赖，方法负责按顺序执行用例。
3. 在调用方定义小接口，只暴露该流程实际需要的能力。
4. adapter 用普通方法满足接口，命令入口创建具体实现并注入。
5. 流程内部依赖暂时保持具体类型，直到替换实现或隔离测试成为实际需求。

这比“所有类型都加 interface”更容易看出真正的模块边界，也避免为了抽象而增加层数。

## 8. 组织原则

- 接口由使用能力的调用方定义，保持小而具体。
- 只有需要替换实现、隔离外部 I/O 或表达稳定边界时才引入接口；不要给每个 struct 自动配一个接口。
- 具体 adapter 放在 `internal/adapters/<name>/`；入口在 `cmd/` 完成依赖组装；流程放在 `internal/app/`。
- 用 struct 表达有名称、有关系的数据；不要用空泛的 `map[string]interface{}` 代替明确的请求或结果类型。
- 接口方法返回错误，让应用层决定错误如何包装、通知或返回。
- 测试应用服务时，可以提供满足接口的 fake 实现，避免访问真实文件、HTTP 服务或集群。

## 9. 项目代码位置

- 应用服务、请求结构和接口：[`internal/app/backup.go`](../../internal/app/backup.go)
- 迁移输入结构和 service：[`internal/app/migration.go`](../../internal/app/migration.go)
- MinIO 存储和 TiDB 备份结构：[`internal/backup/backup.go`](../../internal/backup/backup.go)
- 目标恢复和 changefeed struct：[`internal/migration/restore.go`](../../internal/migration/restore.go)、[`internal/migration/changefeed.go`](../../internal/migration/changefeed.go)
- 本地元数据实现：[`internal/adapters/localmetadata/writer.go`](../../internal/adapters/localmetadata/writer.go)
- 飞书通知实现：[`internal/adapters/feishu/client.go`](../../internal/adapters/feishu/client.go)
- 依赖组装入口：[`cmd/tidb-backup/main.go`](../../cmd/tidb-backup/main.go)
- 模块总览图：[`SDD Architecture`](../SDD/architecture.md)
