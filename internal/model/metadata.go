package model

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// FilmFields carries normalized scalar values across parsers. List values use line separators.
type FilmFields map[string]string

var FilmKeys = []string{"title_zh", "release_date", "runtime_minutes", "studio", "label", "directors", "tags", "description", "description_zh"}

func (m FilmFields) Put(key string, value string) {
	v := strings.TrimSpace(value)
	if !slices.Contains(FilmKeys, key) || v == "" || strings.ContainsRune(v, 0) || utf8.RuneCountInString(v) > 32000 {
		return
	}
	switch key {
	case "release_date":
		v = strings.NewReplacer("/", "-", "年", "-", "月", "-", "日", "").Replace(v)
		d, e := time.Parse("2006-1-2", v)
		if e != nil || d.Year() < 1880 || d.Year() > 2200 {
			return
		}
		v = d.Format("2006-01-02")
	case "runtime_minutes":
		n, e := strconv.Atoi(v)
		if e != nil || n < 1 || n > 1440 {
			return
		}
		v = strconv.Itoa(n)
	case "directors", "tags":
		list := []string{}
		for _, s := range strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune(",，、\n", r) }) {
			if s = strings.TrimSpace(s); s != "" && !slices.Contains(list, s) {
				list = append(list, s)
			}
		}
		if len(list) == 0 {
			return
		}
		v = strings.Join(list, "\n")
	case "title_zh", "studio", "label":
		v = strings.Join(strings.Fields(v), " ")
	}
	m[key] = v
}

type FilmSource struct {
	Provider string            `json:"provider"`
	Key      string            `json:"key"`
	Number   string            `json:"number"`
	URL      string            `json:"url"`
	Title    string            `json:"title"`
	Fields   FilmFields        `json:"fields"`
	Extra    map[string]string `json:"extra"`
	Fetched  string            `json:"fetched,omitempty"`
	Excluded bool              `json:"excluded"`
}

func (f FilmSource) Origin() string { return f.Provider + "/" + f.Key }
func (i Item) FilmSource() FilmSource {
	return FilmSource{Provider: "javdb", Key: i.Path, Number: i.Number, Title: i.Title, URL: i.URL, Fields: i.Metadata, Extra: i.Extra}
}

func Fingerprint(s string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimSpace(s))))
}
