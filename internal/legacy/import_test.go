package legacy

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nekoimi/get-magnet/internal/db"
	"github.com/nekoimi/get-magnet/internal/db/table"
	"github.com/nekoimi/get-magnet/internal/pkg/util"
)

const linkA = "magnet:?xt=urn:btih:1111111111111111111111111111111111111111"
const linkB = "magnet:?xt=urn:btih:2222222222222222222222222222222222222222"

func TestPrepare(t *testing.T) {
	for _, tc := range []struct{ host, path, links, optimal, want string }{
		{"https://javdb.com", "/v/aa?locale=en", `["ed2k://abc","\u006dagnet:?xt=urn:btih:1111111111111111111111111111111111111111"]`, "", linkA},
		{"https://javdb.com", "/v/aa", "[]", linkB, linkB},
		{"https://javdb.com", "/v/aa", `["ed2k://abc"]`, "", ""},
		{"https://javdb.com", "/v/aa", `["ed2k://|file|example.mp4|123|11111111111111111111111111111111|/"]`, "", ""},
		{"https://javdb.com", "/v/aa", "broken", linkA, ""},
		{"https://example.org", "/v/aa", "[]", linkA, ""},
		{"https://javdb.com", "/actors/aa", "[]", linkA, ""},
	} {
		e := entry{Raw: "ＡＢＣ001", Title: "test", Created: time.Now(), Updated: time.Now()}
		reason := e.prepare(tc.host, tc.path, "甲, 乙,甲", tc.optimal, tc.links)
		if tc.want == "" {
			if reason == "" {
				t.Fatal("accepted invalid row", tc)
			}
		} else if reason != "" || e.Number != "ABC-001" || len(e.Links) != 1 || e.Links[0] != tc.want || len(e.Actors) != 2 || e.Path != "/v/aa" {
			t.Fatal(reason, e)
		}
	}
}

// Two disposable databases exercise the same-database guard and the CLI's
// transaction boundary. Requires a test role with CREATEDB, never a live DSN.
func TestDualDatabase(t *testing.T) {
	dsn := os.Getenv("LEGACY_TEST_DSN")
	if dsn == "" {
		t.Skip("LEGACY_TEST_DSN requires disposable PostgreSQL with CREATEDB")
	}
	open := func(dsn string) *sql.DB {
		d, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { d.Close() })
		return d
	}
	exec := func(d *sql.DB, q string, args ...any) {
		t.Helper()
		if _, err := d.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	base := open(dsn)
	makeDB := func(prefix string) string {
		name := fmt.Sprintf("test_%s_%d", prefix, time.Now().UnixNano())
		exec(base, "CREATE DATABASE "+name)
		t.Cleanup(func() { exec(base, "DROP DATABASE "+name) })
		return dsn + " dbname=" + name
	}
	dstDSN := makeDB("new")
	old, dst := open(makeDB("old")), open(dstDSN)
	exec(old, `CREATE TABLE admin(username text,password text,deleted_at timestamp);
 CREATE TABLE magnets(id int,number text,title text,origin text default 'JavDB',raw_url_host text default 'https://javdb.com',
 raw_url_path text,actress0 text,optimal_link text,links text,created_at timestamp default '2024-12-31 23:59:59',
 updated_at timestamp default '2025-01-02',status smallint default 7)`)
	hash, err := util.BcryptEncode(util.Sha256Encode("fixture-password"))
	if err != nil {
		t.Fatal(err)
	}
	exec(old, "INSERT INTO admin VALUES ('admin',$1,NULL),('deleted','invalid',now())", hash)
	exec(old, `INSERT INTO magnets(id,number,title,raw_url_path,actress0,optimal_link,links) VALUES
 (1,'ABC001','A','/v/a','甲', $1,'[]'),
 (2,'ABC_001','B','/v/a?locale=zh','乙',NULL,$3),
 (3,'abc-001','C','/v/b','丙',$1,'[]'),
 (4,'DEF-33','D','/v/b','丁',$2,'[]'),
 (5,'XXX','E','/v/c','','ed2k://abc','[]')`, linkA, linkB, `["`+linkB+`"]`)
	exec(old, `INSERT INTO magnets(id,origin) VALUES (6,'SeHuaTang'),(7,'FC2PPV');
 UPDATE magnets SET updated_at='2025-01-04' WHERE id=2`)
	ctx := t.Context()
	dir := t.TempDir()
	expectEmpty := func() {
		var n int
		if err := dst.QueryRow("SELECT count(*) FROM pg_tables WHERE schemaname='public'").Scan(&n); err != nil || n != 0 {
			t.Fatal(err, n)
		}
	}
	if err := Run(ctx, Import, old, old, dir); err == nil {
		t.Fatal("accepted old DB as target")
	}
	if err := Run(ctx, Check, old, dst, dir); err != nil {
		t.Fatal(err)
	}
	expectEmpty()
	if err := Run(ctx, Import, old, dst, filepath.Join(dir, "records.csv")); err == nil {
		t.Fatal("unwritable report must roll back")
	}
	expectEmpty()
	for _, mode := range []Mode{Import, Verify, Import} {
		if err := Run(ctx, mode, old, dst, dir); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "summary.json"))
		var s summary
		if err != nil || json.Unmarshal(data, &s) != nil || s.Verified != 1 || s.Rejected != 2 || s.Excluded != 2 || s.Sources != 2 || s.Links != 2 || s.Fallback != 1 {
			t.Fatal(err, string(data))
		}
		report, _ := os.ReadFile(filepath.Join(dir, "records.csv"))
		if strings.Count(string(report), "merged") != 2 || strings.Contains(string(report), "magnet:") {
			t.Fatal("mapping")
		}
	}
	var matches bool
	if err := dst.QueryRow(`SELECT created_at='2024-12-31 23:59:59+08' AND updated_at='2025-01-04 00:00:00+08'
 AND (SELECT count(*) FROM item_actors)=3 AND (SELECT count(*) FROM collection_runs)=0 FROM items`).Scan(&matches); err != nil || !matches {
		t.Fatal(err, matches)
	}
	engine, err := db.Open(dstDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	account := table.Admin{Username: "admin"}
	ok, err := engine.Get(&account)
	if err != nil || !ok || !util.Check(account.Password, util.Sha256Encode("fixture-password")) {
		t.Fatal("admin login incompatible", err)
	}
	exec(dst, "UPDATE item_links SET url='broken'")
	if err := Run(ctx, Verify, old, dst, dir); err == nil {
		t.Fatal("verification missed corruption")
	}
	if err := Run(ctx, Import, old, dst, dir); err == nil {
		t.Fatal("overwrote existing data")
	}
	if err := old.QueryRow("SELECT count(*)=7 AND bool_and(status=7) FROM magnets").Scan(&matches); err != nil || !matches {
		t.Fatal(err, matches)
	}
}
