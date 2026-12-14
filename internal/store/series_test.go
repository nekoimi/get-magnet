package store

import (
	"database/sql"
	"testing"

	"github.com/nekoimi/get-magnet/internal/model"
)

func TestSeriesIdentityAndManualOverride(t *testing.T) {
	s := Store{DB: isolatedDB(t)}
	ctx := t.Context()
	if err := s.Init(model.Task{Name: "sample", Source: "one", URL: "https://one.test/list", Pages: 1}); err != nil {
		t.Fatal(err)
	}
	ingest := func(key, number string) {
		t.Helper()
		base := "https://" + key + ".test"
		it := model.Item{
			SourceKey: key, Origin: key, Number: number, Title: "title", URL: base + "/film",
			Links:      []string{"magnet:?xt=urn:btih:1111111111111111111111111111111111111111"},
			SeriesRefs: []model.SeriesRef{{Name: "同名", ExternalID: "S1", URL: base + "/series/S1"}},
		}
		if _, err := s.Ingest(ctx, it, 0); err != nil {
			t.Fatal(err)
		}
	}
	check := func(locked bool, ids ...int64) {
		t.Helper()
		var film model.Item
		n, err := s.Items(ctx, Filter{}, 10, 0, func(it model.Item) error { film = it; return nil })
		if err != nil || n != 1 || film.SeriesLocked != locked || len(film.Series) != len(ids) {
			t.Fatal(err, film)
		}
		for i, id := range ids {
			if film.Series[i].ID != id {
				t.Fatal(film.Series)
			}
		}
	}
	ingest("one", "ABC-01")
	ingest("one", "ABC01")
	check(false, 1)
	if err := s.SetSeries(ctx, 1, nil, false); err != nil {
		t.Fatal(err)
	}
	ingest("two", "abc_01")
	check(true)
	if err := s.SetSeries(ctx, 1, []int64{2}, false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSeries(ctx, 1, []int64{1, 999}, false); err != sql.ErrNoRows {
		t.Fatal(err)
	}
	check(true, 2)
	if err := s.SetSeries(ctx, 1, nil, true); err != nil {
		t.Fatal(err)
	}
	check(false, 1, 2)
}

func TestUpgradeSeriesFavorites(t *testing.T) {
	s := Store{DB: isolatedDB(t)}
	ctx := t.Context()
	seed := model.Task{Name: "sample", Source: "one", URL: "https://one.test/list", Pages: 1}
	// Hold migration 010 until there is an existing manual series, film and bookmark.
	if _, err := s.Exec(`CREATE TABLE schema_migrations(version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now());
 INSERT INTO schema_migrations(version) VALUES('010_series_favorites.sql')`); err != nil {
		t.Fatal(err)
	}
	if err := s.Init(seed); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Exec(`INSERT INTO series(name) VALUES('旧系列');
 INSERT INTO items(origin,path,source_url,number,normalized_number,title,actors,category_id,series_locked,bookmarked_at)
 SELECT 'one','/film','https://one.test/film','ABC-01','ABC-01','film','',id,true,now() FROM categories WHERE is_system;
 INSERT INTO item_series(item_id,series_id) VALUES(1,1);
 DELETE FROM schema_migrations WHERE version='010_series_favorites.sql'`); err != nil {
		t.Fatal(err)
	}
	if err := s.Init(seed); err != nil {
		t.Fatal(err)
	}
	page, err := s.Series(ctx, SeriesFilter{Limit: 1})
	if err != nil || page.FavoriteTotal != 0 || len(page.Series) != 1 || page.Series[0].Bookmarked != 1 || page.Series[0].FavoritedAt != nil {
		t.Fatal(page, err)
	}
	at, err := s.SetSeriesFavorite(ctx, 1, true)
	if err != nil || at == nil {
		t.Fatal(at, err)
	}
	if _, err = s.SaveSeries(ctx, model.Series{SeriesSummary: model.SeriesSummary{ID: 1, Name: "新名称"}, Aliases: []string{"曾用名"}}); err != nil {
		t.Fatal(err)
	}
	if err = s.Init(seed); err != nil {
		t.Fatal(err)
	}
	page, err = s.Series(ctx, SeriesFilter{Q: "曾用名", Favorite: true, Limit: 1})
	if err != nil || page.Total != 1 || len(page.Series) != 1 || page.Series[0].FavoritedAt == nil || !at.Equal(*page.Series[0].FavoritedAt) || page.Series[0].Bookmarked != 1 {
		t.Fatal(page, err)
	}
}
