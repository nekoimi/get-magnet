package collect

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
)

type failingPageBrowser struct {
	err   error
	calls int
}

func (b *failingPageBrowser) Open(context.Context, func(bool) error) (browser.Page, func(), error) {
	return func(string, browser.Rules) (string, string, error) {
		b.calls++
		return "", "", b.err
	}, func() {}, nil
}

func TestPageRetryStopsOnRateLimit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		calls int
	}{
		{"rate limit", browser.ErrRateLimited, 1},
		{"missing document", browser.HTTPError(404), 1},
		{"forbidden", browser.HTTPError(403), 1},
		{"HTTP rate limit", browser.HTTPError(429), 1},
		{"wrapped rate limit", fmt.Errorf("page: %w", browser.ErrRateLimited), 1},
		{"temporary page failure", errors.New("load failed"), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &failingPageBrowser{err: tc.err}
			r := Runner{Browser: fake}
			page, closeTab, err := r.openPage(t.Context(), &model.Run{})
			if err != nil {
				t.Fatal(err)
			}
			defer closeTab()
			_, _, err = page("https://javdb.com/v/test", browser.Rules{})
			if !errors.Is(err, tc.err) || fake.calls != tc.calls {
				t.Fatalf("got %v after %d calls, want %d calls", err, fake.calls, tc.calls)
			}
			if errors.Is(tc.err, browser.ErrRateLimited) && !terminal(err) {
				t.Fatal("rate limit must terminate the entire batch")
			}
		})
	}
}
