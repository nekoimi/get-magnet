package server

import (
	"cmp"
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

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/collect"
	database "github.com/nekoimi/get-magnet/internal/db"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/pkg/jwt"
	"github.com/nekoimi/get-magnet/internal/profile"
	"github.com/nekoimi/get-magnet/internal/source"
	"github.com/nekoimi/get-magnet/internal/source/javdb"
	"github.com/nekoimi/get-magnet/internal/store"
	"github.com/nekoimi/get-magnet/internal/translation"
)

type fakeBrowser struct {
	promote     bool
	wrongNumber bool
	block       bool
	manual      bool
	waiting     chan struct{}
	confirmed   chan struct{}
}

func (b fakeBrowser) Open(ctx context.Context, onAge func(bool) error) (browser.Page, func(), error) {
	return func(raw string, rules browser.Rules) (string, string, error) {
		detail := strings.Contains(raw, "/v/")
		if b.waiting != nil && !detail {
			if err := onAge(true); err != nil {
				return "", "", err
			}
			close(b.waiting)
			select {
			case <-ctx.Done():
				return "", "", ctx.Err()
			case <-b.confirmed:
			}
			if err := onAge(false); err != nil {
				return "", "", err
			}
		}
		if b.block {
			<-ctx.Done()
			return "", "", ctx.Err()
		}
		if b.manual {
			return "", "", browser.ErrManual
		}
		if strings.Contains(raw, "/actors/AB12") {
			return `<h2><span class="actor-section-name">演员甲</span><span class="section-meta">Profile Alias</span><span class="section-meta">40 movie(s)</span></h2><div class="movie-list"><div><a class="box" href="/v/one"></a><a class="box" href="/v/new"></a></div></div>`, raw, nil
		}
		if strings.Contains(raw, "/series/S1") {
			return `<div class="movie-list"><div><a class="box" href="/v/one"></a><a class="box" href="/v/series4"></a><a class="box" href="/v/series5"></a><a class="box" href="/v/series6"></a></div></div>`, raw, nil
		}
		if !detail {
			return `<div hidden><input type="password"></div><div class="movie-list"><div><a class="box" href="/v/one"></a><a class="box" href="/v/two"></a></div></div>`, raw, nil
		}
		if strings.HasSuffix(raw, "two") {
			return "<div></div>", raw, nil
		}
		// Imported before the series migration. No series and no magnets remain.
		if strings.HasSuffix(raw, "/sample") {
			return `<div class="movie-panel-info"><div class="panel-block first-block"><span class="value">legacy</span></div></div>`, raw, nil
		}
		number := "abc-01"
		if strings.Contains(raw, "/v/series") {
			number = "ABC-0" + raw[len(raw)-1:]
		}
		if b.wrongNumber {
			number = "BAD-001"
		}
		extra := ""
		if b.promote {
			extra = `<a href="magnet:?xt=urn:btih:3333333333333333333333333333333333333333"><span class="tag">HD</span><span class="tag">Subtitle</span></a>`
		}
		if strings.HasSuffix(raw, "new") {
			number = "abc-03"
		}
		return `<div class="video-detail"><h2>=sample</h2></div><div class="movie-panel-info"><div class="panel-block"><strong>Series:</strong><span class="value"><a href="/series/S1">沿途风景</a></span></div><div class="first-block"><span class="value">` + number + `</span></div><div class="panel-block"><span class="value"><a class="actor-female" href="/actors/AB12">演员甲</a></span></div></div><div id="magnets-content"><div class="item"><div><a href="magnet:?xt=urn:btih:1111111111111111111111111111111111111111"><span class="tag">HD</span></a>` + extra + `</div></div></div>`, raw, nil
	}, func() {}, nil
}

func TestIntegration(t *testing.T) {
	dsn := cmp.Or(os.Getenv("GET_MAGNET_TEST_DSN"), os.Getenv("SCRAPIO_TEST_DSN"))
	if dsn == "" {
		t.Skip("requires GET_MAGNET_TEST_DSN (PostgreSQL URL)")
	}
	ctx := context.Background()
	base, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	schema := fmt.Sprintf("test_get_magnet_%d", time.Now().UnixNano())
	if _, err = base.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer base.Exec("DROP SCHEMA " + schema + " CASCADE")
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	t.Setenv("GET_MAGNET_ADMIN_PASSWORD", "test-only")
	engine, err := database.Open(dsn + sep + "search_path=" + schema)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	conn := engine.DB().DB
	db := store.Store{DB: conn}
	seed := model.Task{Name: "默认", Source: "javdb", URL: javdb.Default, CategoryID: 1, ID: 1, Pages: 3}
	if err = db.Init(seed); err != nil {
		t.Fatal(err)
	}
	seed.Cron = "0 3 * * *"
	if err = db.Init(seed); err != nil {
		t.Fatal(err)
	}
	runner := &collect.Runner{DB: db, Sources: source.NewRegistry(javdb.Source{}, fixtureSource{}), Parent: ctx, Browser: fakeBrowser{}}
	sched := collect.NewScheduler(runner)
	if err = sched.Start(); err != nil {
		t.Fatal(err)
	}
	defer sched.Stop()
	if sched.Next(1) != nil {
		t.Fatal("legacy configuration was applied twice")
	}
	handler := Router(sched, true)
	const temporary = `{"source":"javdb","category_id":1,"url":"https://javdb.com/censored"}`
	runs := func(ctx context.Context, id int64) ([]model.Run, error) {
		if id != 0 {
			v, e := db.Run(ctx, id)
			return []model.Run{v}, e
		}
		list, _, e := db.History(ctx, store.RunFilter{Limit: 100})
		return list, e
	}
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
		if path == "/api/items/export" && !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment; filename=get-magnet.") {
			t.Fatal("unexpected export filename", w.Header().Get("Content-Disposition"))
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
		if ui := call("GET", "/", ""); !strings.Contains(ui, "assets/") || !strings.Contains(ui, "<title>get-magnet</title>") {
			t.Fatal("UI missing")
		}
	}
	call("POST", "/api/runs", temporary)
	runner.Wait()
	list, err := runs(ctx, 0)
	if err != nil || len(list) != 1 || list[0].Status != "partial" || list[0].Added != 1 || list[0].AddedCensored != 1 || list[0].CategoryMode != "auto" || list[0].Failed != 1 {
		t.Fatal(list, err)
	}
	call("POST", "/api/runs", temporary)
	runner.Wait()
	list, _ = runs(ctx, 0)
	if list[0].Duplicates != 1 {
		t.Fatal(list)
	}
	var result struct {
		Data struct {
			Total int
			Items []model.Item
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
	id, _, err := sched.Run(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	again, started, _ := sched.Run(ctx, 1)
	if again != id || started || !runner.Stop(id) {
		t.Fatal(again, id)
	}
	runner.Wait()
	list, _ = runs(ctx, id)
	if list[0].Status != "stopped" {
		t.Fatal(list)
	}
	runner.Browser = fakeBrowser{manual: true}
	call("POST", "/api/runs", `{"source":"javdb","category_id":1,"url":"https://javdb.com/v/one/?locale=zh-CN&utm_source=test"}`)
	runner.Wait()
	list, _ = runs(ctx, 0)
	if list[0].Status != "completed" || list[0].Duplicates != 1 {
		t.Fatal("known detail should skip the browser", list)
	}
	call("POST", "/api/runs", temporary)
	runner.Wait()
	list, _ = runs(ctx, 0)
	if list[0].Status != "manual" {
		t.Fatal(list)
	}
	// A scheduled run cannot wait for an operator or retry an unknown prompt.
	blocked := fakeBrowser{waiting: make(chan struct{}), confirmed: make(chan struct{})}
	close(blocked.confirmed)
	runner.Browser = blocked
	scheduled, started, err := runner.Enqueue(ctx, seed, "schedule")
	if err != nil || !started {
		t.Fatal("schedule", started, err)
	}
	runner.Wait()
	state, err := runs(ctx, scheduled)
	if err != nil || len(state) != 1 || state[0].Status != "manual" || state[0].Finished == nil ||
		len(state[0].Errors) != 1 || state[0].Errors[0] != browser.ErrAgeRequired.Error() {
		t.Fatal(state, err)
	}
	for _, stop := range []bool{false, true} {
		b := fakeBrowser{waiting: make(chan struct{}), confirmed: make(chan struct{})}
		runner.Browser = b
		id, _, err := sched.Run(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-b.waiting:
		case <-time.After(5 * time.Second):
			runner.Stop(id)
			t.Fatal("no waiting state")
		}
		state, err := runs(ctx, id)
		if err != nil || len(state) != 1 || state[0].Status != "waiting_age" || state[0].Finished != nil {
			runner.Stop(id)
			t.Fatal(state, err)
		}
		want := "partial"
		if stop {
			runner.Stop(id)
			want = "stopped"
		} else {
			close(b.confirmed)
		}
		runner.Wait()
		state, err = runs(ctx, id)
		if err != nil || len(state) != 1 || state[0].Status != want || state[0].Finished == nil {
			t.Fatal(state, err)
		}
	}
	// The dual-database import is exercised in internal/legacy. Keep a
	// historical source here for the API date, identity and backfill checks.
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Save(ctx, model.Item{Origin: "JavDB", Number: "legacy", Title: "示例", URL: "https://javdb.com/v/sample", ActorRefs: []model.ActorRef{{Name: "actor"}}, Links: []string{"magnet:?xt=urn:btih:2222222222222222222222222222222222222222"}, Created: time.Date(2024, 12, 31, 23, 59, 59, 0, loc)}, 0); err != nil {
		t.Fatal(err)
	}
	day := call("GET", "/api/items?q=legacy&from=2024-12-31&until=2024-12-31", "")
	if !strings.Contains(day, "LEGACY") {
		t.Fatal("legacy timestamp shifted to another day", day)
	}
	if _, err = db.Save(ctx, model.Item{Origin: "JavDB", URL: "https://javdb.com/v/sample", Number: "ABC-01", Title: "other", Links: result.Data.Items[0].Links}, 0); err != store.ErrConflict {
		t.Fatal(err)
	}

	if !strings.Contains(call("GET", "/api/actors/1", ""), "https://javdb.com/actors/AB12") {
		t.Fatal("missing actor source")
	}
	call("PUT", "/api/actors/1", `{"name":"新名称","aliases":["别名"," 别名 "],"remark":"示例","profile":{"birthday":"1998-01-02","height_cm":162.5,"locked_fields":["height_cm"]}}`)
	if !strings.Contains(call("GET", "/api/actors?q=别名&source=javdb", ""), `"total":1`) {
		t.Fatal("alias")
	}
	if !strings.Contains(call("GET", "/api/items?q=别名&actor_id=1", ""), "新名称") {
		t.Fatal("actor search")
	}
	if !strings.Contains(call("POST", "/api/items/export", `{"format":"csv","actor_id":1}`), "新名称") {
		t.Fatal("actor CSV")
	}
	var actor struct{ Data int64 }
	if err = json.Unmarshal([]byte(call("POST", "/api/actors", `{"name":"乙"}`)), &actor); err != nil {
		t.Fatal(err)
	}
	call("PUT", "/api/items/1/actors", fmt.Sprintf(`{"actor_ids":[%d,1]}`, actor.Data))
	if !strings.Contains(call("GET", fmt.Sprint("/api/actors/", actor.Data), ""), `"item_count":1`) {
		t.Fatal("relation")
	}
	call("PUT", "/api/items/1/actors", `{"actor_ids":[1]}`)
	call("DELETE", fmt.Sprint("/api/actors/", actor.Data), "")
	// Hold one run open, queue a second task, and edit its configuration.
	runner.Browser = fakeBrowser{block: true}
	createID := func(path, body string) int64 {
		var result struct{ Data int64 }
		if err := json.Unmarshal([]byte(call("POST", path, body)), &result); err != nil || result.Data == 0 {
			t.Fatal(path, result, err)
		}
		return result.Data
	}
	catID := createID("/api/categories", `{"name":"测试分类","color":"#119977"}`)
	task := fmt.Sprintf(`{"name":"补采","source":"javdb","category_id":%d,"entry_url":"https://javdb.com/v/one","max_pages":4,"cron":"0 3 * * *","schedule_enabled":true}`, catID)
	taskID := createID("/api/tasks", task)
	taskPath := fmt.Sprint("/api/tasks/", taskID)
	if sched.Next(taskID) == nil {
		t.Fatal("schedule missing")
	}
	call("PATCH", taskPath+"/schedule", `{"schedule_enabled":false}`)
	if sched.Next(taskID) != nil {
		t.Fatal("not paused")
	}
	if !strings.Contains(call("GET", taskPath, ""), `"max_pages":1`) {
		t.Fatal("detail page limit")
	}
	first, _, err := sched.Run(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	second, created, err := sched.Run(ctx, taskID)
	if err != nil || !created {
		t.Fatal(err)
	}
	if !strings.Contains(call("POST", taskPath+"/run", "{}"), `"created":false`) {
		t.Fatal("duplicate")
	}
	call("PUT", taskPath, strings.ReplaceAll(strings.ReplaceAll(task, "补采", "新名称"), fmt.Sprintf(`"category_id":%d`, catID), `"category_id":2`))
	state2, err := db.Run(ctx, second)
	if err != nil || state2.Status != "queued" || state2.TaskName != "补采" || state2.CategoryID != catID {
		t.Fatal(state2, err)
	}
	if err := db.DeleteCategory(ctx, catID, 3); err != store.ErrInUse {
		t.Fatal("queued category must be protected", err)
	}
	extra, _, e := runner.Enqueue(ctx, model.Task{Source: "javdb", URL: javdb.Default, CategoryID: 1}, "manual")
	if e != nil || !runner.Stop(extra) || !runner.Stop(first) {
		t.Fatal("cancel", e)
	}
	runner.Wait()
	state2, _ = db.Run(ctx, second)
	if state2.Status != "completed" || state2.Duplicates != 1 {
		t.Fatal(state2)
	}
	if !strings.Contains(call("GET", fmt.Sprintf("/api/runs?task_id=%d&status=completed&page=1&size=1", taskID), ""), `"total":1`) {
		t.Fatal("history")
	}
	if !strings.Contains(call("GET", "/api/items?category_id=2&source=javdb", ""), `"total":1`) {
		t.Fatal("category overwritten")
	}
	call("POST", "/api/items/move", fmt.Sprintf(`{"ids":[1],"category_id":%d}`, catID))
	if !strings.Contains(call("POST", "/api/items/export", fmt.Sprintf(`{"format":"csv","category_id":%d}`, catID)), "测试分类") {
		t.Fatal("category csv")
	}
	call("DELETE", taskPath, "")
	if sched.Next(taskID) != nil {
		t.Fatal("deleted schedule")
	}
	call("POST", fmt.Sprintf("/api/categories/%d/move", catID), `{"category_id":2}`)
	if !strings.Contains(call("GET", "/api/categories", ""), `"items":1`) {
		t.Fatal("stats")
	}
	state2, _ = db.Run(ctx, second)
	if state2.CategoryName != "测试分类" || state2.TaskName != "补采" || state2.TaskID != 0 {
		t.Fatal(state2)
	}
	// Restart with a persisted queue.
	queued, _, e := db.Enqueue(ctx, model.Run{Source: "javdb", CategoryID: 1, Entry: "https://javdb.com/v/one", Pages: 1, Kind: "detail", Trigger: "manual"})
	if e != nil {
		t.Fatal(e)
	}
	if err = runner.Resume(); err != nil {
		t.Fatal(err)
	}
	runner.Wait()
	resumed, e := db.Run(ctx, queued)
	if e != nil || resumed.Status != "completed" {
		t.Fatal(resumed, e)
	}

	runner.Browser = fakeBrowser{}
	if _, err = db.Exec(`UPDATE items SET actors_pending=true WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/actors/backfill", `{"source":"javdb"}`)
	runner.Wait()
	castRuns, err := runs(ctx, 0)
	if err != nil || castRuns[0].Kind != "actor_backfill" || castRuns[0].Updated != 1 || castRuns[0].Added != 0 {
		t.Fatal(castRuns[0], err)
	}
	const bookmarkURL = "/api/items/1/bookmark"
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{bookmarkURL, `{}`, 400},
		{bookmarkURL, `{"bookmarked":false,"restore_at":"2025-03-02T01:02:03Z"}`, 400},
		{"/api/series/1/favorite", `{}`, 400},
		{"/api/series/99999/favorite", `{"favorite":true}`, 404},
		{"/api/items/99999/bookmark", `{"bookmarked":true}`, 404},
	} {
		req := httptest.NewRequest("PATCH", tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", token.Token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatal(tc, w.Code, w.Body.String())
		}
	}
	bookmark := func(id int64, body string) *time.Time {
		t.Helper()
		var v struct {
			Data struct {
				At *time.Time `json:"bookmarked_at"`
			}
		}
		raw := call("PATCH", fmt.Sprintf("/api/items/%d/bookmark", id), body)
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			t.Fatal(raw, err)
		}
		return v.Data.At
	}
	const saveFilm = `{"bookmarked":true}`
	const removeFilm = `{"bookmarked":false}`
	at := bookmark(1, saveFilm)
	if again := bookmark(1, saveFilm); at == nil || again == nil || !again.Equal(*at) {
		t.Fatal(at, again)
	}
	// The second source supplements ABC-01 and adds ABC-02.
	runner.Browser = fakeBrowser{}
	other := model.Task{Source: "fixture", Name: "第二站点", CategoryID: 2, URL: "https://sample.test/list", Pages: 2}
	otherID, err := sched.Save(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	otherRun, _, err := sched.Run(ctx, otherID)
	if err != nil {
		t.Fatal(err)
	}
	runner.Wait()
	rr, err := db.Run(ctx, otherRun)
	if err != nil || rr.Page != 2 || rr.Added != 1 || rr.Updated != 1 || rr.AddedLinks != 1 || rr.Failed != 0 || rr.TaskID != otherID {
		t.Fatal(rr, err)
	}
	page := call("GET", fmt.Sprintf("/api/items?source=fixture&task_id=%d&category_id=2", otherID), "")
	if !strings.Contains(page, `"total":1`) || !strings.Contains(page, "ABC-02") {
		t.Fatal(page)
	}
	if v := call("GET", "/api/items?source=fixture&q=abc01", ""); !strings.Contains(v, "ABC-01") || !strings.Contains(v, "JavDB") || !strings.Contains(v, "Sample") {
		t.Fatal(v)
	}
	if err = sched.Delete(ctx, otherID); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(call("GET", "/api/items?source=fixture", ""), "第二站点") {
		t.Fatal("deleted task lost provenance")
	}
	checkFavorites := func(query string, total, liked int, has bool) {
		t.Helper()
		var page struct {
			Data struct {
				Total int          `json:"total"`
				Liked int          `json:"favorite_total"`
				Has   bool         `json:"has_favorites"`
				Items []model.Item `json:"items"`
			}
		}
		raw := call("GET", "/api/items?"+query, "")
		if e := json.Unmarshal([]byte(raw), &page); e != nil || page.Data.Total != total || page.Data.Liked != liked || page.Data.Has != has {
			t.Fatal(query, raw, e)
		}
		if strings.Contains(query, "favorite_actor=") {
			for _, it := range page.Data.Items {
				found := false
				for _, a := range it.Actors {
					found = found || a.Favorite
				}
				if !found {
					t.Fatal("missing favorite", it)
				}
			}
		}
	}
	checkFavorites("favorite_actor=true", 0, 0, false)
	call("PATCH", "/api/actors/1/favorite", `{"favorite":true}`)
	checkFavorites("q=ABC&size=1", 2, 1, true)
	type filmPage struct {
		Total int
		All   int  `json:"all_total"`
		Saved int  `json:"bookmarked_total"`
		Liked int  `json:"favorite_total"`
		Has   bool `json:"has_bookmarks"`
		Items []model.Item
	}
	films := func(query string) filmPage {
		t.Helper()
		var v struct{ Data filmPage }
		raw := call("GET", "/api/items?"+query, "")
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			t.Fatal(err, raw)
		}
		return v.Data
	}
	saved := films("bookmarked=true&source=fixture&size=1")
	if saved.Total != 1 || saved.All != 2 || saved.Saved != 1 || saved.Liked != 1 || !saved.Has || len(saved.Items) != 1 || saved.Items[0].BookmarkedAt == nil || !saved.Items[0].BookmarkedAt.Equal(*at) {
		t.Fatal(saved)
	}
	for _, path := range []string{"/api/items/1", "/api/actors/1"} {
		if raw := call("GET", path, ""); !strings.Contains(raw, at.Format(time.RFC3339Nano)) {
			t.Fatal(path, raw)
		}
	}
	if csv := call("POST", "/api/items/export", `{"bookmarked":true,"format":"csv"}`); !strings.Contains(csv, "ABC-01") || strings.Contains(csv, "ABC-02") {
		t.Fatal(csv)
	}
	if txt := call("POST", "/api/items/export", `{"bookmarked":true,"format":"txt"}`); strings.Count(txt, "magnet:") != 1 {
		t.Fatal(txt)
	}
	otherFilms := films("q=ABC-02")
	if len(otherFilms.Items) != 1 || otherFilms.Saved != 0 || !otherFilms.Has {
		t.Fatal(otherFilms)
	}
	otherFilmID := otherFilms.Items[0].ID
	if bookmark(1, removeFilm) != nil || films("bookmarked=1").Has {
		t.Fatal("remove failed")
	}
	if bookmark(otherFilmID, saveFilm) == nil {
		t.Fatal("otherFilmID film")
	}
	if restored := bookmark(1, fmt.Sprintf(`{"bookmarked":true,"restore_at":%q}`, at.Format(time.RFC3339Nano))); restored == nil || !restored.Equal(*at) {
		t.Fatal(restored)
	}
	firstPage := films("bookmarked=true&size=1")
	if firstPage.Total != 2 || len(firstPage.Items) != 1 || firstPage.Items[0].ID != otherFilmID {
		t.Fatal(firstPage)
	}
	if v := films("bookmarked=1&favorite_actor=1&category_id=2"); v.Total != 1 || v.Saved != 1 || v.All != 1 || v.Items[0].ID != 1 {
		t.Fatal(v)
	}
	if csv := call("POST", "/api/items/export", `{"bookmarked":true,"format":"csv"}`); strings.Index(csv, "ABC-02") >= strings.Index(csv, "ABC-01") || !strings.Contains(csv, "ABC-02") {
		t.Fatal(csv)
	}
	bookmark(otherFilmID, removeFilm)
	if v := films("bookmarked=1&size=1&page=2"); v.Total != 1 || len(v.Items) != 0 {
		t.Fatal(v)
	}
	checkFavorites("favorite_actor=1&category_id=2&source=fixture", 1, 1, true)
	checkFavorites("favorite_actor=true&actor_id=1&unread=1", 0, 0, true)
	if raw := call("GET", "/api/items/1", ""); !strings.Contains(raw, `"favorite":true`) {
		t.Fatal(raw)
	}
	if csv := call("POST", "/api/items/export", `{"format":"csv","favorite_actor":true}`); !strings.Contains(csv, "ABC-01") || strings.Contains(csv, "ABC-02") {
		t.Fatal(csv)
	}
	if txt := call("POST", "/api/items/export", `{"format":"txt","favorite_actor":true}`); strings.Count(txt, "magnet:") != 1 {
		t.Fatal(txt)
	}
	removed := httptest.NewRequest("POST", "/api/actors/1/profile", strings.NewReader(`{"source":"javdb"}`))
	removed.Header.Set("Authorization", token.Token)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, removed)
	if w.Code != http.StatusNotFound {
		t.Fatal("old profile endpoint", w.Code)
	}
	var detail struct{ Data model.ActorDetail }
	if e := json.Unmarshal([]byte(call("GET", "/api/actors/1", "")), &detail); e != nil || detail.Data.Info == nil || detail.Data.Info.Height == nil || *detail.Data.Info.Height != 162.5 || len(detail.Data.Info.Locked) != 1 || len(detail.Data.Series) != 1 || detail.Data.Series[0].Count != 1 {
		t.Fatal(detail.Data, e)
	}
	if v := call("GET", "/api/actors/1", ""); strings.Contains(v, "Profile Alias") || !strings.Contains(v, "新名称") || !strings.Contains(v, `"item_count":1`) {
		t.Fatal(v)
	}
	var suggestions struct {
		Data struct{ Actors []model.Actor }
	}
	if e = json.Unmarshal([]byte(call("GET", "/api/actors?suggest_for=1", "")), &suggestions); e != nil || len(suggestions.Data.Actors) != 1 {
		t.Fatal(suggestions, e)
	}
	target := suggestions.Data.Actors[0].ID
	const batch = `{"source":"javdb","category_id":2,"pages":1}`
	for _, want := range []string{`"created":1`, `"skipped":1`} {
		if v := call("POST", "/api/actors/favorite-tasks", batch); !strings.Contains(v, want) {
			t.Fatal(v)
		}
	}
	tasks, e := db.Tasks(ctx)
	if e != nil || tasks[0].Enabled || tasks[0].CategoryMode != "auto" || tasks[0].CategoryID != 0 {
		t.Fatal(tasks, e)
	}
	n, _, e := sched.Run(ctx, tasks[0].ID)
	if e != nil {
		t.Fatal(e)
	}
	runner.Wait()
	run, e := db.Run(ctx, n)
	if e != nil || run.Kind != "actor" || run.Added != 1 || run.Duplicates != 1 {
		t.Fatal(run, e)
	}
	if v := call("GET", "/api/actors/1", ""); strings.Contains(v, "Profile Alias") || !strings.Contains(v, "新名称") {
		t.Fatal(v)
	}
	if v := call("GET", "/api/items?actor_id=1&unread=1", ""); !strings.Contains(v, "ABC-03") || !strings.Contains(v, `"total":1`) {
		t.Fatal(v)
	}
	if v := call("GET", "/api/actors?favorite=1&unread=1", ""); !strings.Contains(v, `"total":1`) {
		t.Fatal(v)
	}
	checkFavorites("favorite_actor=true&size=1", 2, 2, true)
	if e = db.SetActors(ctx, 1, []int64{1, target}); e != nil {
		t.Fatal(e)
	}
	call("PATCH", fmt.Sprintf("/api/actors/%d/favorite", target), `{"favorite":true}`)
	checkFavorites("q=ABC&size=1", 3, 3, true)
	checkFavorites("favorite_actor=true&q=ABC-01", 1, 1, true)
	call("PATCH", fmt.Sprintf("/api/actors/%d/favorite", target), `{"favorite":false}`)
	checkFavorites("favorite_actor=true", 2, 2, true)
	if _, e = db.Exec(`INSERT INTO actor_sources(actor_id,source,external_id,name,url) VALUES($1,'javdb','other','Other','https://javdb.com/actors/other')`, target); e != nil {
		t.Fatal(e)
	}
	if e = db.MergeActors(ctx, 1, target); e != store.ErrActorConflict {
		t.Fatal(e)
	}
	if _, e = db.Exec("DELETE FROM actor_sources WHERE external_id='other'"); e != nil {
		t.Fatal(e)
	}
	call("POST", "/api/actors/1/merge", fmt.Sprintf(`{"target_id":%d}`, target))
	merged, e := db.Actor(ctx, target)
	if e != nil || merged.Count != 3 || !merged.Favorite || len(merged.Sources) != 2 || merged.Unread != 1 || merged.Remark != "示例" || len(merged.Aliases) != 2 {
		t.Fatal(merged, e)
	}
	if v := call("GET", "/api/runs", ""); !strings.Contains(v, `"actor_updates":1`) {
		t.Fatal(v)
	}
	call("POST", fmt.Sprintf("/api/actors/%d/read", target), fmt.Sprintf(`{"through":%d}`, merged.LastUnreadID))
	if count, e := db.Updates(ctx); e != nil || count != 0 {
		t.Fatal(count, e)
	}
	if v := call("GET", "/api/actors/matches?tab=history", ""); !strings.Contains(v, `"method":"manual"`) && !strings.Contains(v, `"method": "manual"`) {
		t.Fatal(v)
	}
	checkFavorites("favorite_actor=true", 3, 3, true)
	call("POST", "/api/actors/merges/1/undo", "{}")
	checkFavorites("favorite_actor=true", 2, 2, true)
	if v := call("GET", "/api/actors/matches?tab=excluded", ""); !strings.Contains(v, `"total":1`) {
		t.Fatal(v)
	}
	call("POST", "/api/actors/matches/exclude", fmt.Sprintf(`{"lo":1,"hi":%d,"exclude":false}`, target))
	call("PUT", "/api/actors/matches/settings", `{"automatic":false}`)
	call("POST", "/api/actors/matches/run", "{}")
	runner.Wait()
	if v := call("GET", "/api/actors/matches", ""); !strings.Contains(v, `"total":1`) {
		t.Fatal(v)
	}
	if raw := call("GET", "/api/actors/1", ""); !strings.Contains(raw, `"bookmarked_count":1`) {
		t.Fatal(raw)
	}

	// Explicit refresh bypasses the freshness check and never changes source
	// identity, actor credits or the original run, even on a failed attempt.
	call("POST", "/api/items/auto-category", `{"ids":[1]}`)
	runner.Browser = fakeBrowser{wrongNumber: true}
	call("POST", "/api/items/magnets", `{"source":"javdb","scope":"selected","ids":[1]}`)
	runner.Wait()
	list, _ = runs(ctx, 0)
	if list[0].Failed != 1 || list[0].Kind != "magnet_refresh" || !strings.Contains(call("GET", "/api/items/1", ""), `"category_name":"有码磁力"`) {
		t.Fatal(list[0])
	}
	runner.Browser = fakeBrowser{promote: true}
	call("POST", "/api/items/magnets", `{"source":"javdb","scope":"failed"}`)
	runner.Wait()
	list, _ = runs(ctx, 0)
	if list[0].Status != "completed" || list[0].Upgraded != 1 || list[0].Updated != 1 || list[0].AddedLinks != 1 || list[0].Page != 1 {
		t.Fatal(list[0])
	}
	const preferred = "magnet:?xt=urn:btih:3333333333333333333333333333333333333333"
	if txt := call("POST", "/api/items/export", `{"format":"txt","ids":[1]}`); strings.TrimSpace(txt) != preferred {
		t.Fatal(txt)
	}
	if csv := call("POST", "/api/items/export", `{"format":"csv","ids":[1]}`); !strings.Contains(csv, ","+preferred+",") {
		t.Fatal(csv)
	}
	if raw := call("GET", "/api/items/1", ""); !strings.Contains(raw, `"category_name":"中文字幕"`) || !strings.Contains(raw, `"run_id":1`) {
		t.Fatal(raw)
	}
	// The same JavDB series appeared on two films. A matching number prefix alone is insufficient.
	if v := films("series_id=1"); v.Total != 2 || len(v.Items[0].Series) != 1 || v.Items[0].Series[0].Name != "沿途风景" {
		t.Fatal(v)
	}
	if v := call("GET", "/api/series/1", ""); !strings.Contains(v, `"bookmarked_count":1`) || !strings.Contains(v, `"external_id":"S1"`) || !strings.Contains(v, `"aliases":[]`) {
		t.Fatal(v)
	}
	call("PUT", "/api/series/1", `{"name":"海岸四季","aliases":["海边","海边"],"studio":"甲"}`)
	if v := films("q=海边&bookmarked=true&series_id=1"); v.Total != 1 || v.Items[0].ID != 1 {
		t.Fatal(v)
	}
	if v := call("GET", "/api/series?q=沿途风景", ""); !strings.Contains(v, "海岸四季") {
		t.Fatal(v)
	}
	if v := call("POST", "/api/items/export", `{"series_id":1,"format":"csv"}`); strings.Contains(v, "ABC-02") || !strings.Contains(v, "ABC-03") || !strings.Contains(v, "海岸四季") {
		t.Fatal(v)
	}
	call("POST", "/api/series", `{"name":"旅途来信"}`)
	call("PUT", "/api/items/1/series", `{"ids":[1,2]}`)
	if v := films("series_id=2"); v.Total != 1 || len(v.Items[0].Series) != 2 || !v.Items[0].SeriesLocked {
		t.Fatal(v)
	}
	const favoriteSeries = "favorite_series=true"
	if v := films(favoriteSeries); v.Total != 0 {
		t.Fatal(v)
	}
	const follow = `{"favorite":true}`
	const unfollow = `{"favorite":false}`
	const series1 = "/api/series/1/favorite"
	const series2 = "/api/series/2/favorite"
	firstFollow := call("PATCH", series2, follow)
	if again := call("PATCH", series2, follow); firstFollow != again || strings.Contains(firstFollow, "null") {
		t.Fatal(firstFollow, again)
	}
	if v := films(favoriteSeries); v.Total != 1 || v.Items[0].ID != 1 || v.Items[0].Series[0].FavoritedAt != nil || v.Items[0].Series[1].FavoritedAt == nil {
		t.Fatal(v)
	}
	if v := call("GET", "/api/series?favorite=1", ""); !strings.Contains(v, `"all_total":2`) || !strings.Contains(v, `"favorite_total":1`) || strings.Contains(v, "海岸四季") {
		t.Fatal(v)
	}
	call("PATCH", series1, follow)
	var groups struct{ Data store.SeriesPage }
	seriesRaw := call("GET", "/api/series?favorite=true&size=1", "")
	if err := json.Unmarshal([]byte(seriesRaw), &groups); err != nil || groups.Data.Total != 2 || len(groups.Data.Series) != 1 || groups.Data.Series[0].ID != 1 {
		t.Fatal(err, seriesRaw)
	}
	if v := films(favoriteSeries + "&size=1"); v.Total != 2 || v.All != 2 || v.Saved != 1 || len(v.Items) != 1 {
		t.Fatal(v)
	}
	if v := films("favorite_series=1&bookmarked=true&favorite_actor=1"); v.Total != 1 || v.Items[0].ID != 1 {
		t.Fatal(v)
	}
	if csv := call("POST", "/api/items/export", `{"favorite_series":true,"format":"csv"}`); strings.Contains(csv, "ABC-02") || strings.Count(csv, "ABC-01") != 1 || !strings.Contains(csv, "ABC-03") {
		t.Fatal(csv)
	}
	if txt := call("POST", "/api/items/export", `{"favorite_series":true,"format":"txt"}`); strings.Count(txt, "magnet:") != 2 {
		t.Fatal(txt)
	}
	call("PATCH", series2, unfollow)
	call("PUT", "/api/items/1/series", `{"ids":[]}`)
	if v := films(favoriteSeries); v.Total != 1 || v.Saved != 0 {
		t.Fatal(v)
	}
	call("PUT", "/api/items/1/series", `{"auto":true}`)
	if v := films("series_id=1"); v.Total != 2 {
		t.Fatal(v)
	}
	// Simulate an uninspected pre-upgrade source and a mismatching detail page.
	if _, e := db.Exec(`DELETE FROM item_source_series WHERE source_id=1; UPDATE item_sources SET series_checked_at=NULL WHERE id=1`); e != nil {
		t.Fatal(e)
	}
	const seriesFill = "/api/series/backfill"
	if v := call("GET", seriesFill, ""); !strings.Contains(v, `"javdb":2`) {
		t.Fatal(v)
	}
	runner.Browser = fakeBrowser{wrongNumber: true}
	call("POST", seriesFill, `{"source":"javdb"}`)
	runner.Wait()
	list, _ = runs(ctx, 0)
	if list[0].Kind != "series_backfill" || list[0].Skipped != 1 || list[0].Failed != 1 || films("series_id=1").Total != 1 {
		t.Fatal(list[0])
	}
	runner.Browser = fakeBrowser{}
	call("POST", seriesFill, `{"source":"javdb"}`)
	runner.Wait()
	list, _ = runs(ctx, 0)
	if list[0].Updated != 1 || list[0].Status != "completed" || films("series_id=1").Total != 2 {
		t.Fatal(list[0])
	}
	if v := call("GET", seriesFill, ""); !strings.Contains(v, `"javdb":0`) {
		t.Fatal(v)
	}
	if v := films("favorite_series=true&series_id=1&bookmarked=true"); v.Total != 1 || v.Items[0].RunID != 1 || v.Items[0].Links[0] != preferred || v.Items[0].Series[0].Name != "海岸四季" {
		t.Fatal(v)
	}
	// Manual edits, restored associations and backfill do not generate reminders.
	const unreadSeries = "series_id=1&series_unread=true"
	if v := films(unreadSeries); v.Total != 0 {
		t.Fatal(v)
	}
	call("PATCH", series2, follow) // no site identity
	const seriesBatch = "/api/series/favorite-tasks"
	if v := call("POST", seriesBatch, batch); !strings.Contains(v, `"created":1`) || !strings.Contains(v, `"skipped":1`) {
		t.Fatal(v)
	}
	if v := call("POST", seriesBatch, batch); !strings.Contains(v, `"created":0`) || !strings.Contains(v, `"skipped":2`) {
		t.Fatal(v)
	}
	call("PATCH", series2, unfollow)
	tasks, e = db.Tasks(ctx)
	if e != nil || len(tasks) == 0 || tasks[0].Enabled || tasks[0].URL != "https://javdb.com/series/S1" || tasks[0].Name != "系列 · 海岸四季" || tasks[0].CategoryMode != "auto" {
		t.Fatal(tasks, e)
	}
	seriesTask := tasks[0]
	// The same series entry also supports scheduled runs.
	seriesTask.Enabled = true
	seriesTask.Cron = "0 3 * * *"
	if _, e = sched.Save(ctx, seriesTask); e != nil || sched.Next(seriesTask.ID) == nil {
		t.Fatal(e)
	}
	runSeries := func() model.Run {
		t.Helper()
		n, _, err := sched.Run(ctx, seriesTask.ID)
		if err != nil {
			t.Fatal(err)
		}
		runner.Wait()
		r, err := db.Run(ctx, n)
		if err != nil || r.Kind != "series" || r.Status != "completed" {
			t.Fatal(r, err)
		}
		return r
	}
	if r := runSeries(); r.Added != 3 || r.Duplicates != 1 {
		t.Fatal(r)
	}
	if r := runSeries(); r.Added != 0 {
		t.Fatal(r)
	}
	if v := call("GET", "/api/runs", ""); !strings.Contains(v, `"series_updates":1`) {
		t.Fatal(v)
	}
	seriesRaw = call("GET", "/api/series?unread=1&q=海边", "")
	if e = json.Unmarshal([]byte(seriesRaw), &groups); e != nil || groups.Data.UnreadTotal != 1 || groups.Data.Total != 1 || len(groups.Data.Series) != 1 || groups.Data.Series[0].Unread != 3 {
		t.Fatal(e, seriesRaw)
	}
	unreadFilms := films(unreadSeries)
	if unreadFilms.Total != 3 || groups.Data.Series[0].LastUnreadID != unreadFilms.Items[0].ID {
		t.Fatal(unreadFilms)
	}
	const readSeries = "/api/series/1/read"
	call("POST", readSeries, fmt.Sprintf(`{"through":%d}`, unreadFilms.Items[2].ID))
	// Removing and restoring a membership must not resurrect a dismissed alert.
	membership := fmt.Sprintf("/api/items/%d/series", unreadFilms.Items[1].ID)
	call("PUT", membership, `{"ids":[]}`)
	call("PUT", membership, `{"auto":true}`)
	if v := films(unreadSeries); v.Total != 1 || v.Items[0].ID != unreadFilms.Items[0].ID {
		t.Fatal(v)
	}
	if v := call("POST", "/api/items/export", `{"series_id":1,"series_unread":true,"format":"csv"}`); !strings.Contains(v, "ABC-06") || strings.Contains(v, "ABC-05") {
		t.Fatal(v)
	}
	call("PATCH", series1, unfollow)
	if v := call("GET", "/api/runs", ""); !strings.Contains(v, `"series_updates":0`) {
		t.Fatal(v)
	}
	if v := films(unreadSeries); v.Total != 0 {
		t.Fatal(v)
	}
	if v, e := db.Task(ctx, seriesTask.ID); e != nil || !v.Enabled {
		t.Fatal(v, e)
	}
	if v := films(favoriteSeries); v.Total != 0 {
		t.Fatal(v)
	}
	if v := films("series_id=1&bookmarked=true"); v.Total != 1 || v.Items[0].ID != 1 || v.Items[0].Series[0].FavoritedAt != nil {
		t.Fatal(v)
	}
	runner.Profiles = fixtureProfiles{}
	call("POST", "/api/actors/1/profiles", `{"url":"https://www.avbase.net/talents/example"}`)
	runner.Wait()
	if v := call("GET", "/api/actors?pending_profile=1", ""); !strings.Contains(v, `"total":1`) {
		t.Fatal(v)
	}
	if v := call("GET", "/api/runs", ""); !strings.Contains(v, `"pending_profiles":1`) {
		t.Fatal(v)
	}
	call("PATCH", "/api/actors/1/profiles", `{"action":"bind","external_id":42}`)
	if v := call("GET", "/api/actors/1", ""); !strings.Contains(v, `"status":"bound"`) || !strings.Contains(v, `"height_cm":162.5`) || !strings.Contains(v, `"birthplace":"东京"`) {
		t.Fatal(v)
	}
	call("POST", "/api/actors/profiles", `{"scope":"all"}`)
	runner.Wait()
	if v := call("GET", "/api/runs", ""); !strings.Contains(v, `"kind":"profile_sync"`) {
		t.Fatal(v)
	}
	call("POST", "/api/actors/profiles", `{"provider":"jawiki","scope":"missing"}`)
	runner.Wait()
	list, err = runs(ctx, 0)
	if err != nil || len(list) == 0 || list[0].Source != model.Wikipedia || list[0].PendingProfiles < 1 {
		t.Fatal(list, err)
	}
	call("POST", "/api/actors/1/profiles", `{"provider":"jawiki","url":"https://ja.wikipedia.org/wiki/Example"}`)
	runner.Wait()
	call("PATCH", "/api/actors/1/profiles", `{"action":"bind","provider":"jawiki","external_id":42}`)
	detail.Data = model.ActorDetail{}
	if e := json.Unmarshal([]byte(call("GET", "/api/actors/1", "")), &detail); e != nil {
		t.Fatal(e)
	}
	a := detail.Data
	if len(a.ProfileSources) != 2 || a.Info.Birthplace != "东京" || a.Info.BloodType != "AB" || a.ProfileOrigins["blood_type"] != model.Wikipedia {
		t.Fatal(a.ProfileSources, a.Info)
	}
	for _, s := range a.ProfileSources {
		if s.Provider == model.Wikipedia {
			call("PATCH", "/api/actors/1/profiles", fmt.Sprintf(`{"action":"adopt","provider":"jawiki","external_id":42,"field":"birthplace","fetched_at":"%s"}`, s.Fetched.Format(time.RFC3339Nano)))
		}
	}
	call("PATCH", "/api/actors/1/profiles", `{"action":"unbind","provider":"jawiki","external_id":42}`)
	if e := json.Unmarshal([]byte(call("GET", "/api/actors/1", "")), &detail); e != nil {
		t.Fatal(e)
	}
	a = detail.Data
	if len(a.ProfileSources) != 1 || a.ProfileSources[0].Provider != model.AVBase || a.Info.Birthplace != "大阪" || a.ProfileOrigins["birthplace"] != model.Wikipedia {
		t.Fatal(a.ProfileSources, a.Info)
	}
	testMaintenance(t, runner, call)
	testImages(t, runner, call, handler, token.Token)

	const file = "ed2k://|file|sample-LTX.mp4|1234|11111111111111111111111111111111|/"
	film := model.Item{Number: "TEST-777", Title: "Example", URL: "https://javdb.com/v/ed2k", Origin: "JavDB",
		CategoryMode: "auto", MagnetsChecked: true, Links: []string{file},
		LinkDetails: map[string]model.LinkInfo{model.LinkHash(file): {LTX: true}}}
	if res, err := db.Ingest(ctx, film, 0); err != nil || res.Category != "ltx" {
		t.Fatal(res, err)
	}
	if txt := call("POST", "/api/items/export", `{"format":"txt","q":"TEST-777"}`); strings.TrimSpace(txt) != file {
		t.Fatal(txt)
	}
	if csv := call("POST", "/api/items/export", `{"format":"csv","q":"TEST-777"}`); !strings.Contains(csv, ",LTX,") || !strings.Contains(csv, file) {
		t.Fatal(csv)
	}
}

func testMaintenance(t *testing.T, runner *collect.Runner, call func(string, string, string) string) {
	var err error
	// The same translator supports an operator test, manual translation and
	// scheduled translation. No actor fields other than the original are sent.
	var sent []string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" && r.Method == "GET" {
			if r.Header.Get("Authorization") != "Bearer provider-secret" {
				t.Error("expected saved translation key")
			}
			fmt.Fprint(w, `{"data":[{"id":"model-a"},{"id":"mock-model"}]}`)
			return
		}
		var req struct{ Messages []struct{ Content string } }
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil || len(req.Messages) != 2 {
			t.Error("bad translation request")
			http.Error(w, "test", 400)
			return
		}
		text := req.Messages[1].Content
		sent = append(sent, text)
		if text == "fail" {
			http.Error(w, "provider-secret", 503)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"示例译文"}}]}`)
	}))
	defer provider.Close()
	runner.Translation, err = translation.Open(t.Context(), runner.DB, "test-only", translation.Config{})
	if err != nil {
		t.Fatal(err)
	}
	setup, _ := json.Marshal(translation.Update{Config: translation.Config{Revision: 1, Enabled: true, BaseURL: provider.URL, Model: "mock-model", Timeout: 60}, Key: "provider-secret"})
	if v := call("PUT", "/api/translation", string(setup)); strings.Contains(v, "provider-secret") || !strings.Contains(v, `"has_key":true`) {
		t.Fatal(v)
	}
	if v := call("GET", "/api/translation", ""); strings.Contains(v, "provider-secret") || !strings.Contains(v, "mock-model") {
		t.Fatal(v)
	}
	models := call("POST", "/api/translation/models", fmt.Sprintf(`{"draft":{"revision":2,"timeout_seconds":10,"base_url":%q}}`, provider.URL))
	if !strings.Contains(models, `"models":["mock-model","model-a"]`) || strings.Contains(models, "provider-secret") {
		t.Fatal(models)
	}
	call("POST", "/api/translation/test", "{}")
	const settings = "/api/actors/maintenance"
	var config struct {
		Data struct{ Settings model.Maintenance }
	}
	if e := json.Unmarshal([]byte(call("GET", settings, "")), &config); e != nil || config.Data.Settings.Enabled {
		t.Fatal(e, config)
	}
	cfg := config.Data.Settings
	cfg.Enabled = true
	cfg.AVBase = false
	cfg.Translate = true
	cfg.FavoritesOnly = true
	body, _ := json.Marshal(cfg)
	call("PUT", settings, string(body))
	var created struct{ Data int64 }
	if e := json.Unmarshal([]byte(call("POST", "/api/actors", `{"name":"示例乙","biography":"first","remark":"private"}`)), &created); e != nil {
		t.Fatal(e)
	}
	path := fmt.Sprintf("/api/actors/%d", created.Data)
	runner.Wait()
	if len(sent) != 1 {
		t.Fatal(sent)
	}
	call("POST", path+"/translate", "{}")
	runner.Wait()
	if v := call("GET", path, ""); !strings.Contains(v, "示例译文") || !strings.Contains(v, "mock-model") {
		t.Fatal(v)
	}
	call("PATCH", path+"/favorite", `{"favorite":true}`)
	call("PATCH", path+"/maintenance", `{"paused":true}`)
	call("PUT", path, `{"name":"示例乙","biography":"second"}`)
	runner.Wait()
	if len(sent) != 2 {
		t.Fatal(sent)
	}
	call("PATCH", path+"/maintenance", `{"paused":false}`)
	call("POST", settings+"/run", "{}")
	runner.Wait()
	list, _, err := runner.DB.History(t.Context(), store.RunFilter{Limit: 1})
	if err != nil || len(list) == 0 || list[0].Kind != "profile_maintenance" || list[0].Translated != 1 || list[0].Status != "completed" {
		t.Fatal(list, err)
	}
	call("PUT", path, `{"name":"示例乙","biography":"second","remark":"updated"}`)
	call("PUT", path, `{"name":"示例乙","biography":"fail"}`)
	runner.Wait()
	if v := call("GET", path, ""); !strings.Contains(v, "示例译文") || !strings.Contains(v, "HTTP 503") || strings.Contains(v, "provider-secret") {
		t.Fatal(v)
	}
	if strings.Join(sent, ",") != "Hello, world!,first,second,fail" {
		t.Fatal(sent)
	}
	cfg.FavoritesOnly = false
	cfg.Translate = false
	cfg.AVBase = true
	cfg.Wiki = true
	body, _ = json.Marshal(cfg)
	call("PUT", settings, string(body))
	// Only the new identity acquired by this collection is checked on discovery.
	runner.Sources = source.NewRegistry(discoverySource{db: runner.DB})
	call("POST", "/api/runs", `{"source":"fixture","url":"https://sample.test/list","category_id":1,"max_pages":1}`)
	runner.Wait()
	list, _, err = runner.DB.History(t.Context(), store.RunFilter{Limit: 1})
	if err != nil || len(list) == 0 || list[0].Trigger != "discovery" || list[0].Pages != 1 || list[0].PendingProfiles != 1 || list[0].Skipped != 0 || list[0].Status != "completed" {
		t.Fatal(list, err)
	}
}

type discoverySource struct {
	fixtureSource
	db store.Store
}

func (s discoverySource) Detail(ctx context.Context, _ browser.Page, raw string) (model.Item, error) {
	// Simulate an operator linking a newly-created actor to an older item
	// while the collection is running.
	if _, e := s.db.ExecContext(ctx, `WITH manual AS (INSERT INTO actors(name) VALUES('手动新建') RETURNING id)
 INSERT INTO item_actors(item_id,actor_id,position) SELECT 1,id,99 FROM manual`); e != nil {
		return model.Item{}, e
	}
	return model.Item{ActorRefs: []model.ActorRef{{Name: "发现", ExternalID: "found", URL: "https://sample.test/actors/found"}}, Number: "NEW-123", Title: "发现", URL: raw, Links: []string{"magnet:?xt=urn:btih:1111111111111111111111111111111111111111"}}, nil
}
func (discoverySource) List(_ context.Context, _ browser.Page, _ string) (source.ListResult, error) {
	return source.ListResult{Details: []string{"https://sample.test/v/discovery"}}, nil
}

type fixtureProfiles struct{}

func (fixtureProfiles) Lookup(_ context.Context, site profile.Site, path string, _ browser.Page) ([]model.ProfileSource, error) {
	if site.Key == model.Wikipedia {
		return []model.ProfileSource{{ExternalID: 42, Name: "示例", URL: path, Info: model.ActorInfo{Birthplace: "大阪", BloodType: "AB"}}}, nil
	}
	if path == "https://www.avbase.net/talents/qa" {
		return []model.ProfileSource{{ExternalID: 876522, URL: path, AvatarURL: "https://pics.dmm.co.jp/current.jpg"}}, nil
	}
	if path != "https://www.avbase.net/talents/example" {
		return nil, nil
	}
	h := 170.0
	return []model.ProfileSource{{ExternalID: 42, Name: "示例", URL: path, Info: model.ActorInfo{Height: &h, Birthplace: "东京"}}}, nil
}

type fixtureSource struct{}

func (fixtureSource) Info() source.Info { return source.Info{Key: "fixture", Name: "Sample"} }

func (fixtureSource) Validate(raw string) (source.Entry, error) {
	if raw != "https://sample.test/list" {
		return source.Entry{}, fmt.Errorf("unexpected test url")
	}
	return source.Entry{URL: raw, Kind: "list"}, nil
}

func (fixtureSource) Identity(raw string) (string, error) {
	return strings.TrimPrefix(raw, "https://sample.test"), nil
}

func (fixtureSource) List(_ context.Context, _ browser.Page, raw string) (source.ListResult, error) {
	if strings.HasSuffix(raw, "/list") {
		return source.ListResult{Details: []string{"https://sample.test/v/one"}, NextURL: raw + "/next"}, nil
	}
	return source.ListResult{Details: []string{"https://sample.test/v/other"}}, nil
}

func (fixtureSource) Detail(_ context.Context, _ browser.Page, raw string) (model.Item, error) {
	n := "ａｂｃ＿０１"
	if strings.HasSuffix(raw, "other") {
		n = "ABC-02"
	}
	return model.Item{ActorRefs: []model.ActorRef{{Name: "演员甲", ExternalID: "test", URL: "https://sample.test/actors/test"}}, Number: n, Title: "示例", URL: raw, Links: []string{"magnet:?xt=urn:btih:1111111111111111111111111111111111111111"}}, nil
}
