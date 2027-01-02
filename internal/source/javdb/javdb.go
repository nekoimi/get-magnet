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

// Match movie sections independently of the site's changing filter names.
const listPattern = "^/((censored|uncensored|western|amateur|fc2|search|tags|rankings|movies|categories|genres)(/[a-zA-Z0-9_-]+)*" +
	"|(makers|publishers|labels|directors|video_codes|lists|channels|studios)/[a-zA-Z0-9_-]+)/?$"

var listPath = regexp.MustCompile(listPattern)

const description = "可粘贴 https://javdb.com 的搜索结果、标签、片商、排行等影片列表地址（含筛选参数），也支持演员作品、系列和影片详情"

func Entry(raw string) (string, bool, error) {
	entry, err := (Source{}).Validate(raw)
	return entry.URL, entry.Kind == "detail", err
}

type Source struct{}

func (Source) Info() source.Info {
	return source.Info{AutoCategory: true, SeriesTasks: true, Key: "javdb", Name: "JavDB", Description: description}
}

func (Source) Validate(raw string) (source.Entry, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	invalid := errors.New("请使用 https://javdb.com 下的影片列表、搜索结果或详情地址，可带筛选参数")
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.Host != "javdb.com" || u.User != nil || u.RawPath != "" {
		return source.Entry{}, invalid
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return source.Entry{}, errors.New("JavDB 查询参数格式错误，请复制完整地址")
	}
	var kind string
	switch {
	case detailPath.MatchString(u.Path):
		kind = "detail"
	case actorPath.MatchString(u.Path):
		kind = "actor"
	case seriesPath.MatchString(u.Path):
		kind = "series"
	case listPath.MatchString(u.Path):
		kind = "list"
	default:
		return source.Entry{}, invalid
	}
	censored := strings.TrimSuffix(u.Path, "/") == "/censored"
	if censored && len(query["vft"]) > 1 {
		return source.Entry{}, errors.New("JavDB 列表只能指定一个 vft 筛选值")
	}
	return source.Entry{
		URL:      "https://javdb.com" + model.Path(u),
		Kind:     kind,
		Censored: censored,
		LTXList:  isLTXList(u),
	}, nil
}

func isLTXList(u *url.URL) bool {
	return strings.TrimSuffix(u.Path, "/") == "/censored" && u.Query().Get("vft") == "7"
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

// Pagination and redirects may change the query but must stay on this list.
func sameList(a, b string) bool {
	x, err := url.Parse(a)
	if err != nil {
		return false
	}
	y, err := url.Parse(b)
	if err != nil || strings.TrimSuffix(x.Path, "/") != strings.TrimSuffix(y.Path, "/") {
		return false
	}
	// Do not apply LTX list evidence after a redirect to the general feed.
	return isLTXList(x) == isLTXList(y)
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
	doc, e := load(ctx, page, raw, false)
	if e != nil {
		return source.ListResult{}, e
	}
	hints := make(map[string]bool)
	links, next, e := parseListWithHints(doc, raw, hints)
	return source.ListResult{Details: links, NextURL: next, SubtitleHints: hints}, e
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
		return nil, model.ErrImageIdentity
	}
	return doc, nil
}
