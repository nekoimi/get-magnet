package javdb

import (
	"strings"
	"testing"

	"github.com/nekoimi/get-magnet/internal/browser"
)

func TestSeriesMetadata(t *testing.T) {
	for _, tc := range []struct {
		label, html string
		n           int
	}{
		{"系列：", `<a href="/series/ABC?locale=zh">海岸</a><a href="/series/ABC/">海岸</a><a href="/series/B">风景</a>`, 2},
		{"Series:", `<a href="https://javdb.com/series/ABC">Coast</a>`, 1},
		{"番号:", `<a href="/video_codes/ABC">ABC</a>`, 0},
		{"Series:", `<a href="https://other.test/series/ABC">Coast</a>`, -1},
		{"系列:", `<a href="/series/ABC%2Fxyz">Coast</a>`, -1},
		{"系列:", `无链接`, -1},
	} {
		fetch := func(raw string, r browser.Rules) (string, string, error) {
			if strings.Contains(r.Selector, "magnet") {
				t.Fatal("history should not require magnets")
			}
			return `<div class="movie-panel-info"><div class="first-block"><span class="value">abc-001</span></div>
<div class="panel-block"><span class="value"><a href="/makers/Z">片商甲</a></span></div>
<div class="panel-block"><strong>` + tc.label + `</strong><span class="value">` + tc.html + `</span></div></div><a href="/series/elsewhere">Other</a>`, raw, nil
		}
		refs, e := (Source{}).ReadSeries(t.Context(), fetch, "https://javdb.com/v/test", "ABC001")
		if tc.n < 0 {
			if e == nil || refs != nil {
				t.Fatal(tc, refs)
			}
			continue
		}
		if e != nil || refs == nil || len(refs) != tc.n {
			t.Fatal(tc, e, refs)
		}
		if tc.n > 0 && (refs[0].ExternalID != "ABC" || refs[0].URL != "https://javdb.com/series/ABC" || refs[0].Studio != "片商甲") {
			t.Fatal(refs)
		}
		if _, e = (Source{}).ReadSeries(t.Context(), fetch, "https://javdb.com/v/test", "ABC-111"); e == nil {
			t.Fatal("number mismatch")
		}
	}
}

func TestSeriesList(t *testing.T) {
	const raw = "https://javdb.com/series/Ab_1"
	src := Source{}
	entry, e := src.Validate(raw + "/?utm_medium=example")
	if e != nil || entry.Kind != "series" || entry.Censored || entry.URL != raw {
		t.Fatal(entry, e)
	}
	final, next := raw+"?locale=en", "?page=2"
	fetch := func(string, browser.Rules) (string, string, error) {
		return `<div class="movie-list"><div><a class="box" href="/v/test"></a></div></div><div class="pagination"><a class="pagination-next" href="` + next + `"></a></div>`, final, nil
	}
	list, e := src.List(t.Context(), fetch, raw)
	if e != nil || list.NextURL != raw+"?page=2" || len(list.Details) != 1 || list.Profile != nil {
		t.Fatal(list, e)
	}
	for _, bad := range []string{"https://javdb.com/series/ABC", "https://javdb.com/censored", "https://javdb.com/actors/Ab_1", "https://example.org/series/Ab_1"} {
		final, next = raw, bad
		if _, e = src.List(t.Context(), fetch, raw); e == nil {
			t.Fatal("pagination", bad)
		}
		final, next = bad, "?page=2"
		if _, e = src.List(t.Context(), fetch, raw); e == nil {
			t.Fatal("redirect", bad)
		}
	}
}
