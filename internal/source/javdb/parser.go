package javdb

import (
	"errors"
	"net/url"
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/model"
)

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
		if err != nil || d != detail || (!detail && !sameList(raw, v)) {
			return ""
		}
		return v
	}
	var links []string
	actorList := actorRef("", raw).ExternalID != ""
	recognized := false
	doc.Find(".movie-list>div>a.box").Each(func(_ int, s *goquery.Selection) {
		if v := resolve(s, true); v != "" {
			recognized = true
			// Actor filmographies also include entries with no available links.
			// Only skip an explicitly empty tag group. Keep unknown layouts.
			if actorList {
				tags := s.Find(".tags.has-addons")
				if tags.Length() > 0 && tags.Find(".tag").Length() == 0 && strings.TrimSpace(tags.Text()) == "" {
					return
				}
			}
			links = append(links, v)
		}
	})
	if !recognized && doc.Find(".movie-list .empty, .movie-list .no-results").Length() == 0 {
		return nil, "", errors.New("未识别列表，请检查页面结构")
	}
	next := doc.Find(".pagination>a.pagination-next[href]").First()
	target := resolve(next, false)
	if next.Length() > 0 && target == "" {
		return nil, "", errors.New("下一页地址不受支持")
	}
	return links, target, nil
}

func parseDetail(doc *goquery.Document, raw string) (model.Item, error) {
	it := model.Item{URL: raw}
	it.Title = strings.Join(strings.Fields(doc.Find("div.video-detail > h2").First().Text()), " ")
	it.Number = strings.ToUpper(strings.TrimSpace(doc.Find(".movie-panel-info>div.first-block>span.value").First().Text()))
	it.ActorRefs = parseActors(doc)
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
	it.Links = model.UniqueLinks(it.Links)
	if len(it.Links) == 0 {
		it.Links = model.UniqueLinks(hd)
	}
	// The only HD entry can be an ED2K link. Keep eligible magnets in
	// page order when neither of the preferred groups contains one.
	if len(it.Links) == 0 {
		it.Links = model.UniqueLinks(other)
	}
	if it.Title == "" || it.Number == "" || len(it.Links) == 0 {
		return it, model.ErrInvalid
	}
	return it, nil
}
