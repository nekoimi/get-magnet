package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cfg.yaml")
	if err := os.WriteFile(p, []byte("db:\n  dsn: local\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONFIG_FILE", p)
	t.Setenv("JWT_SECRET", "test")
	t.Setenv("DB_DSN", "override")
	t.Setenv("CLOAK_PROFILE_ID", "sample")
	t.Setenv("COLLECT_CRON", "")
	t.Setenv("PORT", "")
	c, err := Load()
	if err != nil || c.Port != 8093 || c.DSN != "override" || c.Profile != "sample" || c.Cron != "" {
		t.Fatal("unexpected config", err)
	}
}
