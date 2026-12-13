package collect

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestEntry(t *testing.T) {
	for _, s := range []string{"http://javdb.com/v/abc", "https://other.test/v/a", "https://javdb.com/v/../a", "https://javdb.com:8888/censored", "https://javdb.com/"} {
		if _, _, err := Entry(s); err == nil {
			t.Fatal(s)
		}
	}
	if got, d, e := Entry("https://javdb.com/v/A-01/?utm_medium=test&x=1#abc"); e != nil || !d || got != "https://javdb.com/v/A-01?x=1" {
		t.Fatal(got, d, e)
	}
}

func TestParseList(t *testing.T) {
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(`<div class="movie-list"><div><a class="box" href="/v/ABC"></a><a class="box" href="https://example.org/v/A"></a></div></div><div class="pagination"><a class="pagination-next" href="?page=2"></a></div>`))
	items, next, e := parseList(doc, Default)
	if e != nil || len(items) != 1 || items[0] != "https://javdb.com/v/ABC" || next != "https://javdb.com/censored?page=2" {
		t.Fatal(items, next, e)
	}
	doc, _ = goquery.NewDocumentFromReader(strings.NewReader("<html></html>"))
	if _, _, err := parseList(doc, Default); err == nil {
		t.Fatal("unexpected page accepted")
	}
}

func TestDetail(t *testing.T) {
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(`<div class="video-detail"><h2>示例 标题</h2></div>
 <div class="movie-panel-info"><div class="first-block"><span class="value"> ab-01 </span></div><div class="panel-block"><strong>演員</strong><span class="value"><a>甲</a><i class="female"></i></span></div></div>
 <div id="magnets-content"><div class="item"><div>
 <a href="magnet:?xt=urn:btih:1111111111111111111111111111111111111111"><span class="name">A-U.mp4</span></a>
 <a href="magnet:?xt=urn:btih:2222222222222222222222222222222222222222"><span class="name">A-UC.mp4</span></a>
 <a href="magnet:?xt=urn:btih:2222222222222222222222222222222222222222&amp;dn=abc"><span class="name">A-C.mp4</span></a></div></div></div>`))
	it, err := parseDetail(doc, "https://javdb.com/v/test")
	if err != nil || it.Actors != "甲" || it.Number != "AB-01" || len(it.Links) != 2 || !strings.HasSuffix(it.Links[0], "2222") {
		t.Fatal(it, err)
	}
}
