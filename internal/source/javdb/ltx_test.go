package javdb

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
)

func TestLTXLinks(t *testing.T) {
	const normal = "magnet:?xt=urn:btih:1111111111111111111111111111111111111111"
	const tagged = "ed2k://|file|277DCV-199_restored.mp4|123|22222222222222222222222222222222|/"
	const named = "ed2k://|file|video.mp4|456|33333333333333333333333333333333|/"
	const dn = "magnet:?xt=urn:btih:4444444444444444444444444444444444444444&dn=demo%20ltx"
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(`<div id="magnets-content">
 <div class="item"><div><a href="` + normal + `"><span class="name">normal.mp4</span><span class="tag">HD</span><span class="tag">字幕</span></a></div></div>
 <div class="item"><div><a href="` + tagged + `"><span class="name">avfan09.com@277DCV-199_restored.mp4</span></a>
 <span class="tag">LTX</span><span class="tag">ED2K</span><span class="tag">高清</span></div></div>
 <div class="item"><div><a href="` + named + `"><span class="name">avfan09.com@STARS-533_Jasna-LTX.mp4</span></a></div></div>
 <div class="item"><div><a href="` + dn + `"></a></div></div>
 <div class="item"><div><a href="` + named + `"><span class="tag">高清</span></a></div></div>
 </div>`))
	it := model.Item{LinkDetails: map[string]model.LinkInfo{}}
	parseMagnets(doc, &it)
	if len(it.Links) != 4 || it.Links[0] != tagged || it.Links[3] != normal {
		t.Fatal(it.Links)
	}
	for _, link := range it.Links {
		info := it.LinkDetails[model.LinkHash(link)]
		if info.LTX != (link != normal) || info.HD != (link == tagged || link == normal) {
			t.Fatal(link, info)
		}
	}
}

func TestLTXList(t *testing.T) {
	const raw = "https://javdb.com/censored?vft=7"
	src := Source{}
	for _, url := range []string{raw, raw + "&vst=2", Default, "https://javdb.com/v/abc?vft=7"} {
		entry, err := src.Validate(url)
		if err != nil || entry.LTXList != strings.HasPrefix(url, raw) {
			t.Fatal(entry, err)
		}
	}
	final, next := raw, "?page=2"
	if _, err := src.Validate(raw + "&vft=1"); err == nil {
		t.Fatal("ambiguous LTX filter")
	}
	fetch := func(string, browser.Rules) (string, string, error) {
		return `<div class="movie-list"><div><a class="box" href="/v/test"></a></div></div>
 <div class="pagination"><a class="pagination-next" href="` + next + `"></a></div>`, final, nil
	}
	list, err := src.List(t.Context(), fetch, raw)
	if err != nil || list.NextURL != "https://javdb.com/censored?page=2&vft=7" {
		t.Fatal(list, err)
	}
	next = "?page=2&vft=1"
	if _, err = src.List(t.Context(), fetch, raw); err == nil {
		t.Fatal("accepted non-LTX pagination")
	}
	final, next = Default, "?page=2"
	if _, err = src.List(t.Context(), fetch, raw); err == nil {
		t.Fatal("accepted non-LTX redirect")
	}
}
