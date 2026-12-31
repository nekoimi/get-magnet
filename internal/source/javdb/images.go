package javdb

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
)

const coverSelector = ".column-video-cover img.video-cover"
const avatarSelector = `.actor-avatar .avatar[style*="/avatars/"], .actor-avatar img[src*="/avatars/"]`

var background = regexp.MustCompile(`url\(\s*['"]?([^'")\s]+)`)

func urls(paths ...string) []string {
	base := url.URL{Scheme: "https", Host: "javdb.com"}
	var out []string
	for _, raw := range paths {
		raw = strings.TrimSpace(raw)
		if raw == "" || len(raw) > 2048 {
			continue
		}
		u, e := base.Parse(raw)
		if e == nil && u.Scheme == "https" && u.User == nil && (strings.HasPrefix(u.Path, "/covers/") || strings.HasPrefix(u.Path, "/avatars/")) && !slices.Contains(out, u.String()) {
			out = append(out, u.String())
		}
	}
	return out
}
func covers(doc *goquery.Document) []string {
	img := doc.Find(coverSelector).First()
	return urls(img.Closest("a").AttrOr("href", ""), img.AttrOr("data-src", ""), img.AttrOr("src", ""))
}
func portraits(doc *goquery.Document) []string {
	// A lazy image may still have a placeholder in src. Keep the screenshot
	// selector limited to elements already displaying an avatar URL.
	img := doc.Find(avatarSelector + `, .actor-avatar img[data-src*="/avatars/"]`).First()
	style := background.FindStringSubmatch(img.AttrOr("style", ""))
	var bg string
	if len(style) > 1 {
		bg = style[1]
	}
	return urls(bg, img.AttrOr("data-src", ""), img.AttrOr("src", ""))
}

// Backfill only needs the identity block, even if a page has lost all magnets.
func (Source) ReadImage(ctx context.Context, page browser.Page, raw, identity string, avatar bool) (model.ImageHints, error) {
	var out model.ImageHints
	entry, e := (Source{}).Validate(raw)
	if e != nil || (avatar && (entry.Kind != "actor" || actorRef("", raw).ExternalID != identity)) || (!avatar && entry.Kind != "detail") {
		return out, model.ErrImageIdentity
	}
	capture := browser.ElementImage{Selector: coverSelector, MaxBytes: 2 << 20, MetadataOnly: true}
	if avatar {
		capture.Selector = avatarSelector
	}
	get := func(raw string, r browser.Rules) (string, string, error) {
		r.Image = &capture
		if avatar {
			r.Selector = ".actor-section-name"
		}
		return page(raw, r)
	}
	var doc *goquery.Document
	if avatar {
		doc, e = load(ctx, get, entry.URL, false)
		if e == nil && strings.TrimSpace(doc.Find(".actor-section-name").First().Text()) == "" {
			return out, errors.New("未识别演员主页")
		}
		if e == nil {
			out.URLs = portraits(doc)
		}
	} else {
		doc, e = metadataPage(ctx, get, entry.URL, identity)
		if e == nil {
			out.URLs = covers(doc)
		}
	}
	if e != nil {
		return out, e
	}
	if len(out.URLs) > 0 {
		out.PNG = capture.PNG
	}
	return out, nil
}
