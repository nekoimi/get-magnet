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
