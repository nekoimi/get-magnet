package model

import (
	"encoding/base32"
	"encoding/hex"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var ErrNoMagnets = errors.New("没有有效磁力或 ED2K 链接")
var ErrInvalid = errors.New("记录缺少有效字段或下载链接")

// Only fold simple alphabetic series. Preserve padding, suffixes and
// punctuation in compound identifiers.
var series = regexp.MustCompile(`^([A-Z]+)[ _-]*([0-9]+)$`)

func NormalizeNumber(raw string) string {
	v := strings.ToUpper(strings.TrimSpace(strings.Map(func(r rune) rune {
		if r >= 0xff01 && r <= 0xff5e {
			return r - 0xfee0
		}
		if r == 0x3000 {
			return ' '
		}
		return r
	}, raw)))
	return series.ReplaceAllString(v, "$1-$2")
}

type ImageHints struct {
	URLs []string
	PNG  []byte
}
type ItemSource struct {
	Origin  string    `json:"origin"`
	Number  string    `json:"number"`
	Title   string    `json:"title"`
	URL     string    `json:"url"`
	Task    string    `json:"task"`
	Run     int64     `json:"run_id"`
	Created time.Time `json:"created"`
	Cast    []string  `json:"cast"`
}
type LinkInfo struct {
	Preference int    `json:"-"`
	LTX        bool   `json:"ltx"`
	Name       string `json:"name"`
	HD         bool   `json:"hd"`
	Subtitle   bool   `json:"subtitle"`
	Origin     string `json:"origin"`
	Size       string `json:"size"`
}
type Item struct {
	ReleaseDate     string              `json:"release_date,omitempty"`
	TitleZH         string              `json:"title_zh,omitempty"`
	Metadata        FilmFields          `json:"-"`
	Extra           map[string]string   `json:"-"`
	CoverLocked     bool                `json:"cover_locked"`
	CoverVersion    int64               `json:"cover_version"`
	CoverURLs       []string            `json:"-"`
	Series          []SeriesSummary     `json:"series"`
	SeriesLocked    bool                `json:"series_locked"`
	SeriesRefs      []SeriesRef         `json:"-"`
	BookmarkedAt    *time.Time          `json:"bookmarked_at"`
	RefreshSourceID int64               `json:"-"`
	MagnetsChecked  bool                `json:"-"`
	Censored        bool                `json:"-"`
	LTXList         bool                `json:"-"`
	CategoryMode    string              `json:"-"`
	CategoryLocked  bool                `json:"category_locked"`
	LastChecked     *time.Time          `json:"last_checked_at"`
	Sources         []ItemSource        `json:"sources"`
	LinkInfo        []LinkInfo          `json:"link_info"`
	RawNumber       string              `json:"-"`
	CompleteCast    bool                `json:"-"`
	LinkDetails     map[string]LinkInfo `json:"-"`
	CategoryID      int64               `json:"category_id"`
	CategoryName    string              `json:"category_name"`
	TaskID          int64               `json:"task_id"`
	TaskName        string              `json:"task_name"`
	RunID           int64               `json:"run_id"`
	Path            string              `json:"-"`
	ID              int64               `json:"id"`
	Origin          string              `json:"origin"`
	Number          string              `json:"number"`
	Title           string              `json:"title"`
	Actors          []ActorSummary      `json:"actors"`
	ActorRefs       []ActorRef          `json:"-"`
	SourceKey       string              `json:"-"`
	URL             string              `json:"url"`
	Links           []string            `json:"links"`
	Created         time.Time           `json:"created"`
}

func Path(u *url.URL) string {
	q := u.Query()
	for key := range q {
		if strings.HasPrefix(strings.ToLower(key), "utm_") || key == "fbclid" {
			q.Del(key)
		}
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	return path
}

func LinkHash(v string) string {
	key, _ := ParseLink(v)
	return key
}

// ParseLink returns the protocol-specific identity and optional display name.
func ParseLink(v string) (string, string) {
	if strings.ContainsAny(v, "\r\n\x00") {
		return "", ""
	}
	if len(v) >= 7 && strings.EqualFold(v[:7], "ed2k://") {
		parts := strings.SplitN(v, "|", 6)
		if len(parts) != 6 || !strings.EqualFold(parts[0], "ed2k://") || !strings.EqualFold(parts[1], "file") ||
			strings.TrimSpace(parts[2]) == "" || len(parts[4]) != 32 || !strings.HasSuffix(v, "|/") {
			return "", ""
		}
		if size, err := strconv.ParseUint(parts[3], 10, 64); err != nil || size == 0 {
			return "", ""
		}
		if _, err := hex.DecodeString(parts[4]); err != nil {
			return "", ""
		}
		name, _ := url.PathUnescape(parts[2])
		return "ed2k:" + strings.ToUpper(parts[4]), name
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "magnet" {
		return "", ""
	}
	q := u.Query()
	hash, ok := strings.CutPrefix(strings.ToUpper(q.Get("xt")), "URN:BTIH:")
	if !ok {
		return "", ""
	}
	if len(hash) == 32 {
		b, e := base32.StdEncoding.DecodeString(hash)
		if e != nil {
			return "", ""
		}
		hash = hex.EncodeToString(b)
	}
	if len(hash) != 40 {
		return "", ""
	}
	if _, e := hex.DecodeString(hash); e != nil {
		return "", ""
	}
	return strings.ToUpper(hash), q.Get("dn")
}

func UniqueLinks(raw []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range raw {
		v = strings.TrimSpace(v)
		hash := LinkHash(v)
		if hash == "" {
			continue
		}
		if !seen[hash] {
			seen[hash] = true
			out = append(out, v)
		}
	}
	return out
}
