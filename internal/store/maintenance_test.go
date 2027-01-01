package store

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nekoimi/get-magnet/internal/model"
)

func TestMaintenancePlan(t *testing.T) {
	s := Store{DB: isolatedDB(t)}
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(s.Init(model.Task{Name: "test", Source: "one", URL: "https://one.test/list", Pages: 1}))
	c, e := s.Maintenance(ctx)
	must(e)
	if c.Enabled || c.Translate || c.Limit != 100 || c.Cron != "0 3 * * *" {
		t.Fatal(c)
	}
	c.Enabled = true
	c.Limit = 2
	must(s.SaveMaintenance(ctx, c))
	_, e = s.Exec(`INSERT INTO actors(name,favorite) VALUES('甲',false),('乙',true),('丙',true),('丁',false);
 INSERT INTO actor_profile_sources(actor_id,provider,external_id,status,observation) VALUES(3,'avbase',3,'pending','{}'),(4,'avbase',4,'rejected','{}')`)
	must(e)
	check := func(want ...int64) {
		t.Helper()
		n, e := s.EnqueueMaintenance(ctx, c, "schedule", 0)
		must(e)
		if n == 0 {
			if len(want) != 0 {
				t.Fatal("nothing queued", want)
			}
			return
		}
		ids, e := s.ProfileTargets(ctx, n)
		must(e)
		if !slices.Equal(want, ids) {
			t.Fatal(want, ids)
		}
		again, e := s.EnqueueMaintenance(ctx, c, "manual", 0)
		must(e)
		if again != 0 {
			t.Fatal("duplicate job")
		}
		_, e = s.CancelQueued(ctx, n)
		must(e)
	}
	check(2, 1)
	c.Limit = 1
	check(2)
	c.FavoritesOnly = true
	must(s.PauseMaintenance(ctx, 2, true))
	check()
	must(s.PauseMaintenance(ctx, 2, false))
	check(2)
	c.FavoritesOnly = false
	must(s.RecordAttempt(ctx, 2, "avbase", "skipped", nil))
	must(s.RecordAttempt(ctx, 2, "jawiki", "skipped", nil))
	must(s.RecordAttempt(ctx, 1, "avbase", "", errors.New("offline")))
	check()
	v, e := s.MaintenanceStatus(ctx, 1, c)
	must(e)
	if v.Attempts[0].Error != "offline" || v.Attempts[0].Next.Sub(*v.Attempts[0].Last) != 24*time.Hour {
		t.Fatal(v)
	}
	_, e = s.Exec("UPDATE actor_maintenance_attempts SET attempted_at=now()-interval '2 days'")
	must(e)
	check(1)
	// An operator-confirmed pending candidate should immediately show as bound.
	must(s.RecordAttempt(ctx, 3, "avbase", "pending", nil))
	_, e = s.Exec("UPDATE actor_profile_sources SET status='bound' WHERE actor_id=3")
	must(e)
	v, e = s.MaintenanceStatus(ctx, 3, c)
	must(e)
	if v.Attempts[0].Outcome != "bound" || v.Attempts[0].Next.Sub(*v.Attempts[0].Last) != 7*24*time.Hour {
		t.Fatal(v)
	}
	c.Wiki = true
	c.Limit = 10
	check(1)
	// Only a clean miss permits a Wiki request, even if the primary is not due.
	_, e = s.Exec("DELETE FROM actor_maintenance_attempts WHERE provider='jawiki'")
	must(e)
	check(2, 1)
	c.AVBase = false
	check(2, 3, 1, 4)
}

func TestBiographyTranslation(t *testing.T) {
	s := Store{DB: isolatedDB(t)}
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(s.Init(model.Task{Name: "test", Source: "one", URL: "https://one.test/list", Pages: 1}))
	a := model.Actor{ActorSummary: model.ActorSummary{Name: "甲"}, Aliases: []string{}}
	id, e := s.SaveActor(ctx, a)
	must(e)
	a.ID = id
	read := func() model.ActorDetail { d, e := s.Actor(ctx, id); must(e); return d }
	if _, e = s.TranslationSource(ctx, id); e != ErrNoTranslation {
		t.Fatal(e)
	}
	a.Biography = "new"
	_, e = s.SaveActor(ctx, a)
	must(e)
	if e = s.FinishTranslation(ctx, id, "old", "错误", "model", nil); e != ErrNoTranslation {
		t.Fatal(e)
	}
	must(s.FinishTranslation(ctx, id, "new", "译文", "model", nil))
	if _, e = s.TranslationSource(ctx, id); e != ErrNoTranslation {
		t.Fatal(e)
	}
	d := read()
	if d.Chinese.Text != "译文" || d.Chinese.Model != "model" || d.Chinese.Stale {
		t.Fatal(d.Chinese)
	}
	a.Biography = "changed"
	_, e = s.SaveActor(ctx, a)
	must(e)
	problem := errors.New("timeout")
	if e = s.FinishTranslation(ctx, id, a.Biography, "", "model", problem); e != problem {
		t.Fatal(e)
	}
	d = read()
	if !d.Chinese.Stale || d.Chinese.Text != "译文" {
		t.Fatal(d.Chinese)
	}
	c, e := s.Maintenance(ctx)
	must(e)
	c.AVBase = false
	c.Translate = true
	status, e := s.MaintenanceStatus(ctx, id, c)
	must(e)
	if status.Attempts[0].Next == nil || status.Attempts[0].Next.Before(time.Now()) {
		t.Fatal(status)
	}
	a.Chinese = d.Chinese
	a.Chinese.Text = "手填"
	_, e = s.SaveActor(ctx, a)
	must(e)
	if e = s.FinishTranslation(ctx, id, a.Biography, "覆盖", "model", nil); e != ErrNoTranslation {
		t.Fatal(e)
	}
	if _, e = s.SaveActor(ctx, a); e == nil {
		t.Fatal("stale manual edit")
	}
	d = read()
	if !d.Chinese.Locked || d.Chinese.Model != "" || d.Chinese.Text != "手填" {
		t.Fatal(d.Chinese)
	}
	a.Chinese = d.Chinese
	a.Chinese.Locked = false
	_, e = s.SaveActor(ctx, a)
	must(e)
	src, e := s.TranslationSource(ctx, id)
	must(e)
	if src != "changed" {
		t.Fatal(src)
	}
}
