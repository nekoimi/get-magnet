package store

import (
	"slices"
	"testing"

	"github.com/nekoimi/get-magnet/internal/model"
)

func TestActorProfileUpgrade(t *testing.T) {
	s := Store{DB: isolatedDB(t)}
	seed := model.Task{Name: "sample", Source: "one", URL: "https://one.test/list", Pages: 1}
	if _, err := s.Exec(`CREATE TABLE schema_migrations(version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now());
 INSERT INTO schema_migrations(version) VALUES('012_actor_profiles.sql')`); err != nil {
		t.Fatal(err)
	}
	if err := s.Init(seed); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Exec(`INSERT INTO actors(name,biography) VALUES('甲','原简介'),('乙','');
 DELETE FROM schema_migrations WHERE version='012_actor_profiles.sql'`); err != nil {
		t.Fatal(err)
	}
	if err := s.Init(seed); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2} {
		d, err := s.Actor(t.Context(), id)
		if err != nil || d.Info == nil || d.Info.Height != nil {
			t.Fatal(d, err)
		}
		if id == 1 && (d.Biography != "原简介" || !slices.Equal(d.Info.Locked, []string{"biography"})) || id == 2 && len(d.Info.Locked) != 0 {
			t.Fatal(d)
		}
	}
}

func TestActorInfo(t *testing.T) {
	ctx := t.Context()
	s := Store{DB: isolatedDB(t)}
	if e := s.Init(model.Task{Name: "sample", Source: "one", URL: "https://one.test/list", Pages: 1}); e != nil {
		t.Fatal(e)
	}
	height := 162.5
	a := model.Actor{ActorSummary: model.ActorSummary{Name: "甲"}, Aliases: []string{}, Biography: "介绍", Info: &model.ActorInfo{
		Height: &height, Birthday: "2000-02-29", Agency: " agency ", Locked: []string{"height_cm", "biography", "height_cm"},
	}}
	id, e := s.SaveActor(ctx, a)
	if e != nil {
		t.Fatal(e)
	}
	check := func() {
		t.Helper()
		d, e := s.Actor(ctx, id)
		if e != nil || d.Info == nil || d.Info.Height == nil || *d.Info.Height != height || d.Info.Weight != nil || d.Info.Agency != "agency" ||
			d.Info.Birthday != "2000-02-29" || !slices.Equal(d.Info.Locked, []string{"biography", "height_cm"}) || d.Biography != "介绍" {
			t.Fatal(d.Info, d.Biography, e)
		}
	}
	check()
	a.ID = id
	a.Info = nil
	if _, e = s.SaveActor(ctx, a); e != nil {
		t.Fatal(e)
	}
	check()
	bad := -1.0
	for _, v := range []model.ActorInfo{{Birthday: "2025-02-29"}, {Debut: "2999-01-01"}, {Birthday: "2000-05-01", Debut: "2000-04-30"}, {Height: &bad}, {Locked: []string{"unknown"}}, {Activity: "other"}} {
		a.Info = &v
		if _, e = s.SaveActor(ctx, a); e == nil {
			t.Fatal("invalid profile accepted", v)
		}
	}
	check()
	other, e := s.SaveActor(ctx, model.Actor{ActorSummary: model.ActorSummary{Name: "乙"}, Aliases: []string{}, Biography: "其他介绍"})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.ConfirmMerge(ctx, other, id, false); e != nil {
		t.Fatal(e)
	}
	check()
	if e = s.UndoMerge(ctx, 1); e != nil {
		t.Fatal(e)
	}
	check()
	a.Info = &model.ActorInfo{}
	if _, e = s.SaveActor(ctx, a); e != nil {
		t.Fatal(e)
	}
	d, e := s.Actor(ctx, id)
	if e != nil || d.Info.Height != nil || d.Info.Birthday != "" || len(d.Info.Locked) > 0 {
		t.Fatal(d.Info, e)
	}
}
