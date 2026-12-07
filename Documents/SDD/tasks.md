# Tasks：实现与验证状态

## 已完成

- [x] 整理为根目录单一 Go module 和两个 `cmd/` 入口。
- [x] 合并共享 TiDB 备份、备份结果及 S3/MinIO 实现。
- [x] 将 RESTORE 与 TiCDC 编排放入 `internal/migration`。
- [x] BACKUP、RESTORE、changefeed 创建不自动重放；失败提示核验远端状态。
- [x] 建立 SDD Constitution、Architecture、Design、system baseline 和验证记录。

## 本轮验证

- [x] Go 1.17 `gofmt -d`：无格式差异。
- [x] Go 1.17 `go build ./...`：通过。
- [x] Go 1.17 `go vet ./...`：通过。
- [x] `git diff --check`：通过。
- [ ] `go mod tidy`：未完成；默认模块缓存不可写，改用临时缓存后因 DNS 无法解析 `goproxy.io` 而失败，未能确认完整 tidy 差异。
- [ ] 单元测试：本轮未执行。
- [ ] 真实 TiDB、MinIO、TiCDC、飞书验收：本轮未执行。

## 后续事项

- [ ] 在模块代理可用环境执行 `go mod tidy` 并审阅依赖差异。
- [ ] 为凭据解析、转义、脱敏和重试取消补充隔离测试。
- [ ] 在隔离集群和专用 bucket/prefix 验收端到端行为。
- [ ] 评估为 prefix 清理增加显式保护开关。
