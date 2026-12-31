package javdb

import (
	"github.com/nekoimi/get-magnet/internal/browser"
	"testing"
)

func TestActorList(t *testing.T) {
	s := Source{}
	const raw = "https://javdb.com/actors/Ab_1"
	entry, e := s.Validate(raw)
	if e != nil || entry.Kind != "actor" {
		t.Fatal(entry, e)
	}
	final, next := raw+"?locale=en", raw+"?page=2"
	page := func(_ string, rules browser.Rules) (string, string, error) {
		if rules.Image != nil {
			t.Fatal("unexpected portrait capture")
		}
		return `<h2><span class="actor-section-name">Actor</span><span class="section-meta">Other</span><span class="section-meta">100 部作品</span></h2><div class="movie-list"><div><a class="box" href="/v/new"></a></div></div><div class="pagination"><a class="pagination-next" href="` + next + `"></a></div>`, final, nil
	}
	list, e := s.List(t.Context(), page, raw)
	if e != nil || list.NextURL != next || len(list.Details) != 1 || list.Details[0] != "https://javdb.com/v/new" {
		t.Fatal(list, e)
	}
	for _, bad := range []string{"https://javdb.com/actors/other", "https://javdb.com/censored", "https://example.org/actors/Ab_1"} {
		next = bad
		if _, e = s.List(t.Context(), page, raw); e == nil {
			t.Fatal("pagination", bad)
		}
		next, final = raw+"?page=2", bad
		if _, e = s.List(t.Context(), page, raw); e == nil {
			t.Fatal("redirect", bad)
		}
		final = raw
	}
}

func TestActorAvailability(t *testing.T) {
	const raw = "https://javdb.com/actors/Ab_1"
	html := `<div class="movie-list"><div>
 <a class="box" href="/v/none"><div class="tags has-addons"> </div></a>
 <a class="box" href="/v/en"><div class="tags has-addons"><span class="tag is-success">DL</span></div></a>
 <a class="box" href="/v/cn"><div class="tags has-addons"><span class="tag is-warning">中文字幕</span></div></a>
 </div></div>`
	page := func(string, browser.Rules) (string, string, error) { return html, raw, nil }
	res, e := (Source{}).List(t.Context(), page, raw)
	if e != nil || len(res.Details) != 2 || res.Details[0] != "https://javdb.com/v/en" || res.Details[1] != "https://javdb.com/v/cn" {
		t.Fatal(res, e)
	}
	html = `<div class="movie-list"><div><a class="box" href="/v/none"><div class="tags has-addons"></div></a></div></div><div class="pagination"><a class="pagination-next" href="?page=2"></a></div>`
	res, e = (Source{}).List(t.Context(), page, raw)
	if e != nil || len(res.Details) != 0 || res.NextURL != raw+"?page=2" {
		t.Fatal(res, e)
	}
}
