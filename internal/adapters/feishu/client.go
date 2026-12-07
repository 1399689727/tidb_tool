// 文件功能：通过飞书 webhook 发送备份结果通知。
package feishu

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"tidb2tidb/internal/retry"
)

// Client 保存飞书 webhook 和 HTTP 客户端。
type Client struct {
	Webhook    string
	HTTPClient *http.Client
}

// Notify 发送文本通知；HTTP 失败时等待 3 秒后重试一次。
func (c Client) Notify(ctx context.Context, message string) error {
	if c.Webhook == "" {
		return fmt.Errorf("飞书 webhook 不能为空")
	}
	data, err := json.Marshal(map[string]interface{}{
		"msg_type": "text",
		"content":  map[string]string{"text": "TiDB Backup: " + message},
	})
	if err != nil {
		return err
	}
	client := c.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return retry.Do(ctx, func() error {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Webhook, bytes.NewReader(data))
		if err != nil {
			return err
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return fmt.Errorf("飞书接口返回 HTTP %s", response.Status)
		}
		return nil
	})
}
