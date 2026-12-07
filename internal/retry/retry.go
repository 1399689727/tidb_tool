// 文件功能：为安全可重试的远程操作提供统一等待与重试策略。
package retry

import (
	"context"
	"fmt"
	"time"
)

// Do 对调用方确认幂等或可核验结果的操作，在首次失败后等待 3 秒重试一次。
func Do(ctx context.Context, operation func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	firstErr := operation()
	if firstErr == nil {
		return nil
	}
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := operation(); err != nil {
		return fmt.Errorf("首次调用失败: %v；重试失败: %w", firstErr, err)
	}
	return nil
}
