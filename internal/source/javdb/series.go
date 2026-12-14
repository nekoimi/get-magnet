package javdb

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
)

var seriesPath = regexp.MustCompile(`^/series/([a-zA-Z0-9_-]+)/?$`)

// An empty slice indicates an inspected page with no series. Nil leaves it pending.
func parseSeries(doc *goquery.Document) ([]model.SeriesRef, error) {
	panel := doc.Find(".movie-panel-info")
	studio := strings.TrimSpace(panel.Find(".panel-block .value a[href*='/makers/']").First().Text())
	refs := []model.SeriesRef{}
	seen := map[string]bool{}
	base := url.URL{Scheme: "https", Host: "javdb.com"}
	invalid := false
	panel.Find(".panel-block").Each(func(_ int, block *goquery.Selection) {
		label := strings.ToLower(strings.Trim(strings.TrimSpace(block.Find("strong").First().Text()), " :："))
		marked := label == "series" || label == "系列" || label == "シリーズ"
		found := false
		block.Find(".value a").Each(func(_ int, a *goquery.Selection) {
			href := strings.TrimSpace(a.AttrOr("href", ""))
			u, e := base.Parse(href)
			if e != nil || u.Host != base.Host || u.Scheme != base.Scheme || u.User != nil || u.RawPath != "" {
				return
			}
			id := seriesPath.FindStringSubmatch(u.Path)
			name := strings.TrimSpace(a.Text())
			if id == nil || name == "" {
				return
			}
			found = true
			if seen[id[1]] {
				return
			}
			seen[id[1]] = true
			refs = append(refs, model.SeriesRef{ExternalID: id[1], Name: name, URL: "https://javdb.com/series/" + id[1], Studio: studio})
		})
		if marked && !found {
			invalid = true
		}
	})
	if invalid || panel.Find(".panel-block .value").Length() == 0 {
		return nil, errors.New("未识别系列信息，保留原关联")
	}
	return refs, nil
}

func (Source) ReadSeries(ctx context.Context, page browser.Page, raw, number string) ([]model.SeriesRef, error) {
	doc, err := metadataPage(ctx, page, raw, number)
	if err != nil {
		return nil, err
	}
	return parseSeries(doc)
}
