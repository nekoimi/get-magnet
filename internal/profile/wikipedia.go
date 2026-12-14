package profile

import (
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/model"
)

var (
	wikiID     = regexp.MustCompile(`"wgArticleId"\s*:\s*([1-9][0-9]*)`)
	wikiTitle  = regexp.MustCompile(`\s*[(（][^()（）]+[)）]$`)
	wikiDate   = regexp.MustCompile(`^([0-9]{4}年[0-9]{1,2}月[0-9]{1,2}日)`)
	wikiHeight = regexp.MustCompile(`^([0-9]{2,3}(?:\.[0-9])?)cm(?:/|$|[（(])`)
	wikiWeight = regexp.MustCompile(`(?:^|/)([0-9]{2,3}(?:\.[0-9])?)kg(?:$|[（(])`)
	wikiSizes  = regexp.MustCompile(`^([0-9]{2,3}(?:\.[0-9])?)[-–−－]([0-9]{2,3}(?:\.[0-9])?)[-–−－]([0-9]{2,3}(?:\.[0-9])?)cm$`)
	wikiCup    = regexp.MustCompile(`^([A-Z]{1,2})(?:カップ)?$`)
	wikiKana   = regexp.MustCompile(`^[ぁ-ゖァ-ヺー・]+$`)
)

// Read structured, public facts only. The article lead and alternate-name
// rows can contain unrelated details or legal names and aren't imported.
func parseWiki(r io.Reader, path string) ([]model.ProfileSource, error) {
	doc, err := goquery.NewDocumentFromReader(io.LimitReader(r, 8<<20))
	if err != nil {
		return nil, err
	}
	config := doc.Find("head script").Text()
	if doc.Find("#disambigbox, #disambig, .mw-disambig-page, [property='mw:PageProp/disambiguation']").Length() > 0 ||
		strings.Contains(config, `"wgIsDisambiguation":true`) {
		return nil, nil
	}
	idMatch := wikiID.FindStringSubmatch(config)
	name := strings.TrimSpace(doc.Find("#firstHeading").First().Text())
	if len(idMatch) == 0 || name == "" || strings.Contains(name, ":") || len([]rune(name)) > 120 {
		return nil, errors.New("未识别日文维基百科词条")
	}
	id, err := strconv.ParseInt(idMatch[1], 10, 64)
	if err != nil {
		return nil, errors.New("无效的维基百科页面编号")
	}
	box := doc.Find("table.infobox").First()
	if box.Length() == 0 {
		return nil, nil
	}
	box.Find("table, sup, .reference, style, script, .noprint, [hidden], [style*='display:none']").Remove()
	clean := func(v string) string { return strings.Join(strings.Fields(v), "") }
	p := model.ActorInfo{}
	kana := clean(box.ChildrenFiltered("caption").ChildrenFiltered("div").First().Text())
	if wikiKana.MatchString(kana) && len([]rune(kana)) <= 120 {
		p.Kana = kana
	}
	size := func(v string) *float64 {
		n, e := strconv.ParseFloat(v, 64)
		if e != nil || n <= 0 {
			return nil
		}
		return &n
	}
	box.Find("tr").Each(func(_ int, row *goquery.Selection) {
		label := clean(row.ChildrenFiltered("th").Text())
		text := strings.Join(strings.Fields(row.ChildrenFiltered("td").Text()), " ")
		value := clean(text)
		if value == "" || len([]rune(text)) > 120 || value == "不明" || value == "非公開" || value == "-" {
			return
		}
		switch label {
		case "生年月日", "誕生日", "生誕":
			if m := wikiDate.FindStringSubmatch(value); m != nil {
				if d, e := time.Parse("2006年1月2日", m[1]); e == nil && d.Year() > 0 && !d.After(time.Now()) {
					p.Birthday = d.Format(time.DateOnly)
				}
			}
		case "出身地", "出生地":
			p.Birthplace = text
		case "血液型":
			switch blood := strings.TrimSuffix(value, "型"); blood {
			case "A", "B", "AB", "O":
				p.BloodType = blood
			}
		case "身長/体重", "身長", "体重":
			if m := wikiHeight.FindStringSubmatch(value); m != nil {
				p.Height = size(m[1])
			}
			if m := wikiWeight.FindStringSubmatch(value); m != nil {
				p.Weight = size(m[1])
			}
		case "スリーサイズ":
			if m := wikiSizes.FindStringSubmatch(value); m != nil {
				p.Bust, p.Waist, p.Hip = size(m[1]), size(m[2]), size(m[3])
			}
		case "カップ", "ブラサイズ", "カップサイズ":
			if m := wikiCup.FindStringSubmatch(value); m != nil {
				p.Cup = m[1]
			}
		case "事務所", "所属事務所":
			p.Agency = text
		case "趣味":
			p.Hobbies = text
		case "特技":
			p.Skills = text
		}
	})
	if p.Birthday == "" && p.Height == nil && p.Bust == nil {
		return nil, nil
	}
	v := model.ProfileSource{ExternalID: id, Name: name, URL: path, Info: p, Aliases: []string{}}
	if plain := wikiTitle.ReplaceAllString(name, ""); plain != "" && plain != name {
		v.Aliases = append(v.Aliases, plain)
	}
	return []model.ProfileSource{v}, nil
}
