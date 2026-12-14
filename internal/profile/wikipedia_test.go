package profile

import (
	"os"
	"strings"
	"testing"

	"github.com/nekoimi/get-magnet/internal/model"
)

func TestWikipedia(t *testing.T) {
	site, _ := Resolve(model.Wikipedia)
	av, _ := Resolve("")
	if av.Key != model.AVBase {
		t.Fatal("default changed")
	}
	if _, e := Resolve("unknown"); e == nil {
		t.Fatal("invalid provider")
	}
	for _, bad := range []string{av.URL("甲"), site.base + "Category:人物", site.base + "a%2Fb", site.base + "%2e%2e", site.base + "a%00b", "https://ja.wikipedia.org.evil.test/wiki/a", "http://ja.wikipedia.org/wiki/a"} {
		if _, e := site.Canonical(bad); e == nil {
			t.Fatal(bad)
		}
	}
	if u, e := site.Canonical(site.base + "甲%20(俳優)?oldid=12#abc"); e != nil || u != site.URL("甲_(俳優)") {
		t.Fatal(u, e)
	}
	html := `<head><script>var config={"wgArticleId":42}</script></head>
 <h1 id="firstHeading">甲 (俳優)</h1><table class="infobox">
 <caption><div>こう</div><div>甲</div></caption>
 <tr><th>生年月日</th><td>1992年5月3日（年齢）</td></tr>
 <tr><th>出身地</th><td>大阪府<sup>[1]</sup></td></tr>
 <tr><th>血液型</th><td>AB型</td></tr>
 <tr><th>身長 / 体重</th><td>166.5 cm / 48 kg</td></tr>
 <tr><th>スリーサイズ</th><td>86 - 60 - 88 cm<sup>[22]</sup></td></tr>
 <tr><th>ブラサイズ</th><td>C</td></tr>
 <tr><td><table><tr><th>スリーサイズ</th><td>33 - 22 - 35 in</td></tr></table></td></tr>
 </table><a class="mw-disambig">另一个消歧义链接</a>`
	v, e := site.parse(strings.NewReader(html), site.URL("甲"))
	if e != nil || len(v) != 1 || v[0].ExternalID != 42 || len(v[0].Aliases) != 1 || v[0].Aliases[0] != "甲" {
		t.Fatal(v, e)
	}
	p := v[0].Info
	if p.Height == nil || *p.Height != 166.5 || p.Weight == nil || *p.Weight != 48 || p.Hip == nil || *p.Hip != 88 || p.Cup != "C" || p.Birthday != "1992-05-03" || p.Birthplace != "大阪府" || p.Kana != "こう" || p.BloodType != "AB" {
		t.Fatal(p)
	}
	for _, page := range []string{html + `<div id="disambigbox"></div>`, strings.Replace(html, "infobox", "other", 1)} {
		if v, e = site.parse(strings.NewReader(page), ""); e != nil || len(v) != 0 {
			t.Fatal(v, e)
		}
	}
}
func TestCapturedWikipedia(t *testing.T) {
	path := os.Getenv("WIKI_SAMPLE")
	if path == "" {
		t.Skip("optional public HTML fixture")
	}
	f, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	v, e := parseWiki(f, "")
	if e != nil || len(v) != 1 || v[0].Info.Height == nil || v[0].Info.Hip == nil || v[0].Info.Birthday == "" {
		t.Fatal(v, e)
	}
	t.Log("parsed profile with height, measurements and birthday")
}
