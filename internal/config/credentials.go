// 文件功能：解析命令行和环境变量提供的凭据对。
package config

import (
	"fmt"
	"strings"
)

// ParsePair 按第一个冒号拆分名称和值，并保留值中后续的冒号。
func ParsePair(value, field string) (string, string, error) {
	parts := strings.SplitN(value, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("%s 格式应为名称:值", field)
	}
	return parts[0], parts[1], nil
}
