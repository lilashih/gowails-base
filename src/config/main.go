package config

import "github.com/lilashih/configenv"

var App AppConfig
var Project ProjectConfig
var Log LogConfig

// Logger 相容既有別名
var Logger = &Log

type configs struct {
	*AppConfig
	*ProjectConfig
	*LogConfig
}

func Initialize() error {
	return configenv.Load(&configs{&App, &Project, &Log})
}
