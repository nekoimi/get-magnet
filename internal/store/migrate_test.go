package store

import (
	"cmp"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nekoimi/get-magnet/internal/model"
)

func isolatedDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := cmp.Or(os.Getenv("GET_MAGNET_TEST_DSN"), os.Getenv("SCRAPIO_TEST_DSN"))
	if dsn == "" {
		t.Skip("requires GET_MAGNET_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("upgrade_%d", time.Now().UnixNano())
	must := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	must("CREATE SCHEMA " + schema)
	t.Cleanup(func() { db.Exec("DROP SCHEMA " + schema + " CASCADE") })
	must("SET search_path TO " + schema)
	return db
}
func TestLTXUpgradePreservesCustomSettings(t *testing.T) {
	db := isolatedDB(t)
	_, err := db.Exec(`CREATE TABLE categories (id bigserial PRIMARY KEY, name text UNIQUE, code text UNIQUE, color text, sort_order int, description text);
 CREATE TABLE collection_tasks (name text, source text, entry_url text, category_mode text, max_pages int);
 CREATE TABLE item_links ();
 CREATE TABLE item_sources ();
 CREATE TABLE collection_runs ();
 INSERT INTO categories(name) VALUES('LTX'),('LTX（自动）');
 INSERT INTO collection_tasks VALUES('自定义','javdb','https://javdb.com/censored?locale=zh&vft=7&vst=2','fixed',12);`)
	if err != nil {
		t.Fatal(err)
	}
	upgrade, err := migrations.ReadFile("migrations/022_ltx.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(upgrade)); err != nil {
		t.Fatal(err)
	}
	var ok bool
	err = db.QueryRow(`SELECT (SELECT count(*) FROM categories WHERE code IS NULL)=2
 AND EXISTS(SELECT FROM categories WHERE code='ltx' AND name='LTX（自动 2）')
 AND count(*)=1 AND bool_and(max_pages=12 AND category_mode='fixed') FROM collection_tasks`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
}

func TestUpgrade(t *testing.T) {
	db := isolatedDB(t)
	must := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	initial, err := migrations.ReadFile("migrations/001_initial.sql")
	if err != nil {
		t.Fatal(err)
	}
	must(string(initial))
	must(`INSERT INTO collection_runs(entry,trigger_type,status)
 VALUES('https://sample.test/list','schedule','completed'),('https://sample.test/other','manual','completed');
 INSERT INTO items(origin,path,source_url,number,title,actors,links,run_id)
 SELECT 'Sample','/'||i,'https://sample.test/'||i,i::text,'test',CASE WHEN i=1 THEN ' 甲,乙, 甲 , ' ELSE '甲' END,ARRAY['test'],CASE WHEN i<=2 THEN i END
 FROM generate_series(1,3) i`)
	s := Store{DB: db}
	seed := model.Task{Name: "默认列表", Source: "sample", URL: "https://sample.test/list", Pages: 3, Cron: "invalid"}
	if s.Init(seed) == nil {
		t.Fatal("invalid schedule should roll back the whole upgrade")
	}
	seed.Cron = "0 3 * * *"
	if err = s.Init(seed); err != nil {
		t.Fatal(err)
	}
	seed.Cron = ""
	if err = s.Init(seed); err != nil {
		t.Fatal(err)
	}
	tasks, err := s.Tasks(t.Context())
	if err != nil || len(tasks) != 2 || !tasks[1].Enabled || tasks[1].Cron != "0 3 * * *" ||
		tasks[0].Enabled || tasks[0].CategoryMode != "auto" || tasks[0].URL != "https://javdb.com/censored?vft=7" {
		t.Fatal(tasks, err)
	}
	actors, count, e := s.Actors(t.Context(), ActorFilter{Limit: 10, Sort: "count"})
	if e != nil || count != 2 || actors[0].Count != 3 || actors[0].Name != "甲" {
		t.Fatal(actors, count, e)
	}
	names := []string{}
	_, err = s.Items(t.Context(), Filter{}, 0, 0, func(i model.Item) error {
		if (i.Number == "1") != (i.TaskID == tasks[1].ID) {
			return fmt.Errorf("wrong task for %s", i.Number)
		}
		if i.Number == "1" && i.ActorNames() != "甲, 乙" {
			t.Fatal(i.Actors)
		}
		names = append(names, i.CategoryName)
		return nil
	})
	if err != nil || strings.Join(names, ",") != "未分类,未分类,中文字幕" {
		t.Fatal(names, err)
	}

	ctx := t.Context()
	a := actors[0]
	a.Name = "自定义"
	a.Aliases = []string{"Alias"}
	if _, e = s.SaveActor(ctx, a); e != nil {
		t.Fatal(e)
	}
	backfill := func(id int64, external string) model.Item {
		return model.Item{ID: id, Origin: "Sample", SourceKey: "sample", Number: fmt.Sprint(id), ActorRefs: []model.ActorRef{{Name: "甲", URL: "https://sample.test/actors/" + external, ExternalID: external}}}
	}
	if _, e = s.BackfillCast(ctx, backfill(1, "a")); e != ErrActorMismatch {
		t.Fatal("lost cast", e)
	}
	if ok, e := s.BackfillCast(ctx, backfill(2, "a")); !ok || e != nil {
		t.Fatal(e)
	}
	if ok, e := s.BackfillCast(ctx, backfill(3, "b")); !ok || e != nil {
		t.Fatal(e)
	}
	d, e := s.Actor(ctx, a.ID)
	if e != nil || d.Name != "自定义" || d.Count != 2 || len(d.Sources) != 1 || d.Sources[0].ExternalID != "a" {
		t.Fatal(d, e)
	}
	if e = s.SetActors(ctx, 1, []int64{a.ID, 9999}); e != sql.ErrNoRows {
		t.Fatal("invalid actor", e)
	}
	if e = s.SetActors(ctx, 1, []int64{actors[1].ID, a.ID}); e != nil {
		t.Fatal(e)
	}
	if ok, e := s.BackfillCast(ctx, backfill(1, "c")); e != nil || ok {
		t.Fatal("manual correction overwritten", e)
	}
	items, e := s.Items(ctx, Filter{Q: "alIAS", ActorID: a.ID}, 10, 0, func(i model.Item) error {
		if i.ID == 1 && i.ActorNames() != "乙, 自定义" {
			t.Fatal(i)
		}
		return nil
	})
	if e != nil || items != 2 {
		t.Fatal(items, e)
	}
	if e = s.DeleteActor(ctx, a.ID); e != ErrActorInUse {
		t.Fatal(e)
	}

	// A different source can use the very same actor id and name.
	other := model.Item{Origin: "Other", SourceKey: "other", Number: "X", CategoryID: 1, Title: "sample", URL: "https://other.test/v/x",
		Links:     []string{"magnet:?xt=urn:btih:1111111111111111111111111111111111111111"},
		ActorRefs: []model.ActorRef{{Name: "甲", ExternalID: "a", URL: "https://other.test/actors/a"}}}
	if added, e := s.Save(ctx, other, 0); !added || e != nil {
		t.Fatal(added, e)
	}
	others, n, e := s.Actors(ctx, ActorFilter{Source: "other", Limit: 5})
	if e != nil || n != 1 || others[0].ID == a.ID {
		t.Fatal(others, n, e)
	}
	// A bad actor identity must roll back the item insert too.
	other.URL = "https://other.test/v/y"
	other.Number = "Y"
	other.ActorRefs[0].URL = ""
	if added, e := s.Save(ctx, other, 0); added || e != model.ErrInvalid {
		t.Fatal(added, e)
	}
	if found, e := s.HasPath(ctx, "Other", "/v/y"); e != nil || found {
		t.Fatal("item persisted after cast failure", e)
	}
	// Prior evidence on this particular credit must survive later conflicts.
	must("UPDATE items SET actors_pending=true WHERE id=2")
	if _, e = s.BackfillCast(ctx, backfill(2, "conflicting")); e != ErrActorMismatch {
		t.Fatal("replaced confirmed credit", e)
	}
	if e = s.SetActors(ctx, 1, []int64{}); e != nil {
		t.Fatal(e)
	}
	if e = s.DeleteActor(ctx, actors[1].ID); e != nil {
		t.Fatal(e)
	}
}
