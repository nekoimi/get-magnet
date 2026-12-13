package model

import (
	"encoding/base32"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"time"
)

var ErrInvalid = errors.New("记录缺少有效字段或磁力链接")

type Item struct {
	CategoryID   int64          `json:"category_id"`
	CategoryName string         `json:"category_name"`
	TaskID       int64          `json:"task_id"`
	TaskName     string         `json:"task_name"`
	RunID        int64          `json:"run_id"`
	Path         string         `json:"-"`
	ID           int64          `json:"id"`
	Origin       string         `json:"origin"`
	Number       string         `json:"number"`
	Title        string         `json:"title"`
	Actors       []ActorSummary `json:"actors"`
	ActorRefs    []ActorRef     `json:"-"`
	SourceKey    string         `json:"-"`
	URL          string         `json:"url"`
	Links        []string       `json:"links"`
	Created      time.Time      `json:"created"`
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

func UniqueLinks(raw []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range raw {
		v = strings.TrimSpace(v)
		u, err := url.Parse(v)
		if err != nil || u.Scheme != "magnet" || strings.ContainsAny(v, "\r\n") {
			continue
		}
		xt := strings.ToUpper(u.Query().Get("xt"))
		hash, ok := strings.CutPrefix(xt, "URN:BTIH:")
		if !ok {
			continue
		}
		if len(hash) == 32 {
			decoded, err := base32.StdEncoding.DecodeString(hash)
			if err != nil {
				continue
			}
			hash = hex.EncodeToString(decoded)
		}
		if len(hash) != 40 {
			continue
		}
		if _, err := hex.DecodeString(hash); err != nil {
			continue
		}
		hash = strings.ToUpper(hash)
		if !seen[hash] {
			seen[hash] = true
			out = append(out, v)
		}
	}
	return out
}
