// 文件功能：根据备份时间戳生成 TiCDC changefeed，并调用 TiUP 创建同步任务。
package migration

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"tidb2tidb/internal/backup"
)

// ChangeFeed 保存创建 TiCDC changefeed 所需的输入。
type ChangeFeed struct {
	Backup     *backup.Backup
	Restore    *Restore
	SPdHost    string
	CtlVersion string
	ConfigPath string
}

// Run 根据备份时间戳生成临时 TiCDC 配置，并调用 TiUP 创建 changefeed。
// 外部命令格式如下，尖括号中的值由迁移配置、备份结果或临时文件路径提供：
//
//	tiup <ctl-version> cdc changefeed create \
//	  --pd=http://<pd-endpoints> \
//	  --sink-uri="mysql://<user>:<password>@<target-tidb-host>:<port>" \
//	  --changefeed-id=<changefeed-id> \
//	  --start-ts=<backup-ts> \
//	  --config <temporary-config-file>
//
// 命令通过 exec.CommandContext 直接执行，不经过 shell；示例中的凭据和地址均为占位符。
func (cf *ChangeFeed) Run(ctx context.Context) error {
	if cf.Backup == nil || cf.Backup.BackResult == nil || cf.Restore == nil {
		return fmt.Errorf("changefeed 缺少备份结果或目标 TiDB 配置")
	}
	configPath := cf.ConfigPath
	if configPath == "" {
		configPath = filepath.Join("configs", "cdc_changefeed.toml")
	}
	template, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("读取 TiCDC 配置模板失败: %w", err)
	}
	databasePattern := cf.Restore.BackupDB
	if databasePattern == "*" {
		databasePattern = "*"
	}
	configText := strings.ReplaceAll(string(template), "*.*", databasePattern+".*")
	temporaryConfig, err := os.CreateTemp("", "tidb-changefeed-*.toml")
	if err != nil {
		return fmt.Errorf("创建 TiCDC 临时配置失败: %w", err)
	}
	configName := temporaryConfig.Name()
	defer os.Remove(configName)
	if _, err = temporaryConfig.WriteString(configText); err != nil {
		temporaryConfig.Close()
		return fmt.Errorf("写入 TiCDC 临时配置失败: %w", err)
	}
	if err = temporaryConfig.Close(); err != nil {
		return fmt.Errorf("关闭 TiCDC 临时配置失败: %w", err)
	}

	databaseTag := strings.ReplaceAll(cf.Restore.BackupDB, "_", "-")
	if cf.Restore.BackupDB == "*" {
		databaseTag = "full"
	}
	destinationTag := strings.NewReplacer(".", "-", ":", "-").Replace(cf.Restore.DHost)
	changefeedID := fmt.Sprintf("%s-%s", databaseTag, destinationTag)
	sinkURI := (&url.URL{
		Scheme: "mysql",
		User:   url.UserPassword(cf.Restore.HostUser, cf.Restore.HostPwd),
		Host:   cf.Restore.DHost,
	}).String()
	args := []string{
		cf.CtlVersion, "cdc", "changefeed", "create",
		"--pd=http://" + cf.SPdHost,
		"--sink-uri=" + sinkURI,
		"--changefeed-id=" + changefeedID,
		fmt.Sprintf("--start-ts=%d", cf.Backup.BackResult.BackupTS),
		"--config", configName,
	}
	command := exec.CommandContext(ctx, "tiup", args...)
	output, err := command.CombinedOutput()
	if err != nil {
		safeOutput := strings.ReplaceAll(string(output), sinkURI, "mysql://[redacted]@"+cf.Restore.DHost)
		return fmt.Errorf("TiUP changefeed 结果未确认；请先查询 changefeed ID %q，再决定是否重试: %w: %s", changefeedID, err, strings.TrimSpace(safeOutput))
	}
	return nil
}
