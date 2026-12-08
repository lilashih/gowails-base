package logger

import (
	"io"
	"log"
	"os"
	"strings"
	"sync"

	"gbase/src/config"
	"gbase/src/helper"

	"github.com/lilashih/godailylog"
)

var (
	logMu sync.RWMutex
	Log   *godailylog.Logger
)

const logFilePrefix = "log-"

// Initialize 初始化系統主日誌
func Initialize() error {
	logMu.Lock()
	defer logMu.Unlock()

	if Log == nil {
		var console io.Writer
		if !helper.IsRelease() {
			console = os.Stdout
		}
		created, err := newLog(logFilePrefix, console)
		if err != nil {
			return err
		}
		Log = created
		log.SetOutput(standardLogWriter{})
	}
	return nil
}

func newLog(prefix string, console io.Writer) (*godailylog.Logger, error) {
	dir, err := helper.GetStorageDirOrCreate("log")
	if err != nil {
		return nil, err
	}
	return godailylog.New(godailylog.Options{
		Dir:         dir,
		Prefix:      prefix,
		CompressOld: strings.EqualFold(strings.TrimSpace(config.Log.CompressOld), "true"),
		Console:     console,
		Flags:       flags(),
		OnError: func(err error) {
			_, _ = os.Stderr.WriteString("日誌處理失敗：" + err.Error() + "\n")
		},
	})
}

// 正式版不要印出檔案行數
func flags() int {
	if helper.IsRelease() {
		return log.LstdFlags
	}
	return log.LstdFlags | log.Lshortfile
}

// GetLogDir 取得日誌目錄路徑
func GetLogDir() string {
	logMu.RLock()
	l := Log
	logMu.RUnlock()

	if l != nil {
		return l.Dir()
	}
	dir, _ := helper.GetStorageDirOrCreate("log")
	return dir
}

// Close 關閉日誌檔案
func Close() error {
	log.SetOutput(os.Stderr)
	logMu.Lock()
	defer logMu.Unlock()

	if Log != nil {
		err := Log.Close()
		Log = nil
		return err
	}
	return nil
}

type standardLogWriter struct{}

func (standardLogWriter) Write(data []byte) (int, error) {
	Error("[標準日誌] %s", strings.TrimSpace(string(data)))
	return len(data), nil
}
