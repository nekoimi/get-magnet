package collect

import (
	"testing"

	"github.com/nekoimi/get-magnet/internal/model"
)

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
		if got, err := r.DB.ObserveProfiles(ctx, id, provider, 0, i == 1, []model.ProfileSource{v}); err != nil || got != "pending" {
			t.Fatal(got, err)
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
	c, err := r.DB.Maintenance(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c.AutoBindName = true
	if err = r.DB.SaveMaintenance(ctx, c); err != nil {
		t.Fatal(err)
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
