package config

type LogConfig struct {
	CompressOld string `env:"LOG_COMPRESS_OLD" envDefault:"false"`
}
