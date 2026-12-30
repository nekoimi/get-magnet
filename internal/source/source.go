package source

import (
	"context"
	"errors"
	"strings"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
)

// Key identifies a source in task configurations. Name also identifies the
// origin in legacy items and must remain stable across releases.
type Info struct {
	SeriesTasks  bool   `json:"series_tasks"`
	AutoCategory bool   `json:"auto_category"`
	Key          string `json:"key"`
	Name         string `json:"name"`
	Description  string `json:"description"`
}

type Entry struct {
	LTXList  bool   `json:"-"`
	Censored bool   `json:"-"`
	URL      string `json:"url"`
	Kind     string `json:"kind"`
}

type ListResult struct {
	SubtitleHints map[string]bool
	Profile       *model.ActorProfile
	Details       []string
	NextURL       string
}

type Source interface {
	Info() Info
	Validate(string) (Entry, error)
	Identity(string) (string, error)
	List(context.Context, browser.Page, string) (ListResult, error)
	Detail(context.Context, browser.Page, string) (model.Item, error)
}

type Registry []Source

func NewRegistry(sources ...Source) Registry {
	seen := map[string]bool{}
	for _, s := range sources {
		i := s.Info()
		if i.Key == "" || i.Name == "" || seen[i.Key] || seen[strings.ToLower(i.Name)] {
			panic("invalid or duplicate source")
		}
		seen[i.Key] = true
		seen[strings.ToLower(i.Name)] = true
	}
	return sources
}

func (r Registry) Get(key string) (Source, error) {
	for _, s := range r {
		if s.Info().Key == key {
			return s, nil
		}
	}
	return nil, errors.New("采集源不可用")
}

func (r Registry) Infos() []Info {
	out := make([]Info, 0, len(r))
	for _, s := range r {
		out = append(out, s.Info())
	}
	return out
}
