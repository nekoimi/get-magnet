package javdb

import (
	"bytes"
	"context"
	"errors"
	"image/png"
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
	if model.NormalizeNumber(doc.Find(".movie-panel-info>div.first-block>span.value").First().Text()) != model.NormalizeNumber(number) {
		return nil, errors.New("详情编号变化，已保留原演员")
	}
	return parseActors(doc), nil
}

// Never follow a redirect or pagination link into another actor's list.
func sameList(a, b string) bool {
	return actorRef("", a).ExternalID == actorRef("", b).ExternalID
}

var movieCount = regexp.MustCompile(`^[0-9,]+`)

func profile(doc *goquery.Document, ref model.ActorRef, avatar []byte) *model.ActorProfile {
	heading := doc.Find(".actor-section-name").First()
	ref.Name = strings.TrimSpace(heading.Text())
	if ref.Name == "" {
		return nil
	}
	out := &model.ActorProfile{ActorRef: ref, Aliases: []string{}}
	heading.Parent().Find(".section-meta").Each(func(_ int, s *goquery.Selection) {
		v := strings.TrimSpace(s.Text())
		if v != "" && v != ref.Name && !movieCount.MatchString(v) && len([]rune(v)) <= 120 {
			out.Aliases = append(out.Aliases, v)
		}
	})
	// Ignore missing or blank placeholders. Keep the last good cached portrait.
	if len(avatar) > 0 && len(avatar) <= 256<<10 {
		cfg, err := png.DecodeConfig(bytes.NewReader(avatar))
		if err == nil && cfg.Width <= 512 && cfg.Height <= 512 && cfg.Width >= 24 && cfg.Height >= 24 {
			if img, err := png.Decode(bytes.NewReader(avatar)); err == nil {
				colors := map[uint32]bool{}
				for y := 0; y < cfg.Height; y += 3 {
					for x := 0; x < cfg.Width; x += 3 {
						r, g, b, _ := img.At(x, y).RGBA()
						colors[(r>>8)<<16|(g>>8)<<8|b>>8] = true
					}
					if len(colors) > 64 {
						out.Avatar = avatar
						break
					}
				}
			}
		}
	}
	return out
}
