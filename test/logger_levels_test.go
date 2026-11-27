package test

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gbase/src/config"
	"gbase/src/logger"

	"github.com/lilashih/godailylog"
)

type logEventCollector struct {
	events []logger.Event
}

func (c *logEventCollector) EmitLog(event logger.Event) {
	c.events = append(c.events, event)
}

func useTestLogger(t *testing.T, level godailylog.Level) string {
	t.Helper()
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	instance, err := godailylog.New(godailylog.Options{Dir: dir, Prefix: "log-", MinLevel: level})
	if err != nil {
		t.Fatal(err)
	}
	logger.Log = instance
	t.Cleanup(func() {
		logger.SetEmitter(nil)
		_ = logger.Close()
	})
	return dir
}

func readTestLog(t *testing.T, dir string) string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "log-*.log"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("日誌檔數量錯誤：%v，%v", paths, err)
	}
	data, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestLoggerLevelsAndEvents(t *testing.T) {
	dir := useTestLogger(t, godailylog.LevelDebug)
	collector := &logEventCollector{}
	logger.SetEmitter(collector)
	logger.Debug("debug %d", 1)
	logger.Info("info %d", 2)
	logger.Warn("warn %d", 3)
	logger.Error("error %d", 4)
	output := readTestLog(t, dir)
	for _, want := range []string{"DEBUG: debug 1", "INFO: info 2", "WARN: warn 3", "ERROR: error 4"} {
		if !strings.Contains(output, want) {
			t.Errorf("日誌缺少 %q：%s", want, output)
		}
	}
	if strings.Contains(output, "INFO: [error]") || len(collector.events) != 4 {
		t.Fatalf("等級或事件數量錯誤：%s，%v", output, collector.events)
	}
	for i, want := range []string{"debug", "info", "warn", "error"} {
		if collector.events[i].Level != want || collector.events[i].Message != []string{"debug 1", "info 2", "warn 3", "error 4"}[i] || collector.events[i].Timestamp == "" {
			t.Errorf("事件格式錯誤：%+v", collector.events[i])
		}
	}
}

func TestLoggerMinLevelKeepsEvents(t *testing.T) {
	dir := useTestLogger(t, godailylog.LevelWarn)
	collector := &logEventCollector{}
	logger.SetEmitter(collector)
	logger.Debug("debug filtered")
	logger.Info("info filtered")
	logger.Warn("warn kept")
	logger.Error("error kept")
	output := readTestLog(t, dir)
	if strings.Contains(output, "filtered") || !strings.Contains(output, "WARN: warn kept") || !strings.Contains(output, "ERROR: error kept") {
		t.Fatalf("最低等級過濾錯誤：%s", output)
	}
	if len(collector.events) != 4 {
		t.Fatalf("前端事件應維持發送，實際 %d 筆", len(collector.events))
	}
}

func TestWailsSlogLevelsAndFields(t *testing.T) {
	dir := useTestLogger(t, godailylog.LevelDebug)
	log := logger.NewSlogLogger(slog.LevelDebug).With("component", "panel").WithGroup("request").With("id", 7)
	log.Debug("除錯訊息")
	log.Info("一般訊息")
	log.Warn("請求失敗", "reason", "timeout")
	log.Error("嚴重錯誤")
	output := readTestLog(t, dir)
	for _, want := range []string{"DEBUG: [WAILS:DEBUG] 除錯訊息", "INFO: [WAILS:INFO] 一般訊息", "WARN: [WAILS:WARN] 請求失敗", "ERROR: [WAILS:ERROR] 嚴重錯誤", `"component":"panel"`, `"request.id":7`, `"request.reason":"timeout"`} {
		if !strings.Contains(output, want) {
			t.Errorf("Wails 日誌缺少 %q：%s", want, output)
		}
	}
}

func TestLoggerInitializeReturnsError(t *testing.T) {
	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile("blocked", []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	previous := config.App.BasePath
	previousMode := config.App.Mode
	config.App.Mode = "test"
	config.App.BasePath = "blocked"
	t.Cleanup(func() {
		config.App.BasePath = previous
		config.App.Mode = previousMode
	})
	if err := logger.Initialize(); err == nil || logger.Log != nil {
		t.Fatalf("初始化應回傳錯誤並保持空 logger：%v", err)
	}
}
