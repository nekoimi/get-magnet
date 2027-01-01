package store

import (
	"slices"
	"testing"
	"time"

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
		if got, err := s.ObserveProfiles(ctx, 1, model.AVBase, bound, false, found); err != nil || got != expect {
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
	if got, err := s.ObserveProfiles(ctx, 1, model.AVBase, 0, true, []model.ProfileSource{alt}); err != nil || got != "pending" {
		t.Fatal(got, err)
	}
	observe("pending", 0, v)
	observe("pending", 0, v, alt)
	if e = s.DecideProfile(ctx, 1, model.ProfileDecision{Provider: model.AVBase, ExternalID: 10, Action: "reject"}); e != nil {
		t.Fatal(e)
	}
	observe("bound", 0, v)
	d, e = s.Actor(ctx, 1)
	if e != nil || d.Info.Agency != "样本" || *d.Info.Height != height || d.Biography != "保留" || len(d.ProfileSources) != 1 || len(d.ProfileSources[0].Common) != 2 {
		t.Fatal(d, e)
	}
	if _, e = s.ObserveProfiles(ctx, 1, model.AVBase, 9, false, []model.ProfileSource{alt}); e == nil {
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
	if _, e = s.ObserveProfiles(ctx, other, model.AVBase, 0, true, []model.ProfileSource{v}); e != nil {
		t.Fatal(e)
	}
	if e = s.DecideProfile(ctx, other, model.ProfileDecision{Provider: model.AVBase, ExternalID: 9, Action: "bind"}); e != errBound {
		t.Fatal(e)
	}
	if e = s.DecideProfile(ctx, 1, model.ProfileDecision{Provider: model.AVBase, ExternalID: 9, Action: "unbind"}); e != nil {
		t.Fatal(e)
	}
	observe("skipped", 0, v)
	if got, err := s.ObserveProfiles(ctx, 1, model.AVBase, 0, true, []model.ProfileSource{v}); err != nil || got != "pending" {
		t.Fatal(got, err)
	}
	// A batch lookup must not bypass confirmation of a manually supplied URL.
	observe("pending", 0, v)
	if e = s.DecideProfile(ctx, 1, model.ProfileDecision{Provider: model.AVBase, ExternalID: 9, Action: "reject"}); e != nil {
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
	if e = s.DecideProfile(ctx, other, model.ProfileDecision{Provider: model.AVBase, ExternalID: 9, Action: "bind"}); e != nil {
		t.Fatal(e)
	}
	if e = s.Favorite(ctx, other, true); e != nil {
		t.Fatal(e)
	}
	run, e := s.EnqueueProfiles(ctx, 0, model.AVBase, "AVBase", "all", "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.EnqueueProfiles(ctx, 0, model.AVBase, "AVBase", "favorites", ""); e == nil {
		t.Fatal("duplicate job")
	}
	ids, e := s.ProfileTargets(ctx, run)
	if e != nil || len(ids) != 2 || ids[0] != other {
		t.Fatal(e, ids)
	}
}

func TestProfileProviders(t *testing.T) {
	ctx := t.Context()
	s := Store{DB: isolatedDB(t)}
	if e := s.Init(model.Task{Name: "test", Source: "one", URL: "https://one.test/list", Pages: 1}); e != nil {
		t.Fatal(e)
	}
	id, e := s.SaveActor(ctx, model.Actor{ActorSummary: model.ActorSummary{Name: "甲"}, Aliases: []string{}, Info: &model.ActorInfo{Locked: []string{"birthday"}}})
	if e != nil {
		t.Fatal(e)
	}
	load := func() model.ActorDetail {
		t.Helper()
		d, e := s.Actor(ctx, id)
		if e != nil {
			t.Fatal(e)
		}
		return d
	}
	height, other := 160.5, 162.0
	av := model.ProfileSource{Name: "甲", Biography: "来源介绍", ExternalID: 42, URL: "https://www.avbase.net/talents/a", Info: model.ActorInfo{Height: &height, Agency: "A"}}
	wiki := model.ProfileSource{Name: "甲", ExternalID: 42, URL: "https://ja.wikipedia.org/wiki/A", Info: model.ActorInfo{Height: &other, Agency: "B", Birthday: "1998-11-11", BloodType: "AB"}}
	watch := func(key string, expected int64, v model.ProfileSource, status string) {
		t.Helper()
		if got, e := s.ObserveProfiles(ctx, id, key, expected, false, []model.ProfileSource{v}); e != nil || got != status {
			t.Fatal(got, e)
		}
	}
	decide := func(key, action string) {
		t.Helper()
		if e := s.DecideProfile(ctx, id, model.ProfileDecision{Provider: key, ExternalID: 42, Action: action}); e != nil {
			t.Fatal(e)
		}
	}
	watch(model.AVBase, 0, av, "pending")
	watch(model.Wikipedia, 0, wiki, "pending")
	if e = s.DecideProfile(ctx, id, model.ProfileDecision{Provider: model.AVBase, ExternalID: 42, Action: "bind", Fetched: time.Unix(1, 0)}); e == nil {
		t.Fatal("stale candidate accepted")
	}
	decide(model.AVBase, "bind")
	if d := load(); len(d.ProfileSources) != 2 || d.Info.BloodType != "" {
		t.Fatal(d)
	}
	decide(model.Wikipedia, "bind")
	d := load()
	if len(d.ProfileSources) != 2 || *d.Info.Height != height || d.Info.Agency != "A" || d.Info.Birthday != "" || d.Info.BloodType != "AB" || d.ProfileOrigins["height_cm"] != model.AVBase || d.ProfileOrigins["blood_type"] != model.Wikipedia {
		t.Fatal(d)
	}
	for _, key := range []string{model.AVBase, model.Wikipedia} {
		_, bound, path, e := s.ProfileTarget(ctx, id, key)
		if e != nil || bound != 42 || (key == model.Wikipedia) != (path == wiki.URL) {
			t.Fatal(bound, path, e)
		}
	}
	stamp := d.ProfileSources[1].Fetched
	adopt := func(key string, at time.Time) error {
		return s.DecideProfile(ctx, id, model.ProfileDecision{Provider: model.Wikipedia, ExternalID: 42, Action: "adopt", Field: key, Fetched: at})
	}
	if adopt("height_cm", stamp.Add(time.Second)) == nil || adopt("birthday", stamp) == nil || adopt("unknown", stamp) == nil {
		t.Fatal("invalid adoption")
	}
	if e := adopt("height_cm", stamp); e != nil {
		t.Fatal(e)
	}
	watch(model.AVBase, 42, av, "bound")
	d = load()
	if !slices.Contains(d.Info.Locked, "height_cm") || *d.Info.Height != other || d.ProfileOrigins["height_cm"] != model.Wikipedia || d.Info.Agency != "A" {
		t.Fatal(d)
	}
	d.Info.BloodType = "O"
	if _, e = s.SaveActor(ctx, d.Actor); e != nil {
		t.Fatal(e)
	}
	d = load()
	if d.ProfileOrigins["blood_type"] != "" || d.ProfileOrigins["height_cm"] != model.Wikipedia || d.ProfileOrigins["agency"] != model.AVBase {
		t.Fatal(d.ProfileOrigins)
	}
	decide(model.Wikipedia, "unbind")
	watch(model.Wikipedia, 0, wiki, "skipped")
	watch(model.AVBase, 42, av, "bound")
	if adopt("agency", stamp) == nil {
		t.Fatal("unbound")
	}
	if _, e = s.EnqueueProfiles(ctx, 0, model.AVBase, "AVBase", "missing", ""); e == nil {
		t.Fatal("already bound")
	}
	if _, e = s.EnqueueProfiles(ctx, 0, model.Wikipedia, "日文维基百科", "missing", ""); e != nil {
		t.Fatal(e)
	}
	otherActor, e := s.SaveActor(ctx, model.Actor{ActorSummary: model.ActorSummary{Name: "另一档案"}, Aliases: []string{}, Biography: "其他介绍"})
	if e != nil {
		t.Fatal(e)
	}
	if e = s.ConfirmMerge(ctx, otherActor, id, false); e != nil {
		t.Fatal(e)
	}
	if load().ProfileOrigins["biography"] != "" {
		t.Fatal("combined biography attributed to one source")
	}
	if e = s.UndoMerge(ctx, 1); e != nil {
		t.Fatal(e)
	}
	if load().ProfileOrigins["biography"] != model.AVBase {
		t.Fatal("lost biography source on undo")
	}
}

func TestProfileAutoBind(t *testing.T) {
	ctx := t.Context()
	s := Store{DB: isolatedDB(t)}
	if e := s.Init(model.Task{Name: "test", Source: "one", URL: "https://one.test/list", Pages: 1}); e != nil {
		t.Fatal(e)
	}
	const birthday = "1995-02-01"
	add := func(name string, aliases ...string) int64 {
		t.Helper()
		id, err := s.SaveActor(ctx, model.Actor{ActorSummary: model.ActorSummary{Name: name}, Aliases: append([]string{}, aliases...), Info: &model.ActorInfo{Birthday: birthday}})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	watch := func(id int64, provider, want string, manual bool, found ...model.ProfileSource) {
		t.Helper()
		if got, err := s.ObserveProfiles(ctx, id, provider, 0, manual, found); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	recheck := func(id int64, want string) {
		t.Helper()
		if got, err := s.RecheckProfile(ctx, id, model.AVBase); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	id := add("甲", "甲旧名")
	v := model.ProfileSource{ExternalID: 1, Name: "甲旧名", Info: model.ActorInfo{Birthday: birthday}}
	watch(id, model.AVBase, "bound", false, v)
	watch(id, model.Wikipedia, "bound", false, v)
	recheck(id, "skipped")

	c, err := s.Maintenance(ctx)
	if err != nil || c.AutoBindName {
		t.Fatal(c, err)
	}
	c.AutoBindName = true
	if err = s.SaveMaintenance(ctx, c); err != nil {
		t.Fatal(err)
	}
	id = add("乙", "乙别名")
	v = model.ProfileSource{ExternalID: 2, Name: "乙"}
	watch(id, model.Wikipedia, "pending", false, v)
	v.Info.Birthday = "1995-02-02"
	watch(id, model.AVBase, "pending", false, v)
	recheck(id, "pending")
	v.Info.Birthday = ""
	v.Name = "乙别名"
	watch(id, model.AVBase, "pending", false, v)
	v.Name = "乙"
	v.Aliases = []string{"甲"}
	watch(id, model.AVBase, "pending", false, v)
	v.Aliases = nil
	watch(id, model.AVBase, "pending", true, v)
	recheck(id, "pending")
	if err = s.DecideProfile(ctx, id, model.ProfileDecision{Provider: model.AVBase, ExternalID: 2, Action: "reject"}); err != nil {
		t.Fatal(err)
	}
	recheck(id, "skipped")
	watch(id, model.AVBase, "skipped", false, v)
	v.ExternalID = 1 // Already bound to 甲.
	watch(id, model.AVBase, "pending", false, v)
	recheck(id, "pending")

	id = add("丙")
	v = model.ProfileSource{ExternalID: 3, Name: "丙"}
	watch(id, model.AVBase, "pending", false, v, model.ProfileSource{ExternalID: 4, Name: "丙"})
	recheck(id, "pending")
	if err = s.DecideProfile(ctx, id, model.ProfileDecision{Provider: model.AVBase, ExternalID: 4, Action: "reject"}); err != nil {
		t.Fatal(err)
	}
	recheck(id, "bound")
	watch(add("Ｄ"), model.AVBase, "bound", false, model.ProfileSource{ExternalID: 5, Name: "d"})
}

func TestProfileSingleWork(t *testing.T) {
	ctx := t.Context()
	s := Store{DB: isolatedDB(t)}
	if e := s.Init(model.Task{Name: "test", Source: "one", URL: "https://one.test/list", Pages: 1}); e != nil {
		t.Fatal(e)
	}
	it := model.Item{SourceKey: "one", Origin: "one", Number: "AA-01", URL: "https://one.test/AA-01", Title: "test",
		Links:     []string{"magnet:?xt=urn:btih:1111111111111111111111111111111111111111"},
		ActorRefs: []model.ActorRef{{ExternalID: "A", Name: "甲", URL: "https://one.test/actors/A"}}}
	if _, err := s.Ingest(ctx, it, 0); err != nil {
		t.Fatal(err)
	}
	found := []model.ProfileSource{{ExternalID: 3, Name: "甲", Solo: []string{"AA-01", "AA-02"}}}
	if got, err := s.ObserveProfiles(ctx, 1, model.AVBase, 0, false, found); err != nil || got != "pending" {
		t.Fatal(got, err)
	}
	it.Number, it.URL, it.CompleteCast = "AA-02", "https://one.test/AA-02", true
	if _, err := s.Ingest(ctx, it, 0); err != nil {
		t.Fatal(err)
	}
	if got, err := s.RecheckProfile(ctx, 1, model.AVBase); err != nil || got != "bound" {
		t.Fatal(got, err)
	}
	d, err := s.Actor(ctx, 1)
	if err != nil || len(d.ProfileSources) != 1 || !slices.Equal(d.ProfileSources[0].Common, []string{"AA-02"}) {
		t.Fatal(d, err)
	}
}

func TestLegacyProfileObservation(t *testing.T) {
	ctx := t.Context()
	s := Store{DB: isolatedDB(t)}
	seed := model.Task{Name: "test", Source: "one", URL: "https://one.test/list", Pages: 1}
	if _, e := s.Exec(`CREATE TABLE schema_migrations(version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now());
 INSERT INTO schema_migrations(version) VALUES('014_profile_origins.sql')`); e != nil {
		t.Fatal(e)
	}
	if e := s.Init(seed); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Exec(`INSERT INTO actors(name) VALUES ('旧档案');
 INSERT INTO actor_profile_sources(actor_id,provider,external_id,status,observation)
 VALUES(1,'avbase',12,'pending','{"external_id":12,"name":"旧候选","profile":{"agency":"旧事务所"}}');
 DELETE FROM schema_migrations WHERE version='014_profile_origins.sql'`); e != nil {
		t.Fatal(e)
	}
	if e := s.Init(seed); e != nil {
		t.Fatal(e)
	}
	a, e := s.Actor(ctx, 1)
	if e != nil || len(a.ProfileSources) != 1 || a.ProfileSources[0].Provider != model.AVBase || len(a.ProfileOrigins) != 0 {
		t.Fatal(a, e)
	}
	if e = s.DecideProfile(ctx, 1, model.ProfileDecision{Action: "bind", Provider: model.AVBase, ExternalID: 12}); e != nil {
		t.Fatal(e)
	}
	a, e = s.Actor(ctx, 1)
	if e != nil || a.Info.Agency != "旧事务所" || a.ProfileOrigins["agency"] != model.AVBase {
		t.Fatal(a, e)
	}
}
