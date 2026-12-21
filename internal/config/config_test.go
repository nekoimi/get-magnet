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
	t.Setenv("COLLECT_AUTO_CONFIRM_AGE", "")
	t.Setenv("COLLECT_PAGE_INTERVAL_SECONDS", "")
	t.Setenv("PORT", "")
	c, err := Load()
	if err != nil || c.Port != 8093 || c.DSN != "override" || c.Profile != "sample" || c.LegacyCron != "" || c.AutoConfirmAge || c.PageIntervalSeconds != 10 {
		t.Fatal("unexpected config", err)
	}
	t.Setenv("COLLECT_AUTO_CONFIRM_AGE", "true")
	c, err = Load()
	if err != nil || !c.AutoConfirmAge {
		t.Fatal("missing age confirmation setting", err)
	}
}

func TestPageIntervalConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cfg.yaml")
	if err := os.WriteFile(path, []byte("collect:\n  page_interval_seconds: 20\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONFIG_FILE", path)
	t.Setenv("DB_DSN", "test")
	t.Setenv("JWT_SECRET", "test")
	t.Setenv("COLLECT_PAGE_INTERVAL_SECONDS", "")
	c, err := Load()
	if err != nil || c.PageIntervalSeconds != 20 {
		t.Fatal("missing YAML page interval", c.PageIntervalSeconds, err)
	}
	t.Setenv("COLLECT_PAGE_INTERVAL_SECONDS", "30")
	c, err = Load()
	if err != nil || c.PageIntervalSeconds != 30 {
		t.Fatal("missing environment override", c.PageIntervalSeconds, err)
	}
	for _, invalid := range []string{"0", "-1", "3601", "invalid"} {
		t.Setenv("COLLECT_PAGE_INTERVAL_SECONDS", invalid)
		if _, err := Load(); err == nil {
			t.Fatalf("invalid interval accepted: %s", invalid)
		}
	}
}
func TestLegacyTranslationConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cfg.yaml")
	if e := os.WriteFile(path, []byte("translation:\n  model: test-model\n  timeout_seconds: 45\n"), 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("CONFIG_FILE", path)
	t.Setenv("DB_DSN", "test")
	t.Setenv("JWT_SECRET", "test")
	t.Setenv("TRANSLATION_ENABLED", "true")
	t.Setenv("TRANSLATION_BASE_URL", "https://example.test/v1")
	t.Setenv("TRANSLATION_MODEL", "")
	t.Setenv("TRANSLATION_TIMEOUT_SECONDS", "")
	t.Setenv("TRANSLATION_API_KEY", "sample-key")
	c, e := Load()
	if e != nil || !c.LegacyTranslation.Enabled || c.LegacyTranslation.BaseURL != "https://example.test/v1" || c.LegacyTranslation.Model != "test-model" || c.LegacyTranslation.Timeout != 45 || c.LegacyTranslation.APIKey != "sample-key" {
		t.Fatal("translation settings missing", e)
	}
}
