package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

func (s Store) Maintenance(ctx context.Context) (model.Maintenance, error) {
	c := model.Maintenance{AVBase: true, OnDiscovery: true, Cron: "0 3 * * *", FavoriteDays: 7, RegularDays: 30, IncompleteDays: 14, MissingDays: 30, RetryDays: 1, Limit: 100}
	var b []byte
	if e := s.QueryRowContext(ctx, "SELECT settings FROM actor_maintenance_settings").Scan(&b); e != nil {
		return c, e
	}
	err := json.Unmarshal(b, &c)
	return c, err
}

func (s Store) SaveMaintenance(ctx context.Context, c model.Maintenance) error {
	b, e := json.Marshal(c)
	if e != nil {
		return e
	}
	_, e = s.ExecContext(ctx, "UPDATE actor_maintenance_settings SET settings=$1", string(b))
	return e
}

func (s Store) PauseMaintenance(ctx context.Context, id int64, paused bool) error {
	return s.QueryRowContext(ctx, "UPDATE actors SET maintenance_paused=$2 WHERE id=$1 AND merged_into IS NULL RETURNING id", id, paused).Scan(&id)
}

// One due-date calculation for the scheduler, execution-time check and actor page.
// A rejected identity stays excluded. A confirmed binding still refreshes even
// when another candidate from the same provider was previously rejected.
const maintenancePlan = `WITH candidates AS (
 SELECT a.id,a.favorite,a.created_at,src.provider,
  a.biography,a.zh_locked,a.zh_original,a.biography_zh,
  src.provider='jawiki' AND 'avbase'=ANY($1::text[]) AND NOT EXISTS (
   SELECT FROM actor_maintenance_attempts av WHERE av.actor_id=a.id AND av.provider='avbase' AND av.outcome='skipped'
   AND NOT EXISTS (SELECT FROM actor_profile_sources saved WHERE saved.actor_id=a.id
    AND saved.provider='avbase' AND saved.status IN ('bound','pending'))
  ) AS wait_for_avbase,
  p.birthday IS NULL OR p.height_cm IS NULL OR a.biography='' AS incomplete,
  m.attempted_at,m.outcome,m.error,m.original,
  obs.bound,obs.pending,obs.rejected,
  greatest(obs.bound,m.attempted_at) AS last
 FROM actors a CROSS JOIN unnest($1::text[]) src(provider)
 LEFT JOIN actor_profiles p ON p.actor_id=a.id
 LEFT JOIN actor_maintenance_attempts m ON m.actor_id=a.id AND m.provider=src.provider
 LEFT JOIN LATERAL (
  SELECT max(fetched_at) FILTER(WHERE status='bound') AS bound,
   bool_or(status='pending') AS pending,bool_or(status='rejected') AS rejected
  FROM actor_profile_sources WHERE actor_id=a.id AND provider=src.provider
 ) obs ON true
 WHERE a.merged_into IS NULL AND ($2::bigint=0 OR a.id=$2)
 AND ($3::bigint=0 OR (
  a.created_at>=(SELECT started_at FROM collection_runs WHERE id=$3)
  AND EXISTS (SELECT FROM item_actors ia JOIN item_sources src ON src.item_id=ia.item_id
   WHERE ia.actor_id=a.id AND src.run_id=$3)))
 AND ($2<>0 OR (NOT a.maintenance_paused AND (NOT $4 OR a.favorite)))
), plan AS (
 SELECT id,favorite,provider,last,
 CASE WHEN pending THEN 'pending' WHEN bound IS NULL AND rejected THEN 'rejected'
 WHEN bound IS NOT NULL AND (bound>=attempted_at OR outcome IS DISTINCT FROM 'failed') THEN 'bound'
 ELSE coalesce(outcome,'') END AS outcome,
 coalesce(error,'') AS error,
 CASE
 WHEN provider='translation' THEN CASE
  WHEN zh_locked OR btrim(biography)='' OR (biography_zh<>'' AND zh_original=sha256(convert_to(biography,'UTF8'))) THEN NULL
  WHEN outcome='failed' AND original=sha256(convert_to(biography,'UTF8')) THEN attempted_at+make_interval(days=>$5)
  ELSE created_at END
 WHEN wait_for_avbase OR pending OR (bound IS NULL AND rejected) THEN NULL
 WHEN last IS NULL THEN created_at
 ELSE last+make_interval(days=>CASE
  WHEN outcome='failed' AND attempted_at=last THEN $5
  WHEN bound IS NULL THEN $6
  WHEN favorite THEN $7
  WHEN incomplete THEN $8 ELSE $9 END::int)
 END AS due
 FROM candidates
) `

func planArgs(c model.Maintenance, id int64, discoveryRun int64) []any {
	var providers []string
	if c.AVBase {
		providers = append(providers, model.AVBase)
	}
	if c.AVBase || c.Wiki {
		providers = append(providers, model.Wikipedia)
	}
	if c.Translate {
		providers = append(providers, "translation")
	}
	return []any{pq.Array(providers), id, discoveryRun, c.FavoritesOnly, c.RetryDays, c.MissingDays, c.FavoriteDays, c.IncompleteDays, c.RegularDays}
}

func (s Store) EnqueueMaintenance(ctx context.Context, c model.Maintenance, trigger string, discoveryRun int64) (int64, error) {
	label := "演员档案 · 到期维护"
	if discoveryRun != 0 {
		label = "演员档案 · 新发现"
	}
	var run int64
	e := s.QueryRowContext(ctx, maintenancePlan+`, targets AS (
 SELECT id,favorite,min(due) AS due FROM plan WHERE due<=now()
 GROUP BY id,favorite ORDER BY favorite DESC,min(due),id LIMIT $10
 )
 INSERT INTO collection_runs(kind,source,task_name,entry,max_pages,trigger_type,status,profile_targets)
 SELECT 'profile_maintenance','演员档案',$11,'',count(*),$12,'queued',array_agg(id ORDER BY favorite DESC,due,id)
 FROM targets HAVING count(*)>0 ON CONFLICT DO NOTHING RETURNING id`, append(planArgs(c, 0, discoveryRun), c.Limit, label, trigger)...).Scan(&run)
	if e == sql.ErrNoRows {
		return 0, nil
	}
	return run, e
}

func (s Store) MaintenanceStatus(ctx context.Context, id int64, c model.Maintenance) (model.MaintenanceStatus, error) {
	v := model.MaintenanceStatus{Enabled: c.Enabled, Attempts: []model.Attempt{}}
	if e := s.QueryRowContext(ctx, "SELECT maintenance_paused,NOT maintenance_paused AND (favorite OR NOT $2) FROM actors WHERE id=$1 AND merged_into IS NULL", id, c.FavoritesOnly).Scan(&v.Paused, &v.Eligible); e != nil {
		return v, e
	}
	// Keep the last manual translation result visible without scheduling it.
	autoTranslate := c.Translate
	c.Translate = true
	rows, e := s.QueryContext(ctx, maintenancePlan+`SELECT provider,last,outcome,error,coalesce(due<=now(),false),
 CASE WHEN provider<>'translation' OR $10 THEN due END
 FROM plan WHERE provider<>'translation' OR $10 OR last IS NOT NULL ORDER BY provider`, append(planArgs(c, id, 0), autoTranslate)...)
	if e != nil {
		return v, e
	}
	defer rows.Close()
	for rows.Next() {
		var a model.Attempt
		if e = rows.Scan(&a.Provider, &a.Last, &a.Outcome, &a.Error, &a.Due, &a.Next); e != nil {
			return v, e
		}
		v.Attempts = append(v.Attempts, a)
	}
	return v, rows.Err()
}

func (s Store) RecordAttempt(ctx context.Context, id int64, provider, outcome string, err error) error {
	message := ""
	if err != nil {
		outcome = "failed"
		message = err.Error()
	}
	_, e := s.ExecContext(ctx, `INSERT INTO actor_maintenance_attempts(actor_id,provider,outcome,error)
 SELECT id,$2,$3,$4 FROM actors WHERE id=$1 AND merged_into IS NULL
 ON CONFLICT(actor_id,provider) DO UPDATE SET attempted_at=now(),outcome=excluded.outcome,error=excluded.error`, id, provider, outcome, message)
	return e
}

var ErrNoTranslation = errors.New("没有可翻译的原文、中文简介已锁定或译文已是最新")

const needsTranslation = `merged_into IS NULL AND NOT zh_locked AND btrim(biography)<>'' AND
 (biography_zh='' OR zh_original IS DISTINCT FROM sha256(convert_to(biography,'UTF8')))`

func (s Store) EnqueueTranslation(ctx context.Context, id int64, trigger string) (int64, error) {
	var run int64
	e := s.QueryRowContext(ctx, `INSERT INTO collection_runs(kind,source,task_name,entry,max_pages,trigger_type,status,profile_targets)
 SELECT 'profile_translation','翻译服务','中文简介 · '||name,'',1,$2,'queued',ARRAY[id] FROM actors WHERE id=$1 AND `+needsTranslation+`
 ON CONFLICT DO NOTHING RETURNING id`, id, trigger).Scan(&run)
	if e == sql.ErrNoRows {
		return 0, errors.New("请检查原文、译文锁或是否已有翻译任务")
	}
	return run, e
}

func (s Store) TranslationSource(ctx context.Context, id int64) (string, error) {
	var src string
	e := s.QueryRowContext(ctx, "SELECT biography FROM actors WHERE id=$1 AND "+needsTranslation, id).Scan(&src)
	if e == sql.ErrNoRows {
		return "", ErrNoTranslation
	}
	return src, e
}

// Do not hold a transaction across the provider call. Discard stale responses,
// including failures, when a person was merged or the operator edited the text.
func (s Store) FinishTranslation(ctx context.Context, id int64, src, text, modelName string, callErr error) error {
	message := ""
	if callErr != nil {
		message = callErr.Error()
	}
	var saved int64
	e := s.QueryRowContext(ctx, `WITH changed AS (
 UPDATE actors SET biography_zh=CASE WHEN $5='' THEN $3 ELSE biography_zh END,
 zh_model=CASE WHEN $5='' THEN $4 ELSE zh_model END,
 zh_original=CASE WHEN $5='' THEN sha256(convert_to($2,'UTF8')) ELSE zh_original END,
 zh_updated_at=CASE WHEN $5='' THEN now() ELSE zh_updated_at END
 WHERE id=$1 AND biography=$2 AND `+needsTranslation+` RETURNING id)
 INSERT INTO actor_maintenance_attempts(actor_id,provider,outcome,error,original)
 SELECT id,'translation',CASE WHEN $5='' THEN 'translated' ELSE 'failed' END,$5,sha256(convert_to($2,'UTF8')) FROM changed
 ON CONFLICT(actor_id,provider) DO UPDATE SET attempted_at=now(),outcome=excluded.outcome,error=excluded.error,original=excluded.original RETURNING actor_id`, id, src, text, modelName, message).Scan(&saved)
	if e == sql.ErrNoRows {
		return ErrNoTranslation
	}
	if e != nil {
		return e
	}
	return callErr
}
