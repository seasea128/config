package config

import (
	"encoding/json"
	"sync/atomic"

	"github.com/fsnotify/fsnotify"
	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/viper"
)

// Common config
type BaseConfig struct {
	ServerPort       int    `json:"ServerPort"`
	Production       bool   `json:"Production"`
	DBType           DBType `json:"DBType"`
	ConnectionString string `json:"ConnectionString"`
}

var BaseConfigDefault = map[string]any{
	"ServerPort":       8080,
	"Production":       false,
	"DBType":           SQLite,
	"ConnectionString": "test.db",
}

func (b BaseConfig) IsProduction() bool {
	return b.Production
}

type DBType string

const (
	SQLite DBType = "sqlite"
	MSSQL  DBType = "mssql"
)

type Config interface {
	IsProduction() bool
}

type logger interface {
	Info(i ...any)
	Infof(string, ...any)
	Fatalf(string, ...any)
	Errorf(string, ...any)
}

func Configure[T Config](log logger, defaults map[string]any, configFileName string) (*atomic.Pointer[T], error) {
	viper.SetConfigName(configFileName)
	viper.SetConfigType("json")
	viper.AddConfigPath(".")
	for key, def := range BaseConfigDefault {
		viper.SetDefault(key, def)
	}
	for key, def := range defaults {
		viper.SetDefault(key, def)
	}

	var config T
	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			log.Infof("%s.json not found, creating default config file", configFileName)
			err := viper.SafeWriteConfig()
			if err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	if err := viper.Unmarshal(&config, func(config *mapstructure.DecoderConfig) {
		config.Squash = true
	}); err != nil {
		return nil, err
	}

	var atomicCfg atomic.Pointer[T]
	if !config.IsProduction() {
		log.Infof("Development mode: Reloading configuration enabled")
		viper.WatchConfig()
		viper.OnConfigChange(func(event fsnotify.Event) {
			var newConfig T
			log.Infof("Event: %s", event)
			if err := viper.Unmarshal(&newConfig, func(config *mapstructure.DecoderConfig) {
				config.Squash = true
			}); err != nil {
				log.Errorf("Config reload error: %s", err.Error())
				return
			}

			atomicCfg.Store(&newConfig)
			json, err := json.Marshal(atomicCfg.Load())
			if err != nil {
				log.Fatalf("Config marshal error: %s", err.Error())
				return
			}

			log.Infof("New config loaded: %s", json)
		})
	}

	json, err := json.Marshal(&config)
	if err != nil {
		log.Fatalf("Config marshal error: %s", err.Error())
		return nil, err
	}
	log.Infof("Configuration: %s", string(json))

	atomicCfg.Store(&config)

	return &atomicCfg, nil
}
