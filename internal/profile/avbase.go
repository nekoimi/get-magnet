// Package profile reads public actor metadata, independently of film collection.
package profile

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/nekoimi/get-magnet/internal/model"
)

const base = "https://www.avbase.net/talents/"

var ErrUnavailable = errors.New("AVBase 暂不可用，请稍后重试")
var errPage = errors.New("未识别 AVBase 演员资料页")

func URL(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\?#%\r\n\x00") || len([]rune(name)) > 120 {
		return ""
	}
	return base + url.PathEscape(name)
}

func Canonical(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err == nil && u.Scheme == "https" && u.Host == "www.avbase.net" && u.User == nil && strings.HasPrefix(u.Path, "/talents/") {
		if v := URL(strings.TrimSuffix(strings.TrimPrefix(u.Path, "/talents/"), "/")); v != "" {
			return v, nil
		}
	}
	return "", errors.New("请输入 https://www.avbase.net/talents/ 下的演员地址")
}

// The single queue worker serializes requests, including redirects and retries.
type AVBase struct{ last time.Time }

func (a *AVBase) Lookup(ctx context.Context, raw string) ([]model.ProfileSource, error) {
	path, err := Canonical(raw)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	retried := false
	for redirects := 0; redirects <= 2; {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Until(a.last.Add(3 * time.Second))):
		}
		a.last = time.Now()
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
		if e != nil {
			return nil, e
		}
		req.Header.Set("User-Agent", "Scrapio/1.0 (actor profile lookup)")
		res, e := client.Do(req)
		if e != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			var certErr *tls.CertificateVerificationError
			if errors.As(e, &certErr) {
				return nil, fmt.Errorf("%w：无法验证站点证书，请检查系统 CA 证书", ErrUnavailable)
			}
			if !retried {
				retried = true
				continue
			}
			var ne net.Error
			if errors.As(e, &ne) && ne.Timeout() {
				return nil, fmt.Errorf("%w：访问超时", ErrUnavailable)
			}
			return nil, fmt.Errorf("%w：网络请求失败，请检查服务端网络", ErrUnavailable)
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
		}
		switch res.StatusCode {
		case 404:
			return nil, nil
		case 301, 302, 307, 308:
			redirects++
			next, e := res.Location()
			if e != nil {
				return nil, errPage
			}
			path, e = Canonical(next.String())
			if e != nil {
				return nil, errPage
			}
			continue
		case 200:
			defer res.Body.Close()
			return parse(res.Body, path)
		default:
			return nil, fmt.Errorf("%w（HTTP %d）", ErrUnavailable, res.StatusCode)
		}
	}
	return nil, errPage
}

type identity struct{ Name, Ruby string }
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
		v := model.ProfileSource{ExternalID: t.ID, URL: path, Name: strings.TrimSpace(t.Primary.Name), Aliases: []string{}, Solo: []string{}, Common: []string{}}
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
