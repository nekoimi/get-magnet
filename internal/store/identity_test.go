package store

import (
	"fmt"
	"testing"

	"github.com/nekoimi/get-magnet/internal/model"
)

const hashA = "magnet:?xt=urn:btih:1111111111111111111111111111111111111111"
const hashB = "magnet:?xt=urn:btih:2222222222222222222222222222222222222222"

func TestCatalogUpgrade(t *testing.T) {
	s := Store{isolatedDB(t)}
	initial, e := migrations.ReadFile("migrations/001_initial.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Exec(string(initial)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Exec(`INSERT INTO items(origin,path,source_url,number,title,actors,links,created_at) VALUES
 ('First','/a','https://a.test/a','ABC-001','first','Alice',ARRAY[$1::text],'2024-01-01'),
 ('Second','/a','https://b.test/a','ａｂｃ００１','second','Bob',ARRAY[$1::text,$2::text],'2025-01-01')`, hashA, hashB); e != nil {
		t.Fatal(e)
	}
	if e = s.CheckNumbers(); e != nil {
		t.Fatal(e)
	}
	var original int
	if e = s.QueryRow("SELECT count(*) FROM items").Scan(&original); e != nil || original != 2 {
		t.Fatal(original, e)
	}
	seed := model.Task{Name: "seed", Source: "first", URL: "https://a.test/list", Pages: 1}
	if e = s.Init(seed); e != nil {
		t.Fatal(e)
	}
	if e = s.Init(seed); e != nil {
		t.Fatal(e)
	}
	n, e := s.Items(t.Context(), Filter{Source: "Second", Q: "abc_001"}, 10, 0, func(i model.Item) error {
		if i.ID != 1 || len(i.Links) != 2 || len(i.Sources) != 2 || len(i.Actors) != 2 || i.Title != "first" || i.Links[0] != hashA || i.Links[1] != hashB {
			t.Fatal(i)
		}
		return nil
	})
	if e != nil || n != 1 {
		t.Fatal(n, e)
	}
}

func TestIdentity(t *testing.T) {
	s := Store{isolatedDB(t)}
	ctx := t.Context()
	if e := s.Init(model.Task{Name: "seed", Source: "left", URL: "https://a.test/list", Pages: 1}); e != nil {
		t.Fatal(e)
	}
	observe := func(site, name, id string, num int, complete bool) SaveResult {
		t.Helper()
		url := "https://" + site + ".test"
		links := []string{hashA}
		if site == "right" {
			links = append(links, hashB)
		}
		it := model.Item{Origin: site, SourceKey: site, Title: "title", URL: fmt.Sprintf("%s/%d", url, num), Number: fmt.Sprintf("abc_%03d", num),
			ActorRefs: []model.ActorRef{{Name: name, ExternalID: id, URL: url + "/actors/" + id}}, CompleteCast: complete, Links: links}
		r, e := s.Ingest(ctx, it, 0)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	match := func(want int) {
		t.Helper()
		if n, e := s.MatchActors(ctx, false); n != want || e != nil {
			t.Fatal(n, e)
		}
	}
	count := func(q string, want int) {
		t.Helper()
		var n int
		if e := s.QueryRow("SELECT count(*) FROM " + q).Scan(&n); e != nil || n != want {
			t.Fatal(q, n, want, e)
		}
	}
	for i := 1; i <= 3; i++ {
		if r := observe("left", "林 夏", "a", i, true); !r.Added || r.Links != 1 {
			t.Fatal(r)
		}
		if r := observe("right", "林夏", "b", i, true); !r.Updated || r.Links != 1 {
			t.Fatal(r)
		}
	}
	match(0)
	count("items", 3)
	count("item_links", 6)
	count("actor_matches WHERE eligible AND solo=3 AND shared=3", 1)
	if _, e := s.Exec("UPDATE match_settings SET automatic=true"); e != nil {
		t.Fatal(e)
	}
	match(1)
	count("actors WHERE merged_into IS NULL", 1)
	count("visible_credits", 3)
	count("actor_merges WHERE method='auto'", 1)
	observe("right", "新名字", "b", 4, true)
	if e := s.UndoMerge(ctx, 1); e != nil {
		t.Fatal(e)
	}
	match(0)
	count("actor_matches", 0)
	count("match_exclusions", 1)
	a, e := s.Actor(ctx, 2)
	if e != nil || a.Count != 4 || len(a.Sources) != 1 || a.Sources[0].Name != "新名字" || string(a.History) == "[]" {
		t.Fatal(a, e)
	}
	if e = s.Exclude(ctx, 1, 2, false); e != nil {
		t.Fatal(e)
	}
	for i := 1; i <= 3; i++ {
		observe("third", "林夏", "c", i, true)
	}
	match(0)
	count("actor_matches WHERE eligible", 3)
	if e = s.MergeSelected(ctx, [][2]int64{{1, 2}, {1, 3}}); e == nil {
		t.Fatal("overlapping batch accepted")
	}
	count("actors WHERE merged_into IS NULL", 3)

	if e = s.Exclude(ctx, 1, 2, true); e != nil {
		t.Fatal(e)
	}
	if e = s.MergeActors(ctx, 2, 1); e == nil {
		t.Fatal("excluded pair merged")
	}
	for i := 10; i < 16; i++ {
		observe("left", "其他甲", "d", i, false)
		observe("right", "其他乙", "e", i, true)
	}
	match(0)
	count("actor_matches WHERE shared=6 AND solo=0 AND NOT eligible", 1)
	for i := 20; i < 25; i++ {
		observe("left", "改名前", "f", i, true)
		observe("right", "改名后", "g", i, true)
	}
	match(1)
	count("actor_merges WHERE method='auto' AND reverted_at IS NULL", 1)
	observe("left", "同名", "h", 40, true)
	observe("left", "同名", "i", 41, true)
	match(0)
	count("actor_matches WHERE same_site AND NOT eligible", 1)
	var lo, hi int64
	if e = s.QueryRow("SELECT lo,hi FROM actor_matches WHERE same_site").Scan(&lo, &hi); e != nil {
		t.Fatal(e)
	}
	if e = s.ConfirmMerge(ctx, hi, lo, true); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ActorEntry(ctx, lo, "left", ""); e == nil {
		t.Fatal("ambiguous profile")
	}
	if _, e = s.ActorEntry(ctx, lo, "left", "i"); e != nil {
		t.Fatal(e)
	}
	var last int64
	if e = s.QueryRow("SELECT max(id) FROM actor_merges").Scan(&last); e != nil {
		t.Fatal(e)
	}
	if e = s.UndoMerge(ctx, last); e != nil {
		t.Fatal(e)
	}
}

func TestCoappearance(t *testing.T) {
	s := Store{isolatedDB(t)}
	ctx := t.Context()
	if e := s.Init(model.Task{Name: "seed", Source: "left", URL: "https://a.test/list", Pages: 1}); e != nil {
		t.Fatal(e)
	}
	ref := func(id string) model.ActorRef {
		return model.ActorRef{Name: "Same", ExternalID: id, URL: "https://site.test/" + id}
	}
	it := model.Item{Origin: "site", SourceKey: "site", URL: "https://site.test/one", Number: "S-1", Title: "sample", Links: []string{hashA}, ActorRefs: []model.ActorRef{ref("a"), ref("b")}}
	if _, e := s.Ingest(ctx, it, 0); e != nil {
		t.Fatal(e)
	}
	if _, e := s.MatchActors(ctx, true); e != nil {
		t.Fatal(e)
	}
	var blocked bool
	if e := s.QueryRow("SELECT together AND NOT eligible FROM actor_matches").Scan(&blocked); e != nil || !blocked {
		t.Fatal(blocked, e)
	}
}
