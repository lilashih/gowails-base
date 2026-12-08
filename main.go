package main

import (
	"embed"
	"fmt"
	"log"
	"log/slog"
	"os"
	"time"

	backendapp "gbase/src/app"
	"gbase/src/cmd/webview"
	"gbase/src/config"
	"gbase/src/logger"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	backendapp.RegisterEvents()
}

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run() error {
	if err := config.Initialize(); err != nil {
		return fmt.Errorf("config 載入失敗：%w", err)
	}
	if err := logger.Initialize(); err != nil {
		return fmt.Errorf("初始化 log 失敗：%w", err)
	}
	defer func() {
		_ = logger.Close()
	}()
	logger.Log.Print("系統已啟動")
	if err := webview.Preflight(); err != nil {
		logger.Error("啟動預檢失敗：%v", err)
		return err
	}

	backend := backendapp.New()

	app := application.New(application.Options{
		Name:        config.App.Name,
		Description: "",
		Services:    backend.Services(),
		Logger:      logger.NewSlogLogger(slog.LevelInfo),
		LogLevel:    slog.LevelInfo,
		WarningHandler: func(message string) {
			logger.Warn("[WAILS:WARN] %s", message)
		},
		ErrorHandler: func(err error) {
			logger.Error("[WAILS:ERROR] %v", err)
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	backend.ConnectWails(app)

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  fmt.Sprintf("%s - %s", config.App.Name, config.App.Version),
		Width:  1400,
		Height: 660,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(6, 7, 15),
		URL:              "/",
	})

	go func() {
		for {
			now := time.Now().Format(time.RFC1123)
			app.Event.Emit("time", now)
			time.Sleep(time.Second)
		}
	}()

	if err := app.Run(); err != nil {
		logger.Error("Wails 啟動失敗：%v", err)
		return err
	}
	return nil
}
