package logger

import (
	"io"
	"log/slog"
	"slices"
	"strings"

	"github.com/ForbiddenR/mo-system/internal/config"
)

func newHandler(out io.Writer, format string, level slog.Level) slog.Handler {
	opts := &slog.HandlerOptions{Level: level, ReplaceAttr: replaceAttr}
	if format == "json" {
		return slog.NewJSONHandler(out, opts)
	}
	return slog.NewTextHandler(out, opts)
}

// Only structured attributes can be redacted. Keep secrets out of messages,
// errors and arbitrary objects passed to slog.Any.
func replaceAttr(groups []string, attr slog.Attr) slog.Attr {
	if slices.ContainsFunc(groups, func(s string) bool {
		return sensitiveKey(s)
	}) {
		return slog.Attr{}
	}
	if sensitiveKey(attr.Key) {
		return slog.Attr{}
	}
	switch attr.Value.Any().(type) {
	case config.DatabaseConfig, *config.DatabaseConfig, config.ServerConfig, *config.ServerConfig:
		return slog.Attr{}
	}
	if len(groups) == 0 && attr.Key == slog.TimeKey && attr.Value.Kind() == slog.KindTime {
		attr.Value = slog.StringValue(attr.Value.Time().UTC().Format("2006-01-02T15:04:05.000Z"))
	}
	return attr
}

func sensitiveKey(key string) bool {
	key = strings.ToLower(key)
	for _, part := range []string{"password", "passwd", "token", "secret", "authorization", "api_key", "api-key", "apikey", "private_key", "cookie", "dsn"} {
		if strings.Contains(key, part) {
			return true
		}
	}
	return false
}
