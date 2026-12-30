package store

import (
	"testing"

	"github.com/nekoimi/get-magnet/internal/model"
)

func TestMagnetRefresh(t *testing.T) {
	ctx := t.Context()
	s := Store{DB: isolatedDB(t)}
	if e := s.Init(model.Task{Name: "JavDB · 中文字幕", Source: "javdb", URL: "https://javdb.com/censored?vft=2&vst=2", Pages: 3, Cron: "0 3 * * *"}); e != nil {
		t.Fatal(e)
	}
	task, e := s.Task(ctx, 1)
	if e != nil || task.CategoryMode != "auto" || task.URL != "https://javdb.com/censored?vft=1&vst=2" || !task.Enabled {
		t.Fatal(task, e)
	}
	const a = "magnet:?xt=urn:btih:1111111111111111111111111111111111111111"
	const b = "magnet:?xt=urn:btih:2222222222222222222222222222222222222222"
	it := model.Item{Origin: "JavDB", SourceKey: "javdb", URL: "https://javdb.com/v/test", Path: "/v/test", Number: "AB-12", Title: "sample", Links: []string{a, b}, CategoryID: 1}
	if _, e := s.Ingest(ctx, it, 0); e != nil {
		t.Fatal(e)
	}
	read := func() model.Item {
		var out model.Item
		n, e := s.Items(ctx, Filter{}, 10, 0, func(i model.Item) error { out = i; return nil })
		if n != 1 || e != nil {
			t.Fatal(n, e)
		}
		return out
	}
	initial := read()
	if initial.CategoryName != "中文字幕" || initial.LastChecked != nil {
		t.Fatal(initial)
	}
	id, e := s.EnqueueMagnets(ctx, "javdb", "JavDB", "missing", nil)
	if e != nil {
		t.Fatal(e)
	}
	targets, e := s.MagnetTargets(ctx, id)
	if e != nil || len(targets) != 1 || targets[0].Number != it.Number {
		t.Fatal(targets, e)
	}
	it.RefreshSourceID = targets[0].ID
	it.CategoryMode = "auto"
	it.CategoryID = 0
	it.MagnetsChecked = true
	it.Censored = true
	it.LinkDetails = map[string]model.LinkInfo{model.LinkHash(a): {HD: true}, model.LinkHash(b): {Subtitle: true}}
	ingest := func() SaveResult {
		res, e := s.Ingest(ctx, it, 0)
		if e != nil || res.Added || res.Links != 0 {
			t.Fatal(res, e)
		}
		return res
	}
	if !ingest().Updated || read().CategoryName != "有码磁力" {
		t.Fatal(read())
	}
	skip := func(hint bool) bool {
		v, e := s.SkipMagnetCheck(ctx, it.Origin, it.Path, hint, true, false)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	if !skip(false) || skip(true) {
		t.Fatal("unexpected ordinary refresh interval")
	}
	it.LinkDetails[model.LinkHash(a)] = model.LinkInfo{Subtitle: true}
	if ingest().Updated || read().LinkInfo[0].Subtitle {
		t.Fatal("combined separate observations")
	}
	it.LinkDetails[model.LinkHash(b)] = model.LinkInfo{HD: true, Subtitle: true, Name: "strong"}
	if !ingest().Upgraded || !skip(true) {
		t.Fatal("upgrade failed")
	}
	after := read()
	if after.CategoryName != "中文字幕" || after.Links[0] != b || after.LinkInfo[0].Name != "strong" || after.LastChecked == nil || after.ID != initial.ID || !after.Created.Equal(initial.Created) {
		t.Fatal(after)
	}
	if ingest().Updated {
		t.Fatal("not idempotent")
	}
	ids := []int64{initial.ID}
	if _, e = s.MoveItems(ctx, ids, 3); e != nil {
		t.Fatal(e)
	}
	it.LinkDetails[model.LinkHash(b)] = model.LinkInfo{}
	ingest()
	if !read().CategoryLocked || read().CategoryName != "未分类" || read().Links[0] != b {
		t.Fatal(read())
	}
	if _, e = s.UnlockCategory(ctx, ids); e != nil || read().CategoryLocked || read().CategoryName != "中文字幕" {
		t.Fatal(read(), e)
	}
	// A refreshed link can identify LTX even outside the dedicated list.
	if _, e = s.MoveItems(ctx, ids, 3); e != nil {
		t.Fatal(e)
	}
	it.LinkDetails[model.LinkHash(a)] = model.LinkInfo{LTX: true, Name: "sample-LTX.mp4"}
	if !ingest().Updated || !read().CategoryLocked || read().CategoryName != "未分类" {
		t.Fatal(read())
	}
	if _, e = s.UnlockCategory(ctx, ids); e != nil || read().CategoryName != "LTX" {
		t.Fatal(read(), e)
	}
	it.LinkDetails[model.LinkHash(a)] = model.LinkInfo{HD: true, Subtitle: true}
	if ingest().Updated || read().Links[0] != a || !read().LinkInfo[0].LTX || read().LinkInfo[0].HD {
		t.Fatal("lost verified LTX observation", read())
	}
	if _, e = s.CancelQueued(ctx, id); e != nil {
		t.Fatal(e)
	}
	if e = s.MagnetFailed(ctx, it.Origin, it.Path); e != nil || skip(false) {
		t.Fatal(e)
	}
	if _, e = s.EnqueueMagnets(ctx, "javdb", "JavDB", "failed", nil); e != nil {
		t.Fatal(e)
	}
}
