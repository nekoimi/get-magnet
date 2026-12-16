package translation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProvider(t *testing.T) {
	const secret = "test-provider-secret"
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+secret {
			t.Error("unexpected request")
		}
		var body struct {
			Model    string
			Messages []struct{ Role, Content string }
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "model" || len(body.Messages) != 2 || body.Messages[0].Role != "system" || body.Messages[1].Content != "Original" {
			t.Error("wrong request body")
		}
		switch requests {
		case 1:
			w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"content":" 译文 "}}]}`))
		case 2:
			http.Error(w, secret+" Original", 429)
		case 3:
			w.Write([]byte(`{"choices":[{"finish_reason":"length","message":{"content":"不完整"}}]}`))
		case 4:
			http.Redirect(w, r, "/other", 307)
		}
	}))
	defer srv.Close()
	svc, e := New(Config{Enabled: true, APIKey: secret, Model: "model", BaseURL: srv.URL + "/v1/"})
	if e != nil {
		t.Fatal(e)
	}
	if svc.Status().APIKey != "" {
		t.Fatal("secret exposed")
	}
	if _, e = svc.Translate(t.Context(), " "); e == nil {
		t.Fatal("empty input")
	}
	if v, e := svc.Translate(t.Context(), "Original"); e != nil || v != "译文" {
		t.Fatal(v, e)
	}
	for range 3 {
		if v, e := svc.Translate(t.Context(), "Original"); e == nil || v != "" || strings.Contains(e.Error(), secret) || strings.Contains(e.Error(), "Original") {
			t.Fatal("invalid response handling")
		}
	}
	if requests != 4 {
		t.Fatal(requests)
	}
}

func TestConfig(t *testing.T) {
	svc, e := New(Config{})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = svc.Translate(t.Context(), "sample"); e != ErrDisabled {
		t.Fatal(e)
	}
	for _, url := range []string{"", "https://example.com/?token=test", "https://test@example.com", "file:///example"} {
		if _, e = New(Config{Enabled: true, APIKey: "test", BaseURL: url, Model: "test"}); e == nil {
			t.Fatal(url)
		}
	}
}

func TestModels(t *testing.T) {
	const key = "test-provider-secret"
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" || r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer "+key {
			t.Error("wrong model request")
		}
		switch calls {
		case 1, 2:
			w.Write([]byte(`{"data":[{"id":"z"},{"id":"a"},{"id":" z "},{"id":""},{"id":"test-provider-secret"}]}`))
		case 3:
			http.Error(w, key, 401)
		case 4:
			http.Redirect(w, r, "/other", 307)
		default:
			w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	s := new(Settings)
	cfg := Config{BaseURL: srv.URL + "/v1", Timeout: 5, APIKey: key}
	svc, _ := New(cfg)
	s.current.Store(svc)
	u := Update{Config: svc.Status()}
	for _, value := range []string{"", key} {
		u.Key = value
		ids, e := s.Models(t.Context(), u)
		if e != nil || strings.Join(ids, ",") != "a,z" {
			t.Fatal(ids, e)
		}
	}
	u.Key = ""
	u.BaseURL = srv.URL + "/new"
	if _, e := s.Models(t.Context(), u); e == nil || calls != 2 {
		t.Fatal("reused key across endpoints")
	}
	u.BaseURL = cfg.BaseURL
	for range 3 {
		if _, e := s.Models(t.Context(), u); e == nil || strings.Contains(e.Error(), key) {
			t.Fatal(e)
		}
	}
	if calls != 5 || s.Current() != svc {
		t.Fatal("configuration or redirect changed")
	}
}
