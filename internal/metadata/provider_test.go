package metadata

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/nekoimi/get-magnet/internal/browser"
)

type fake func(*http.Request) (*http.Response, error)

func (f fake) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func page(s string) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(s))}, nil
}

func TestStudio(t *testing.T) {
	const sample = `<h1>Title</h1><div class="item"><div class="th">品番</div><div class="td"><p><span>DVD</span>SONE007</p><p><span>Blu-ray</span>9SONE007</p></div></div><p class="p-workPage__text">介紹</p>`
	for _, n := range []string{"SONE-007", "SONE-7", "MIDE-007"} {
		c := Client{Transport: fake(func(r *http.Request) (*http.Response, error) { return page(sample) })}
		x, e := c.Lookup(t.Context(), "official", n)
		if n == "SONE-007" {
			if e != nil || x.Fields["description"] != "介紹" {
				t.Fatal(x, e)
			}
		} else if e == nil {
			t.Fatal("unexpected match")
		}
	}
	for _, n := range []string{"SDAB-007", "SDAB-009"} {
		c := Client{Transport: fake(func(r *http.Request) (*http.Response, error) {
			return page(`<table id="v_introduction"><tr><td>品番</td><td>SDAB-007</td></tr><tr><td>再生時間</td><td>120分</td></tr></table><div class="videos_textli"><article>Sample</article><div class="videos_sampb"><a href="/sample">preview</a></div></div>`)
		})}
		x, e := c.Lookup(t.Context(), "sod", n)
		if n == "SDAB-007" {
			if e != nil || x.Extra["preview"] != "https://ec.sod.co.jp/sample" || x.Fields["runtime_minutes"] != "120" {
				t.Fatal(x, e)
			}
		} else if e == nil {
			t.Fatal("wrong number")
		}
	}
}

func TestAVBase(t *testing.T) {
	for _, test := range []struct {
		search, detail string
		ok             bool
	}{
		{`{"work_id":"AA-007"}`, `"work_id":"AA-007"`, true},
		{`{"work_id":"AA-007"}`, `"work_id":"AA-7"`, false},
		{`{"work_id":"AA-007"},{"prefix":"other","work_id":"AA-007"}`, "", false},
		{`{"product_id":"AA-007"}`, "", false},
	} {
		load := func(raw string, rules browser.Rules) (string, string, error) {
			if !rules.CheckHTTP || rules.Selector != "script#__NEXT_DATA__" || rules.State == "" {
				t.Fatal(rules)
			}
			v := `"works":[` + test.search + `]`
			if raw == "https://www.avbase.net/works/AA-007" {
				v = `"work":{` + test.detail + `,"products":[{"iteminfo":{"description":"<p>sample</p>"},"maker":{"name":"studio"}}]}`
			} else if raw != "https://www.avbase.net/works?q=AA-007" {
				t.Fatal(raw)
			}
			return `<script id="__NEXT_DATA__">{"props":{"pageProps":{` + v + `}}}</script>`, raw, nil
		}
		x, e := LookupAVBase(t.Context(), load, "AA-007")
		if test.ok != (e == nil) || e == nil && x.Fields["description"] != "sample" {
			t.Fatal(x, e)
		}
	}
	c := Client{Transport: fake(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 403, Body: http.NoBody}, nil
	})}
	if _, e := c.Lookup(t.Context(), "official", "SONE-007"); !errors.Is(e, ErrLimited) {
		t.Fatal(e)
	}
	for status, want := range map[browser.HTTPError]error{404: ErrMissing, 401: browser.ErrManual, 403: browser.ErrManual, 429: browser.ErrRateLimited} {
		load := func(string, browser.Rules) (string, string, error) { return "", "", status }
		if _, err := LookupAVBase(t.Context(), load, "AA-007"); !errors.Is(err, want) {
			t.Fatal(status, err)
		}
	}
}

func TestLiveStudios(t *testing.T) {
	if os.Getenv("GET_MAGNET_TEST_STUDIOS") != "1" {
		t.Skip("optional external check")
	}
	c := Client{}
	for _, n := range []string{"SONE-711", "MIDA-500", "JUQ-846", "JUR-081", "IPZZ-809", "PRED-124", "KAWD-701"} {
		x, e := c.Lookup(t.Context(), "official", n)
		if e != nil || x.Number != n || x.Fields["description"] == "" {
			t.Errorf("%s: %v", n, e)
			continue
		}
		t.Log(n, len(x.Fields), len([]rune(x.Fields["description"])))
	}
}
