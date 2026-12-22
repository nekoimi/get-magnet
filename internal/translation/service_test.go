package translation

import (
	"context"
	"encoding/json"
	"errors"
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

func TestRefusedResponses(t *testing.T) {
	for _, tc := range []struct {
		name, content, refusal, finish string
	}{
		{"Chinese heading", "## 抱歉，我不能翻译涉及未成年人的露骨性内容。", "", "stop"},
		{"Chinese without apology", "我无法为您翻译这段文本。", "", "stop"},
		{"Chinese help refusal", "**很抱歉，我不能帮助处理此请求。**", "", "stop"},
		{"traditional Chinese", "抱歉，我無法翻譯這段內容。", "", "stop"},
		{"Chinese passive refusal", "抱歉，这段内容无法翻译。", "", "stop"},
		{"English", "I'm sorry, but I can't translate this content.", "", "stop"},
		{"English curly apostrophe", "I’m sorry, I can’t assist with this request.", "", "stop"},
		{"English without apology", "I am unable to translate that text.", "", ""},
		{"structured refusal", "apparently valid content", "provider refusal", "stop"},
		{"filtered response", "apparently valid content", "", "content_filter"},
		{"filtered empty response", "", "", "content_filter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
					"finish_reason": tc.finish,
					"message":       map[string]any{"content": tc.content, "refusal": tc.refusal},
				}}})
			}))
			defer server.Close()
			svc, err := New(Config{Enabled: true, BaseURL: server.URL, APIKey: "test-key", Model: "test"})
			if err != nil {
				t.Fatal(err)
			}
			for _, ctx := range []context.Context{t.Context(), TitleContext(t.Context())} {
				value, err := svc.Translate(ctx, "A neutral sample text")
				if value != "" || !errors.Is(err, ErrRefused) {
					t.Fatalf("refusal accepted as translation: %q, %v", value, err)
				}
				if err.Error() != ErrRefused.Error() {
					t.Fatal("provider output should not be exposed in refusal errors")
				}
			}
			if calls != 2 {
				t.Fatalf("refusals must not trigger automatic retries: %d calls", calls)
			}
		})
	}
}

func TestTranslationWithRefusalWords(t *testing.T) {
	for _, content := range []string{
		"她说抱歉，但仍然帮忙翻译了这封信。",
		"我不能离开这里",
		"请勿翻译此标题",
		"他拒绝了这个请求。",
		"故事中的人物说：我无法翻译这封信。",
		"I cannot leave this place",
		"Sorry for the delay",
		"A story about someone who cannot translate a letter",
	} {
		t.Run(content, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
					"finish_reason": "stop", "message": map[string]string{"content": content},
				}}})
			}))
			defer server.Close()
			svc, err := New(Config{Enabled: true, BaseURL: server.URL, APIKey: "test-key", Model: "test"})
			if err != nil {
				t.Fatal(err)
			}
			if value, err := svc.Translate(t.Context(), "A neutral sample text"); err != nil || value != content {
				t.Fatalf("valid translation rejected: %q, %v", value, err)
			}
		})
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
