package collect

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/nekoimi/get-magnet/internal/browser"
	"github.com/nekoimi/get-magnet/internal/model"
	"github.com/nekoimi/get-magnet/internal/profile"
)

type priorityProfiles struct{ calls []string }

func (p *priorityProfiles) Lookup(_ context.Context, site profile.Site, path string, _ browser.Page) ([]model.ProfileSource, error) {
	name := path[len(path)-1:]
	p.calls = append(p.calls, site.Key+"/"+name)
	if site.Key == model.AVBase {
		switch name {
		case "B":
			return nil, nil
		case "C":
			return nil, errors.New("network failure")
		}
	}
	return []model.ProfileSource{{Name: name, URL: path, ExternalID: int64(name[0])}}, nil
}

func TestProfilePriority(t *testing.T) {
	for _, kind := range []string{"manual", "maintenance"} {
		t.Run(kind, func(t *testing.T) {
			r, _ := enrichmentRunner(t)
			reader := &priorityProfiles{}
			r.Profiles, r.Media = reader, nil
			ctx := t.Context()
			for _, name := range []string{"A", "B", "C"} {
				if _, err := r.DB.SaveActor(ctx, model.Actor{ActorSummary: model.ActorSummary{Name: name}, Aliases: []string{}}); err != nil {
					t.Fatal(err)
				}
			}
			c, err := r.DB.Maintenance(ctx)
			if err != nil {
				t.Fatal(err)
			}
			c.Enabled = true
			if err = r.DB.SaveMaintenance(ctx, c); err != nil {
				t.Fatal(err)
			}
			var id int64
			if kind == "manual" {
				id, err = r.EnqueueProfiles(ctx, 0, model.AVBase, "all", "")
			} else {
				id, err = r.EnqueueMaintenance(ctx, "schedule", 0)
			}
			if err != nil || id == 0 {
				t.Fatal(id, err)
			}
			r.Wait()
			run, err := r.DB.Run(ctx, id)
			if err != nil || run.Updated != 2 || run.Skipped != 0 || run.Failed != 1 || run.PendingProfiles != 0 ||
				!slices.Equal(reader.calls, []string{"avbase/A", "avbase/B", "jawiki/B", "avbase/C"}) {
				t.Fatal(reader.calls, run, err)
			}
			if n, err := r.EnqueueMaintenance(ctx, "schedule", 0); err != nil || n != 0 {
				t.Fatal("unexpected immediate retry", n, err)
			}
		})
	}
}

func TestUpgradeBindsHistoricalProfiles(t *testing.T) {
	r, _ := enrichmentRunner(t)
	r.Browser, r.Media, r.NoImageBrowser = nil, nil, true
	ctx := t.Context()
	for _, name := range []string{"甲", "乙", "丙", "丁"} {
		if _, err := r.DB.SaveActor(ctx, model.Actor{ActorSummary: model.ActorSummary{Name: name}, Aliases: []string{}}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := r.DB.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version='024_bind_pending_profiles.sql';
 INSERT INTO actor_profile_sources(actor_id,provider,external_id,status,observation) VALUES
 (1,'jawiki',1,'pending','{"name":"甲","external_id":1,"profile":{"blood_type":"AB"}}'),
 (1,'avbase',8,'pending','{"name":"旧候选","external_id":8}'),
 (1,'avbase',1,'pending','{"name":"甲","external_id":1,"manual":true,"profile":{"agency":"AVBase"}}'),
 (2,'jawiki',2,'pending','{"name":"乙","external_id":2,"profile":{"agency":"Wiki"}}'),
 (3,'avbase',3,'rejected','{"name":"丙","external_id":3}'),
 (4,'avbase',4,'pending','{"name":"其他","external_id":4}')`)
	if err != nil {
		t.Fatal(err)
	}
	seed := model.Task{Name: "test", Source: "one", URL: "https://one.test/list", Pages: 1}
	for range 2 {
		if err := r.DB.Init(seed); err != nil {
			t.Fatal(err)
		}
	}
	// Simulate a process exit after the first queued job was claimed.
	first, err := r.DB.Claim(ctx)
	if err != nil || first.Source != model.AVBase || first.Trigger != "auto_bind" {
		t.Fatal(first, err)
	}
	for range 2 {
		if err = r.Resume(); err != nil {
			t.Fatal(err)
		}
		r.Wait()
	}
	for i, want := range []string{"AVBase", "Wiki", "", ""} {
		d, err := r.DB.Actor(ctx, int64(i+1))
		if err != nil || d.Info.Agency != want || d.Info.BloodType != "" {
			t.Fatal(d, err)
		}
	}
	var jobs, updated, pending int
	if err = r.DB.QueryRowContext(ctx, `SELECT count(*),sum(updated_items),sum(pending_profiles) FROM collection_runs
 WHERE trigger_type='auto_bind' AND status='completed'`).Scan(&jobs, &updated, &pending); err != nil || jobs != 2 || updated != 3 || pending != 1 {
		t.Fatal(jobs, updated, pending, err)
	}
}

func TestRecheckPendingProfiles(t *testing.T) {
	r, _ := enrichmentRunner(t)
	r.Browser, r.Media, r.NoImageBrowser = nil, nil, true
	ctx := t.Context()
	for i, name := range []string{"甲", "乙", "丙", "丁"} {
		id, err := r.DB.SaveActor(ctx, model.Actor{ActorSummary: model.ActorSummary{Name: name}, Aliases: []string{},
			Info: &model.ActorInfo{Agency: "保留", Locked: []string{"agency"}}})
		if err != nil {
			t.Fatal(err)
		}
		provider := model.AVBase
		if i == 3 {
			provider = model.Wikipedia
		}
		v := model.ProfileSource{ExternalID: id, Name: name, Info: model.ActorInfo{Agency: "新值", Hobbies: "游泳"}}
		if i == 1 {
			v.Name = "不同名"
		}
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = r.DB.ExecContext(ctx, `INSERT INTO actor_profile_sources(actor_id,provider,external_id,status,observation)
 VALUES($1,$2,$1,'pending',$3)`, id, provider, string(data)); err != nil {
			t.Fatal(err)
		}
		if i == 2 {
			if err := r.DB.PauseMaintenance(ctx, id, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	before, err := r.DB.ProfileSources(ctx, 1)
	if err != nil || len(before) != 1 {
		t.Fatal(before, err)
	}
	job, err := r.EnqueueProfiles(ctx, 0, model.AVBase, "pending", "")
	if err != nil {
		t.Fatal(err)
	}
	r.Wait()
	run, err := r.DB.Run(ctx, job)
	if err != nil || run.Status != "completed" || run.Trigger != "recheck" || run.Page != 2 || run.Updated != 1 || run.PendingProfiles != 1 {
		t.Fatal(run, err)
	}
	d, err := r.DB.Actor(ctx, 1)
	if err != nil || d.Info.Agency != "保留" || d.Info.Hobbies != "游泳" || len(d.ProfileSources) != 1 ||
		d.ProfileSources[0].Status != "bound" || !d.ProfileSources[0].Fetched.Equal(before[0].Fetched) {
		t.Fatal(d, err)
	}
	var n int
	if err = r.DB.QueryRowContext(ctx, "SELECT count(*) FROM actor_maintenance_attempts").Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}
