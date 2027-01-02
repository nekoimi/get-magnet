package javdb

import (
	"fmt"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/model"
)

func TestLocalizedPages(t *testing.T) {
	const hd = "magnet:?xt=urn:btih:2222222222222222222222222222222222222222"
	for _, tc := range []struct{ locale, number, actors, quality, next string }{
		{"zh-CN", "番号", "演员", "高清", "下一页"},
		{"zh", "番號", "演員", "高清", "下一頁"},
		{"en", "ID", "Actor(s)", "HD", "Next"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			list, err := goquery.NewDocumentFromReader(strings.NewReader(fmt.Sprintf(`
				<div class="movie-list"><div><a class="box" href="/v/example?locale=%[1]s"></a></div></div>
				<div class="pagination"><a class="pagination-next" href="?locale=%[1]s&amp;page=2">%[2]s</a></div>`, tc.locale, tc.next)))
			if err != nil {
				t.Fatal(err)
			}
			links, next, err := parseList(list, Default)
			if err != nil || len(links) != 1 || links[0] != "https://javdb.com/v/example?locale="+tc.locale || next != "https://javdb.com/censored?locale="+tc.locale+"&page=2&vft=1&vst=2" {
				t.Fatal(links, next, err)
			}
			detail, err := goquery.NewDocumentFromReader(strings.NewReader(fmt.Sprintf(`
				<div class="video-detail"><h2>Example</h2></div>
				<div class="movie-panel-info">
				 <div class="first-block"><strong>%s:</strong><span class="value">ab-01</span></div>
				 <div class="panel-block"><strong>%s:</strong><span class="value"><a class="actor-female">甲</a><a>乙</a></span></div>
				</div>
				<div id="magnets-content"><div class="item"><div>
				 <a href="magnet:?xt=urn:btih:1111111111111111111111111111111111111111">Example</a>
				 <a href="%s"><span class="tag">%s</span></a>
				</div></div></div>`, tc.number, tc.actors, hd, tc.quality)))
			if err != nil {
				t.Fatal(err)
			}
			it, err := parseDetail(detail, links[0])
			if err != nil || it.Number != "AB-01" || len(it.ActorRefs) != 1 || it.ActorRefs[0].Name != "甲" || len(it.Links) != 2 || it.Links[0] != hd {
				t.Fatal(it, err)
			}
		})
	}
}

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
	if e != nil || len(items) != 1 || items[0] != "https://javdb.com/v/ABC" || next != "https://javdb.com/censored?page=2&vft=1&vst=2" {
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
	if err != nil || len(it.ActorRefs) != 1 || it.ActorRefs[0].Name != "甲" || it.Number != "AB-01" || len(it.Links) != 2 || !strings.HasSuffix(it.Links[0], "2222") {
		t.Fatal(it, err)
	}
}

func TestActorLinkClass(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(`
		<div class="video-detail"><h2>Example</h2></div>
		<div class="movie-panel-info">
		  <div class="first-block"><span class="value">EX-01</span></div>
		  <div class="panel-block"><strong>Actor(s):</strong><span class="value">
		    <a class="actor-female">甲</a><a>乙</a><a class="actor-female">丙</a>
		  </span></div>
		</div>
		<div id="magnets-content"><div class="item"><div>
		  <a href="magnet:?xt=urn:btih:1111111111111111111111111111111111111111">HD</a>
		</div></div></div>`))
	if err != nil {
		t.Fatal(err)
	}
	it, err := parseDetail(doc, "https://javdb.com/v/example")
	if err != nil || len(it.ActorRefs) != 2 || it.ActorRefs[0].Name != "甲" || it.ActorRefs[1].Name != "丙" {
		t.Fatal(it.ActorRefs, err)
	}
}

func TestDetailFallback(t *testing.T) {
	const normal = "magnet:?xt=urn:btih:1111111111111111111111111111111111111111"
	const hd = "magnet:?xt=urn:btih:2222222222222222222222222222222222222222"
	for _, tc := range []struct{ high, want string }{
		{"ed2k://example", normal},
		{hd, hd},
	} {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(`
			<div class="video-detail"><h2>Example</h2></div>
			<div class="movie-panel-info"><div class="first-block"><span class="value">EX-01</span></div></div>
			<div id="magnets-content"><div class="item"><div>
			  <a href="` + normal + `">Example</a>
			  <a href="` + tc.high + `"><span class="tag">HD</span></a>
			</div></div></div>`))
		if err != nil {
			t.Fatal(err)
		}
		it, err := parseDetail(doc, "https://javdb.com/v/example")
		if err != nil || len(it.Links) == 0 || it.Links[0] != tc.want || it.Links[len(it.Links)-1] != normal {
			t.Fatal(it.Links, err)
		}
	}
}

func TestActorIdentities(t *testing.T) {
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(`<div class="movie-panel-info"><div class="panel-block"><span class="value">
 <a class="actor-female" href="/actors/Ab-1?locale=en">甲</a>
 <a href="https://javdb.com/actors/Ab-1/">别名</a><i class="female"></i>
 <a href="/actors/B_2">甲</a><i class="female"></i>
 <a class="actor-female" href="https://example.com/actors/Ab-1">乙</a>
 <a href="/actors/C">无标记</a>
 </span></div></div>`))
	a := parseActors(doc)
	if len(a) != 3 || a[0].ExternalID != "Ab-1" || a[0].URL != "https://javdb.com/actors/Ab-1" || a[1].ExternalID != "B_2" || a[2].Name != "乙" || a[2].URL != "" {
		t.Fatal(a)
	}
}

func TestSoloEvidence(t *testing.T) {
	for _, extra := range []string{"", `<a href="/actors/other">乙</a>`, `<span class="more"></span>`, "、乙"} {
		d, _ := goquery.NewDocumentFromReader(strings.NewReader(`<div class="movie-panel-info"><div class="panel-block"><span class="value"><a class="actor-female" href="/actors/solo">甲</a>` + extra + `</span></div></div>`))
		it, _ := parseDetail(d, Default)
		if it.CompleteCast != (extra == "") {
			t.Fatal(extra, it)
		}
	}
}

func TestStrictMagnetTags(t *testing.T) {
	const first = "magnet:?xt=urn:btih:1111111111111111111111111111111111111111"
	const second = "magnet:?xt=urn:btih:2222222222222222222222222222222222222222"
	for _, lang := range [][2]string{{"高清", "字幕"}, {"高畫質", "中文字幕"}, {"HD", "Subtitle"}} {
		html := fmt.Sprintf(`<div class="video-detail"><h2>Example</h2></div>
	<div class="movie-panel-info"><div class="first-block"><span class="value">EX-01</span></div></div>
	<div id="magnets-content"><div class="item"><div>
	<a href="%[1]s"><span class="name">HD-CNSUB-UC.mp4</span><span class="tag">%[3]s</span></a>
	<a href="%[1]s"><span class="tag">%[4]s</span></a>
	<a href="%[2]s"><span class="tag">%[3]s</span><span class="tag">%[4]s</span></a>
	<a href="ed2k://x"><span class="tag">%[3]s</span><span class="tag">%[4]s</span></a>
	</div></div></div>`, first, second, lang[0], lang[1])
		doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
		it, e := parseDetail(doc, Default)
		if e != nil || len(it.Links) != 2 || it.Links[0] != second || it.LinkDetails[strings.Repeat("1", 40)].Subtitle || !it.LinkDetails[strings.Repeat("2", 40)].Subtitle {
			t.Fatal(it, e)
		}
	}
}

func TestMagnetHintsAndEmptyDetails(t *testing.T) {
	d, _ := goquery.NewDocumentFromReader(strings.NewReader(`<div class="movie-list"><div><a class="box" href="/v/one?locale=en"><span class="tag">CnSub DL</span></a></div></div>`))
	hints := map[string]bool{}
	_, _, e := parseListWithHints(d, Default, hints)
	if e != nil || !hints["/v/one"] {
		t.Fatal(hints, e)
	}
	for _, tc := range []struct {
		fragment string
		want     error
	}{
		{`<div class="empty"></div>`, model.ErrNoMagnets},
		{`<div class="item"><div><a href="ed2k://x">HD</a></div></div>`, model.ErrNoMagnets},
		{`<div>unknown layout</div>`, model.ErrInvalid},
	} {
		doc, _ := goquery.NewDocumentFromReader(strings.NewReader(`<div class="video-detail"><h2>Example</h2></div>
	<div class="movie-panel-info"><div class="first-block"><span class="value">EX-01</span></div></div>
	<div id="magnets-content">` + tc.fragment + `</div>`))
		if _, e = parseDetail(doc, Default); e != tc.want {
			t.Fatal(e)
		}
	}
}
