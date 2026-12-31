package collect

import (
	"context"
	"strings"
	"testing"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/profile"
	"github.com/nekoimi/get-magnet/internal/store"
)

type avbaseBrowser struct {
	opens, closes, visits int
	fetch                 browser.Page
}

func (b *avbaseBrowser) Open(context.Context, func(bool) error) (browser.Page, func(), error) {
	b.opens++
	return func(raw string, rules browser.Rules) (string, string, error) {
		b.visits++
		return b.fetch(raw, rules)
	}, func() { b.closes++ }, nil
}

func TestAVBaseFilmBrowser(t *testing.T) {
	r, _ := enrichmentRunner(t)
	ctx := t.Context()
	if err := r.DB.SaveFilmSettings(ctx, store.FilmSettings{AVBase: true}); err != nil {
		t.Fatal(err)
	}
	for _, number := range []string{"AA-007", "BB-008"} {
		_, err := r.DB.Ingest(ctx, model.Item{Number: number, Title: "test", Origin: "JavDB", URL: "https://javdb.com/v/" + number, Links: []string{"magnet:?xt=urn:btih:" + strings.Repeat("a", 40)}}, 0)
		if err != nil {
			t.Fatal(err)
		}
	}
	j := store.FilmJob{Provider: model.AVBase, Mode: "refresh"}
	r.NoImageBrowser = true
	if _, _, err := r.EnqueueFilm(ctx, j, false); err == nil {
		t.Fatal("accepted unconfigured browser")
	}
	r.NoImageBrowser = false
	b := &avbaseBrowser{}
	r.Browser = b
	run := func() model.Run {
		t.Helper()
		id, total, err := r.EnqueueFilm(ctx, j, false)
		if err != nil || total != 2 {
			t.Fatal(id, total, err)
		}
		r.Wait()
		job, err := r.DB.Run(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return job
	}
	b.fetch = func(raw string, rules browser.Rules) (string, string, error) { return "", "", browser.HTTPError(429) }
	limited := run()
	if limited.Status != "failed" || limited.Page != 1 || limited.Failed != 1 || b.visits != 1 || b.closes != 1 || !strings.Contains(strings.Join(limited.Errors, ""), "AA-007 · AVBase 作品搜索 · HTTP 429") {
		t.Fatal(limited, b)
	}
	b.fetch = func(raw string, rules browser.Rules) (string, string, error) {
		n := raw[len(raw)-6:]
		v := `"works":[{"work_id":"` + n + `"}]`
		if !strings.Contains(raw, "?q=") {
			v = `"work":{"work_id":"` + n + `","products":[{"iteminfo":{"description":"sample"}}]}`
		}
		return `<script id="__NEXT_DATA__">{"props":{"pageProps":{` + v + `}}}</script>`, raw, nil
	}
	if got := run(); got.Status != "completed" || got.Updated != 2 || b.opens != 2 || b.closes != 2 || b.visits != 5 {
		t.Fatal(got, b)
	}
}

func TestAVBaseAvatarBrowser(t *testing.T) {
	ctx := t.Context()
	b := &avbaseBrowser{fetch: func(raw string, rules browser.Rules) (string, string, error) {
		if raw != "https://www.avbase.net/talents/example" || !rules.CheckHTTP {
			t.Fatal(raw, rules)
		}
		return `<script id="__NEXT_DATA__">{"props":{"pageProps":{"talent":{"id":42,"primary":{"name":"Example","image_url":"https://pics.dmm.co.jp/image.jpg"}}}}}</script>`, raw, nil
	}}
	r := Runner{Browser: b, Profiles: &profile.Client{}}
	page, closeTab := r.lazyPage(ctx, &model.Run{})
	v := store.ImageSource{URL: "https://www.avbase.net/talents/example", External: "42", URLs: []string{"cached"}}
	if _, err := r.avbaseImage(ctx, page, v); err != nil || b.opens != 0 {
		t.Fatal(err, b)
	}
	v.URLs = nil
	hints, err := r.avbaseImage(ctx, page, v)
	if err != nil || len(hints.URLs) != 1 || hints.URLs[0] != "https://pics.dmm.co.jp/image.jpg" {
		t.Fatal(hints, err)
	}
	v.External = "101"
	if _, err = r.avbaseImage(ctx, page, v); err != model.ErrImageIdentity {
		t.Fatal(err)
	}
	closeTab()
	if b.opens != 1 || b.closes != 1 || b.visits != 2 {
		t.Fatal(b)
	}
}
