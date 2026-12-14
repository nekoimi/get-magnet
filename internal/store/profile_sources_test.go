package store

import (
	"testing"

	"github.com/nekoimi/get-magnet/internal/model"
)

func TestProfileSources(t *testing.T) {
	ctx := t.Context()
	s := Store{DB: isolatedDB(t)}
	if e := s.Init(model.Task{Name: "test", Source: "one", URL: "https://one.test/list", Pages: 1}); e != nil {
		t.Fatal(e)
	}
	for _, n := range []string{"ABC-01", "ABC-02"} {
		_, e := s.Ingest(ctx, model.Item{SourceKey: "one", Origin: "one", Number: n, URL: "https://one.test/" + n, Title: "test", Links: []string{"magnet:?xt=urn:btih:1111111111111111111111111111111111111111"}, CompleteCast: true, ActorRefs: []model.ActorRef{{ExternalID: "A", Name: "甲", URL: "https://one.test/actors/A"}}}, 0)
		if e != nil {
			t.Fatal(e)
		}
	}
	a, e := s.Actor(ctx, 1)
	if e != nil {
		t.Fatal(e)
	}
	height, observed := 163.5, 165.0
	a.Info.Height = &height
	a.Info.Birthday = "1990-01-01"
	a.Info.Locked = []string{"height_cm", "biography", "birthday"}
	a.Aliases = []string{"原名"}
	a.Biography = "保留"
	if _, e = s.SaveActor(ctx, a.Actor); e != nil {
		t.Fatal(e)
	}
	v := model.ProfileSource{ExternalID: 9, URL: "https://www.avbase.net/talents/a", Name: "原名", Biography: "新简介", Info: model.ActorInfo{Height: &observed, Agency: "样本"}, Solo: []string{"ABC-01", "ABC-01"}}
	observe := func(expect string, bound int64, found ...model.ProfileSource) {
		t.Helper()
		if got, err := s.ObserveProfiles(ctx, 1, bound, false, found); err != nil || got != expect {
			t.Fatal(got, err)
		}
	}
	observe("pending", 0, v)
	d, e := s.Actor(ctx, 1)
	if e != nil || len(d.ProfileSources) != 1 || d.Info.Agency != "" || len(d.ProfileSources[0].Common) != 1 {
		t.Fatal(d, e)
	}
	v.Solo = append(v.Solo, "ABC-02")
	v.Info.Birthday = "1990-01-02"
	observe("pending", 0, v)
	d, e = s.Actor(ctx, 1)
	if e != nil || len(d.ProfileSources) != 1 || d.ProfileSources[0].Reason != "出生日期不一致" {
		t.Fatal(d, e)
	}
	v.Info.Birthday = ""
	alt := v
	alt.ExternalID = 10
	if got, err := s.ObserveProfiles(ctx, 1, 0, true, []model.ProfileSource{alt}); err != nil || got != "pending" {
		t.Fatal(got, err)
	}
	observe("pending", 0, v)
	observe("pending", 0, v, alt)
	if e = s.DecideProfile(ctx, 1, 10, "reject"); e != nil {
		t.Fatal(e)
	}
	observe("bound", 0, v)
	d, e = s.Actor(ctx, 1)
	if e != nil || d.Info.Agency != "样本" || *d.Info.Height != height || d.Biography != "保留" || len(d.ProfileSources) != 1 || len(d.ProfileSources[0].Common) != 2 {
		t.Fatal(d, e)
	}
	if _, e = s.ObserveProfiles(ctx, 1, 9, false, []model.ProfileSource{alt}); e == nil {
		t.Fatal("changed id")
	}
	v.Info.Agency = ""
	v.Info.Hobbies = "摄影"
	observe("bound", 9, v)
	d, e = s.Actor(ctx, 1)
	if e != nil || d.Info.Hobbies != "摄影" || d.Info.Agency != "样本" {
		t.Fatal(d, e)
	}
	other, e := s.SaveActor(ctx, model.Actor{ActorSummary: model.ActorSummary{Name: "乙"}, Aliases: []string{}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ObserveProfiles(ctx, other, 0, true, []model.ProfileSource{v}); e != nil {
		t.Fatal(e)
	}
	if e = s.DecideProfile(ctx, other, 9, "bind"); e != errBound {
		t.Fatal(e)
	}
	if e = s.DecideProfile(ctx, 1, 9, "unbind"); e != nil {
		t.Fatal(e)
	}
	observe("skipped", 0, v)
	if got, err := s.ObserveProfiles(ctx, 1, 0, true, []model.ProfileSource{v}); err != nil || got != "pending" {
		t.Fatal(got, err)
	}
	// A batch lookup must not bypass confirmation of a manually supplied URL.
	observe("pending", 0, v)
	if e = s.DecideProfile(ctx, 1, 9, "reject"); e != nil {
		t.Fatal(e)
	}
	ambiguous := v
	ambiguous.ExternalID = 11
	ambiguous.Aliases = []string{"乙"}
	observe("pending", 0, ambiguous)
	d, e = s.Actor(ctx, 1)
	if e != nil || len(d.ProfileSources) != 1 || d.ProfileSources[0].Reason != "本地存在同名档案" {
		t.Fatal(d, e)
	}
	if e = s.DecideProfile(ctx, other, 9, "bind"); e != nil {
		t.Fatal(e)
	}
	if e = s.Favorite(ctx, other, true); e != nil {
		t.Fatal(e)
	}
	run, e := s.EnqueueProfiles(ctx, 0, "all", "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.EnqueueProfiles(ctx, 0, "favorites", ""); e == nil {
		t.Fatal("duplicate job")
	}
	ids, e := s.ProfileTargets(ctx, run)
	if e != nil || len(ids) != 2 || ids[0] != other {
		t.Fatal(e, ids)
	}
}
