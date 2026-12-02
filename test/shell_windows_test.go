//go:build windows

package test

import (
	"gbase/src/cmd/shell"
	"gbase/src/logger"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/lilashih/godailylog"
	"golang.org/x/sys/windows"
)

func TestWithUTF8Command(t *testing.T) {
	if got := shell.WithUTF8Command("   "); got != "   " {
		t.Fatalf("空指令不應加上 UTF-8 前綴，實際為 %q", got)
	}

	got := shell.WithUTF8Command("taskkill /IM WebhisAPI_win.exe /F")
	want := "chcp 65001 >nul && taskkill /IM WebhisAPI_win.exe /F"
	if got != want {
		t.Fatalf("WithUTF8Command() = %q, want %q", got, want)
	}
}

func TestRunGetOutputKeepsUTF8CommandOutput(t *testing.T) {
	const expected = "繁體中文輸出測試"

	output, err := shell.RunGetOutput("echo "+expected, "")
	if err != nil {
		t.Fatalf("RunGetOutput() error = %v", err)
	}
	if output != expected {
		t.Fatalf("RunGetOutput() = %q, want %q", output, expected)
	}
}

func TestRunWithTimeoutLogsUTF8CommandOutput(t *testing.T) {
	logDir := t.TempDir()
	instance, err := godailylog.New(godailylog.Options{
		Dir:      logDir,
		Prefix:   "log-",
		MinLevel: godailylog.LevelInfo,
	})
	if err != nil {
		t.Fatalf("godailylog.New() error = %v", err)
	}

	origLog := logger.Log
	logger.Log = instance
	t.Cleanup(func() {
		_ = instance.Close()
		logger.Log = origLog
	})

	const expected = "成功: 處理程序已終止"
	if err := shell.RunWithTimeout("echo "+expected, "", 10*time.Second); err != nil {
		t.Fatalf("RunWithTimeout() error = %v", err)
	}

	paths, err := filepath.Glob(filepath.Join(logDir, "log-*.log"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("日誌檔數量錯誤：%v, err=%v", paths, err)
	}

	content, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	if !strings.Contains(string(content), expected) {
		t.Fatalf("日誌內容未包含預期的繁體中文 %q，實際內容：%s", expected, string(content))
	}
}

func TestDecodeCommandOutput(t *testing.T) {
	if got := shell.DecodeCommandOutput([]byte("繁體中文 UTF-8")); got != "繁體中文 UTF-8" {
		t.Fatalf("合法 UTF-8 不應被修改，實際為 %q", got)
	}

	procGetACP := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetACP")
	acp, _, _ := procGetACP.Call()

	// Big5 (CP950) "成功"
	big5Success := []byte{0xa6, 0xa8, 0xa5, 0x5c}
	got := shell.DecodeCommandOutput(big5Success)
	if !utf8.ValidString(got) {
		t.Fatalf("DecodeCommandOutput() 應回傳合法 UTF-8 字串，實際為 %q", got)
	}
	if acp == 950 && got != "成功" {
		t.Fatalf("CP950 解碼錯誤：got %q, want %q", got, "成功")
	}
}
