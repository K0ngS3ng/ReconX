package config
package config

import (
    "github.com/spf13/viper"
)

type Config struct {
    RedisAddr string `mapstructure:"redis_addr"`
    DOAPIToken string `mapstructure:"do_api_token"`
}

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
