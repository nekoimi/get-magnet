package store

import (
	"context"

	"github.com/nekoimi/get-magnet/internal/translation"
)

func (s Store) LoadTranslation(ctx context.Context) (translation.Config, []byte, error) {
	var c translation.Config
	var sealed []byte
	err := s.QueryRowContext(ctx, `SELECT enabled,base_url,model,timeout_seconds,encrypted_key,revision
 FROM translation_settings WHERE singleton`).Scan(&c.Enabled, &c.BaseURL, &c.Model, &c.Timeout, &sealed, &c.Revision)
	return c, sealed, err
}

func (s Store) SaveTranslation(ctx context.Context, c translation.Config, sealed []byte) error {
	_, err := s.ExecContext(ctx, `INSERT INTO translation_settings(enabled,base_url,model,timeout_seconds,encrypted_key,revision)
 VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(singleton) DO UPDATE SET
 enabled=excluded.enabled,base_url=excluded.base_url,model=excluded.model,timeout_seconds=excluded.timeout_seconds,
 encrypted_key=excluded.encrypted_key,revision=excluded.revision`, c.Enabled, c.BaseURL, c.Model, c.Timeout, sealed, c.Revision)
	return err
}
