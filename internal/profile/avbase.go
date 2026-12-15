// Package profile reads public actor metadata, independently of film collection.
package profile

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/model"
)

var errPage = errors.New("未识别 AVBase 演员资料页")

type identity struct {
	Name, Ruby string
	ImageURL   string `json:"image_url"`
}
type talent struct {
	ID      int64
	Primary identity
	Actors  []identity
	Profile string
	Meta    struct {
		Basic map[string]any `json:"basic_info"`
	}
}
type page struct {
	Talent  talent
	Talents []talent
	Works   []struct {
		Number string `json:"work_id"`
		Actors []struct {
			Talent struct {
				ID      int64
				Deleted *string `json:"deleted_at"`
			}
		}
	}
}

func parse(r io.Reader, path string) ([]model.ProfileSource, error) {
	doc, err := goquery.NewDocumentFromReader(io.LimitReader(r, 5<<20))
	if err != nil {
		return nil, errPage
	}
	var data struct {
		Props struct {
			Page page `json:"pageProps"`
		}
	}
	if json.Unmarshal([]byte(doc.Find("script#__NEXT_DATA__").First().Text()), &data) != nil {
		return nil, errPage
	}
	p := data.Props.Page
	seen := map[int64]bool{}
	var result []model.ProfileSource
	for _, t := range append([]talent{p.Talent}, p.Talents...) {
		if t.ID <= 0 || seen[t.ID] || strings.TrimSpace(t.Primary.Name) == "" {
			continue
		}
		seen[t.ID] = true
		v := model.ProfileSource{AvatarURL: t.Primary.ImageURL, ExternalID: t.ID, URL: path, Name: strings.TrimSpace(t.Primary.Name), Aliases: []string{}, Solo: []string{}, Common: []string{}}
		for _, alias := range t.Actors {
			name := strings.TrimSpace(alias.Name)
			if name != "" && name != v.Name && !slices.Contains(v.Aliases, name) {
				v.Aliases = append(v.Aliases, name)
			}
		}
		for _, work := range p.Works {
			if len(work.Actors) != 1 || work.Actors[0].Talent.ID != t.ID || work.Actors[0].Talent.Deleted != nil {
				continue
			}
			n := model.NormalizeNumber(work.Number)
			if n != "" && !slices.Contains(v.Solo, n) {
				v.Solo = append(v.Solo, n)
			}
		}
		v.Info, v.Biography = t.fields()
		result = append(result, v)
	}
	if len(result) == 0 {
		return nil, errPage
	}
	return result, nil
}

func (t talent) fields() (model.ActorInfo, string) {
	text := func(key string) string {
		switch v := t.Meta.Basic[key].(type) {
		case string:
			if len([]rune(v)) <= 120 {
				return strings.TrimSpace(v)
			}
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
		return ""
	}
	size := func(key string) *float64 {
		n, e := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(text(key), "cm"), "kg")), 64)
		if e != nil || !(n > 0 && n <= 999.9) || math.Round(n*10)/10 != n {
			return nil
		}
		return &n
	}
	date := func(key string) string {
		v := text(key)
		if _, e := time.Parse(time.DateOnly, v); e != nil || v < "0001-01-01" || v > time.Now().Format(time.DateOnly) {
			return ""
		}
		return v
	}
	p := model.ActorInfo{Kana: strings.TrimSpace(t.Primary.Ruby), Birthday: date("birthday"), Birthplace: text("prefectures"),
		BloodType: strings.ToUpper(strings.TrimSuffix(text("blood_type"), "型")), Height: size("height"), Weight: size("weight"),
		Bust: size("bust"), Waist: size("waist"), Hip: size("hip"), Cup: strings.ToUpper(text("cup")), Hobbies: text("hobby"), Skills: text("skill"), Agency: text("agency"), Debut: date("debut_date")}
	if !slices.Contains([]string{"A", "B", "O", "AB"}, p.BloodType) {
		p.BloodType = ""
	}
	if len([]rune(p.Cup)) > 8 {
		p.Cup = ""
	}
	if len([]rune(p.Kana)) > 120 {
		p.Kana = ""
	}
	if p.Debut < p.Birthday {
		p.Debut = ""
	}
	bio := []rune(strings.TrimSpace(t.Profile))
	if len(bio) > 2000 {
		bio = bio[:2000]
	}
	return p, string(bio)
}
