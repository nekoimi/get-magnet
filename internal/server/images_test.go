package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/collect"
	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/source"
	"github.com/nekoimi/get-magnet/internal/source/javdb"
	"github.com/nekoimi/get-magnet/internal/store"
)

type imageFixture struct {
	data     []byte
	visits   int
	mismatch bool
}

func (f *imageFixture) Open(ctx context.Context, _ func(bool) error) (browser.Page, func(), error) {
	return func(raw string, r browser.Rules) (string, string, error) {
		f.visits++
		if strings.Contains(raw, "/actors/") {
			return "", "", fmt.Errorf("unexpected actor visit %s", raw)
		}
		n := "QA-102"
		if f.mismatch {
			n = "wrong"
		}
		return `<div class="video-detail"><h2>fixture</h2></div><div class="column-video-cover"><a href="https://c0.jdbstatic.com/covers/full.jpg"><img class="video-cover" src="/covers/thumb.jpg"></a></div><div class="movie-panel-info"><div class="first-block"><span class="value">` + n + `</span></div><div class="panel-block"><span class="value"><a class="actor-female" href="/actors/imgTest">sample</a></span></div></div><div id="magnets-content"><div class="item"><div><a href="magnet:?xt=urn:btih:8888888888888888888888888888888888888888">sample</a></div></div></div>`, raw, nil
	}, func() {}, nil
}
func (f *imageFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(f.data))}, nil
}

func testImages(t *testing.T, r *collect.Runner, call func(string, string, string) string, handler http.Handler, token string) {
	t.Helper()
	ctx := t.Context()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	for x := range 640 {
		for y := range 400 {
			img.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	f := &imageFixture{data: bytes.Clone(buf.Bytes())}
	r.Browser = f
	r.Media = &media.Service{Root: t.TempDir(), Transport: f}
	r.Sources = source.NewRegistry(javdb.Source{})
	if _, e := r.DB.Exec("UPDATE actor_maintenance_settings SET settings='{}'"); e != nil {
		t.Fatal(e)
	}
	call("POST", "/api/runs", `{"source":"javdb","url":"https://javdb.com/v/imgTest"}`)
	r.Wait()
	runs, _, e := r.DB.History(ctx, store.RunFilter{Limit: 2})
	if e != nil || len(runs) != 2 || runs[0].Kind != store.CoverJob || runs[1].Kind != "detail" || runs[0].Updated != 1 || f.visits != 1 {
		t.Fatalf("%+v %v visits=%d", runs, e, f.visits)
	}
	var list struct{ Data struct{ Items []model.Item } }
	if e = json.Unmarshal([]byte(call("GET", "/api/items?q=QA-102", "")), &list); e != nil || len(list.Data.Items) != 1 {
		t.Fatal(e, list)
	}
	it := list.Data.Items[0]
	if it.CoverVersion == 0 || len(it.Actors) != 1 || it.Actors[0].AvatarVersion != 0 {
		t.Fatal(it)
	}
	// An actor credit cannot start avatar collection. Old local images remain usable.
	key := it.Actors[0].ID
	if id, err := r.EnqueueImages(ctx, store.AvatarJob, store.ImageRequest{Scope: "selected", IDs: []int64{key}}, 0); err != nil || id != 0 {
		t.Fatal(id, err)
	}
	old, err := r.Media.Save(f.data, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.DB.RecordImage(ctx, store.ImageSource{Owner: key, Provider: "javdb", External: "imgTest"}, old, "https://javdb.com/actors/imgTest", nil); err != nil {
		t.Fatal(err)
	}
	checkRecentCover := func(version int64) {
		t.Helper()
		var detail struct{ Data model.ActorDetail }
		path := fmt.Sprintf("/api/actors/%d", it.Actors[0].ID)
		if err := json.Unmarshal([]byte(call("GET", path, "")), &detail); err != nil {
			t.Fatal(err)
		}
		recent := detail.Data.Recent
		if len(recent) != 1 || recent[0].ID != it.ID || recent[0].CoverVersion != version {
			t.Fatalf("recent: %+v want cover %d", recent, version)
		}
	}
	checkRecentCover(it.CoverVersion)
	metaPath := fmt.Sprintf("/api/items/%d/metadata", it.ID)
	var film struct{ Data store.Film }
	if e = json.Unmarshal([]byte(call("GET", metaPath, "")), &film); e != nil || film.Data.ID != it.ID {
		t.Fatal(e, film)
	}
	call("PATCH", metaPath, fmt.Sprintf(`{"revision":%d,"action":"edit","field":"title_zh","value":"测试中文标题"}`, film.Data.Revision))
	if response := call("GET", fmt.Sprintf("/api/items/%d", it.ID), ""); !strings.Contains(response, "测试中文标题") {
		t.Fatal(response)
	}
	if response := call("POST", "/api/items/metadata/coverage", fmt.Sprintf(`{"ids":[%d]}`, it.ID)); !strings.Contains(response, `"title":1`) {
		t.Fatal(response)
	}
	call("GET", "/api/items/metadata/settings", "")
	job := fmt.Sprintf(`{"provider":"javdb","mode":"refresh","filter":{"ids":[%d]}}`, it.ID)
	var lastID int64
	for range 2 {
		preview := call("POST", "/api/items/metadata/jobs?preview=1", job)
		if !strings.Contains(preview, `"eligible":true`) {
			t.Fatal(preview)
		}
		var result struct{ Data struct{ ID int64 } }
		if e = json.Unmarshal([]byte(call("POST", "/api/items/metadata/jobs", job)), &result); e != nil || result.Data.ID <= lastID {
			t.Fatal(e, result)
		}
		lastID = result.Data.ID
		r.Wait()
		if e = json.Unmarshal([]byte(call("GET", metaPath, "")), &film); e != nil || film.Data.Fields["title_zh"] != "测试中文标题" || !film.Data.Locks["title_zh"] {
			t.Fatal(e, film)
		}
	}
	if f.visits != 3 {
		t.Fatalf("expected two explicit metadata refreshes, visits=%d", f.visits)
	}
	call("PATCH", metaPath, fmt.Sprintf(`{"revision":%d,"action":"edit","field":"release_date","value":"2025-06-10"}`, film.Data.Revision))
	if raw := call("GET", "/api/items?q=QA-102&release_from=2025-06-10&sort=release_desc", ""); !strings.Contains(raw, `"release_date":"2025-06-10"`) {
		t.Fatal(raw)
	}
	if raw := call("GET", "/api/items?q=QA-102&release_until=2025-06-09", ""); !strings.Contains(raw, `"total":0`) {
		t.Fatal(raw)
	}
	if csv := call("POST", "/api/items/export", `{"format":"csv","release_from":"2025-06-10","sort":"release_asc","q":"QA-102"}`); !strings.Contains(csv, "发行日期") || !strings.Contains(csv, "2025-06-10") {
		t.Fatal(csv)
	}
	if txt := call("POST", "/api/items/export", `{"format":"txt","release_until":"2025-06-09","q":"QA-102"}`); txt != "" {
		t.Fatal(txt)
	}
	for path, width := range map[string]int{fmt.Sprintf("/api/items/%d/cover", it.ID): 640, fmt.Sprintf("/api/items/%d/cover?size=thumb", it.ID): 360, fmt.Sprintf("/api/actors/%d/avatar", it.Actors[0].ID): 320} {
		cfg, e := jpeg.DecodeConfig(strings.NewReader(call("GET", path, "")))
		if e != nil || cfg.Width != width {
			t.Fatal(path, cfg, e)
		}
	}
	if n, e := r.DB.EnqueueImages(ctx, store.CoverJob, store.ImageRequest{Scope: "current", Filter: store.Filter{Q: "QA-102"}}, 0); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	f.mismatch = true
	call("POST", "/api/items/covers", fmt.Sprintf(`{"scope":"selected","ids":[%d]}`, it.ID))
	r.Wait()
	history, _, e := r.DB.History(ctx, store.RunFilter{Limit: 1})
	if e != nil || history[0].Failed != 1 {
		t.Fatal(history, e)
	}
	if h, e := r.DB.ImageHash(ctx, it.ID, false); e != nil || h == "" {
		t.Fatal(h, e)
	}
	f.mismatch = false
	call("POST", "/api/items/covers", fmt.Sprintf(`{"scope":"failed_run","run_id":%d}`, history[0].ID))
	r.Wait()
	history, _, e = r.DB.History(ctx, store.RunFilter{Limit: 1})
	if e != nil || history[0].Updated != 1 {
		t.Fatal(history, e)
	}
	_, err = r.DB.Exec(`INSERT INTO actor_profile_sources(actor_id,provider,external_id,status,observation)
 VALUES($1,'avbase',876522,'bound','{"url":"https://www.avbase.net/talents/qa","avatar_url":"https://pics.dmm.co.jp/sample.jpg"}')`, key)
	if err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/actors/avatars", fmt.Sprintf(`{"scope":"selected","ids":[%d]}`, it.Actors[0].ID))
	r.Wait()

	// A long job yields to a queued refresh and resumes at the saved offset.
	var runID int64
	if e := r.DB.QueryRow(`INSERT INTO collection_runs(kind,task_name,entry,source,trigger_type,status,max_pages,image_targets,image_refresh)
 VALUES('cover_backfill','test','','javdb','manual','queued',21,array_fill($1::bigint,ARRAY[21]),true) RETURNING id`, it.ID).Scan(&runID); e != nil {
		t.Fatal(e)
	}
	if _, e := r.DB.EnqueueImages(ctx, store.AvatarJob, store.ImageRequest{Scope: "selected", IDs: []int64{it.Actors[0].ID}}, 0); e != nil {
		t.Fatal(e)
	}
	if e := r.Resume(); e != nil {
		t.Fatal(e)
	}
	r.Wait()
	finished, e := r.DB.Run(ctx, runID)
	if e != nil || finished.Updated != 21 || finished.Page != 21 || finished.Status != "completed" {
		t.Fatal(finished, e)
	}
	// The manual selection is independent of automatic observations.
	request := func(method, path string, body []byte, auth string, want int) {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Authorization", auth)
		if method == "PUT" {
			req.Header.Set("Content-Type", "image/png")
		} else {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: expected %d, got %d: %.160s", method, path, want, w.Code, w.Body.String())
		}
	}
	// A legitimate upload above the 1 MiB JSON limit.
	img = image.NewRGBA(image.Rect(0, 0, 900, 500))
	var seed uint32 = 1
	for i := range img.Pix {
		seed = 1664525*seed + 1013904223
		img.Pix[i] = byte(seed >> 24)
		if i%4 == 3 {
			img.Pix[i] = 255
		}
	}
	buf.Reset()
	if e := png.Encode(&buf, img); e != nil || buf.Len() < 1<<20 {
		t.Fatal(e, buf.Len())
	}
	for _, avatar := range []bool{false, true} {
		path, provider, w := fmt.Sprintf("/api/items/%d/cover", it.ID), "JavDB", 900
		if avatar {
			path, provider, w = fmt.Sprintf("/api/actors/%d/avatar", it.Actors[0].ID), "avbase", 320
		}
		state := func() store.ImageSelection {
			t.Helper()
			var got struct{ Data store.ImageSelection }
			if err := json.Unmarshal([]byte(call("GET", path+"/selection", "")), &got); err != nil {
				t.Fatal(err)
			}
			return got.Data
		}
		action := func(a, rev string) string { return fmt.Sprintf(`{"action":"%s","revision":"%s"}`, a, rev) }
		before := state()
		if before.Current.Provider != provider || before.Current.URL == "" || before.PinnedAt != nil {
			t.Fatal(before)
		}
		original := call("GET", path, "")
		call("PATCH", path+"/selection", action("pin", before.Revision))
		pinned := state()
		if pinned.Current != before.Current || pinned.PinnedAt == nil {
			t.Fatal(pinned)
		}
		upload := path + "?revision=" + pinned.Revision
		request("PUT", upload, buf.Bytes(), "", 401)
		request("PUT", upload, []byte("broken"), token, 400)
		request("PUT", upload, make([]byte, media.MaxBytes+1), token, 413)
		if state().Revision != pinned.Revision {
			t.Fatal("bad upload changed the image")
		}
		request("PUT", upload, buf.Bytes(), token, 200)
		custom := state()
		if custom.Current.Provider != "upload" || custom.Current.Width != w || custom.PinnedAt == nil || custom.Automatic != before.Current {
			t.Fatal(custom)
		}
		if avatar {
			detail, err := r.DB.Actor(ctx, it.Actors[0].ID)
			if err != nil || !detail.AvatarLocked || detail.AvatarVersion != custom.Current.Version {
				t.Fatal(detail, err)
			}
		} else {
			checkRecentCover(custom.Current.Version)
			raw := call("GET", fmt.Sprintf("/api/items/%d", it.ID), "")
			if !strings.Contains(raw, `"cover_locked":true`) {
				t.Fatal(raw)
			}
			cfg, e := jpeg.DecodeConfig(strings.NewReader(call("GET", path+"?size=thumb", "")))
			if e != nil || cfg.Width != 360 {
				t.Fatal(e, cfg)
			}
		}
		if call("GET", path, "") == original || call("GET", path+"?auto=1", "") != original {
			t.Fatal("wrong image")
		}
		request("PATCH", path+"/selection", []byte(action("auto", pinned.Revision)), token, 409)
		request("PUT", upload, buf.Bytes(), token, 409)
		call("PATCH", path+"/selection", action("auto", custom.Revision))
		now := state()
		if now.PinnedAt != nil || now.Current != before.Current || call("GET", path, "") != original {
			t.Fatal(now)
		}
	}
	checkRecentCover(it.CoverVersion)
	// Existing PNG avatars remain lockable after the migration.
	buf.Reset()
	if err := png.Encode(&buf, img.SubImage(image.Rect(0, 0, 200, 200))); err != nil {
		t.Fatal(err)
	}
	var legacy int64
	if err := r.DB.QueryRow("INSERT INTO actors(name) VALUES('旧头像') RETURNING id").Scan(&legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DB.Exec("INSERT INTO actor_sources(actor_id,source,name,external_id,url,avatar,synced_at) VALUES($1,'javdb','旧头像','old','https://javdb.com/actors/old',$2,now())", legacy, buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	prev, err := r.DB.ImageSelection(ctx, legacy, true)
	if err != nil || !prev.Current.Legacy {
		t.Fatal(prev, err)
	}
	call("PATCH", fmt.Sprintf("/api/actors/%d/avatar/selection", legacy), fmt.Sprintf(`{"action":"pin","revision":"%s"}`, prev.Revision))
	next, err := r.DB.ImageSelection(ctx, legacy, true)
	if err != nil || next.Current.Legacy || !next.Automatic.Legacy || next.PinnedAt == nil || next.Current.Width != 200 {
		t.Fatal(next, err)
	}

	// Exercise real authenticated settings, maintenance, image switching and cleanup.
	settings := func() model.ImageSettings {
		var payload struct {
			Data struct{ Settings model.ImageSettings }
		}
		if e := json.Unmarshal([]byte(call("GET", "/api/images/settings", "")), &payload); e != nil {
			t.Fatal(e)
		}
		return payload.Data.Settings
	}
	cfg := settings()
	if !cfg.DiscoverAvatars || !cfg.DiscoverCovers || cfg.Enabled {
		t.Fatal(cfg)
	}
	cfg.FavoritesOnly = true
	if _, err := r.DB.Exec("UPDATE items SET bookmarked_at=CASE WHEN id=$1 THEN now() END", it.ID); err != nil {
		t.Fatal(err)
	}
	cfg.Avatars = false
	cfg.Enabled = true
	cfg.DiscoverCovers = false
	cfg.Cron = "0 3 1 1 *"
	b, _ := json.Marshal(cfg)
	call("PUT", "/api/images/settings", string(b))
	if settings().DiscoverCovers || !settings().Enabled {
		t.Fatal(settings())
	}
	request("PUT", "/api/images/settings", []byte(`{"cron":"invalid"}`), token, 400)
	if id, e := r.EnqueueImages(ctx, store.CoverJob, store.ImageRequest{Scope: "missing"}, runID); e != nil || id != 0 {
		t.Fatal(id, e)
	}
	if _, err := r.DB.Exec("UPDATE item_covers SET succeeded_at=now()-interval '91 days',checked_at=now()-interval '91 days'"); err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/images/maintenance", "{}")
	r.Wait()
	jobs, err := r.DB.LatestImageRuns(ctx)
	if err != nil || len(jobs) != 1 || jobs[0].Duplicates != 1 || jobs[0].Updated != 0 || jobs[0].Trigger != "maintenance" {
		t.Fatal(jobs, err)
	}
	call("POST", "/api/images/maintenance", "{}")
	r.Wait()
	if jobs, e := r.DB.LatestImageRuns(ctx); e != nil || len(jobs) != 1 {
		t.Fatal(jobs, e)
	}
	base := fmt.Sprintf("/api/actors/%d/avatar", it.Actors[0].ID)
	f.data = buf.Bytes()
	call("POST", "/api/actors/avatars", fmt.Sprintf(`{"scope":"candidates","ids":[%d]}`, key))
	r.Wait()
	var pick struct{ Data store.ImageSelection }
	if err = json.Unmarshal([]byte(call("GET", base+"/selection", "")), &pick); err != nil {
		t.Fatal(err)
	}
	if len(pick.Data.Candidates) != 2 || pick.Data.Automatic.Provider != "avbase" || pick.Data.Automatic.URL != "https://pics.dmm.co.jp/current.jpg" {
		t.Fatal(pick)
	}
	candidate := pick.Data.Candidates[1]
	if candidate.Provider != "javdb" || candidate.Fetched == nil {
		t.Fatal(candidate)
	}
	chosen := call("GET", base+"?candidate="+candidate.Key, "")
	request("GET", fmt.Sprintf("/api/actors/%d/avatar?candidate=%s", legacy, candidate.Key), nil, token, 404)
	call("PATCH", base+"/selection", fmt.Sprintf(`{"action":"candidate","candidate":"%s","revision":"%s"}`, candidate.Key, pick.Data.Revision))
	selection, err := r.DB.ImageSelection(ctx, key, true)
	if err != nil || selection.PinnedAt == nil || selection.Current.Provider != "javdb" || call("GET", base, "") != chosen {
		t.Fatal(err, selection)
	}
	// Stats count physical bytes, while coverage only counts visible records.
	call("POST", "/api/images/stats", "{}")
	if !strings.Contains(call("GET", "/api/images/settings", ""), `"available"`) {
		t.Fatal("stats missing")
	}
	request("GET", "/api/images/cleanup", nil, "", 401)
	var preview struct{ Data media.Storage }
	inspect := func() {
		t.Helper()
		preview.Data = media.Storage{}
		if err = json.Unmarshal([]byte(call("GET", "/api/images/cleanup", "")), &preview); err != nil {
			t.Fatal(err)
		}
	}
	inspect()
	if preview.Data.Unused.Files == 0 || preview.Data.Revision == "" {
		t.Fatal(preview)
	}
	confirm := []byte(fmt.Sprintf(`{"revision":"%s"}`, preview.Data.Revision))
	r.Media.Files.RLock()
	request("POST", "/api/images/cleanup", confirm, token, 400)
	r.Media.Files.RUnlock()
	// Changing references between preview and execution invalidates the preview.
	other, err := r.Media.SaveUpload(buf.Bytes(), false)
	if err != nil {
		t.Fatal(err)
	}
	request("POST", "/api/images/cleanup", confirm, token, 409)
	inspect()
	before := preview.Data.Revision
	target, err := r.DB.ImageSelection(ctx, it.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.DB.ChangeImage(ctx, it.ID, false, target.Revision, "upload", other); err != nil {
		t.Fatal(err)
	}
	request("POST", "/api/images/cleanup", []byte(fmt.Sprintf(`{"revision":"%s"}`, before)), token, 409)
	inspect()
	call("POST", "/api/images/cleanup", fmt.Sprintf(`{"revision":"%s"}`, preview.Data.Revision))
	inspect()
	if preview.Data.Unused.Files != 0 {
		t.Fatal(preview)
	}
	call("GET", fmt.Sprintf("/api/items/%d/cover?size=thumb", it.ID), "")
	call("GET", fmt.Sprintf("/api/items/%d/cover?auto=1", it.ID), "")
	call("GET", base+"?candidate="+candidate.Key, "")
}
