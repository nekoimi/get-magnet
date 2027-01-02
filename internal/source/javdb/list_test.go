package javdb

import (
	"testing"

	"github.com/nekoimi/get-magnet/internal/browser"
)

func TestFilteredListEntries(t *testing.T) {
	src := Source{}
	for _, path := range []string{
		"/makers/6M?f=cnsub", "/search?q=AB-01&f=all", "/tags?c1=1&c2=2",
		"/tags/uncensored?c1=1", "/rankings/movies?p=weekly", "/uncensored?vft=7",
		"/video_codes/AB?sort=date", "/directors/abc?f=hd", "/lists/a_B-1?f=cnsub",
	} {
		entry, err := src.Validate("https://javdb.com" + path)
		if err != nil || entry.Kind != "list" || entry.Censored || entry.LTXList {
			t.Errorf("%s: %+v, %v", path, entry, err)
		}
	}
	for _, path := range []string{
		"/users/sign_out?x=1", "/over18?respond=1", "/makers/../login?f=cnsub",
		"/makers/6M%2Fother?f=cnsub", "/search?q=%zz", "/v/?q=abc", "/actors/abc/edit?f=cnsub",
	} {
		if _, err := src.Validate("https://javdb.com" + path); err == nil {
			t.Errorf("accepted %s", path)
		}
	}
}

func TestFilteredListPagination(t *testing.T) {
	const maker = "https://javdb.com/makers/6M?f=cnsub"
	src := Source{}
	entry, err := src.Validate(maker)
	if err != nil || entry.URL != maker {
		t.Fatal(entry, err)
	}
	for _, tc := range []struct{ raw, href, want string }{
		{maker, "?page=2", maker + "&page=2"},
		{maker, "/makers/6M/?page=2&amp;f=cnsub", maker + "&page=2"},
		{"https://javdb.com/search?q=测试&tag[]=A&tag[]=B&page=3", "?page=4", "https://javdb.com/search?page=4&q=%E6%B5%8B%E8%AF%95&tag%5B%5D=A&tag%5B%5D=B"},
		{maker, "https://other.test/makers/6M?page=2", ""},
		{maker, "/makers/another?page=2", ""},
		{maker, "/search?q=abc", ""},
	} {
		fetch := func(raw string, _ browser.Rules) (string, string, error) {
			return `<div class="movie-list"><div><a class="box" href="/v/ABC"></a></div></div>
<div class="pagination"><a class="pagination-next" href="` + tc.href + `"></a></div>`, raw, nil
		}
		list, err := src.List(t.Context(), fetch, tc.raw)
		if tc.want == "" {
			if err == nil {
				t.Errorf("accepted pagination to %s", tc.href)
			}
			continue
		}
		if err != nil || list.NextURL != tc.want || len(list.Details) != 1 || list.Details[0] != "https://javdb.com/v/ABC" {
			t.Errorf("%s -> %s: %+v, %v", tc.raw, tc.href, list, err)
		}
	}
}
