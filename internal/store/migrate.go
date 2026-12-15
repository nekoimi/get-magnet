package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"strings"

	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/robfig/cron/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Upgrade existing installations and seed the original schedule exactly once.
func (s Store) Init(seed model.Task) error {
	tx, err := s.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = InitTx(tx, seed); err != nil {
		return err
	}
	return tx.Commit()
}

// InitTx allows the offline importer to roll back schema and data together.
func InitTx(tx *sql.Tx, seed model.Task) error {
	var err error
	if _, err = tx.Exec(`SELECT pg_advisory_xact_lock(72840502);
 CREATE TABLE IF NOT EXISTS schema_migrations(version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, f := range files {
		var applied bool
		if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)", f.Name()).Scan(&applied); err != nil {
			return err
		}
		if applied {
			continue
		}
		b, err := migrations.ReadFile("migrations/" + f.Name())
		if err != nil {
			return err
		}
		if f.Name() == "005_catalog.sql" {
			if err = prepareCatalog(tx, false); err != nil {
				return fmt.Errorf("编号预检失败: %w", err)
			}
		}
		if _, err = tx.Exec(string(b)); err != nil {
			return fmt.Errorf("%s: %w", f.Name(), err)
		}
		if f.Name() == "006_identity.sql" {
			if err = refreshMatches(context.Background(), tx, false); err != nil {
				return err
			}
		}
		if f.Name() == "002_tasks.sql" {
			if err = seedTask(tx, seed); err != nil {
				return err
			}
		}
		if _, err = tx.Exec("INSERT INTO schema_migrations(version) VALUES ($1)", f.Name()); err != nil {
			return err
		}
	}
	return nil
}

func seedTask(tx *sql.Tx, t model.Task) error {
	t.Cron = strings.TrimSpace(t.Cron)
	if t.Cron != "" {
		if _, err := cron.ParseStandard(t.Cron); err != nil {
			return fmt.Errorf("原采集周期无效: %w", err)
		}
	}
	var id int64
	err := tx.QueryRow(`INSERT INTO collection_tasks(name,source,entry_url,category_id,max_pages,cron,schedule_enabled)
 SELECT $1,$2,$3,id,$4,$5,$6 FROM categories WHERE name='中文字幕' RETURNING id`,
		t.Name, t.Source, t.URL, t.Pages, t.Cron, t.Cron != "").Scan(&id)
	if err != nil {
		return err
	}
	// Only attribute exact matches. Old ad hoc runs did not store their page limit.
	_, err = tx.Exec(`UPDATE collection_runs r SET source=$1,task_id=CASE WHEN entry=$2 THEN $3::bigint END,
 task_name=CASE WHEN entry=$2 THEN $4 ELSE '历史采集' END,
 category_id=c.id,category_name=c.name FROM categories c
 WHERE c.name=CASE WHEN entry=$2 THEN '中文字幕' ELSE '未分类' END`, t.Source, t.URL, id, t.Name)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE items i SET category_id=r.category_id,task_id=r.task_id FROM collection_runs r WHERE i.run_id=r.id;
 UPDATE items SET category_id=(SELECT id FROM categories WHERE is_system) WHERE category_id IS NULL;
 ALTER TABLE items ALTER COLUMN category_id SET NOT NULL`)
	return err
}
