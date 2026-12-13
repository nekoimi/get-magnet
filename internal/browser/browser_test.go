package browser

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nekoimi/get-magnet/internal/config"
)

func TestManager(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /api/profiles/test/launch":
			w.WriteHeader(409)
		case "GET /api/profiles/test/cdp/json/version":
			fmt.Fprint(w, `{"webSocketDebuggerUrl":"ws://localhost:1234/profile/cdp"}`)
		default:
			t.Error(r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	ws, err := (Client{Config: config.Config{Manager: s.URL, Profile: "test"}}).endpoint(context.Background())
	if err != nil || ws != "ws://localhost:1234/profile/cdp" {
		t.Fatal(ws, err)
	}
}

// TestRenderedPrompts uses a dedicated test profile and inline documents only.
func TestRenderedPrompts(t *testing.T) {
	manager, profile := os.Getenv("SCRAPIO_TEST_MANAGER"), os.Getenv("SCRAPIO_TEST_PROFILE")
	if manager == "" || profile == "" {
		t.Skip("requires SCRAPIO_TEST_MANAGER and SCRAPIO_TEST_PROFILE")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	client := Client{Config: config.Config{Manager: manager, Profile: profile}}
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
		{"login", `<input type=password>`, ErrManual},
		{"login above age prompt", `<input type=password><div class="over18-modal is-active"></div>`, ErrManual},
		{"resume after manual prompt", `<div class="over18-modal is-active">confirm</div>` + list +
			`<script>setTimeout(() => document.body.innerHTML = '<div class="movie-list"><div><a class="box">confirmed</a></div></div>', 1500)</script>`, nil},
		{"visible challenge", `<div id="challenge-running">confirm</div>` + list, ErrManual},
		{"after heartbeat", list, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "after heartbeat" {
				// The Manager's default WebSocket ping interval is 20 seconds.
				time.Sleep(22 * time.Second)
			}
			events = nil
			html, _, err := fetch("data:text/html,"+url.PathEscape(tc.html), false)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if tc.name == "resume after manual prompt" {
				if len(events) != 2 || !events[0] || events[1] || !strings.Contains(html, ">confirmed</a>") {
					t.Fatalf("expected pause and resume, got %v", events)
				}
			} else if len(events) != 0 {
				t.Fatalf("unexpected age prompt: %v", events)
			}
		})
	}
}

func TestAutoConfirmRejectsNonSitePage(t *testing.T) {
	manager, profile := os.Getenv("SCRAPIO_TEST_MANAGER"), os.Getenv("SCRAPIO_TEST_PROFILE")
	if manager == "" || profile == "" {
		t.Skip("requires SCRAPIO_TEST_MANAGER and SCRAPIO_TEST_PROFILE")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := Client{Config: config.Config{Manager: manager, Profile: profile, AutoConfirmAge: true}}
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
	_, _, err = fetch("data:text/html,"+url.PathEscape(html), false)
	if !errors.Is(err, ErrAgeRequired) {
		t.Fatalf("unexpected result on unrelated origin: %v", err)
	}
}
