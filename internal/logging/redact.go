// 文件功能：在 Logrus 将日志写入终端或文件前遮蔽连接串和凭据字段。
package logging

import (
	"errors"
	"regexp"

	"github.com/sirupsen/logrus"
)

var (
	mysqlDSNPattern  = regexp.MustCompile(`(?i)([^:/\s@]+):([^/\s]+)@tcp\(`)
	urlUserPattern   = regexp.MustCompile(`(?i)(\b[a-z][a-z0-9+.-]*://[^:/@\s]+):([^@\s]+)@`)
	secretKVPattern  = regexp.MustCompile(`(?i)\b(password|passwd|pwd|secret(?:[-_]?access[-_]?key|[-_]?key)?|access[-_]?key|api[-_]?key|token|credential)\b\s*[:=]\s*["']?[^\s,"';&]+`)
	secretKeyPattern = regexp.MustCompile(`(?i)(password|passwd|pwd|secret|access[-_]?key|api[-_]?key|token|credential)`)
)

// AddRedactionHook 注册日志脱敏钩子，覆盖 Logrus 的终端和文件输出。
func AddRedactionHook() {
	logrus.AddHook(redactionHook{})
}

type redactionHook struct{}

// Levels 让脱敏钩子应用于所有日志级别。
func (redactionHook) Levels() []logrus.Level {
	return logrus.AllLevels
}

// Fire 在格式化和输出日志前清理消息与结构化字段。
func (redactionHook) Fire(entry *logrus.Entry) error {
	entry.Message = Redact(entry.Message)
	fields := make(logrus.Fields, len(entry.Data))
	for key, value := range entry.Data {
		if secretKeyPattern.MatchString(key) {
			fields[key] = "[REDACTED]"
			continue
		}
		fields[key] = redactValue(value)
	}
	entry.Data = fields
	return nil
}

// redact 遮蔽常见 MySQL DSN、URL 用户信息和键值形式的秘密。
// Redact 在日志和通知文本中遮蔽常见连接串及凭据键值。
func Redact(message string) string {
	message = mysqlDSNPattern.ReplaceAllString(message, "$1:[REDACTED]@tcp(")
	message = urlUserPattern.ReplaceAllString(message, "$1:[REDACTED]@")
	message = secretKVPattern.ReplaceAllString(message, "$1=[REDACTED]")
	return message
}

// redactValue 递归处理日志字段中的字符串、错误和常见集合。
func redactValue(value interface{}) interface{} {
	switch typed := value.(type) {
	case string:
		return Redact(typed)
	case error:
		return errors.New(Redact(typed.Error()))
	case map[string]interface{}:
		fields := make(map[string]interface{}, len(typed))
		for key, nested := range typed {
			if secretKeyPattern.MatchString(key) {
				fields[key] = "[REDACTED]"
			} else {
				fields[key] = redactValue(nested)
			}
		}
		return fields
	case []interface{}:
		items := make([]interface{}, len(typed))
		for index, nested := range typed {
			items[index] = redactValue(nested)
		}
		return items
	case []string:
		items := make([]string, len(typed))
		for index, nested := range typed {
			items[index] = Redact(nested)
		}
		return items
	default:
		return typed
	}
}
