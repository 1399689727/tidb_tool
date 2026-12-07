// 文件功能：将备份摘要写入本地元数据文件。
package localmetadata

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// Writer 将元数据写入指定路径。
type Writer struct {
	Path string
}

// Write 创建父目录并以受限权限写入备份元数据。
func (w Writer) Write(ctx context.Context, content []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if w.Path == "" {
		return fmt.Errorf("备份元数据路径不能为空")
	}
	if err := os.MkdirAll(filepath.Dir(w.Path), 0750); err != nil {
		return fmt.Errorf("创建备份元数据目录失败: %w", err)
	}
	if err := os.WriteFile(w.Path, content, 0640); err != nil {
		return fmt.Errorf("写入备份元数据文件失败: %w", err)
	}
	return nil
}
