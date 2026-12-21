package config

import (
	"errors"
	"os"
	"strings"

	"github.com/nekoimi/get-magnet/internal/translation"
	"github.com/spf13/viper"
)

type Config struct {
	ImageDir                                         string
	LegacyTranslation                                translation.Config
	Port                                             int
	PageIntervalSeconds                              int
	DSN, Secret, Manager, Profile, Token, LegacyCron string
	AutoConfirmAge                                   bool
}

func Load() (Config, error) {
	v := viper.New()
	v.SetDefault("port", 8093)
	v.SetDefault("image_dir", "data/images")
	v.SetDefault("collect.page_interval_seconds", 10)
	v.SetDefault("translation.timeout_seconds", 60)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	if path := os.Getenv("CONFIG_FILE"); path != "" {
		v.SetConfigFile(path)
	} else {
		env := os.Getenv("APP_ENV")
		if env == "" {
			env = "dev"
		}
		v.SetConfigName(env)
		v.AddConfigPath("config")
	}
	if err := v.ReadInConfig(); err != nil {
		var missing viper.ConfigFileNotFoundError
		if !errors.As(err, &missing) {
			return Config{}, err
		}
	}
	c := Config{ImageDir: v.GetString("image_dir"),
		LegacyTranslation: translation.Config{
			Enabled: v.GetBool("translation.enabled"),
			BaseURL: v.GetString("translation.base_url"),
			APIKey:  v.GetString("translation.api_key"),
			Model:   v.GetString("translation.model"),
			Timeout: v.GetInt("translation.timeout_seconds"),
		},
		Port:                v.GetInt("port"),
		PageIntervalSeconds: v.GetInt("collect.page_interval_seconds"),
		DSN:                 v.GetString("db.dsn"),
		Secret:              v.GetString("jwt_secret"),
		Manager:             strings.TrimRight(v.GetString("cloak.manager_url"), "/"),
		Profile:             v.GetString("cloak.profile_id"),
		Token:               v.GetString("cloak.auth_token"),
		LegacyCron:          v.GetString("collect.cron"),
		AutoConfirmAge:      v.GetBool("collect.auto_confirm_age"),
	}
	if c.DSN == "" || c.Secret == "" {
		return c, errors.New("请配置 DB_DSN 和 JWT_SECRET")
	}
	if c.PageIntervalSeconds < 1 || c.PageIntervalSeconds > 3600 {
		return c, errors.New("COLLECT_PAGE_INTERVAL_SECONDS 应为 1 到 3600 秒")
	}
	return c, nil
}
