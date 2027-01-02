package javdb

import (
	"errors"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/model"
)

func parseList(doc *goquery.Document, raw string) ([]string, string, error) {
	return parseListWithHints(doc, raw, nil)
}

func parseListWithHints(doc *goquery.Document, raw string, hints map[string]bool) ([]string, string, error) {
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
		if !detail {
			// Relative links such as ?page=2 replace the entire query. Restore
			// omitted filters, including multi-select values, only on list pages.
			q, err := url.ParseQuery(target.RawQuery)
			if err != nil {
				return ""
			}
			for key, values := range base.Query() {
				if key != "page" && !q.Has(key) {
					q[key] = values
				}
			}
			target.RawQuery = q.Encode()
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
			if hints != nil {
				key, _ := (Source{}).Identity(v)
				s.Find(".tag").Each(func(_ int, tag *goquery.Selection) {
					switch strings.ToUpper(strings.TrimSpace(tag.Text())) {
					case "含中字磁链", "含中字磁鏈", "CNSUB DL":
						hints[key] = true
					}
				})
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
	it := model.Item{URL: raw, CoverURLs: covers(doc)}
	it.Title = strings.Join(strings.Fields(doc.Find("div.video-detail > h2").First().Text()), " ")
	it.RawNumber = strings.TrimSpace(doc.Find(".movie-panel-info>div.first-block>span.value").First().Text())
	it.Number = strings.ToUpper(it.RawNumber)
	it.LinkDetails = map[string]model.LinkInfo{}
	it.Metadata, it.Extra = filmFields(doc)
	it.ActorRefs = parseActors(doc)
	// Defer ambiguous metadata to backfill without losing the rest of the film.
	it.SeriesRefs, _ = parseSeries(doc)
	// A filtered actor list alone cannot establish a solo credit.
	if len(it.ActorRefs) == 1 && it.ActorRefs[0].ExternalID != "" {
		panel := doc.Find(".movie-panel-info .panel-block span.value").FilterFunction(func(_ int, s *goquery.Selection) bool { return s.Find("a[href*='/actors/']").Length() > 0 })
		it.CompleteCast = panel.Length() == 1 && panel.Find("a").Length() == 1 && strings.TrimSpace(panel.Text()) == it.ActorRefs[0].Name && panel.Find("[hidden],.more,.is-hidden").Length() == 0
	}
	parseMagnets(doc, &it)
	it.MagnetsChecked = true
	// JavDB uses /tags?… for censored works and /tags/{section}?… for other sections.
	it.Censored = doc.Find(".movie-panel-info a[href^='/tags?']").Length() > 0
	if it.Title == "" || it.Number == "" {
		return it, model.ErrInvalid
	}
	if len(it.Links) == 0 {
		if doc.Find("#magnets-content .empty, #magnets-content a[href^='ed2k:'], #magnets-content a[href^='magnet:']").Length() > 0 {
			return it, model.ErrNoMagnets
		}
		return it, model.ErrInvalid
	}
	return it, nil
}
