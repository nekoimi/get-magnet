// Package metadata enriches existing records. A search result alone never proves identity.
package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/source/avbase"
)

var (
	ErrNumber      = errors.New("来源缺少明确作品编号、编号不符或存在多个候选")
	ErrUnsupported = errors.New("该来源暂不支持此编号")
	ErrMissing     = errors.New("来源暂无作品资料")
	ErrLimited     = errors.New("来源限制访问，已停止此批次")
)
var studios = map[string]string{"SONE": "s1s1s1.com", "MIDA": "moodyz.com", "JUQ": "madonna-av.com", "JUR": "madonna-av.com", "IPZZ": "ideapocket.com", "PRED": "premium-beauty.com", "KAWD": "kawaiikawaii.jp"}

func OfficialPrefixes() []string {
	result := make([]string, 0, len(studios))
	for k := range studios {
		result = append(result, k)
	}
	return result
}

var simple = regexp.MustCompile(`^([A-Z]+)-[0-9]+$`)
var duration = regexp.MustCompile(`^(\d+)\s*分(?:間)?$`)

type Client struct {
	Transport http.RoundTripper
	last      time.Time
}

// Calls are serialized by the application runner.
func (c *Client) fetch(ctx context.Context, raw string) (*goquery.Document, error) {
	if wait := time.Until(c.last.Add(time.Second)); wait > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
	c.last = time.Now()
	client := http.Client{Timeout: 15 * time.Second, Transport: c.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if e != nil {
		return nil, e
	}
	res, e := client.Do(req)
	if e != nil {
		return nil, errors.New("无法连接资料来源")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 404:
		return nil, ErrMissing
	case 403, 401, 429:
		return nil, ErrLimited
	case 200:
	default:
		return nil, fmt.Errorf("资料来源 HTTP %d", res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 4<<20+1))
	if e != nil || len(b) > 4<<20 {
		return nil, errors.New("来源页面过大或读取失败")
	}
	return goquery.NewDocumentFromReader(strings.NewReader(string(b)))
}

func (c *Client) Lookup(ctx context.Context, provider, number string) (model.FilmSource, error) {
	x := model.FilmSource{Provider: provider, Fields: model.FilmFields{}, Extra: map[string]string{}}
	m := simple.FindStringSubmatch(number)
	if m == nil {
		return x, ErrUnsupported
	}
	x.Key = number
	switch provider {
	case "official":
		host := studios[m[1]]
		if host == "" {
			return x, ErrUnsupported
		}
		x.URL = "https://" + host + "/works/detail/" + strings.ReplaceAll(number, "-", "")
	case "sod":
		if !strings.HasPrefix(m[1], "SD") {
			return x, ErrUnsupported
		}
		x.URL = "https://ec.sod.co.jp/prime/videos/?id=" + number
	default:
		return x, ErrUnsupported
	}
	d, e := c.fetch(ctx, x.URL)
	if e != nil {
		return x, e
	}
	return parseStudio(d, x, number)
}

func parseStudio(d *goquery.Document, x model.FilmSource, number string) (model.FilmSource, error) {
	x.Title = strings.TrimSpace(d.Find("h1,p.product_title").First().Text())
	var ids []string
	d.Find(".item > .th, #v_introduction tr > td:first-child").Each(func(_ int, h *goquery.Selection) {
		val := h.Next()
		text := strings.TrimSpace(val.Text())
		var lines []string
		val.Find("p,a").Each(func(_ int, s *goquery.Selection) {
			if s.Find("a").Length() == 0 {
				lines = append(lines, strings.TrimSpace(s.Text()))
			}
		})
		switch strings.TrimSpace(h.Text()) {
		case "品番", "作品番号":
			if val.Find("p").Length() == 0 {
				ids = append(ids, text)
			}
			val.Find("p").Each(func(_ int, p *goquery.Selection) {
				label := strings.TrimSpace(p.Find("span").Text())
				if label == "" || label == "DVD" {
					p = p.Clone()
					p.Find("span").Remove()
					ids = append(ids, strings.TrimSpace(p.Text()))
				}
			})
		case "発売日", "発売年月日", "DVD発売日":
			x.Fields.Put("release_date", text)
		case "収録時間", "再生時間":
			if m := duration.FindStringSubmatch(text); m != nil {
				x.Fields.Put("runtime_minutes", m[1])
			}
		case "メーカー":
			x.Fields.Put("studio", text)
		case "レーベル":
			x.Fields.Put("label", text)
		case "監督", "ジャンル":
			if len(lines) > 0 {
				text = strings.Join(lines, "\n")
			}
			if strings.TrimSpace(h.Text()) == "監督" {
				x.Fields.Put("directors", text)
			} else {
				x.Fields.Put("tags", text)
			}
		}
	})
	if len(ids) != 1 || model.NormalizeNumber(ids[0]) != number {
		return model.FilmSource{}, ErrNumber
	}
	x.Number = number
	var paragraphs []string
	d.Find("p.p-workPage__text,.videos_textli > article").Each(func(_ int, p *goquery.Selection) {
		v := strings.TrimSpace(p.Text())
		if v != "" && v != x.Title {
			paragraphs = append(paragraphs, v)
		}
	})
	x.Fields.Put("description", strings.Join(paragraphs, "\n"))
	if x.Fields["description"] != "" {
		x.Extra["language"] = "ja"
	}
	if link, ok := d.Find(".videos_sampb a[href]").First().Attr("href"); ok && x.Provider == "sod" {
		if u, e := url.Parse(x.URL); e == nil {
			if l, e := u.Parse(link); e == nil && l.Host == u.Host && l.Scheme == "https" && l.User == nil {
				x.Extra["preview"] = l.String()
			}
		}
	}
	return x, nil
}

type named struct{ Name string }
type work struct {
	ID            string `json:"work_id"`
	Prefix, Title string
	Date          string `json:"min_date"`
	Genres        []named
	Products      []struct {
		Maker, Label named
		ItemInfo     struct{ Description, Volume string }
		Samples      []struct{ L string } `json:"sample_image_urls"`
	}
}

func (w work) key() string {
	if w.Prefix != "" {
		return w.Prefix + ":" + w.ID
	}
	return w.ID
}

type pageData struct {
	Props struct {
		PageProps struct {
			Work  work
			Works []work
		}
	}
}

func workPage(ctx context.Context, page browser.Page, raw string) (p pageData, e error) {
	html, final, e := avbase.Load(ctx, page, raw)
	if errors.Is(e, browser.HTTPError(404)) {
		return p, ErrMissing
	}
	if e != nil {
		return p, e
	}
	want, _ := url.Parse(raw)
	got, _ := url.Parse(final)
	if strings.TrimSuffix(got.Path, "/") != want.Path || got.Query().Get("q") != want.Query().Get("q") {
		return p, errors.New("AVBase 跳转到非预期作品页")
	}
	d, e := goquery.NewDocumentFromReader(strings.NewReader(html))
	if e != nil || json.Unmarshal([]byte(d.Find("script#__NEXT_DATA__").First().Text()), &p) != nil {
		return p, errors.New("AVBase 页面结构异常")
	}
	return
}

var workKey = regexp.MustCompile(`^[A-Za-z0-9_:-]{1,128}$`)

func LookupAVBase(ctx context.Context, page browser.Page, number string) (model.FilmSource, error) {
	x := model.FilmSource{Provider: model.AVBase, Fields: model.FilmFields{}, Extra: map[string]string{}}
	const base = "https://www.avbase.net/works"
	p, e := workPage(ctx, page, base+"?q="+url.QueryEscape(number))
	if e != nil {
		return x, fmt.Errorf("AVBase 作品搜索 · %w", e)
	}
	for _, w := range p.Props.PageProps.Works {
		if model.NormalizeNumber(w.ID) != number {
			continue
		}
		if !workKey.MatchString(w.key()) || x.Key != "" && x.Key != w.key() {
			return x, ErrNumber
		}
		x.Key = w.key()
	}
	if x.Key == "" {
		return x, ErrMissing
	}
	x.URL = base + "/" + url.PathEscape(x.Key)
	p, e = workPage(ctx, page, x.URL)
	if e != nil {
		return x, fmt.Errorf("AVBase 作品详情 · %w", e)
	}
	w := p.Props.PageProps.Work
	if w.key() != x.Key || model.NormalizeNumber(w.ID) != number {
		return model.FilmSource{}, ErrNumber
	}
	x.Number = number
	x.Title = w.Title
	x.Fields.Put("release_date", w.Date)
	var tags []string
	for _, g := range w.Genres {
		tags = append(tags, g.Name)
	}
	x.Fields.Put("tags", strings.Join(tags, "\n"))
	for _, prod := range w.Products {
		if x.Fields["studio"] == "" {
			x.Fields.Put("studio", prod.Maker.Name)
		}
		if x.Fields["label"] == "" {
			x.Fields.Put("label", prod.Label.Name)
		}
		if x.Fields["description"] == "" && prod.ItemInfo.Description != "" {
			doc, _ := goquery.NewDocumentFromReader(strings.NewReader(prod.ItemInfo.Description))
			doc.Find("script,style").Remove()
			if text := strings.TrimSpace(doc.Text()); text != w.Title {
				x.Fields.Put("description", text)
				x.Extra["language"] = "ja"
			}
		}
		if x.Fields["runtime_minutes"] == "" {
			if m := duration.FindStringSubmatch(prod.ItemInfo.Volume); m != nil {
				x.Fields.Put("runtime_minutes", m[1])
			}
		}
		for _, sample := range prod.Samples {
			if u, e := url.Parse(sample.L); e == nil && u.Scheme == "https" && u.User == nil && (u.Host == "pics.dmm.co.jp" || u.Host == "pics.dmm.com") {
				x.Extra["preview"] = u.String()
				break
			}
		}
	}
	return x, nil
}
