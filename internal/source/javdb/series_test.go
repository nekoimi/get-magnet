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
