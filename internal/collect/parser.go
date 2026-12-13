package collect

import (
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/store"
)

const Default = "https://javdb.com/censored?vft=2&vst=2"
const Alternate = "https://javdb.com/censored?vft=2&vst=1"

var detailPath = regexp.MustCompile("^/v/[a-zA-Z0-9_-]+/?$")

func Entry(raw string) (string, bool, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.Host != "javdb.com" || u.User != nil || u.RawPath != "" || (!detailPath.MatchString(u.Path) && strings.TrimSuffix(u.Path, "/") != "/censored") {
		return "", false, errors.New("仅支持 https://javdb.com/censored 列表或 /v/ 详情地址")
	}
	return "https://javdb.com" + store.Path(u), detailPath.MatchString(u.Path), nil
}

func parseList(doc *goquery.Document, raw string) ([]string, string, error) {
	base, _ := url.Parse(raw)
	resolve := func(s *goquery.Selection, detail bool) string {
		href, _ := s.Attr("href")
		if href == "" {
			return ""
		}
		target, err := base.Parse(href)
		if err != nil {
			return ""
		}
		v, d, err := Entry(target.String())
		if err != nil || d != detail {
			return ""
		}
		return v
	}
	var links []string
	doc.Find(".movie-list>div>a.box").Each(func(_ int, s *goquery.Selection) {
		if v := resolve(s, true); v != "" {
			links = append(links, v)
		}
	})
	if len(links) == 0 && doc.Find(".movie-list .empty, .movie-list .no-results").Length() == 0 {
		return nil, "", errors.New("未识别列表，请检查页面结构")
	}
	next := doc.Find(".pagination>a.pagination-next[href]").First()
	target := resolve(next, false)
	if next.Length() > 0 && target == "" {
		return nil, "", errors.New("下一页地址不受支持")
	}
	return links, target, nil
}

func parseDetail(doc *goquery.Document, raw string) (store.Item, error) {
	it := store.Item{Origin: "JavDB", URL: raw}
	it.Title = strings.Join(strings.Fields(doc.Find("div.video-detail > h2").First().Text()), " ")
	it.Number = strings.ToUpper(strings.TrimSpace(doc.Find(".movie-panel-info>div.first-block>span.value").First().Text()))
	var actors []string
	// Both generations of actor markers are independent of the UI locale.
	doc.Find(".movie-panel-info .panel-block span.value a").Each(func(_ int, a *goquery.Selection) {
		if a.HasClass("actor-female") || a.Next().HasClass("female") {
			if name := strings.TrimSpace(a.Text()); name != "" {
				actors = append(actors, name)
			}
		}
	})
	it.Actors = strings.Join(actors, ", ")
	type candidate struct {
		rank int
		link string
	}
	var ranked []candidate
	var hd, other []string
	doc.Find("#magnets-content>.item>div>a").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		other = append(other, href)
		name := strings.ToUpper(a.Find("span.name").Text())
		for i, key := range []string{"-UC.", "-C.", "-U.", "-UNCENSORED-HD.", "-AI."} {
			if strings.Contains(name, key) {
				ranked = append(ranked, candidate{i, href})
				break
			}
		}
		text := strings.ToUpper(a.Text())
		if strings.Contains(text, "高清") || strings.Contains(text, "高畫質") || strings.Contains(text, "HD") {
			hd = append(hd, href)
		}
	})
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].rank < ranked[j].rank })
	for _, c := range ranked {
		it.Links = append(it.Links, c.link)
	}
	it.Links = store.UniqueLinks(it.Links)
	if len(it.Links) == 0 {
		it.Links = store.UniqueLinks(hd)
	}
	// The only HD entry can be an ED2K link. Keep eligible magnets in
	// page order when neither of the preferred groups contains one.
	if len(it.Links) == 0 {
		it.Links = store.UniqueLinks(other)
	}
	if it.Title == "" || it.Number == "" || len(it.Links) == 0 {
		return it, store.ErrInvalid
	}
	return it, nil
}
