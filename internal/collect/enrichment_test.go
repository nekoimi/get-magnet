package collect

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/source"
	"github.com/nekoimi/get-magnet/internal/source/javdb"
	"github.com/nekoimi/get-magnet/internal/store"
	"github.com/nekoimi/get-magnet/internal/translation"
)

type responseFunc func(*http.Request) (*http.Response, error)

func (f responseFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func enrichmentRunner(t *testing.T) (*Runner, *historyFixture) {
	t.Helper()
	dsn := os.Getenv("GET_MAGNET_TEST_DSN")
	if dsn == "" {
		t.Skip("requires independent database")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("enrichment_%d", time.Now().UnixNano())
	if _, e = db.Exec("CREATE SCHEMA " + schema + "; SET search_path TO " + schema); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Exec("DROP SCHEMA " + schema + " CASCADE"); db.Close() })
	f := &historyFixture{}
	r := &Runner{DB: store.Store{DB: db}, Parent: t.Context(), Media: &media.Service{Root: t.TempDir(), Transport: f}, Browser: f, Sources: source.NewRegistry(javdb.Source{})}
	if e = r.DB.Init(model.Task{Name: "demo", Source: "javdb", URL: javdb.Default, Pages: 1}); e != nil {
		t.Fatal(e)
	}
	return r, f
}

func TestFilmQueue(t *testing.T) {
	r, fixture := enrichmentRunner(t)
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var b struct{ Messages []struct{ Content string } }
		if json.NewDecoder(req.Body).Decode(&b) != nil || len(b.Messages) != 2 || b.Messages[1].Content != "Sample title" {
			t.Error("unexpected translation input")
		}
		calls.Add(1)
		fmt.Fprint(w, `{"choices":[{"message":{"content":"标题翻译"}}]}`)
	}))
	defer server.Close()
	var e error
	r.Translation, e = translation.Open(ctx, r.DB, "demo", translation.Config{BaseURL: server.URL, Model: "demo", APIKey: "test-private-value", Enabled: true})
	must(e)
	item := model.Item{URL: "https://javdb.com/v/test", Origin: "JavDB", Number: "ABC-001", Title: "Sample title", Links: []string{"magnet:?xt=urn:btih:" + strings.Repeat("1", 40)}}
	_, e = r.DB.Ingest(ctx, item, 0)
	must(e)
	run := func(p string, want int) {
		t.Helper()
		id, n, e := r.EnqueueFilm(ctx, store.FilmJob{Provider: p, Mode: "missing"}, false)
		must(e)
		if n != want {
			t.Fatal(p, n, id)
		}
		r.Wait()
		if id != 0 {
			job, e := r.DB.Run(ctx, id)
			must(e)
			if job.Status != "completed" {
				t.Fatal(job)
			}
		}
	}
	run("title_zh", 1)
	run("title_zh", 0)
	run("description_zh", 0)
	run("javdb", 1)
	run("javdb", 0)
	m, e := r.DB.Film(ctx, 1)
	must(e)
	if m.Fields["title_zh"] != "标题翻译" || m.Fields["description"] != "" || calls.Load() != 1 || fixture.pages != 1 {
		t.Fatal(m, fixture)
	}
	var one bool
	must(r.DB.QueryRow(`SELECT (SELECT count(*) FROM item_links)=1 AND NOT EXISTS(SELECT FROM item_actors) AND NOT EXISTS(SELECT FROM item_sources WHERE last_checked_at IS NOT NULL)`).Scan(&one))
	if !one {
		t.Fatal("unexpected side effect")
	}
}

func TestFilmRefusalPreservesTranslation(t *testing.T) {
	r, _ := enrichmentRunner(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"## 抱歉，我不能翻译这段内容。"}}]}`)
	}))
	defer server.Close()
	var err error
	r.Translation, err = translation.Open(ctx, r.DB, "test", translation.Config{BaseURL: server.URL, Model: "test", APIKey: "test-private-value", Enabled: true})
	must(err)
	_, err = r.DB.Ingest(ctx, model.Item{URL: "https://javdb.com/v/test", Origin: "JavDB", Number: "ABC-001", Title: "Sample title",
		Links: []string{"magnet:?xt=urn:btih:" + strings.Repeat("1", 40)}, Metadata: model.FilmFields{"description": "Sample description"}}, 0)
	must(err)
	for _, existing := range []string{"", "已有中文译文"} {
		for _, field := range []string{"title_zh", "description_zh"} {
			before, err := r.DB.Film(ctx, 1)
			must(err)
			if existing != "" {
				must(r.DB.SaveFilmTranslation(ctx, before, field, existing))
				before, err = r.DB.Film(ctx, 1)
				must(err)
			}
			id, n, err := r.EnqueueFilm(ctx, store.FilmJob{Provider: field, Mode: "refresh"}, false)
			must(err)
			if id == 0 || n != 1 {
				t.Fatalf("expected one translation target: %d, %d", id, n)
			}
			r.Wait()
			job, err := r.DB.Run(ctx, id)
			must(err)
			if job.Status != "partial" || job.Failed != 1 || job.Translated != 0 || job.Updated != 0 || len(job.Errors) != 1 || !strings.Contains(job.Errors[0], translation.ErrRefused.Error()) {
				t.Fatalf("refusal must count as failure, not translation: %+v", job)
			}
			after, err := r.DB.Film(ctx, 1)
			must(err)
			if after.Title != before.Title || after.Fields[field] != existing || after.Translated[field] != before.Translated[field] || after.Revision != before.Revision {
				t.Fatalf("refusal changed stored translation or fingerprint: %+v", after)
			}
			var status, reason string
			must(r.DB.QueryRowContext(ctx, "SELECT status,reason FROM item_metadata_checks WHERE item_id=1 AND provider=$1", field).Scan(&status, &reason))
			if status != "failed" || reason != translation.ErrRefused.Error() {
				t.Fatalf("missing refusal reason: %s, %s", status, reason)
			}
		}
	}
	if calls.Load() != 4 {
		t.Fatalf("refusal was retried: %d calls", calls.Load())
	}
}

func TestGfriendsQueue(t *testing.T) {
	r, f := enrichmentRunner(t)
	r.NoImageBrowser = true
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	c := model.DefaultImageSettings()
	c.Gfriends = true
	must(r.DB.SaveImageSettings(ctx, c))
	names := map[string]string{}
	for i := 1; i <= 50; i++ {
		names[fmt.Sprintf("actor%d.jpg", i)] = fmt.Sprintf("photo%d.jpg?t=123", i)
	}
	names["actor49.jpg"] = "shared.jpg"
	names["actor50.jpg"] = "shared.jpg"
	data, _ := json.Marshal(map[string]any{"Content": map[string]any{"Demo": names}})
	r.GF.Transport = responseFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
	})
	_, e := r.DB.Exec(`INSERT INTO actors(name,maintenance_paused) SELECT 'actor'||i,i=48 FROM generate_series(1,50) i`)
	must(e)
	id, e := r.QueueIndex(ctx, "manual")
	must(e)
	r.Wait()
	job, e := r.DB.Run(ctx, id)
	must(e)
	if job.Status != "completed" {
		t.Fatal(job)
	}
	req := store.ImageRequest{Scope: "missing", AVBaseOnly: true}
	report, e := r.GFPreview(ctx, req, 0)
	must(e)
	if report.Counts["auto"] != 47 || report.Counts["review"] != 2 || report.Counts["paused"] != 1 || f.images != 0 {
		t.Fatal(report)
	}
	req.Preview = report.Revision
	id, e = r.EnqueueImages(ctx, store.AvatarJob, req, 0)
	must(e)
	r.Wait()
	job, e = r.DB.Run(ctx, id)
	must(e)
	if job.Updated != 47 || job.Status != "completed" || f.images != 47 || f.pages > 0 {
		t.Fatal(job, f)
	}
	if _, e = r.EnqueueImages(ctx, store.AvatarJob, req, 0); e != store.ErrRevision {
		t.Fatal("stale preview", e)
	}
	match, e := r.GFPreview(ctx, store.ImageRequest{}, 49)
	must(e)
	id, e = r.GFAction(ctx, 49, match.Revision, "fetch", "", 0)
	must(e)
	r.Wait()
	job, e = r.DB.Run(ctx, id)
	must(e)
	selected, e := r.DB.ImageSelection(ctx, 49, true)
	must(e)
	if job.Status != "completed" || len(selected.Candidates) != 1 || selected.Automatic.Version != 0 {
		t.Fatal(selected, job)
	}
	c.Gfriends = false
	must(r.DB.SaveImageSettings(ctx, c))
	if _, e = r.QueueIndex(ctx, "manual"); e == nil {
		t.Fatal("disabled source queued")
	}
	if _, e = r.GFAction(ctx, 49, match.Revision, "fetch", "", 0); e == nil {
		t.Fatal("disabled candidate queued")
	}
	var count int
	must(r.DB.QueryRow("SELECT count(*) FROM media_assets").Scan(&count))
	if count != 1 {
		t.Fatal(count)
	}
}
