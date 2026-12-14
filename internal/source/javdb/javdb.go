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
	"github.com/nekoimi/get-magnet/internal/source"
)

const Default = "https://javdb.com/censored?vft=1&vst=2"

var detailPath = regexp.MustCompile("^/v/[a-zA-Z0-9_-]+/?$")

func Entry(raw string) (string, bool, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.Host != "javdb.com" || u.User != nil || u.RawPath != "" || (!detailPath.MatchString(u.Path) && !actorPath.MatchString(u.Path) && strings.TrimSuffix(u.Path, "/") != "/censored") {
		return "", false, errors.New("仅支持 JavDB 的 /censored 列表、/actors/ 演员主页和 /v/ 详情地址")
	}
	return "https://javdb.com" + model.Path(u), detailPath.MatchString(u.Path), nil
}

type Source struct{}

func (Source) Info() source.Info {
	return source.Info{AutoCategory: true, Key: "javdb", Name: "JavDB", Description: "支持 /censored 列表、/actors/ 演员主页和 /v/ 详情地址"}
}

func (Source) Validate(raw string) (source.Entry, error) {
	u, d, e := Entry(raw)
	kind := "list"
	if d {
		kind = "detail"
	} else if actorRef("", u).ExternalID != "" {
		kind = "actor"
	}
	return source.Entry{URL: u, Kind: kind, Censored: kind == "list"}, e
}

func (Source) Identity(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Del("locale")
	u.RawQuery = q.Encode()
	return model.Path(u), nil
}

func load(ctx context.Context, page browser.Page, raw string, detail bool) (*goquery.Document, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	html, final, err := page(raw, rules(detail))
	if err != nil {
		return nil, err
	}
	if _, d, e := Entry(final); e != nil || d != detail || (!detail && !sameList(raw, final)) {
		return nil, errors.New("页面跳转到非预期地址，请检查登录状态")
	}
	return goquery.NewDocumentFromReader(strings.NewReader(html))
}

func (Source) List(ctx context.Context, page browser.Page, raw string) (source.ListResult, error) {
	ref := actorRef("", raw)
	var capture browser.ElementImage
	u, err := url.Parse(raw)
	if err != nil {
		return source.ListResult{}, err
	}
	n := u.Query().Get("page")
	if ref.ExternalID != "" && (n == "" || n == "1") {
		original := page
		capture.Selector = `.actor-avatar .avatar[style*="/avatars/"]`
		page = func(raw string, r browser.Rules) (string, string, error) {
			r.Image = &capture
			return original(raw, r)
		}
	}
	doc, e := load(ctx, page, raw, false)
	if e != nil {
		return source.ListResult{}, e
	}
	hints := make(map[string]bool)
	links, next, e := parseListWithHints(doc, raw, hints)
	result := source.ListResult{Details: links, NextURL: next, SubtitleHints: hints}
	if ref.ExternalID != "" {
		result.Profile = profile(doc, ref, capture.PNG)
	}
	return result, e
}

func (Source) Detail(ctx context.Context, page browser.Page, raw string) (model.Item, error) {
	doc, e := load(ctx, page, raw, true)
	if e != nil {
		return model.Item{}, e
	}
	return parseDetail(doc, raw)
}

func metadataPage(ctx context.Context, page browser.Page, raw, number string) (*goquery.Document, error) {
	metadata := func(raw string, r browser.Rules) (string, string, error) {
		r.Selector = ".movie-panel-info>div.first-block>span.value"
		return page(raw, r)
	}
	doc, err := load(ctx, metadata, raw, true)
	if err != nil {
		return nil, err
	}
	if model.NormalizeNumber(number) == "" || model.NormalizeNumber(doc.Find(".movie-panel-info>div.first-block>span.value").First().Text()) != model.NormalizeNumber(number) {
		return nil, errors.New("详情编号变化，已保留原关联")
	}
	return doc, nil
}
