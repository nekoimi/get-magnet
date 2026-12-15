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
			return `<div class="actor-section-name">sample</div><div class="actor-avatar"><div class="avatar" style="background-image:url('//c0.jdbstatic.com/avatars/test.jpg')"></div></div>`, raw, nil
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
	f := &imageFixture{data: buf.Bytes()}
	r.Browser = f
	r.Media = &media.Service{Root: t.TempDir(), Transport: f}
	r.Sources = source.NewRegistry(javdb.Source{})
	if _, e := r.DB.Exec("UPDATE actor_maintenance_settings SET settings='{}'"); e != nil {
		t.Fatal(e)
	}
	call("POST", "/api/runs", `{"source":"javdb","url":"https://javdb.com/v/imgTest"}`)
	r.Wait()
	runs, _, e := r.DB.History(ctx, store.RunFilter{Limit: 3})
	if e != nil || len(runs) != 3 || runs[0].Kind != store.AvatarJob || runs[1].Kind != store.CoverJob || runs[0].Updated != 1 || runs[1].Updated != 1 || f.visits != 2 {
		t.Fatalf("%+v %v visits=%d", runs, e, f.visits)
	}
	var list struct{ Data struct{ Items []model.Item } }
	if e = json.Unmarshal([]byte(call("GET", "/api/items?q=QA-102", "")), &list); e != nil || len(list.Data.Items) != 1 {
		t.Fatal(e, list)
	}
	it := list.Data.Items[0]
	if it.CoverVersion == 0 || len(it.Actors) != 1 || it.Actors[0].AvatarVersion == 0 {
		t.Fatal(it)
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
	call("POST", "/api/items/covers", `{"scope":"failed"}`)
	r.Wait()
	history, _, e = r.DB.History(ctx, store.RunFilter{Limit: 1})
	if e != nil || history[0].Updated != 1 {
		t.Fatal(history, e)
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
			path, provider, w = fmt.Sprintf("/api/actors/%d/avatar", it.Actors[0].ID), "javdb", 320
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
}
