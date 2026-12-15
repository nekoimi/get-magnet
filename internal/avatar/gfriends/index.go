// Package gfriends indexes names locally. An image key is never an actor identity.
package gfriends

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/unicode/norm"
)

const base = "https://raw.githubusercontent.com/gfriends/gfriends/master/"
const maxSize = 32 << 20

var stamp = regexp.MustCompile(`^t=\d{1,16}$`)
var suffix = regexp.MustCompile(`-[1-9]\d*$`)
var invalid = errors.New("Gfriends 索引格式错误")

type Candidate struct {
	Name     string `json:"name"`
	Dir      string `json:"directory"`
	File     string `json:"file"`
	Key      string `json:"key"`
	Reason   string `json:"reason"`
	Rank     int    `json:"-"`
	Exact    bool   `json:"-"`
	Variant  bool   `json:"-"`
	Excluded bool   `json:"excluded"`
}

func (c Candidate) URL() string {
	file, q, _ := strings.Cut(c.File, "?")
	u := base + "Content/" + url.PathEscape(c.Dir) + "/" + url.PathEscape(file)
	if q != "" {
		u += "?" + q
	}
	return u
}

func segment(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\?#%\x00\r\n")
}

func valid(dir, file string) bool {
	name, q, has := strings.Cut(file, "?")
	if len(dir) > 255 || len(name) > 512 || !segment(dir) || !segment(name) || (has && !stamp.MatchString(q)) {
		return false
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp":
		return true
	}
	return false
}

func Allowed(raw string) bool {
	if !strings.HasPrefix(raw, base+"Content/") {
		return false
	}
	u, e := url.Parse(raw)
	if e != nil || u.Fragment != "" || u.ForceQuery {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/gfriends/gfriends/master/Content/"), "/")
	if len(parts) != 2 || strings.Contains(parts[1], "?") {
		return false
	}
	c := Candidate{Dir: parts[0], File: parts[1]}
	if u.RawQuery != "" {
		c.File += "?" + u.RawQuery
	}
	return valid(c.Dir, c.File) && c.URL() == raw
}

func normName(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(norm.NFKC.String(s))), "")
}

func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

type Stats struct {
	Version string    `json:"version"`
	Dirs    int       `json:"dirs"`
	Count   int       `json:"count"`
	Checked time.Time `json:"checked"`
	Error   string    `json:"error"`
	ETag    string    `json:"-"`
}

type Index struct {
	Stats
	byName map[string][]Candidate
}

func Parse(b []byte) (*Index, error) {
	var root struct{ Content json.RawMessage }
	if len(b) > maxSize || json.Unmarshal(b, &root) != nil {
		return nil, invalid
	}
	d := json.NewDecoder(bytes.NewReader(root.Content))
	take := func(delim rune) bool { v, e := d.Token(); return e == nil && v == json.Delim(delim) }
	if !take('{') {
		return nil, invalid
	}
	idx := &Index{Stats: Stats{Version: hash(b)}, byName: map[string][]Candidate{}}
	for d.More() {
		t, _ := d.Token()
		dir, ok := t.(string)
		if !ok || !segment(dir) || !take('{') {
			return nil, invalid
		}
		idx.Dirs++
		batch := []Candidate{}
		names := map[string]bool{}
		for d.More() {
			k, _ := d.Token()
			key, ok := k.(string)
			var file string
			if !ok || d.Decode(&file) != nil || !valid(dir, file) {
				return nil, invalid
			}
			name := strings.TrimSuffix(key, path.Ext(key))
			if name == "" {
				continue
			}
			names[name] = true
			idx.Count++
			if idx.Count > 450000 {
				return nil, invalid
			}
			real, _, _ := strings.Cut(file, "?")
			batch = append(batch, Candidate{Name: name, Dir: dir, File: file, Key: hash([]byte(dir + "/" + real)), Rank: idx.Count})
		}
		if !take('}') {
			return nil, invalid
		}
		for _, c := range batch {
			n := normName(c.Name)
			idx.byName[n] = append(idx.byName[n], c)
			if short := suffix.ReplaceAllString(c.Name, ""); short != c.Name && names[short] {
				c.Variant = true
				n = normName(short)
				idx.byName[n] = append(idx.byName[n], c)
			}
		}
	}
	if !take('}') || idx.Count == 0 {
		return nil, invalid
	}
	return idx, nil
}

type Actor struct {
	ID             int64
	Names, Aliases []string
	Verified       bool
	Excluded       map[string]bool
}

type Result struct {
	Candidates []Candidate `json:"candidates"`
	State      string      `json:"state"`
	Reason     string      `json:"reason"`
	Auto       string      `json:"auto"`
}

func (idx *Index) Match(actors []Actor) map[int64]Result {
	out := map[int64]Result{}
	owners := map[string]int64{}
	for _, a := range actors {
		r := Result{State: "missing", Reason: "无匹配"}
		exactSets := []map[string]bool{}
		for pass, names := range [][]string{a.Names, a.Aliases} {
			for _, name := range names {
				exact := map[string]bool{}
				for _, c := range idx.byName[normName(name)] {
					if id, ok := owners[c.Key]; !ok {
						owners[c.Key] = a.ID
					} else if id != a.ID {
						owners[c.Key] = -1
					}
					c.Excluded = a.Excluded[c.Key]
					c.Exact = pass == 0 && !c.Variant && c.Name == name
					if !c.Variant && c.Name == name && !c.Excluded {
						exact[c.Key] = true
					}
					switch {
					case c.Exact:
						c.Reason = "姓名精确命中"
					case c.Variant:
						c.Reason = "同目录扩展图"
					case pass == 1:
						c.Reason = "别名命中"
					default:
						c.Reason = "规范化命中"
					}
					r.Candidates = append(r.Candidates, c)
				}
				if len(exact) > 0 {
					exactSets = append(exactSets, exact)
				}
			}
		}
		sort.SliceStable(r.Candidates, func(i, j int) bool {
			x, y := r.Candidates[i], r.Candidates[j]
			if x.Exact != y.Exact {
				return x.Exact
			}
			if (x.Dir == "0-Hand-Storage") != (y.Dir == "0-Hand-Storage") {
				return x.Dir == "0-Hand-Storage"
			}
			return x.Rank > y.Rank
		})
		seen := map[string]bool{}
		kept := r.Candidates[:0]
		count := 0
		for _, c := range r.Candidates {
			if seen[c.Key] {
				continue
			}
			seen[c.Key] = true
			kept = append(kept, c)
			if !c.Excluded {
				count++
				if c.Exact && r.Auto == "" {
					r.Auto = c.Key
				}
			}
		}
		r.Candidates = kept
		if count > 0 {
			r.State = "review"
			r.Reason = "需核对匹配姓名"
			if r.Auto != "" && (a.Verified || count == 1) {
				r.State = "auto"
				r.Reason = "已确认姓名"
				if !a.Verified {
					r.Reason = "仅姓名匹配"
				}
			} else if !a.Verified && count > 1 {
				r.Reason = "临时姓名有多张候选"
			}
			if len(exactSets) > 1 {
				for _, set := range exactSets[1:] {
					for k := range exactSets[0] {
						if !set[k] {
							delete(exactSets[0], k)
						}
					}
				}
				if len(exactSets[0]) != 0 && r.Auto != "" {
					for _, c := range kept {
						if c.Exact && exactSets[0][c.Key] {
							r.Auto = c.Key
							break
						}
					}
				}
				if len(exactSets[0]) == 0 {
					r.State = "review"
					r.Reason = "多个姓名指向不同图片"
				}
			}
		} else if len(kept) > 0 {
			r.Reason = "均已排除"
		}
		out[a.ID] = r
	}
	for id, r := range out {
		for _, c := range r.Candidates {
			if !c.Excluded && owners[c.Key] < 0 {
				r.State = "review"
				r.Reason = "多个演员共享同一图片"
				break
			}
		}
		if r.State != "auto" {
			r.Auto = ""
		}
		out[id] = r
	}
	return out
}

type Cache struct {
	mu        sync.RWMutex
	refresh   sync.Mutex
	index     *Index
	loaded    bool
	lastError string
	Transport http.RoundTripper
}

func location(root string) string {
	return filepath.Join(root, "_indexes", "gfriends", "Filetree.json")
}

func (c *Cache) Load(root string) *Index {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loaded {
		c.loaded = true
		f, e := os.Open(location(root))
		if e == nil {
			defer f.Close()
			b, e := io.ReadAll(io.LimitReader(f, maxSize+1))
			if e == nil {
				c.index, e = Parse(b)
			}
			if e != nil {
				c.lastError = e.Error()
			} else if st, e := f.Stat(); e == nil {
				c.index.Checked = st.ModTime()
			}
		} else if !os.IsNotExist(e) {
			c.lastError = "索引目录不可读"
		}
	}
	return c.index
}

func (c *Cache) Status() Stats {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var st Stats
	if c.index != nil {
		st = c.index.Stats
	}
	st.Error = c.lastError
	return st
}

func (c *Cache) Sync(ctx context.Context, root string) (err error) {
	c.refresh.Lock()
	defer c.refresh.Unlock()
	old := c.Load(root)
	defer func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if err != nil {
			c.lastError = err.Error()
		} else {
			c.lastError = ""
		}
	}()
	req, _ := http.NewRequestWithContext(ctx, "GET", base+"Filetree.json", nil)
	if old != nil && old.ETag != "" {
		req.Header.Set("If-None-Match", old.ETag)
	}
	client := http.Client{Timeout: 3 * time.Minute, Transport: c.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return errors.New("无法连接 Gfriends")
	}
	defer res.Body.Close()
	target := location(root)
	if res.StatusCode == 304 && old != nil {
		copy := *old
		copy.Checked = time.Now()
		c.mu.Lock()
		c.index = &copy
		c.mu.Unlock()
		return os.Chtimes(target, copy.Checked, copy.Checked)
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("Gfriends HTTP %d", res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if e != nil {
		return e
	}
	next, e := Parse(b)
	if e != nil {
		return e
	}
	next.ETag = res.Header.Get("ETag")
	next.Checked = time.Now()
	dir := filepath.Dir(target)
	if e = os.MkdirAll(dir, 0750); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, "sync-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), target); e != nil {
		return e
	}
	c.mu.Lock()
	c.index = next
	c.mu.Unlock()
	return nil
}
