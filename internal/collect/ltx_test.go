package collect

import (
	"context"
	"strings"
	"testing"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/store"
)

type ltxBrowser struct{}

const ed2k = "ed2k://|file|example.mp4|1234|aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa|/"

func (ltxBrowser) Open(context.Context, func(bool) error) (browser.Page, func(), error) {
	return func(raw string, _ browser.Rules) (string, string, error) {
		if strings.Contains(raw, "/censored") {
			return `<div class="movie-list"><div><a class="box" href="/v/old"></a><a class="box" href="/v/new"></a></div></div>`, raw, nil
		}
		number, tag := "OLD-001", `<span class="tag">ltx</span>`
		if strings.HasSuffix(raw, "/new") {
			number, tag = "NEW-001", ""
		}
		return `<div class="video-detail"><h2>Example</h2></div>
 <div class="movie-panel-info"><div class="first-block"><span class="value">` + number + `</span></div></div>
 <div id="magnets-content"><div class="item"><div><a href="` + ed2k + `">` + tag + `</a></div></div></div>`, raw, nil
	}, func() {}, nil
}

func TestLTXTask(t *testing.T) {
	r, _ := enrichmentRunner(t)
	r.Media, r.Browser = nil, ltxBrowser{}
	ctx := t.Context()
	tasks, err := r.DB.Tasks(ctx)
	if err != nil || len(tasks) != 2 || tasks[0].Name != "JavDB · LTX" || tasks[0].Enabled {
		t.Fatal(tasks, err)
	}
	const ordinary = "magnet:?xt=urn:btih:1111111111111111111111111111111111111111"
	it := model.Item{Number: "OLD-001", Title: "old", Origin: "JavDB", URL: "https://javdb.com/v/old",
		CategoryMode: "auto", Censored: true, MagnetsChecked: true, Links: []string{ordinary},
		LinkDetails: map[string]model.LinkInfo{model.LinkHash(ordinary): {HD: true, Subtitle: true}}}
	if res, err := r.DB.Ingest(ctx, it, 0); err != nil || res.Category != "zh_subtitle" {
		t.Fatal(res, err)
	}
	run := func() model.Run {
		t.Helper()
		id, _, err := r.Enqueue(ctx, tasks[0], "manual")
		if err != nil {
			t.Fatal(err)
		}
		r.Wait()
		result, err := r.DB.Run(ctx, id)
		if err != nil || result.Status != "completed" {
			t.Fatal(result, err)
		}
		return result
	}
	if got := run(); got.AddedLTX != 1 || got.Added != 1 || got.Updated != 1 || got.AddedLinks != 2 {
		t.Fatal(got)
	}
	if got := run(); got.Duplicates != 2 || got.AddedLinks != 0 {
		t.Fatal(got)
	}
	n, err := r.DB.Items(ctx, store.Filter{}, 10, 0, func(i model.Item) error {
		if i.CategoryName != "LTX" || i.Links[0] != ed2k || i.LinkInfo[0].LTX != (i.Number == "OLD-001") {
			t.Fatal(i)
		}
		return nil
	})
	if err != nil || n != 2 {
		t.Fatal(n, err)
	}
}
