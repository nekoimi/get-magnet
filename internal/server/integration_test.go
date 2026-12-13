package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nekoimi/get-magnet/internal/collect"
	database "github.com/nekoimi/get-magnet/internal/db"
	"github.com/nekoimi/get-magnet/internal/pkg/jwt"
	"github.com/nekoimi/get-magnet/internal/store"
)

type fakeBrowser struct {
	block  bool
	manual bool
}

func (b fakeBrowser) Open(ctx context.Context) (func(string, bool) (string, string, error), func(), error) {
	return func(raw string, detail bool) (string, string, error) {
		if b.block {
			<-ctx.Done()
			return "", "", ctx.Err()
		}
		if b.manual {
			return "<input type=password>", raw, nil
		}
		if !detail {
			return `<div class="movie-list"><div><a class="box" href="/v/one"></a><a class="box" href="/v/two"></a></div></div>`, raw, nil
		}
		if strings.HasSuffix(raw, "two") {
			return "<div></div>", raw, nil
		}
		return `<div class="video-detail"><h2>=sample</h2></div><div class="movie-panel-info"><div class="first-block"><span class="value">abc-01</span></div></div><div id="magnets-content"><div class="item"><div><a href="magnet:?xt=urn:btih:1111111111111111111111111111111111111111">HD</a></div></div></div>`, raw, nil
	}, func() {}, nil
}

func TestIntegration(t *testing.T) {
	dsn := os.Getenv("SCRAPIO_TEST_DSN")
	if dsn == "" {
		t.Skip("requires SCRAPIO_TEST_DSN (PostgreSQL URL)")
	}
	ctx := context.Background()
	base, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	schema := fmt.Sprintf("test_scrapio_%d", time.Now().UnixNano())
	if _, err = base.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer base.Exec("DROP SCHEMA " + schema + " CASCADE")
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	t.Setenv("SCRAPIO_ADMIN_PASSWORD", "test-only")
	engine, err := database.Open(dsn + sep + "search_path=" + schema)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	conn := engine.DB().DB
	db := store.Store{DB: conn}
	if err = db.Init(); err != nil {
		t.Fatal(err)
	}
	runner := &collect.Runner{DB: db, Parent: ctx, Browser: fakeBrowser{}}
	handler := Router(runner, true)
	jwt.SetSecret("integration-only")
	var token jwt.TokenResult
	call := func(method, path, body string) string {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", token.Token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	var login struct{ Data jwt.TokenResult }
	if err := json.Unmarshal([]byte(call("POST", "/api/auth/login", `{"username":"admin","plain":"test-only"}`)), &login); err != nil || login.Data.Token == "" {
		t.Fatal("login failed", err)
	}
	token = login.Data
	if !strings.Contains(call("GET", "/api/v1/me", ""), "admin") {
		t.Fatal("missing admin")
	}
	if os.Getenv("CHECK_UI") == "1" {
		if !strings.Contains(call("GET", "/", ""), "assets/") {
			t.Fatal("UI missing")
		}
	}
	call("POST", "/api/runs", "{}")
	runner.Wait()
	list, err := db.Runs(ctx, 0)
	if err != nil || len(list) != 1 || list[0].Status != "partial" || list[0].Added != 1 || list[0].Failed != 1 {
		t.Fatal(list, err)
	}
	call("POST", "/api/runs", "{}")
	runner.Wait()
	list, _ = db.Runs(ctx, 0)
	if list[0].Duplicates != 1 {
		t.Fatal(list)
	}
	var result struct {
		Data struct {
			Total int
			Items []store.Item
		}
	}
	raw := call("GET", "/api/items?q=ABC&run=1", "")
	if err = json.Unmarshal([]byte(raw), &result); err != nil || result.Data.Total != 1 || result.Data.Items[0].Number != "ABC-01" {
		t.Fatal(raw, err)
	}
	if !strings.Contains(call("POST", "/api/items/export", `{"format":"csv","ids":[1]}`), "'=sample") {
		t.Fatal("csv")
	}
	if !strings.HasPrefix(call("POST", "/api/items/export", `{"format":"txt","q":"sample"}`), "magnet:") {
		t.Fatal("txt")
	}
	runner.Browser = fakeBrowser{block: true}
	id, _, err := runner.Start(collect.Request{}, "manual")
	if err != nil {
		t.Fatal(err)
	}
	again, started, _ := runner.Start(collect.Request{}, "manual")
	if again != id || started || !runner.Stop(id) {
		t.Fatal(again, id)
	}
	runner.Wait()
	list, _ = db.Runs(ctx, id)
	if list[0].Status != "stopped" {
		t.Fatal(list)
	}
	runner.Browser = fakeBrowser{manual: true}
	call("POST", "/api/runs", `{"url":"https://javdb.com/v/one/?utm_source=test"}`)
	runner.Wait()
	list, _ = db.Runs(ctx, 0)
	if list[0].Status != "completed" || list[0].Duplicates != 1 {
		t.Fatal("known detail should skip the browser", list)
	}
	call("POST", "/api/runs", "{}")
	runner.Wait()
	list, _ = db.Runs(ctx, 0)
	if list[0].Status != "manual" {
		t.Fatal(list)
	}
	_, err = db.Exec(`CREATE TABLE magnets AS SELECT 7 id,'JavDB' origin,'legacy' number,'示例' title,'actor' actress0,'https://javdb.com' raw_url_host,'/v/sample' raw_url_path,'magnet:?xt=urn:btih:2222222222222222222222222222222222222222' optimal_link,'[]' links,timestamp '2024-12-31 23:59:59' created_at,0 status`)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"新增 1", "重复 1"} {
		var b bytes.Buffer
		if err = db.Import(ctx, &b); err != nil || !strings.Contains(b.String(), expected) {
			t.Fatal(err, b.String())
		}
	}
	var status int
	day := call("GET", "/api/items?q=legacy&from=2024-12-31&until=2024-12-31", "")
	if !strings.Contains(day, "LEGACY") {
		t.Fatal("legacy timestamp shifted to another day", day)
	}
	if err = db.QueryRow("SELECT status FROM magnets WHERE id=7").Scan(&status); err != nil || status != 0 {
		t.Fatal(err, status)
	}
	if _, err = db.Save(ctx, store.Item{Origin: "JavDB", URL: "https://javdb.com/v/sample", Number: "ABC-01", Title: "other", Links: result.Data.Items[0].Links}, 0); err != store.ErrConflict {
		t.Fatal(err)
	}
}
