package config

import (
	"errors"
	"os"
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	Port                                             int
	DSN, Secret, Manager, Profile, Token, LegacyCron string
	AutoConfirmAge                                   bool
}

func Load() (Config, error) {
	v := viper.New()
	v.SetDefault("port", 8093)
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
	c := Config{
		Port:           v.GetInt("port"),
		DSN:            v.GetString("db.dsn"),
		Secret:         v.GetString("jwt_secret"),
		Manager:        strings.TrimRight(v.GetString("cloak.manager_url"), "/"),
		Profile:        v.GetString("cloak.profile_id"),
		Token:          v.GetString("cloak.auth_token"),
		LegacyCron:     v.GetString("collect.cron"),
		AutoConfirmAge: v.GetBool("collect.auto_confirm_age"),
	}
	if c.DSN == "" || c.Secret == "" {
		return c, errors.New("请配置 DB_DSN 和 JWT_SECRET")
	}
	return c, nil
}
