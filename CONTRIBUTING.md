# 贡献指南

本仓库是单一 Go module，提交前请阅读 [Go 项目通用开发规范](Documents/go/go-project-standard.md)。

## 开发约定

- Go 版本以根目录 `go.mod` 为准（当前 Go 1.17）。
- 源码统一使用 `gofmt`，每个 Go 文件提供中文功能注释，每个函数提供中文用途注释。
- 网络、数据库和外部进程调用使用 context、超时与统一重试；写操作重试需核对幂等性或远端状态。
- 配置通过命令行参数或环境变量提供；不把凭据、连接串和运行日志写入源码或版本库。
- 普通检查不得连接真实 TiDB、TiCDC 或 MinIO 集群。

## 架构边界检查

Go 命令入口和应用层的职责边界以[Go 项目通用开发规范第 9 节](Documents/go/go-project-standard.md#9-命令入口与应用层边界)为准。本指南不复制该规则，避免多处定义不一致。

## 质量检查

在仓库根目录运行：

```sh
gofmt -w cmd/*/*.go internal/*/*.go
go test ./...
go vet ./...
go build ./cmd/...
```

未执行的检查应在变更说明中标明。真实集群验收与本地构建分开记录。
