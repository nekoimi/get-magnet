package collect

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/source"
	"github.com/nekoimi/get-magnet/internal/source/javdb"
	"github.com/nekoimi/get-magnet/internal/store"
)

type historyFixture struct{ pages, images int }

func (f *historyFixture) Open(context.Context, func(bool) error) (browser.Page, func(), error) {
	return func(raw string, _ browser.Rules) (string, string, error) {
		f.pages++
		return `<div class="video-detail"><h2>Test</h2></div>
 <div class="column-video-cover"><img class="video-cover" src="/covers/test.jpg"></div>
 <div class="movie-panel-info"><div class="first-block"><span class="value">abc001</span></div>
 <div class="panel-block"><strong>系列</strong><span class="value"><a href="/series/S1">系列甲</a></span></div>
 <div class="panel-block"><span class="value"><a class="actor-female" href="/actors/AA">甲</a></span></div></div>
 <div id="magnets-content"><div class="item"><div><a href="magnet:?xt=urn:btih:2222222222222222222222222222222222222222"><span class="tag">HD</span><span class="tag">Subtitle</span></a></div></div></div>`, raw, nil
	}, func() {}, nil
}
func (f *historyFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	f.images++
	img := image.NewRGBA(image.Rect(0, 0, 200, 120))
	for y := range 120 {
		for x := range 200 {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 0, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(&buf)}, nil
}

func TestHistoryBatch(t *testing.T) {
	dsn := os.Getenv("GET_MAGNET_TEST_DSN")
	if dsn == "" {
		t.Skip("requires GET_MAGNET_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("history_%d", time.Now().UnixNano())
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.Exec("CREATE SCHEMA " + schema + "; SET search_path TO " + schema)
	must(err)
	defer db.Exec("DROP SCHEMA " + schema + " CASCADE")
	ctx := t.Context()
	fixture := &historyFixture{}
	s := store.Store{DB: db}
	r := Runner{DB: s, Parent: ctx, Browser: fixture, Sources: source.NewRegistry(javdb.Source{}), Media: &media.Service{Root: t.TempDir(), Transport: fixture}}
	must(s.Init(model.Task{Name: "default", Source: "javdb", URL: javdb.Default, Pages: 1}))
	it := model.Item{URL: "https://javdb.com/v/test", Origin: "JavDB", Number: "ABC-001", Title: "test", ActorRefs: []model.ActorRef{{Name: "甲"}}, Links: []string{"magnet:?xt=urn:btih:1111111111111111111111111111111111111111"}}
	_, err = s.Ingest(ctx, it, 0)
	must(err)
	id, err := r.EnqueueMagnets(ctx, "javdb", "history", nil)
	must(err)
	r.Wait()
	run, err := s.Run(ctx, id)
	must(err)
	var ok bool
	must(s.QueryRow(`SELECT NOT actors_pending AND (SELECT count(*) FROM item_links)=2
 AND EXISTS(SELECT FROM item_actors WHERE identity_confirmed AND NOT unread)
 AND EXISTS(SELECT FROM visible_series)
 AND EXISTS(SELECT FROM item_covers WHERE asset_id IS NOT NULL)
 AND category_id=(SELECT id FROM categories WHERE code='zh_subtitle') FROM items`).Scan(&ok))
	if !ok || run.Status != "completed" || run.Updated != 1 || fixture.pages != 1 || fixture.images != 1 {
		t.Fatal(ok, run, fixture)
	}
	if _, err = s.EnqueueMagnets(ctx, "javdb", "JavDB", "history", nil); err == nil {
		t.Fatal("checked row queued again")
	}
	_, err = s.Exec(`INSERT INTO item_sources(item_id,origin,path,url,number,title,collected_at,magnet_failed)
 SELECT 1,'JavDB','/v/'||i,'https://javdb.com/v/'||i,'ABC-001','test',now(),i=1 FROM generate_series(1,202) i`)
	must(err)
	id, err = s.EnqueueMagnets(ctx, "javdb", "JavDB", "history", nil)
	must(err)
	batch, err := s.MagnetTargets(ctx, id)
	must(err)
	if len(batch) != 200 || batch[0].Path != "/v/2" {
		t.Fatal("history limit or failure exclusion", len(batch))
	}
}
