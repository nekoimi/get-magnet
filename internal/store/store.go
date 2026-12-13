package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/lib/pq"
)

//go:embed schema.sql
var schema string

type Store struct{ *sql.DB }

func (s Store) Init() error { _, err := s.Exec(schema); return err }

type Item struct {
	ID      int64     `json:"id"`
	Origin  string    `json:"origin"`
	Number  string    `json:"number"`
	Title   string    `json:"title"`
	Actors  string    `json:"actors"`
	URL     string    `json:"url"`
	Links   []string  `json:"links"`
	Created time.Time `json:"created"`
}

func Path(u *url.URL) string {
	q := u.Query()
	for key := range q {
		if strings.HasPrefix(strings.ToLower(key), "utm_") || key == "fbclid" {
			q.Del(key)
		}
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	return path
}

// Keep locale in navigation URLs, but never use it as a detail's identity.
func itemPath(origin string, u *url.URL) string {
	if origin == "JavDB" {
		q := u.Query()
		q.Del("locale")
		copyURL := *u
		copyURL.RawQuery = q.Encode()
		return Path(&copyURL)
	}
	return Path(u)
}

func UniqueLinks(raw []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range raw {
		v = strings.TrimSpace(v)
		u, err := url.Parse(v)
		if err != nil || u.Scheme != "magnet" || strings.ContainsAny(v, "\r\n") {
			continue
		}
		xt := strings.ToUpper(u.Query().Get("xt"))
		hash, ok := strings.CutPrefix(xt, "URN:BTIH:")
		if !ok {
			continue
		}
		if len(hash) == 32 {
			decoded, err := base32.StdEncoding.DecodeString(hash)
			if err != nil {
				continue
			}
			hash = hex.EncodeToString(decoded)
		}
		if len(hash) != 40 {
			continue
		}
		if _, err := hex.DecodeString(hash); err != nil {
			continue
		}
		hash = strings.ToUpper(hash)
		if !seen[hash] {
			seen[hash] = true
			out = append(out, v)
		}
	}
	return out
}

var ErrConflict = errors.New("编号与路径对应不同记录")
var ErrInvalid = errors.New("记录缺少有效字段或磁力链接")

// HasURL avoids loading known detail pages. Save still enforces both unique keys.
func (s Store) HasURL(ctx context.Context, origin, raw string) (bool, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return false, err
	}
	var found bool
	err = s.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM items WHERE origin=$1 AND path=$2 AND path <> '')", origin, itemPath(origin, u)).Scan(&found)
	return found, err
}

func (s Store) Save(ctx context.Context, it Item, runID int64) (bool, error) {
	u, err := url.Parse(it.URL)
	it.Number = strings.ToUpper(strings.TrimSpace(it.Number))
	it.Title = strings.TrimSpace(it.Title)
	it.Links = UniqueLinks(it.Links)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Path == "" || Path(u) == "" || it.Number == "" || it.Title == "" || it.Origin == "" || len(it.Links) == 0 {
		return false, ErrInvalid
	}
	if it.Created.IsZero() {
		it.Created = time.Now()
	}
	path := itemPath(it.Origin, u)
	res, err := s.ExecContext(ctx, `INSERT INTO items(origin,path,source_url,number,title,actors,links,created_at,run_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9::bigint,0)) ON CONFLICT DO NOTHING`, it.Origin, path, it.URL, it.Number, it.Title, it.Actors, pq.Array(it.Links), it.Created, runID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n > 0 {
		return n > 0, err
	}
	var count int
	err = s.QueryRowContext(ctx, "SELECT count(*) FROM items WHERE origin=$1 AND (path=$2 OR number=$3)", it.Origin, path, it.Number).Scan(&count)
	if count > 1 {
		return false, ErrConflict
	}
	return false, err
}

type Filter struct {
	Q     string  `json:"q"`
	From  string  `json:"from"`
	Until string  `json:"until"`
	Run   int64   `json:"run"`
	IDs   []int64 `json:"ids"`
}

func (f Filter) Where() (string, []any, error) {
	w := " WHERE true"
	var args []any
	add := func(clause string, arg any) { args = append(args, arg); w += " AND " + fmt.Sprintf(clause, len(args)) }
	if q := strings.TrimSpace(f.Q); q != "" {
		add("strpos(lower(number||' '||title||' '||actors),lower($%d))>0", q)
	}
	if f.From != "" && f.Until != "" && f.From > f.Until {
		return "", nil, errors.New("日期范围无效")
	}
	for i, v := range []string{f.From, f.Until} {
		if v == "" {
			continue
		}
		d, err := time.ParseInLocation("2006-01-02", v, time.FixedZone("CST", 8*3600))
		if err != nil {
			return "", nil, errors.New("日期格式无效")
		}
		if i == 0 {
			add("created_at >= $%d", d)
		} else {
			add("created_at < $%d", d.AddDate(0, 0, 1))
		}
	}
	if f.Run > 0 {
		add("run_id=$%d", f.Run)
	}
	if len(f.IDs) > 0 {
		add("id=ANY($%d)", pq.Array(f.IDs))
	}
	return w, args, nil
}

// A zero limit streams all matching rows to the export writer.
func (s Store) Items(ctx context.Context, f Filter, limit, offset int, visit func(Item) error) (int, error) {
	w, args, err := f.Where()
	if err != nil {
		return 0, err
	}
	var total int
	query := "SELECT id,origin,number,title,actors,source_url,links,created_at FROM items" + w + " ORDER BY created_at DESC,id DESC"
	if limit > 0 {
		if err = s.QueryRowContext(ctx, "SELECT count(*) FROM items"+w, args...).Scan(&total); err != nil {
			return 0, err
		}
		query += fmt.Sprintf(" LIMIT %d OFFSET %d", limit, offset)
	}
	rows, err := s.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var it Item
		if err = rows.Scan(&it.ID, &it.Origin, &it.Number, &it.Title, &it.Actors, &it.URL, pq.Array(&it.Links), &it.Created); err != nil {
			return 0, err
		}
		if err = visit(it); err != nil {
			return 0, err
		}
	}
	return total, rows.Err()
}
