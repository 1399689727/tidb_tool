# TiDB 备份与迁移工具 SDD

本目录维护本项目的软件设计文档（Software Design Description）。项目由 `tidb-backup` 和 `tidb2tidb` 两个命令组成，共用备份与 S3/MinIO 实现。

## 文档索引

- [Constitution：项目工程约束](constitution.md)
- [Architecture：模块职责和依赖方向](architecture.md)
- [Design：运行流程、配置和副作用](design.md)
- [System baseline：当前命令行为基线](specs/system-baseline.md)
- [Tasks：实现状态和验证记录](tasks.md)
- [Go 项目通用规范](../go/go-project-standard.md)
- [Go 学习：struct、interface 与实现组织](../go/go学习.md)

## 基线

- 仓库根目录只有一个 `go.mod`，当前声明 Go 1.17。
- 命令入口：`cmd/tidb-backup`、`cmd/tidb2tidb`。
- 验证状态见 [Tasks](tasks.md)；未执行的检查不得标记通过。
- 代码行为变化时同步更新设计和系统基线。
