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

func TestAvatarFailuresAndSelectedRetry(t *testing.T) {
	r, valid := enrichmentRunner(t)
	ctx := t.Context()
	_, err := r.DB.Exec(`INSERT INTO actors(name) VALUES('演员甲'),('演员乙');
 INSERT INTO actor_sources(actor_id,name,source,external_id,url) VALUES
 (1,'演员甲','javdb','abc','https://javdb.com/actors/abc'),(2,'演员乙','javdb','def','https://javdb.com/actors/def');
 INSERT INTO actor_profile_sources(actor_id,provider,external_id,status,observation)
 VALUES(1,'avbase',23,'bound','{"url":"https://www.avbase.net/talents/a"}')`)
	if err != nil {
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
		if raw == "https://javdb.com/actors/def" {
			return `<span class="actor-section-name">演员乙</span><div class="actor-avatar"><img src="/placeholder.png" data-src="//c0.jdbstatic.com/avatars/def.jpg"></div>`, raw, nil
		}
		rules.Image.PNG = blank.Bytes()
		return `<span class="actor-section-name">例</span><div class="actor-avatar"><img src="/avatars/test.jpg"></div>`, raw, nil
	}}
	r.Browser = b
	invalid := responseFunc(func(*http.Request) (*http.Response, error) {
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
	if failed.Status != "failed" || failed.Page != 2 || failed.Failed != 2 || len(failed.Errors) != 2 || b.opens != 1 || b.closes != 1 || b.visits != 3 {
		t.Fatal(failed, b)
	}
	for _, want := range []string{"#1 · 演员甲 · AVBase", "text/html", "JavDB · 直连下载", "浏览器截图", "疑似占位图", "#2 · 演员乙 · JavDB"} {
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
	r.Media.Transport = valid
	if got := retry(); got.Status != "completed" || got.Page != 1 || got.Updated != 1 || b.visits != 4 {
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
		if req.URL.String() == "https://c0.jdbstatic.com/avatars/def.jpg" {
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
