package javdb

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
)

const coverSelector = ".column-video-cover img.video-cover"

func urls(paths ...string) []string {
	base := url.URL{Scheme: "https", Host: "javdb.com"}
	var out []string
	for _, raw := range paths {
		raw = strings.TrimSpace(raw)
		if raw == "" || len(raw) > 2048 {
			continue
		}
		u, e := base.Parse(raw)
		if e == nil && u.Scheme == "https" && u.User == nil && strings.HasPrefix(u.Path, "/covers/") && !slices.Contains(out, u.String()) {
			out = append(out, u.String())
		}
	}
	return out
}
func covers(doc *goquery.Document) []string {
	img := doc.Find(coverSelector).First()
	return urls(img.Closest("a").AttrOr("href", ""), img.AttrOr("data-src", ""), img.AttrOr("src", ""))
}

// Cover refreshes validate the film number even if magnets have disappeared.
func (Source) ReadCover(ctx context.Context, page browser.Page, raw, number string) (model.ImageHints, error) {
	var out model.ImageHints
	entry, err := (Source{}).Validate(raw)
	if err != nil || entry.Kind != "detail" {
		return out, model.ErrImageIdentity
	}
	capture := browser.ElementImage{Selector: coverSelector, MaxBytes: 2 << 20, MetadataOnly: true}
	get := func(raw string, r browser.Rules) (string, string, error) {
		r.Image = &capture
		return page(raw, r)
	}
	doc, err := metadataPage(ctx, get, entry.URL, number)
	if err != nil {
		return out, err
	}
	out.URLs = covers(doc)
	if len(out.URLs) > 0 {
		out.PNG = capture.PNG
	}
	return out, nil
}
