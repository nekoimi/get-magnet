package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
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
	ws, err := (&Client{Config: config.Config{Manager: s.URL, Profile: "test"}}).endpoint(context.Background())
	if err != nil || ws != "ws://localhost:1234/profile/cdp" {
		t.Fatal(ws, err)
	}
}

func TestOpenFailureReleasesProfile(t *testing.T) {
	var stops atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/profiles/test/cdp/json/version":
			json.NewEncoder(w).Encode(map[string]string{"webSocketDebuggerUrl": "ws://" + r.Host + "/cdp"})
		case "GET /cdp":
			http.Error(w, "CDP is unavailable", http.StatusServiceUnavailable)
		case "POST /api/profiles/test/stop":
			stops.Add(1)
			fmt.Fprint(w, `{"ok":true}`)
		default:
			t.Errorf("unexpected operation: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	c := NewClient(config.Config{Manager: s.URL, Profile: "test"})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	page, closeTab, err := c.Open(ctx, func(bool) error { return nil })
	if err == nil || page != nil || closeTab != nil {
		t.Fatalf("expected a failed CDP connection: %v", err)
	}
	if err := c.life.lock(t.Context()); err != nil {
		t.Fatal(err)
	}
	active, scheduled := c.life.active, c.life.timer != nil
	c.life.unlock()
	if active != 0 || !scheduled {
		t.Fatal("failed tab setup leaked its profile lease or omitted idle cleanup")
	}
	shutdownProfile(t, c)
	if stops.Load() != 1 {
		t.Fatal("failed browser setup must still be cleaned up on service exit")
	}
}

func TestManagerDoesNotFollowRedirects(t *testing.T) {
	var leaked atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked.Store(true)
	}))
	defer target.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer s.Close()
	c := &Client{Config: config.Config{Manager: s.URL, Profile: "test", Token: "manager-test-secret"}}
	_, err := c.endpoint(t.Context())
	if err == nil || !strings.Contains(err.Error(), "307") || leaked.Load() || strings.Contains(err.Error(), c.Config.Token) {
		t.Fatalf("Manager redirects must not forward credentials or expose them in errors: %v", err)
	}
}
