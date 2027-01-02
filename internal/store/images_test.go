package store

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/nekoimi/get-magnet/internal/media"
	"github.com/nekoimi/get-magnet/internal/model"
)

func TestRetryImageRun(t *testing.T) {
	ctx := t.Context()
	s := Store{isolatedDB(t)}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Init(model.Task{Name: "test", Source: "javdb", URL: "https://javdb.com/censored", Pages: 1}))
	_, err := s.Exec(`INSERT INTO actors(name) SELECT '演员'||i FROM generate_series(1,110) i;
 INSERT INTO actor_profile_sources(actor_id,provider,external_id,status,observation)
 SELECT id,'avbase',id,'bound','{}' FROM actors`)
	must(err)
	id, err := s.EnqueueImages(ctx, AvatarJob, ImageRequest{Scope: "all"}, 0)
	must(err)
	run, err := s.Claim(ctx)
	must(err)
	req := ImageRequest{Scope: "failed_run", RunID: id}
	if _, err := s.EnqueueImages(ctx, AvatarJob, req, 0); err == nil {
		t.Fatal("accepted running batch")
	}
	// Persist more failures than fit in the error log or manual selection.
	// The last one ends the run early, leaving target 110 unprocessed.
	for i := 1; i <= 109; i++ {
		run.Page = i
		switch i {
		case 2:
			run.Updated++
		case 4:
			run.Skipped++
		default:
			run.Failed++
		}
		if i == 109 {
			run.Status = "failed"
		}
		must(s.Progress(ctx, run))
	}
	if _, err := s.EnqueueImages(ctx, CoverJob, req, 0); err == nil {
		t.Fatal("accepted different job kind")
	}
	_, err = s.Exec(`UPDATE actors SET maintenance_paused=true WHERE id=5;
 INSERT INTO media_assets(sha256,width,height,size_bytes) VALUES(repeat('a',64),80,80,500);
 UPDATE actors SET pinned_image=1 WHERE id=6;
 INSERT INTO actor_avatars(actor_id,provider,external_id,asset_id,succeeded_at,outcome) VALUES(7,'avbase','7',1,now(),'ok')`)
	must(err)
	_, err = s.EnqueueImages(ctx, AvatarJob, ImageRequest{Scope: "selected", IDs: []int64{8}}, 0)
	must(err)
	retry, err := s.EnqueueImages(ctx, AvatarJob, req, 0)
	must(err)
	ids, refresh, err := s.ImageTargets(ctx, retry)
	must(err)
	want := []int64{1, 3}
	for i := int64(9); i <= 109; i++ {
		want = append(want, i)
	}
	if !refresh || !slices.Equal(ids, want) {
		t.Fatal(ids, refresh)
	}
	if n, err := s.EnqueueImages(ctx, AvatarJob, req, 0); err != nil || n != 0 {
		t.Fatal("duplicate retry", n, err)
	}
	// A pre-upgrade batch has only log IDs and timestamped provider results.
	_, err = s.Exec(`UPDATE collection_runs SET status='stopped' WHERE status='queued';
 INSERT INTO actor_avatars(actor_id,provider,external_id,outcome,checked_at) VALUES
 (3,'avbase','3','missing',now()-interval '90 minutes'),
 (4,'avbase','4','missing',now()-interval '3 days')`)
	must(err)
	must(s.QueryRow(`INSERT INTO collection_runs(kind,source,entry,trigger_type,status,started_at,finished_at,page,failed,image_targets,errors)
 VALUES('avatar_backfill','avatars','','change','partial',now()-interval '2 hours',now()-interval '1 hour',4,2,
 ARRAY[1,2,3,4,5],ARRAY['#1 · AVBase · 来源暂无可用图片']) RETURNING id`).Scan(&req.RunID))
	retry, err = s.EnqueueImages(ctx, AvatarJob, req, 0)
	must(err)
	ids, _, err = s.ImageTargets(ctx, retry)
	must(err)
	if !slices.Equal(ids, []int64{1, 3}) {
		t.Fatal(ids)
	}
}

func TestAvatarIdentity(t *testing.T) {
	ctx := t.Context()
	s := Store{isolatedDB(t)}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(s.Init(model.Task{Name: "sample", Source: "javdb", URL: "https://javdb.com/censored", Pages: 1}))
	_, err := s.Exec(`INSERT INTO actors(name)VALUES('甲'),('乙');
 INSERT INTO actor_sources(actor_id,name,source,external_id,url) VALUES(1,'甲','javdb','abc','https://javdb.com/actors/abc');
 INSERT INTO actor_profile_sources(actor_id,provider,external_id,status,observation) VALUES(1,'avbase',23,'pending','{"url":"https://www.avbase.net/talents/a"}')`)
	must(err)
	refs, err := s.ImageSources(ctx, 1, true, false)
	must(err)
	if len(refs) != 0 {
		t.Fatal(refs)
	}
	_, n, err := s.Actors(ctx, ActorFilter{Avatar: "missing", Limit: 10})
	must(err)
	if n != 2 {
		t.Fatal(n)
	}
	first := media.Asset{Hash: strings.Repeat("a", 64), Width: 80, Height: 80, Size: 500}
	// Simulate a locally stored image from before JavDB avatar collection was retired.
	old := ImageSource{Owner: 1, Provider: "javdb", External: "abc"}
	must(s.RecordImage(ctx, old, first, "test", nil))
	must(s.RecordImage(ctx, old, media.Asset{}, "", errors.New("offline")))
	_, n, err = s.Actors(ctx, ActorFilter{Avatar: "failed", Limit: 10})
	must(err)
	if n != 0 {
		t.Fatal("obsolete avatar failure", n)
	}
	_, err = s.Exec("UPDATE actor_profile_sources SET status='bound'")
	must(err)
	refs, err = s.ImageSources(ctx, 1, true, true)
	must(err)
	if len(refs) != 1 || refs[0].Provider != "avbase" {
		t.Fatal(refs)
	}
	second := first
	second.Hash = strings.Repeat("b", 64)
	must(s.RecordImages(ctx, []ImageObservation{
		{Source: refs[0], Asset: second, URL: "test"},
		{Source: old, Failure: errors.New("offline")},
	}))
	reason, next, e := s.ImageRetry(ctx, 1, true)
	must(e)
	if reason != "ok" || next != nil {
		t.Fatal(reason, next)
	}
	_, n, err = s.Actors(ctx, ActorFilter{Avatar: "failed", Limit: 10})
	must(err)
	if n != 0 {
		t.Fatal("successful candidate should suppress target retry")
	}
	check := func(id int64, want string) {
		t.Helper()
		h, e := s.ImageHash(ctx, id, true)
		if want == "" && e == sql.ErrNoRows {
			return
		}
		if h != want || e != nil {
			t.Fatal(h, e)
		}
	}
	check(1, second.Hash)
	nOnly, err := s.EnqueueImages(ctx, AvatarJob, ImageRequest{Scope: "all"}, 0)
	must(err)
	jobOnly, err := s.Run(ctx, nOnly)
	must(err)
	if jobOnly.Source != AvatarSource || jobOnly.Pages != 1 {
		t.Fatal(jobOnly)
	}
	must(s.MergeActors(ctx, 1, 2))
	check(1, "")
	check(2, second.Hash)
	must(s.UndoMerge(ctx, 1))
	check(1, second.Hash)
	check(2, "")
	_, err = s.Exec("UPDATE actor_profile_sources SET status='rejected'")
	must(err)
	check(1, first.Hash)
	job, e := s.EnqueueImages(ctx, AvatarJob, ImageRequest{Scope: "current", Actors: ActorFilter{Query: "甲"}}, 0)
	if e != nil || job != 0 {
		t.Fatal(job, e)
	}

	state, e := s.ImageSelection(ctx, 1, true)
	must(e)
	if len(state.Candidates) != 1 || state.Candidates[0].Provider != "javdb" {
		t.Fatal("rejected binding offered for selection", state)
	}
	must(s.ChangeImage(ctx, 1, true, state.Revision, "pin", media.Asset{}))
	// Simulate an old queue job finishing after a manual edit.
	must(s.RecordImage(ctx, old, second, "new", nil))
	check(1, first.Hash)
	state, e = s.ImageSelection(ctx, 1, true)
	must(e)
	if state.PinnedAt == nil || state.Current.URL != "test" || state.Automatic.URL != "new" {
		t.Fatal(state)
	}
	must(s.Exclude(ctx, 1, 2, false))
	must(s.MergeActors(ctx, 1, 2))
	check(1, "")
	check(2, second.Hash)
	if err := s.ChangeImage(ctx, 1, true, state.Revision, "auto", media.Asset{}); err != sql.ErrNoRows {
		t.Fatal(err)
	}
	files, e := s.ImageReferences(ctx)
	must(e)
	if !files[media.FileKey{Hash: first.Hash, Avatar: true}] || !files[media.FileKey{Hash: second.Hash, Avatar: true}] {
		t.Fatal("merged actor lost pinned image or candidate", files)
	}
	must(s.UndoMerge(ctx, 2))
	check(1, first.Hash)
	must(s.ChangeImage(ctx, 1, true, state.Revision, "auto", media.Asset{}))
	check(1, second.Hash)
	// No source is needed for uploads. The automatic fallback can be empty.
	empty, e := s.ImageSelection(ctx, 2, true)
	must(e)
	must(s.ChangeImage(ctx, 2, true, empty.Revision, "upload", first))
	check(2, first.Hash)
	custom, e := s.ImageSelection(ctx, 2, true)
	must(e)
	if custom.Automatic.Version != 0 || custom.Current.Provider != "upload" {
		t.Fatal(custom)
	}
	must(s.ChangeImage(ctx, 2, true, custom.Revision, "auto", media.Asset{}))
	check(2, "")
}
