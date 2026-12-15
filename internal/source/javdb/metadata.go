package javdb

import (
	"context"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
)

var minutes = regexp.MustCompile(`(?i)^(\d{1,4})\s*(分鐘|分钟|分|min(s|utes?)?\.?)$`)
var score = regexp.MustCompile(`([0-5](?:\.\d+)?)\s*(?:分|points?|/5|$)`)
var votes = regexp.MustCompile(`([\d,]+)\s*(?:人|ratings|votes)`)

func filmFields(doc *goquery.Document) (model.FilmFields, map[string]string) {
	f := model.FilmFields{}
	extra := map[string]string{}
	doc.Find(".movie-panel-info .panel-block").Each(func(_ int, row *goquery.Selection) {
		label := strings.Trim(strings.ToLower(row.Find("strong").First().Text()), " \t\n:：")
		val := row.Find(".value").First()
		raw := strings.Join(strings.Fields(val.Text()), " ")
		if raw == "" || raw == "N/A" || raw == "-" {
			return
		}
		list := []string{}
		val.Find("a").Each(func(_ int, s *goquery.Selection) { list = append(list, s.Text()) })
		switch label {
		case "日期", "發行日", "发行日", "發行日期", "发行日期", "發售日期", "发售日期", "released date", "release date", "released", "date":
			f.Put("release_date", raw)
		case "時長", "時數", "时数", "时长", "長度", "长度", "duration", "runtime":
			if m := minutes.FindStringSubmatch(raw); m != nil {
				f.Put("runtime_minutes", m[1])
			}
		case "片商", "製作商", "制作商", "maker", "studio", "producer":
			f.Put("studio", raw)
		case "廠牌", "發行商", "发行商", "publisher", "distributor", "厂牌", "品牌", "label":
			f.Put("label", raw)
		case "導演", "导演", "director", "directors":
			if len(list) > 0 {
				raw = strings.Join(list, "\n")
			}
			f.Put("directors", raw)
		case "類別", "category", "类别", "類型", "类型", "標籤", "标签", "genre", "genres", "tags", "categories":
			if len(list) > 0 {
				raw = strings.Join(list, "\n")
			}
			f.Put("tags", raw)
		case "評分", "评分", "rating", "score":
			if m := score.FindStringSubmatch(strings.ToLower(raw)); m != nil {
				extra["score"] = m[1]
				extra["scale"] = "5"
				if n := votes.FindStringSubmatch(strings.ToLower(raw)); n != nil {
					extra["votes"] = strings.ReplaceAll(n[1], ",", "")
				}
			}
		}
	})
	return f, extra
}

func (s Source) Film(ctx context.Context, p browser.Page, raw, number string) (model.FilmSource, error) {
	entry, e := s.Validate(raw)
	if e != nil || entry.Kind != "detail" {
		return model.FilmSource{}, model.ErrInvalid
	}
	doc, e := metadataPage(ctx, p, entry.URL, number)
	if e != nil {
		return model.FilmSource{}, e
	}
	fields, extra := filmFields(doc)
	key, e := s.Identity(entry.URL)
	if e != nil {
		return model.FilmSource{}, e
	}
	return model.FilmSource{Provider: "javdb", Key: key, Number: number, Title: strings.TrimSpace(doc.Find("div.video-detail > h2").First().Text()), Fields: fields, Extra: extra, URL: entry.URL}, nil
}
