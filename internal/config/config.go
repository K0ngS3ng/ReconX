package config

import (
	"github.com/spf13/viper"
)

// Config holds runtime configuration values used by the services.
type Config struct {
	RedisAddr  string `mapstructure:"redis_addr"`
	DOAPIToken string `mapstructure:"do_api_token"`
}

// Load reads a YAML config file and unmarshals into Config.
func Load(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")
	if err := v.ReadInConfig(); err != nil {
		return nil, err
	}
	var c Config
	if err := v.Unmarshal(&c); err != nil {
		return nil, err
	}
	return &c, nil
}
