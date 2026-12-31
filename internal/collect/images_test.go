package collect

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/profile"
	"github.com/nekoimi/get-magnet/internal/store"
)

func TestRetiredJavDBJobsDoNotVisitActors(t *testing.T) {
	r, f := enrichmentRunner(t)
	ctx := t.Context()
	_, err := r.DB.Exec(`INSERT INTO actors(name) VALUES('仅出演');
 INSERT INTO actor_sources(actor_id,name,source,external_id,url) VALUES(1,'仅出演','javdb','abc','https://javdb.com/actors/abc');
 INSERT INTO collection_runs(kind,task_name,entry,source,trigger_type,status,max_pages,image_targets,image_refresh) VALUES
 ('actor_profile','刷新演员档案','https://javdb.com/actors/abc','javdb','manual','queued',1,NULL,false),
 ('avatar_backfill','补全头像','','javdb','manual','queued',1,ARRAY[1],true)`)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Resume(); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	runs, n, err := r.DB.History(ctx, store.RunFilter{Limit: 2})
	if err != nil || n != 2 || f.pages != 0 || f.images != 0 {
		t.Fatal(err, runs, f)
	}
	for _, job := range runs {
		if job.Status != "completed" || job.Skipped != 1 || job.Updated != 0 {
			t.Fatal(job)
		}
	}
}

func TestAvatarFailuresAndSelectedRetry(t *testing.T) {
	r, valid := enrichmentRunner(t)
	ctx := t.Context()
	_, err := r.DB.Exec(`INSERT INTO actors(name) VALUES('演员甲'),('演员乙'),('仅出演');
 INSERT INTO actor_sources(actor_id,name,source,external_id,url) VALUES
 (1,'演员甲','javdb','abc','https://javdb.com/actors/abc'),(2,'演员乙','javdb','def','https://javdb.com/actors/def'),
 (3,'仅出演','javdb','xyz','https://javdb.com/actors/xyz');
 INSERT INTO actor_profile_sources(actor_id,provider,external_id,status,observation)
 VALUES(1,'avbase',23,'bound','{"url":"https://www.avbase.net/talents/a"}')`)
	if err != nil {
		t.Fatal(err)
	}
	cfg := model.DefaultImageSettings()
	cfg.Gfriends = true
	if err = r.DB.SaveImageSettings(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	r.GF.Transport = responseFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"Content":{"Demo":{"演员甲.jpg":"a.jpg","演员乙.jpg":"b.jpg"}}}`))}, nil
	})
	if err = r.GF.Sync(ctx, r.Media.Root); err != nil {
		t.Fatal(err)
	}
	var blank bytes.Buffer
	if err := png.Encode(&blank, image.NewGray(image.Rect(0, 0, 64, 64))); err != nil {
		t.Fatal(err)
	}
	r.Profiles = &profile.Client{}
	b := &avbaseBrowser{fetch: func(raw string, rules browser.Rules) (string, string, error) {
		if raw == "https://www.avbase.net/talents/a" {
			return `<script id="__NEXT_DATA__">{"props":{"pageProps":{"talent":{"id":23,"primary":{"name":"演员甲","image_url":"https://pics.dmm.co.jp/image.jpg"}}}}}</script>`, raw, nil
		}
		t.Errorf("unexpected avatar page %s", raw)
		return "", "", browser.ErrManual
	}}
	r.Browser = b
	invalid := responseFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "raw.githubusercontent.com" {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(blank.Bytes()))}, nil
		}
		if req.URL.Host != "pics.dmm.co.jp" {
			t.Errorf("unexpected avatar URL %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("<html>unavailable</html>"))}, nil
	})
	r.Media.Transport = invalid
	jobs, err := r.MaintainImages(ctx, "maintenance")
	if err != nil || len(jobs) != 1 {
		t.Fatal(jobs, err)
	}
	result := func(id int64) model.Run {
		t.Helper()
		r.Wait()
		got, err := r.DB.Run(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	failed := result(jobs[0])
	if failed.Source != store.AvatarSource || failed.Status != "failed" || failed.Page != 2 || failed.Failed != 2 || len(failed.Errors) != 2 || b.opens != 1 || b.closes != 1 || b.visits != 1 {
		t.Fatal(failed, b)
	}
	for _, want := range []string{"#1 · 演员甲 · Gfriends", "text/html", "AVBase · 图片无效", "疑似占位图", "#2 · 演员乙 · Gfriends"} {
		if !strings.Contains(strings.Join(failed.Errors, "\n"), want) {
			t.Fatalf("missing %s in %v", want, failed.Errors)
		}
	}
	retry := func() model.Run {
		t.Helper()
		id, err := r.EnqueueImages(ctx, store.AvatarJob, store.ImageRequest{Scope: "selected", IDs: []int64{1}}, 0)
		if err != nil || id == 0 {
			t.Fatal(id, err)
		}
		return result(id)
	}
	// An ordinary Gfriends failure can fall back to AVBase. A subsequent refresh
	// restores the preferred source without opening another browser tab.
	r.Media.Transport = responseFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "pics.dmm.co.jp" {
			return valid.RoundTrip(req)
		}
		return invalid(req)
	})
	if got := retry(); got.Updated != 1 || b.visits != 2 {
		t.Fatal(got, b)
	}
	if state, err := r.DB.ImageSelection(ctx, 1, true); err != nil || state.Current.Provider != "avbase" {
		t.Fatal(state, err)
	}
	r.Media.Transport = valid
	if got := retry(); got.Status != "completed" || got.Page != 1 || got.Updated != 1 || b.visits != 2 {
		t.Fatal(got, b)
	}
	if state, err := r.DB.ImageSelection(ctx, 1, true); err != nil || state.Current.Provider != "gfriends" || len(state.Candidates) != 2 {
		t.Fatal(state, err)
	}
	if _, err := r.DB.Exec("UPDATE actor_avatars SET checked_at=now()-interval '31 days',succeeded_at=now()-interval '31 days' WHERE actor_id=1"); err != nil {
		t.Fatal(err)
	}
	jobs, err = r.MaintainImages(ctx, "maintenance")
	if err != nil || len(jobs) != 1 {
		t.Fatal(jobs, err)
	}
	if got := result(jobs[0]); got.Duplicates != 1 || got.Page != 1 || b.visits != 2 {
		t.Fatal(got, b)
	}
	hash, err := r.DB.ImageHash(ctx, 1, true)
	if err != nil || hash == "" {
		t.Fatal(hash, err)
	}
	r.Media.Transport = invalid
	if got := retry(); got.Status != "failed" || got.Failed != 1 {
		t.Fatal(got)
	}
	if now, err := r.DB.ImageHash(ctx, 1, true); err != nil || now != hash {
		t.Fatal(now, err)
	}
	r.Media.Transport = responseFunc(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/b.jpg") {
			return valid.RoundTrip(req)
		}
		return invalid(req)
	})
	id, err := r.EnqueueImages(ctx, store.AvatarJob, store.ImageRequest{Scope: "failed"}, 0)
	if err != nil || id == 0 {
		t.Fatal(id, err)
	}
	if got := result(id); got.Status != "partial" || got.Updated != 1 || got.Failed != 1 {
		t.Fatal(got)
	}
}
