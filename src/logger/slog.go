package logger

import (
	"context"
	"log/slog"
	"strings"

	"github.com/lilashih/godailylog"
)

func NewSlogLogger(level slog.Leveler) *slog.Logger {
	if level == nil {
		level = slog.LevelInfo
	}

	return slog.New(&slogHandler{level: level})
}

type slogHandler struct {
	level  slog.Leveler
	attrs  []slogField
	groups []string
}

type slogField struct {
	prefix string
	attr   slog.Attr
}

func (h *slogHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level.Level()
}

func (h *slogHandler) Handle(_ context.Context, record slog.Record) error {
	fields := godailylog.Fields{}
	for _, field := range h.attrs {
		addSlogAttr(fields, field.prefix, field.attr)
	}
	group := strings.Join(h.groups, ".")
	record.Attrs(func(attr slog.Attr) bool {
		addSlogAttr(fields, group, attr)
		return true
	})

	logMu.RLock()
	defer logMu.RUnlock()
	if Log == nil {
		return nil
	}
	message := "[WAILS:" + record.Level.String() + "] " + record.Message
	switch {
	case record.Level < slog.LevelInfo:
		Log.Debug(message, fields)
	case record.Level < slog.LevelWarn:
		Log.Info(message, fields)
	case record.Level < slog.LevelError:
		Log.Warn(message, fields)
	default:
		Log.Error(message, fields)
	}
	return nil
}

func (h *slogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := *h
	next.attrs = append([]slogField(nil), h.attrs...)
	for _, attr := range attrs {
		next.attrs = append(next.attrs, slogField{prefix: strings.Join(h.groups, "."), attr: attr})
	}
	return &next
}

func (h *slogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	next := *h
	next.groups = append(append([]string(nil), h.groups...), name)
	return &next
}

func addSlogAttr(fields godailylog.Fields, prefix string, attr slog.Attr) {
	if attr.Equal(slog.Attr{}) {
		return
	}
	attr.Value = attr.Value.Resolve()
	if attr.Value.Kind() == slog.KindGroup {
		group := attr.Key
		if prefix != "" {
			group = prefix + "." + group
		}
		for _, child := range attr.Value.Group() {
			addSlogAttr(fields, group, child)
		}
		return
	}
	key := attr.Key
	if prefix != "" {
		key = prefix + "." + key
	}
	fields[key] = attr.Value.Any()
}
