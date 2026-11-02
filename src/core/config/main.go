package config

import "github.com/lilashih/configenv"

var App AppConfig
var Project ProjectConfig
var Logger LoggerConfig

type configs struct {
	*AppConfig
	*ProjectConfig
	*LoggerConfig
}

// Initialize 載入設定；設定檔搜尋位置由共用套件處理。
func Initialize() error {
	return configenv.Load(&configs{&App, &Project, &Logger})
}
