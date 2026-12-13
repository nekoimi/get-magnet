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

var actorPath = regexp.MustCompile(`^/actors/([a-zA-Z0-9_-]+)/?$`)

// Accept only links from this site and remove locale, sorting and tracking.
func actorRef(name, href string) model.ActorRef {
	ref := model.ActorRef{Name: strings.TrimSpace(name)}
	base := url.URL{Scheme: "https", Host: "javdb.com"}
	u, err := base.Parse(strings.TrimSpace(href))
	if err != nil || u.Scheme != base.Scheme || u.Host != base.Host || u.User != nil || u.RawPath != "" {
		return ref
	}
	matches := actorPath.FindStringSubmatch(u.Path)
	if matches == nil {
		return ref
	}
	ref.ExternalID = matches[1]
	ref.URL = "https://javdb.com/actors/" + ref.ExternalID
	return ref
}

func parseActors(doc *goquery.Document) []model.ActorRef {
	var actors []model.ActorRef
	seen := map[string]bool{}
	doc.Find(".movie-panel-info .panel-block span.value a").Each(func(_ int, a *goquery.Selection) {
		if !a.HasClass("actor-female") && !a.Next().HasClass("female") {
			return
		}
		ref := actorRef(a.Text(), a.AttrOr("href", ""))
		key := ref.URL
		if key == "" {
			key = "name:" + ref.Name
		}
		if ref.Name != "" && !seen[key] {
			actors = append(actors, ref)
			seen[key] = true
		}
	})
	return actors
}

// Backfill does not depend on whether links on an older page are still available.
func (Source) ReadActors(ctx context.Context, page browser.Page, raw, number string) ([]model.ActorRef, error) {
	metadata := func(raw string, r browser.Rules) (string, string, error) {
		r.Selector = ".movie-panel-info>div.first-block>span.value"
		return page(raw, r)
	}
	doc, err := load(ctx, metadata, raw, true)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(strings.TrimSpace(doc.Find(".movie-panel-info>div.first-block>span.value").First().Text()), number) {
		return nil, errors.New("详情编号变化，已保留原演员")
	}
	return parseActors(doc), nil
}
