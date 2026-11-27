package test

import (
	"os"
	"path/filepath"
	"testing"

	"gbase/src/config"
)

func TestConfigInitialize(t *testing.T) {
	previousDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("APP_NAME=檔案名稱\nPROJECT_BASE_PATH=./custom-projects\nLOG_COMPRESS_OLD=false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previousDir) })
	t.Setenv("APP_NAME", "程序名稱")

	if err := config.Initialize(); err != nil {
		t.Fatal(err)
	}
	if config.App.Name != "程序名稱" || config.App.Mode != "release" {
		t.Fatalf("應用設定載入錯誤：%+v", config.App)
	}
	if config.Project.BasePath != "./custom-projects" || config.Project.Json != "project.json" {
		t.Fatalf("專案設定載入錯誤：%+v", config.Project)
	}
	if config.Logger.CompressOld != "false" || config.Log.CompressOld != "false" {
		t.Fatalf("日誌設定載入錯誤：%+v", config.Logger)
	}
	if got := os.Getenv("APP_NAME"); got != "程序名稱" {
		t.Fatalf("程序環境遭修改：%q", got)
	}
}
