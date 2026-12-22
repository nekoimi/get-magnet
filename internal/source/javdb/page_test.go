package javdb

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/config"
)

func testBrowser(t *testing.T) (string, string) {
	t.Helper()
	manager, profile := os.Getenv("GET_MAGNET_TEST_MANAGER"), os.Getenv("GET_MAGNET_TEST_PROFILE")
	if manager == "" && profile == "" {
		manager, profile = os.Getenv("SCRAPIO_TEST_MANAGER"), os.Getenv("SCRAPIO_TEST_PROFILE")
	}
	if manager == "" || profile == "" {
		t.Skip("requires GET_MAGNET_TEST_MANAGER and GET_MAGNET_TEST_PROFILE")
	}
	return manager, profile
}

// TestRenderedPrompts uses a dedicated test profile and inline documents only.
func TestRenderedPrompts(t *testing.T) {
	manager, profile := testBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	client := browser.Client{Config: config.Config{Manager: manager, Profile: profile}}
	var events []bool
	fetch, closeTab, err := client.Open(ctx, func(waiting bool) error {
		events = append(events, waiting)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer closeTab()

	const list = `<div class="movie-list"><div><a class="box">item</a></div></div>`
	for _, tc := range []struct {
		name string
		html string
		want error
	}{
		{"hidden form", `<form style="display:none"><input type=password></form>` + list, nil},
		{"hidden input", `<input type=password style="visibility:hidden">` + list, nil},
		{"hidden rest message", `<div style="display:none">Please take a rest.</div>` + list, nil},
		{"rest message", `<h1>Please take a rest.</h1>`, browser.ErrRateLimited},
		{"rest above content", `<p>PLEASE take<br>a rest.</p>` + list, browser.ErrRateLimited},
		{"login", `<input type=password>`, browser.ErrManual},
		{"login above age prompt", `<input type=password><div class="over18-modal is-active"></div>`, browser.ErrManual},
		{"resume after manual prompt", `<div class="over18-modal is-active">confirm</div>` + list +
			`<script>setTimeout(() => document.body.innerHTML = '<div class="movie-list"><div><a class="box">confirmed</a></div></div>', 1500)</script>`, nil},
		{"visible challenge", `<div id="challenge-running">confirm</div>` + list, browser.ErrManual},
		{"rest after age prompt", `<div class="over18-modal is-active">confirm</div>` + list +
			`<script>setTimeout(() => document.body.innerHTML = '<h1>Please take a rest.</h1>', 1500)</script>`, browser.ErrRateLimited},
		{"after heartbeat", list, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "after heartbeat" {
				// The Manager's default WebSocket ping interval is 20 seconds.
				time.Sleep(22 * time.Second)
			}
			events = nil
			html, _, err := fetch("data:text/html,"+url.PathEscape(tc.html), rules(false))
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if tc.name == "resume after manual prompt" {
				if len(events) != 2 || !events[0] || events[1] || !strings.Contains(html, ">confirmed</a>") {
					t.Fatalf("expected pause and resume, got %v", events)
				}
			} else if tc.name == "rest after age prompt" {
				if len(events) != 2 || !events[0] || events[1] {
					t.Fatalf("expected pause and resume before rate limit, got %v", events)
				}
			} else if len(events) != 0 {
				t.Fatalf("unexpected age prompt: %v", events)
			}
		})
	}
}

func TestAutoConfirmRejectsNonSitePage(t *testing.T) {
	manager, profile := testBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := browser.Client{Config: config.Config{Manager: manager, Profile: profile, AutoConfirmAge: true}}
	fetch, closeTab, err := client.Open(ctx, func(bool) error {
		t.Fatal("automatic mode should not enter the operator wait")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer closeTab()
	const html = `<div class="over18-modal is-active">
		<a class="button is-success is-large" href="https://javdb.com/over18?respond=1"
		   onclick="return false">Yes, I am.</a>
	</div>`
	_, _, err = fetch("data:text/html,"+url.PathEscape(html), rules(false))
	if !errors.Is(err, browser.ErrAgeRequired) {
		t.Fatalf("unexpected result on unrelated origin: %v", err)
	}
}

// This test owns the dedicated test profile and stops it after checking that
// closing a batch tab leaves the browser available for the next batch.
func TestManagedProfileLifecycle(t *testing.T) {
	manager, profile := testBrowser(t)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	client := browser.NewClient(config.Config{Manager: manager, Profile: profile})
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 20*time.Second)
		defer stop()
		if err := client.Shutdown(cleanup); err != nil {
			t.Error(err)
		}
	}()
	const html = `<div class="movie-list"><div><a class="box">inline test</a></div></div>`
	for range 2 {
		fetch, closeTab, err := client.Open(ctx, func(bool) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		defer closeTab()
		result, _, err := fetch("data:text/html,"+url.PathEscape(html), rules(false))
		closeTab()
		closeTab()
		if err != nil || !strings.Contains(result, "inline test") {
			t.Fatalf("cannot read inline page: %v", err)
		}
	}
	cleanup, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	if err := client.Shutdown(cleanup); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(cleanup, http.MethodGet, manager+"/api/profiles/"+url.PathEscape(profile)+"/cdp/json/version", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("profile still running after explicit cleanup: HTTP %d", response.StatusCode)
	}
}
