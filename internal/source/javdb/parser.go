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
	it.RawNumber = strings.TrimSpace(doc.Find(".movie-panel-info>div.first-block>span.value").First().Text())
	it.Number = strings.ToUpper(it.RawNumber)
	it.LinkDetails = map[string]model.LinkInfo{}
	it.ActorRefs = parseActors(doc)
	// A filtered actor list alone cannot establish a solo credit.
	if len(it.ActorRefs) == 1 && it.ActorRefs[0].ExternalID != "" {
		panel := doc.Find(".movie-panel-info .panel-block span.value").FilterFunction(func(_ int, s *goquery.Selection) bool { return s.Find("a[href*='/actors/']").Length() > 0 })
		it.CompleteCast = panel.Length() == 1 && panel.Find("a").Length() == 1 && strings.TrimSpace(panel.Text()) == it.ActorRefs[0].Name && panel.Find("[hidden],.more,.is-hidden").Length() == 0
	}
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
		info := model.LinkInfo{Name: strings.TrimSpace(a.Find("span.name").Text()), Size: strings.TrimSpace(a.Find(".meta").Text()), Subtitle: strings.Contains(text, "字幕") || strings.Contains(text, "CNSUB") || strings.Contains(text, "-C.") || strings.Contains(text, "-UC.")}
		if strings.Contains(text, "高清") || strings.Contains(text, "高畫質") || strings.Contains(text, "HD") {
			hd = append(hd, href)
			info.HD = true
		}
		if key := model.LinkHash(href); key != "" {
			if old, exists := it.LinkDetails[key]; exists {
				info.HD = old.HD || info.HD
				info.Subtitle = old.Subtitle || info.Subtitle
				if old.Name != "" {
					info.Name = old.Name
				}
				if old.Size != "" {
					info.Size = old.Size
				}
			}
			it.LinkDetails[key] = info
		}
	})
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].rank < ranked[j].rank })
	for _, c := range ranked {
		it.Links = append(it.Links, c.link)
	}
	// Preserve the preferred order while retaining alternative hashes.
	it.Links = model.UniqueLinks(append(append(it.Links, hd...), other...))
	if it.Title == "" || it.Number == "" || len(it.Links) == 0 {
		return it, model.ErrInvalid
	}
	return it, nil
}
