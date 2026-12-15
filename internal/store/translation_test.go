package store

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/translation"
)

func TestTranslationSettings(t *testing.T) {
	db := Store{DB: isolatedDB(t)}
	ctx := t.Context()
	if e := db.Init(model.Task{Name: "test", Source: "one", URL: "https://one.test/list", Pages: 1}); e != nil {
		t.Fatal(e)
	}
	const token = "test-api-key"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("missing credential")
		}
		var req struct{ Model string }
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil || req.Model != "draft" {
			t.Error("wrong draft model")
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"你好"}}]}`))
	}))
	defer srv.Close()
	legacy := translation.Config{Enabled: true, BaseURL: srv.URL, APIKey: token, Model: "old"}
	settings, e := translation.Open(ctx, db, "test-secret", legacy)
	if e != nil {
		t.Fatal(e)
	}
	old := settings.Current()
	c := settings.Status()
	if !c.HasKey || c.APIKey != "" || c.Revision != 1 || !c.Enabled {
		t.Fatal("initial configuration missing")
	}
	_, sealed, e := db.LoadTranslation(ctx)
	if e != nil || len(sealed) == 0 || bytes.Contains(sealed, []byte(token)) {
		t.Fatal("key not encrypted")
	}
	draft := translation.Update{Config: c.Config}
	draft.BaseURL = srv.URL + "/different"
	if _, e = settings.Test(ctx, &draft); e == nil {
		t.Fatal("reused key on another endpoint")
	}
	if _, e = settings.Save(ctx, draft); e == nil {
		t.Fatal("saved another endpoint without a new key")
	}
	draft.BaseURL = srv.URL + "/"
	draft.Model = "draft"
	draft.Enabled = false
	if v, e := settings.Test(ctx, &draft); e != nil || v != "你好" {
		t.Fatal(e)
	}
	if settings.Status() != c {
		t.Fatal("test changed saved settings")
	}
	next, e := settings.Save(ctx, draft)
	if e != nil || next.Enabled || !next.HasKey || next.Model != "draft" || old.Status().Model != "old" {
		t.Fatal("save", e)
	}
	if _, e = settings.Save(ctx, draft); e == nil {
		t.Fatal("stale edit")
	}
	settings, e = translation.Open(ctx, db, "test-secret", legacy)
	if e != nil || settings.Status() != next {
		t.Fatal("settings not retained after restart", e)
	}
	if _, e = settings.Current().Translate(ctx, "sample"); e != translation.ErrDisabled {
		t.Fatal("disabled translator ran")
	}
	draft.Config = next.Config
	draft.Enabled = true
	next, e = settings.Save(ctx, draft)
	if e != nil {
		t.Fatal(e)
	}
	if v, e := settings.Current().Translate(ctx, "sample"); e != nil || v != "你好" {
		t.Fatal("live update failed", e)
	}
	settings, e = translation.Open(ctx, db, "rotated-secret", legacy)
	if e != nil || settings.Status().Enabled || !settings.Status().KeyUnavailable {
		t.Fatal("rotation did not disable translation", e)
	}
	draft.Config = settings.Status().Config
	draft.Key = "replacement"
	next, e = settings.Save(ctx, draft)
	if e != nil || next.KeyUnavailable || !next.HasKey {
		t.Fatal("replacement failed", e)
	}
	next, e = settings.Save(ctx, translation.Update{Config: next.Config, ClearKey: true})
	if e != nil || next.HasKey {
		t.Fatal("removal failed", e)
	}
	_, sealed, e = db.LoadTranslation(ctx)
	if e != nil || len(sealed) != 0 {
		t.Fatal("key still present")
	}
}
