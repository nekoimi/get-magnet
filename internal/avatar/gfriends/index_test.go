package gfriends

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

const sample = `{"Content":{"2-Studio":{"甲.jpg":"AI-Fix-1.jpg?t=123","甲-1.png":"other.png","乙.jpg":"乙.jpg","小乙.jpg":"乙.jpg","Mix.jpg":"3.png"},"0-Hand-Storage":{"甲.jpg":"first.jpg?t=987"}}}`

func TestMatch(t *testing.T) {
	idx, e := Parse([]byte(sample))
	if e != nil {
		t.Fatal(e)
	}
	r := idx.Match([]Actor{{ID: 1, Names: []string{"甲"}, Verified: true}, {ID: 2, Names: []string{"乙"}}, {ID: 3, Names: []string{"小乙"}}, {ID: 4, Names: []string{" Ｍix "}}})
	if r[1].State != "auto" || len(r[1].Candidates) != 3 || r[1].Candidates[0].Dir != "0-Hand-Storage" || r[2].State != "review" || r[3].State != "review" || r[4].State != "review" {
		t.Fatal(r)
	}
	for _, c := range r[1].Candidates {
		if !Allowed(c.URL()) {
			t.Fatal(c)
		}
	}
	if idx.Match([]Actor{{ID: 1, Names: []string{"甲"}, Aliases: []string{"乙"}, Verified: true}})[1].State != "review" {
		t.Fatal("alias conflict")
	}
	if idx.Match([]Actor{{ID: 1, Names: []string{"甲"}}})[1].State != "review" {
		t.Fatal("ambiguous")
	}
	for _, s := range []string{"../bad.jpg", "x/y.png", "%2e.jpg", "x.jpg?t=a", "x.jpg#f", "x.jpg?x=1"} {
		if Allowed(base + "Content/A/" + s) {
			t.Fatal(s)
		}
	}
}

func TestCache(t *testing.T) {
	dir := t.TempDir()
	data := sample
	c := Cache{Transport: transport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	if e := c.Sync(t.Context(), dir); e != nil {
		t.Fatal(e)
	}
	data = "{}"
	if e := c.Sync(t.Context(), dir); e == nil || c.Status().Count != 6 {
		t.Fatal(e, c.Status())
	}
	var fresh Cache
	if fresh.Load(dir) == nil || fresh.Status().Version != c.Status().Version {
		t.Fatal(fresh.Status())
	}
}

func TestSnapshot(t *testing.T) {
	file := os.Getenv("GFRIENDS_TEST_INDEX")
	if file == "" {
		t.Skip("optional local index")
	}
	b, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	idx, e := Parse(b)
	if e != nil {
		t.Fatal(e)
	}
	for _, cs := range idx.byName {
		for _, c := range cs {
			if !Allowed(c.URL()) {
				t.Fatal(c.URL())
			}
		}
	}
	t.Log(idx.Dirs, idx.Count)
}
