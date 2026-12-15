package legacy

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"slices"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/source/javdb"
	"github.com/nekoimi/get-magnet/internal/store"
)

//go:embed import.sql
var importSQL string

type Mode string

const (
	Check  Mode = "check"
	Import Mode = "import"
	Verify Mode = "verify"
)

// Run never opens the application engine: opening it can seed an administrator
// before the old and new databases have been distinguished.
func Run(ctx context.Context, mode Mode, src, dst *sql.DB, dir string) error {
	if mode != Check && mode != Import && mode != Verify {
		return errors.New("无效的迁移操作")
	}
	p, err := snapshot(ctx, src)
	if err != nil {
		return fmt.Errorf("读取旧库失败: %w", err)
	}
	p.Mode = mode
	p.Admins = len(p.admins)
	fmt.Printf("旧库 %d 条，JavDB %d，排除 %d，预计影片 %d，来源 %d，有效磁力 %d，待核对 %d\n", p.Total, p.Selected, p.Excluded, p.Items, p.Sources, p.Links, p.Rejected)
	if err = p.validate(); err == nil {
		err = p.target(ctx, dst, dir)
	}
	if err != nil {
		p.Status = "failed"
		return errors.Join(err, p.report(dir))
	}
	if p.Rejected > 0 {
		fmt.Printf("请核对 %d 条异常记录，详见 %s/rejected.csv\n", p.Rejected, dir)
	}
	return nil
}

func (p *plan) target(ctx context.Context, db *sql.DB, dir string) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: p.Mode != Import, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var legacy, initialized, admins, locked bool
	// A different search_path or username must not allow the old DB as target.
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM pg_class WHERE relname IN ('magnets','migrates') AND relkind IN ('r','p','v','f')),
 to_regclass('items') IS NOT NULL,to_regclass('admin') IS NOT NULL,pg_try_advisory_xact_lock(72840501)`).Scan(&legacy, &initialized, &admins, &locked)
	if err != nil {
		return err
	}
	if legacy {
		return errors.New("目标库中存在旧表，请将 DB_DSN 指向独立的新库")
	}
	if !locked {
		return errors.New("目标库正在运行服务或迁移，请先停止")
	}
	if admins {
		existing, e := readAdmins(ctx, tx)
		if e != nil {
			return e
		}
		if len(existing) > 0 && !slices.Equal(existing, p.admins) {
			return errors.New("目标库管理员与旧库不一致，拒绝覆盖")
		}
		admins = len(existing) > 0
	}
	populated := false
	if initialized {
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM items) OR EXISTS(SELECT FROM actors)").Scan(&populated); err != nil {
			return err
		}
	}
	// A complete replay is a read-only comparison. Never mix historical data
	// with a live catalog or replace manual changes.
	if populated || p.Mode == Verify {
		if !initialized || !admins {
			return errors.New("目标资料库或管理员尚未导入")
		}
		if err = p.verify(ctx, tx); err != nil {
			return err
		}
		p.Status = "verified"
		return p.report(dir)
	}
	if p.Mode == Check {
		p.Status = "checked"
		return p.report(dir)
	}
	if !admins {
		if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS admin (
 id bigserial PRIMARY KEY,created_at timestamp,updated_at timestamp,deleted_at timestamp,
 username varchar(255),password varchar(255))`); err != nil {
			return err
		}
		for _, a := range p.admins {
			if _, err = tx.ExecContext(ctx, `INSERT INTO admin(username,password,created_at,updated_at) VALUES($1,$2,now(),now())`, a.Name, a.Hash); err != nil {
				return err
			}
		}
	}
	seed := model.Task{Name: "JavDB · 有码磁力", Source: "javdb", URL: javdb.Default, Pages: 3}
	if err = store.InitTx(tx, seed); err != nil {
		return err
	}
	if err = p.insert(ctx, tx); err != nil {
		return err
	}
	if err = p.verify(ctx, tx); err != nil {
		return err
	}
	p.Status = "pending"
	if err = p.report(dir); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	p.Status = "imported"
	return p.writeSummary(dir)
}

func (p *plan) insert(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `CREATE TEMP TABLE legacy_stage(
 old_id bigint,num text,raw_number text,title text,path text,url text,created timestamptz,updated timestamptz,
 names text[],film_cast text[],hashes text[],links text[],first_source boolean) ON COMMIT DROP`)
	if err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, pq.CopyIn("legacy_stage", "old_id", "num", "raw_number", "title", "path", "url", "created", "updated", "names", "film_cast", "hashes", "links", "first_source"))
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, e := range p.sources {
		f := p.films[e.Number]
		var hashes []string
		for _, link := range e.Links {
			hashes = append(hashes, model.LinkHash(link))
		}
		if _, err = stmt.ExecContext(ctx, e.ID, e.Number, e.Raw, e.Title, e.Path, e.URL, e.Created, f.Updated,
			pq.Array(e.Actors), pq.Array(f.Actors), pq.Array(hashes), pq.Array(e.Links), f.ID == e.ID); err != nil {
			return err
		}
	}
	if _, err = stmt.ExecContext(ctx); err != nil {
		return err
	}
	if err = stmt.Close(); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, importSQL)
	return err
}
