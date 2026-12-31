package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/model"
)

func TestImageMaintenance(t *testing.T) {
	s := Store{isolatedDB(t)}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Init(model.Task{Name: "demo", Source: "javdb", URL: "https://javdb.com/censored", Pages: 1}))
	exec := func(q string) { t.Helper(); _, err := s.Exec(q); must(err) }
	exec(`INSERT INTO actors(name,favorite,maintenance_paused) VALUES('甲',false,false),('乙',true,false),('丙',true,true);
 INSERT INTO actor_profile_sources(actor_id,provider,external_id,status,observation) SELECT id,'avbase',id,'bound',jsonb_build_object('url','https://www.avbase.net/talents/'||id) FROM actors;
 INSERT INTO items(origin,path,source_url,number,normalized_number,title,actors,category_id) VALUES('JavDB','/v/test','https://javdb.com/v/test','QA-01','QA-01','sample','甲',1);
 INSERT INTO item_sources(item_id,origin,path,url,number,title,collected_at) SELECT id,origin,path,source_url,number,title,now() FROM items;`)
	settings, e := s.ImageSettings(ctx)
	must(e)
	if settings.Enabled || settings.Limit != 50 || len(settings.RetryDays) != 3 {
		t.Fatal(settings)
	}
	enqueue := func(trigger string, now time.Time, count int) []int64 {
		t.Helper()
		ids, err := s.EnqueueImageMaintenance(ctx, trigger, true, now)
		must(err)
		if len(ids) != count {
			t.Fatalf("got %v want %d", ids, count)
		}
		return ids
	}
	enqueue("schedule", time.Now(), 0)
	settings.Enabled = true
	settings.Limit = 2
	must(s.SaveImageSettings(ctx, settings))
	jobs := enqueue("schedule", time.Now(), 2)
	ids, refresh, e := s.ImageTargets(ctx, jobs[0])
	must(e)
	if !refresh || len(ids) != 1 || ids[0] != 2 {
		t.Fatal(ids)
	}
	jobs = enqueue("maintenance", time.Now(), 1)
	ids, _, e = s.ImageTargets(ctx, jobs[0])
	must(e)
	if len(ids) != 1 || ids[0] != 1 {
		t.Fatal(ids)
	}
	enqueue("maintenance", time.Now(), 0)
	exec("UPDATE collection_runs SET status='stopped'; UPDATE actors SET maintenance_paused=true WHERE id=2; UPDATE items SET bookmarked_at=now()")
	settings.FavoritesOnly = true
	must(s.SaveImageSettings(ctx, settings))
	jobs = enqueue("schedule", time.Now(), 1)
	job, e := s.Run(ctx, jobs[0])
	must(e)
	if job.Kind != CoverJob {
		t.Fatal(job)
	}
	exec("UPDATE collection_runs SET status='stopped'")
	settings.FavoritesOnly = false
	settings.Covers = false
	must(s.SaveImageSettings(ctx, settings))
	refs, e := s.ImageSources(ctx, 1, true, true)
	must(e)
	src := refs[0]
	asset := media.Asset{Hash: strings.Repeat("b", 64), Width: 200, Height: 200, Size: 500}
	must(s.RecordImage(ctx, src, asset, "sample", nil))
	var success time.Time
	must(s.QueryRow("SELECT succeeded_at FROM actor_avatars").Scan(&success))
	enqueue("schedule", success.Add(30*24*time.Hour-time.Second), 0)
	enqueue("schedule", success.Add(30*24*time.Hour), 1)
	exec("UPDATE collection_runs SET status='stopped'")
	for i, days := range []int{1, 3, 7, 0} {
		must(s.RecordImage(ctx, src, media.Asset{}, "", errors.New("network")))
		var last, ok time.Time
		var n int
		must(s.QueryRow("SELECT checked_at,succeeded_at,failures FROM actor_avatars").Scan(&last, &ok, &n))
		if n != i+1 || !ok.Equal(success) {
			t.Fatal(n, ok)
		}
		reason, next, e := s.ImageRetry(ctx, 1, true)
		must(e)
		if reason != "retry" || days == 0 && next != nil || days > 0 && (next == nil || next.Sub(last) != time.Duration(days)*24*time.Hour) {
			t.Fatal(i, reason, next)
		}
		if next != nil {
			enqueue("schedule", next.Add(-time.Second), 0)
			enqueue("schedule", *next, 1)
			exec("UPDATE collection_runs SET status='stopped'")
		}
	}
	enqueue("schedule", success.Add(500*24*time.Hour), 0)
	must(s.RecordImage(ctx, src, asset, "same", nil))
	must(s.RecordImage(ctx, src, media.Asset{}, "", errors.New("network")))
	settings.RetryDays = nil
	must(s.SaveImageSettings(ctx, settings))
	_, next, e := s.ImageRetry(ctx, 1, true)
	must(e)
	if next != nil {
		t.Fatal(next)
	}
	settings.RetryDays = []int{2}
	must(s.SaveImageSettings(ctx, settings))
	_, next, e = s.ImageRetry(ctx, 1, true)
	must(e)
	if next == nil || time.Until(*next) < 47*time.Hour {
		t.Fatal(next)
	}
	must(s.RecordImage(ctx, src, media.Asset{}, "", model.ErrImageMissing))
	reason, next, e := s.ImageRetry(ctx, 1, true)
	must(e)
	if reason != "missing" || next == nil || time.Until(*next) < 29*24*time.Hour {
		t.Fatal(reason, next)
	}
	must(s.RecordImage(ctx, src, media.Asset{}, "", model.ErrImageIdentity))
	enqueue("schedule", success.Add(500*24*time.Hour), 0)
	must(s.RecordImage(ctx, src, asset, "same", nil))
	state, e := s.ImageSelection(ctx, 1, true)
	must(e)
	must(s.ChangeImage(ctx, 1, true, state.Revision, "pin", media.Asset{}))
	enqueue("maintenance", success.Add(500*24*time.Hour), 0)
	stats, e := s.SaveImageStats(ctx, media.Storage{Present: map[media.FileKey]bool{{Hash: asset.Hash, Avatar: true}: true}})
	must(e)
	if stats.Actors.Total != 3 || stats.Actors.Available != 1 || stats.Items.Never != 1 {
		t.Fatal(stats)
	}
}
