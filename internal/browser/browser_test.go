package browser

import (
	"context"

	"fmt"
	"net/http"
	"net/http/httptest"

	"testing"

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
