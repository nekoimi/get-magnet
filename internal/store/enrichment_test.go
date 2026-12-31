package store

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	gf "github.com/nekoimi/get-magnet/internal/avatar/gfriends"
	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/model"
)

func TestUpgradeFrom019(t *testing.T) {
	s := Store{isolatedDB(t)}
	ctx := t.Context()
	seed := model.Task{Name: "demo", Source: "javdb", URL: "https://javdb.com/censored", Pages: 1}
	exec := func(q string) {
		t.Helper()
		if _, e := s.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	// Apply the real 001..019 migrations only, then populate legacy rows.
	exec(`CREATE TABLE schema_migrations(version text PRIMARY KEY,applied_at timestamptz NOT NULL DEFAULT now());
 INSERT INTO schema_migrations(version) VALUES ('020_metadata.sql'),('021_avatar_matches.sql')`)
	if e := s.Init(seed); e != nil {
		t.Fatal(e)
	}
	exec(`DELETE FROM schema_migrations WHERE version IN ('020_metadata.sql','021_avatar_matches.sql');
 INSERT INTO items(origin,path,source_url,number,normalized_number,title,actors,category_id)
 VALUES('JavDB','/v/test','https://javdb.com/v/test','ABC-001','ABC-001','Original','',1);
 INSERT INTO actors(name)VALUES('sample');
 INSERT INTO actor_sources(actor_id,name,source,external_id,url)VALUES(1,'sample','javdb','abc','https://javdb.com/actors/abc');
 INSERT INTO media_assets(sha256,width,height,size_bytes) VALUES(repeat('a',64),120,120,256);
 INSERT INTO actor_avatars(actor_id,provider,external_id,asset_id,outcome)VALUES(1,'javdb','abc',1,'ok')`)
	for range 2 {
		if e := s.Init(seed); e != nil {
			t.Fatal(e)
		}
	}
	c, e := s.ImageSettings(ctx)
	if e != nil || c.Gfriends || c.FaceCrop {
		t.Fatal(c, e)
	}
	f, e := s.FilmSettings(ctx)
	if e != nil || f != (FilmSettings{}) {
		t.Fatal(f, e)
	}
	h, e := s.ImageHash(ctx, 1, true)
	if e != nil || h != strings.Repeat("a", 64) {
		t.Fatal(h, e)
	}
	m, e := s.Film(ctx, 1)
	if e != nil || m.Title != "Original" || m.Fields["title_zh"] != "" {
		t.Fatal(m, e)
	}
}

func TestFilmMetadata(t *testing.T) {
	s := Store{isolatedDB(t)}
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(s.Init(model.Task{Name: "sample", Source: "javdb", URL: "https://javdb.com/censored", Pages: 1}))
	item := model.Item{Origin: "JavDB", Title: "Test title", Number: "SONE-001", URL: "https://javdb.com/v/test", Links: []string{"magnet:?xt=urn:btih:" + strings.Repeat("1", 40)}, Metadata: model.FilmFields{"studio": "A", "tags": "a\nb", "runtime_minutes": "88", "release_date": "2025-01-02"}}
	_, e := s.Ingest(ctx, item, 0)
	must(e)
	m, e := s.Film(ctx, 1)
	must(e)
	if m.Fields["tags"] != "a\nb" || m.Fields["runtime_minutes"] != "88" || m.Revision != 1 {
		t.Fatal(m)
	}
	single := FilmJob{Provider: "javdb", Mode: "refresh", Filter: Filter{IDs: []int64{1}}}
	batch, e := s.FilmTargets(ctx, single)
	must(e)
	if batch.Total != 1 {
		t.Fatal(batch)
	}
	run, e := s.AddJob(ctx, "film_metadata", "javdb", "refresh", "manual", batch, 1)
	must(e)
	blocked, e := s.FilmTargets(ctx, single)
	must(e)
	preview, e := s.FilmPreview(ctx, single, blocked.Total)
	must(e)
	if blocked.Total != 0 || preview["reason"] != "already_running" || preview["active_job"].(FilmActivity).ID != run {
		t.Fatal(preview)
	}
	_, e = s.ExecContext(ctx, "UPDATE collection_runs SET status='completed' WHERE id=$1", run)
	must(e)
	for _, status := range []string{"ok", "failed", "missing"} {
		must(s.FilmCheck(ctx, 1, "javdb", status, ""))
		for _, mode := range []string{"missing", "refresh"} {
			single.Mode = mode
			targets, err := s.FilmTargets(ctx, single)
			must(err)
			preview, err := s.FilmPreview(ctx, single, targets.Total)
			must(err)
			if preview["eligible"] != (mode == "refresh") || preview["last_check"] == nil {
				t.Fatal(preview)
			}
		}
	}
	f := model.FilmSource{Provider: "official", Key: "SONE001", Number: "SONE-1", Fields: model.FilmFields{"studio": "B", "description": "sample"}}
	if _, e = s.ObserveFilm(ctx, m, f, true); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	f.Number = "sone001"
	_, e = s.ObserveFilm(ctx, m, f, true)
	must(e)
	m, e = s.Film(ctx, 1)
	must(e)
	if m.Fields["studio"] != "A" || len(m.Sources) != 2 {
		t.Fatal(m)
	}
	must(s.EditFilm(ctx, 1, FilmEdit{Field: "title_zh", Action: "edit", Value: " 中文标题 ", Revision: m.Revision}))
	if e = s.SaveFilmTranslation(ctx, m, "title_zh", "过期"); !errors.Is(e, ErrRevision) {
		t.Fatal(e)
	}
	for _, q := range []string{"Test title", "中文标题"} {
		n, e := s.Items(ctx, Filter{Q: q}, 10, 0, func(it model.Item) error {
			if it.TitleZH != "中文标题" || it.Title != item.Title {
				t.Fatal(it)
			}
			return nil
		})
		must(e)
		if n != 1 {
			t.Fatal(n)
		}
	}
	b, e := s.FilmTargets(ctx, FilmJob{Provider: "title_zh", Mode: "refresh"})
	must(e)
	if b.Total != 0 {
		t.Fatal("locked", b)
	}
	b, e = s.FilmTargets(ctx, FilmJob{Provider: "description_zh", Mode: "missing"})
	must(e)
	if b.Total != 1 {
		t.Fatal(b)
	}
	m, e = s.Film(ctx, 1)
	must(e)
	must(s.SaveFilmTranslation(ctx, m, "description_zh", "简短介绍"))
	m, e = s.Film(ctx, 1)
	must(e)
	must(s.EditFilm(ctx, 1, FilmEdit{Field: "description", Action: "edit", Value: "changed", Revision: m.Revision}))
	m, e = s.Film(ctx, 1)
	must(e)
	if !m.Stale["description_zh"] || m.Fields["description_zh"] != "简短介绍" {
		t.Fatal(m)
	}
	stats, e := s.FilmCoverage(ctx, Filter{Q: "中文标题"})
	must(e)
	if stats["all"] != 1 || stats["title"] != 1 || stats["zh"] != 1 {
		t.Fatal(stats)
	}
	must(s.EditFilm(ctx, 1, FilmEdit{Field: "studio", Action: "select", Value: "B", Origin: f.Origin(), Revision: m.Revision}))
	m, e = s.Film(ctx, 1)
	must(e)
	if !m.Locks["studio"] || m.Fields["studio"] != "B" {
		t.Fatal(m)
	}
	must(s.EditFilm(ctx, 1, FilmEdit{Action: "exclude", Origin: f.Origin(), Revision: m.Revision}))
	m, e = s.Film(ctx, 1)
	must(e)
	f.Fields["label"] = "hidden"
	if changed, e := s.ObserveFilm(ctx, m, f, true); e != nil || changed {
		t.Fatal("excluded source", changed, e)
	}
	must(s.FilmCheck(ctx, 1, "official", "failed", "error"))
	b, e = s.FilmTargets(ctx, FilmJob{Provider: "official", Mode: "failed"})
	must(e)
	if b.Total != 1 {
		t.Fatal(b)
	}
}

func TestNameOnlyAvatar(t *testing.T) {
	s := Store{isolatedDB(t)}
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(s.Init(model.Task{Name: "sample", Source: "javdb", URL: "https://javdb.com/censored", Pages: 1}))
	c := model.DefaultImageSettings()
	c.Gfriends = true
	must(s.SaveImageSettings(ctx, c))
	_, e := s.Exec("INSERT INTO actors(name)VALUES('甲'),('乙'),('乙')")
	must(e)
	idx, e := gf.Parse([]byte(`{"Content":{"Test":{"甲.jpg":"portrait.jpg","乙.jpg":"2.png"}}}`))
	must(e)
	p, e := s.MatchIndex(ctx, idx, false, ImageRequest{}, 0)
	must(e)
	if p.Counts["auto"] != 1 || p.Counts["review"] != 2 {
		t.Fatal(p)
	}
	_, e = s.MatchIndex(ctx, idx, true, ImageRequest{}, 0)
	must(e)
	jobs, e := s.EnqueueImageMaintenance(ctx, "maintenance", false, time.Now())
	must(e)
	if len(jobs) != 1 {
		t.Fatal(jobs)
	}
	ids, _, e := s.ImageTargets(ctx, jobs[0])
	must(e)
	if len(ids) != 1 || ids[0] != 1 {
		t.Fatal(ids)
	}
	sources, e := s.ImageSources(ctx, 1, true, false)
	must(e)
	if len(sources) != 1 || sources[0].Provider != "gfriends" {
		t.Fatal(sources)
	}
	obs := ImageObservation{Source: sources[0], Asset: media.Asset{Hash: strings.Repeat("2", 64), Width: 100, Height: 100, Size: 1000}}
	must(s.RecordImages(ctx, []ImageObservation{obs}))
	st, e := s.ImageSelection(ctx, 1, true)
	must(e)
	if st.Current.Provider != "gfriends" || len(st.Candidates) != 1 {
		t.Fatal(st)
	}
	must(s.SelectImage(ctx, 1, true, st.Revision, "candidate", st.Candidates[0].Key, media.Asset{}))
	must(s.GFDecision(ctx, 1, sources[0].External, true))
	st, e = s.ImageSelection(ctx, 1, true)
	must(e)
	if st.Automatic.Version != 0 || st.Current.Version == 0 {
		t.Fatal(st)
	}
	if e = s.RecordImages(ctx, []ImageObservation{obs}); !errors.Is(e, ErrImageChanged) {
		t.Fatal(e)
	}
}

func TestLibraryReleaseDate(t *testing.T) {
	s := Store{isolatedDB(t)}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Init(model.Task{Name: "sample", Source: "javdb", URL: "https://javdb.com/censored", Pages: 1}))
	for i, date := range []string{"2024-02-29", "2025-01-01", "2024-02-29", ""} {
		number := fmt.Sprintf("QA-%03d", i+1)
		it := model.Item{Origin: "JavDB", Number: number, Title: "Film", URL: "https://javdb.com/v/" + number, Links: []string{"magnet:?xt=urn:btih:" + strings.Repeat(fmt.Sprint(i+1), 40)}, Created: time.Date(2026, 4, i+1, 1, 0, 0, 0, time.UTC)}
		if date != "" {
			it.Metadata = model.FilmFields{"release_date": date}
		}
		_, err := s.Ingest(ctx, it, 0)
		must(err)
	}
	_, err := s.ExecContext(ctx, "UPDATE items SET bookmarked_at=created_at WHERE id IN (1,2,4)")
	must(err)
	check := func(f Filter, limit, offset int, want ...int64) ItemCounts {
		t.Helper()
		var ids []int64
		counts, e := s.ItemsWithCounts(ctx, f, limit, offset, func(it model.Item) error {
			ids = append(ids, it.ID)
			if it.ID == 1 && it.ReleaseDate != "2024-02-29" || it.ID == 4 && it.ReleaseDate != "" {
				t.Fatal(it.ReleaseDate)
			}
			return nil
		})
		must(e)
		if !slices.Equal(ids, want) {
			t.Fatalf("%+v got %v want %v", f, ids, want)
		}
		return counts
	}
	check(Filter{}, 10, 0, 4, 3, 2, 1)
	check(Filter{Sort: "release_desc"}, 10, 0, 2, 3, 1, 4)
	check(Filter{Sort: "release_asc"}, 0, 0, 3, 1, 2, 4)
	check(Filter{Sort: "release_desc"}, 1, 2, 1)
	check(Filter{Sort: "release_asc", Bookmarked: true}, 10, 0, 1, 2, 4)
	day := Filter{ReleaseFrom: "2024-02-29", ReleaseUntil: "2024-02-29", Q: "Film"}
	if counts := check(day, 10, 0, 3, 1); counts.Total != 2 || counts.BookmarkedTotal != 1 {
		t.Fatal(counts)
	}
	stats, e := s.FilmCoverage(ctx, day)
	must(e)
	if stats["all"] != 2 {
		t.Fatal(stats)
	}
	check(Filter{ReleaseUntil: "2024-12-31", From: "2026-04-02"}, 10, 0, 3)
	check(Filter{ReleaseFrom: "2025-01-01"}, 10, 0, 2)
	for _, bad := range []Filter{{ReleaseFrom: "2025-02-29"}, {ReleaseUntil: "invalid"}, {ReleaseFrom: "2026-01-01", ReleaseUntil: "2025-12-31"}, {Sort: "invalid"}} {
		if _, _, e := bad.Where(); e == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}
