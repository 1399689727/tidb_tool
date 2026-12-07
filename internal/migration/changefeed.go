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

// Run 生成临时 TiCDC 配置并使用 TiUP 创建 changefeed。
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
		cf.CtlVersion, "cdc", "changefeed",
		"--pd=http://" + cf.SPdHost,
		"--sink-uri=" + sinkURI,
		"--changefeed-id=" + changefeedID,
		fmt.Sprintf("--start-ts=%d", cf.Backup.BackResult.BackupTS),
		"--config", configName, "create",
	}
	command := exec.CommandContext(ctx, "tiup", args...)
	output, err := command.CombinedOutput()
	if err != nil {
		safeOutput := strings.ReplaceAll(string(output), sinkURI, "mysql://[redacted]@"+cf.Restore.DHost)
		return fmt.Errorf("TiUP changefeed 结果未确认；请先查询 changefeed ID %q，再决定是否重试: %w: %s", changefeedID, err, strings.TrimSpace(safeOutput))
	}
	return nil
}
