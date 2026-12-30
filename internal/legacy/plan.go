// Package legacy migrates a read-only snapshot of the original JavDB library.
package legacy

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/source/javdb"
	"golang.org/x/crypto/bcrypt"
)

type admin struct{ Name, Hash string }
type entry struct {
	ID                            int64
	itemID, sourceID              int64
	Number, Raw, Title, URL, Path string
	Created, Updated              time.Time
	Actors, Links                 []string
}
type record struct {
	id     int64
	source *entry
	reason string
}
type plan struct {
	summary
	admins  []admin
	records []record
	sources map[string]*entry
	films   map[string]*entry
}

const readMagnets = `
 SELECT id,coalesce(number,''),coalesce(title,''),coalesce(actress0,''),
 coalesce(raw_url_host,''),coalesce(raw_url_path,''),coalesce(optimal_link,''),coalesce(links::text,''),
 CASE WHEN pg_typeof(created_at)='timestamp'::regtype THEN created_at::timestamp AT TIME ZONE 'Asia/Shanghai' ELSE created_at::timestamptz END,
 CASE WHEN pg_typeof(updated_at)='timestamp'::regtype THEN updated_at::timestamp AT TIME ZONE 'Asia/Shanghai' ELSE updated_at::timestamptz END
 FROM magnets WHERE lower(btrim(origin))='javdb' ORDER BY created_at,id`

func snapshot(ctx context.Context, db *sql.DB) (*plan, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	p := &plan{sources: map[string]*entry{}, films: map[string]*entry{}}
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM magnets").Scan(&p.Total); err != nil {
		return nil, err
	}
	p.admins, err = readAdmins(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, readMagnets)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e entry
		var names, host, path, optimal, links string
		if err = rows.Scan(&e.ID, &e.Raw, &e.Title, &names, &host, &path, &optimal, &links, &e.Created, &e.Updated); err != nil {
			return nil, err
		}
		reason := e.prepare(host, path, names, optimal, links)
		if reason == "" {
			if len(e.Links) == 0 || e.Links[0] != strings.TrimSpace(optimal) {
				p.Fallback++
			}
			if len(e.Actors) == 0 {
				p.NoActors++
			}
		}
		p.add(&e, reason)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	p.Selected = len(p.records)
	p.Excluded = p.Total - p.Selected
	p.Items = len(p.films)
	p.Sources = len(p.sources)
	for _, e := range p.films {
		p.Links += len(e.Links)
	}
	return p, nil
}

func readAdmins(ctx context.Context, tx *sql.Tx) ([]admin, error) {
	rows, err := tx.QueryContext(ctx, `SELECT username,password FROM admin
 WHERE deleted_at IS NULL OR deleted_at=timestamp '0001-01-01' ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []admin
	for rows.Next() {
		var a admin
		if err = rows.Scan(&a.Name, &a.Hash); err != nil {
			return nil, err
		}
		if _, err = bcrypt.Cost([]byte(a.Hash)); err != nil || strings.TrimSpace(a.Name) == "" || (len(out) > 0 && out[len(out)-1].Name == a.Name) {
			return nil, errors.New("管理员账号无效或重复")
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (e *entry) prepare(host, path, names, optimal, links string) string {
	e.Number = model.NormalizeNumber(e.Raw)
	e.Title = strings.TrimSpace(e.Title)
	if e.Number == "" {
		return "缺少编号"
	}
	if e.Title == "" {
		return "缺少标题"
	}
	if e.Created.IsZero() || e.Updated.IsZero() {
		return "时间无效"
	}
	src := javdb.Source{}
	host = strings.TrimRight(strings.TrimSpace(host), "/")
	path = strings.TrimSpace(path)
	if host != "https://javdb.com" || !strings.HasPrefix(path, "/v/") {
		return "详情地址无效"
	}
	detail, err := src.Validate(host + path)
	if err != nil || detail.Kind != "detail" {
		return "详情地址无效"
	}
	e.URL = detail.URL
	e.Path, err = src.Identity(e.URL)
	if err != nil {
		return "来源路径无效"
	}
	var candidates []string
	if strings.TrimSpace(links) != "" && json.Unmarshal([]byte(links), &candidates) != nil {
		return "links 不是 JSON 字符串数组"
	}
	// The offline importer only accepts the original BTIH format.
	linksToImport := slices.DeleteFunc(append([]string{optimal}, candidates...), func(link string) bool {
		return !strings.HasPrefix(strings.ToLower(strings.TrimSpace(link)), "magnet:")
	})
	e.Links = model.UniqueLinks(linksToImport)
	if len(e.Links) == 0 {
		return "没有有效磁力"
	}
	e.Actors = []string{}
	for _, name := range strings.Split(names, ",") {
		name = strings.TrimSpace(name)
		if len([]rune(name)) > 120 {
			return "演员姓名过长"
		}
		if name != "" && !slices.Contains(e.Actors, name) {
			e.Actors = append(e.Actors, name)
		}
	}
	return ""
}

// Rows arrive in collection order. Retain the first title and preferred
// link, every distinct source and hash, and the latest historical edit.
func (p *plan) add(e *entry, reason string) {
	src := p.sources[e.Path]
	if reason == "" && src != nil && src.Number != e.Number {
		reason = "同一来源路径对应不同编号"
	}
	if reason != "" {
		p.Rejected++
		p.records = append(p.records, record{id: e.ID, reason: reason})
		return
	}
	if src == nil {
		src = e
		p.sources[e.Path] = src
	} else {
		for _, name := range e.Actors {
			if !slices.Contains(src.Actors, name) {
				src.Actors = append(src.Actors, name)
			}
		}
	}
	film := p.films[e.Number]
	if film == nil {
		// Keep the per-source observations separate from the combined film.
		first := *e
		first.Links = nil
		first.Actors = []string{}
		film = &first
		p.films[e.Number] = film
	}
	if e.Updated.After(film.Updated) {
		film.Updated = e.Updated
	}
	// Assign a hash to its first observation even if that path recurs
	// after another source has already supplied a different tracker URL.
	before := len(film.Links)
	film.Links = model.UniqueLinks(append(film.Links, e.Links...))
	if src == e {
		src.Links = nil
	}
	src.Links = append(src.Links, film.Links[before:]...)
	for _, name := range e.Actors {
		if !slices.Contains(film.Actors, name) {
			film.Actors = append(film.Actors, name)
		}
	}
	p.records = append(p.records, record{id: e.ID, source: src})
}

func (p *plan) validate() error {
	if len(p.admins) == 0 {
		return errors.New("旧库没有有效管理员")
	}
	if p.Items == 0 {
		return fmt.Errorf("没有可迁移的 JavDB 资料，待核对 %d 条", p.Rejected)
	}
	return nil
}
