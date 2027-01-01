package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

func (s Store) ProfileSources(ctx context.Context, id int64) ([]model.ProfileSource, error) {
	rows, e := s.QueryContext(ctx, `SELECT (observation-'solo'-'avatar_url') || jsonb_build_object('provider',provider,'status',status,'fetched_at',fetched_at)
 FROM actor_profile_sources WHERE actor_id=$1 AND status<>'rejected' ORDER BY status DESC,provider,external_id`, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []model.ProfileSource{}
	for rows.Next() {
		var v model.ProfileSource
		var b []byte
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(b, &v); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s Store) ProfileTarget(ctx context.Context, id int64, provider string) (names []string, bound int64, path string, err error) {
	var name string
	err = s.QueryRowContext(ctx, `SELECT a.name,ARRAY(SELECT DISTINCT n.name FROM visible_names n
 WHERE n.actor_id=a.id AND n.name<>a.name ORDER BY n.name LIMIT 2),
 coalesce(p.external_id,0),coalesce(p.observation->>'url','')
 FROM actors a LEFT JOIN actor_profile_sources p ON p.actor_id=a.id AND p.provider=$2 AND p.status='bound'
 WHERE a.id=$1 AND a.merged_into IS NULL`, id, provider).Scan(&name, pq.Array(&names), &bound, &path)
	names = append([]string{name}, names...)
	return
}

// Compare confirmed single-cast observations on both sides, not the editable cast list.
func evidence(ctx context.Context, tx *sql.Tx, id int64, v *model.ProfileSource) (bool, error) {
	var matches, ambiguous, conflict, sameBirthday, primaryMatch bool
	var common []string
	err := tx.QueryRowContext(ctx, `WITH names AS (SELECT actor_key(x) k FROM unnest($2::text[]) x WHERE actor_key(x)<>'')
 SELECT EXISTS(SELECT FROM visible_names WHERE actor_id=$1 AND normalized_name IN(SELECT k FROM names)),
 EXISTS(SELECT FROM visible_names WHERE actor_id<>$1 AND normalized_name IN(SELECT k FROM names)),
 coalesce(p.birthday<>nullif($3,'')::date,false),coalesce(p.birthday=nullif($3,'')::date,false),
 actor_key(a.name)=actor_key($5) AND actor_key($5)<>'',
 ARRAY(SELECT DISTINCT i.normalized_number FROM observed_credits c JOIN items i ON i.id=c.item_id
 WHERE c.actor_id=$1 AND c.complete_cast AND i.normalized_number=ANY($4::text[]) ORDER BY i.normalized_number)
 FROM actors a LEFT JOIN actor_profiles p ON p.actor_id=a.id WHERE a.id=$1`,
		id, pq.Array(append([]string{v.Name}, v.Aliases...)), v.Info.Birthday, pq.Array(v.Solo), v.Name).
		Scan(&matches, &ambiguous, &conflict, &sameBirthday, &primaryMatch, pq.Array(&common))
	if err != nil {
		return false, err
	}
	v.Common = common
	switch {
	case !matches:
		v.Reason = "名称或别名不一致"
	case ambiguous:
		v.Reason = "本地存在同名档案"
	case primaryMatch:
		v.Reason = "主名一致，自动绑定"
		return true, nil
	case v.Manual:
		v.Reason = "手动指定页面与主名不同，请确认身份"
	case conflict:
		v.Reason = "出生日期不一致"
	case sameBirthday:
		v.Reason = "姓名或别名与完整出生日期一致"
		return true, nil
	case v.Provider != model.AVBase:
		v.Reason = "缺少可核对的完整出生日期"
	case len(common) >= 2:
		v.Reason = "别名匹配且至少两部单人作品一致"
		return true, nil
	default:
		v.Reason = "仅别名匹配，缺少生日佐证且共同单人作品不足两部"
	}
	return false, nil
}

func lockProfile(ctx context.Context, tx *sql.Tx, id int64, provider string) (int64, error) {
	var bound int64
	err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT external_id FROM actor_profile_sources WHERE actor_id=a.id AND provider=$2 AND status='bound'),0)
 FROM actors a WHERE id=$1 AND merged_into IS NULL FOR UPDATE`, id, provider).Scan(&bound)
	return bound, err
}

var errBound = errors.New("该来源身份已绑定其他演员，请先核对原档案")
var errChanged = errors.New("演员绑定已变化，请刷新后重试")

func applyProfile(ctx context.Context, tx *sql.Tx, id int64, v model.ProfileSource, identityOnly bool) error {
	var taken bool
	if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM actor_profile_sources WHERE provider=$3 AND external_id=$1 AND actor_id<>$2 AND status='bound')`, v.ExternalID, id, v.Provider).Scan(&taken); e != nil {
		return e
	}
	if taken {
		return errBound
	}
	if identityOnly {
		return nil
	}
	return writeProfile(ctx, tx, id, v, "")
}

func writeProfile(ctx context.Context, tx *sql.Tx, id int64, v model.ProfileSource, field string) error {
	var raw []byte
	var biography string
	if e := tx.QueryRowContext(ctx, `SELECT biography,coalesce((SELECT to_jsonb(p)-'actor_id' FROM actor_profiles p WHERE actor_id=$1),'{}') FROM actors WHERE id=$1`, id).Scan(&biography, &raw); e != nil {
		return e
	}
	var p model.ActorInfo
	if e := json.Unmarshal(raw, &p); e != nil {
		return e
	}
	origins := map[string]string{}
	// The secondary source only fills blanks. AVBase retains its original
	// refresh policy. Neither path can override a field lock.
	allowed := func(k string, empty bool) bool {
		if slices.Contains(p.Locked, k) {
			return false
		}
		if field != "" {
			return k == field
		}
		return empty || v.Provider == model.AVBase
	}
	text := func(k string, dst *string, val string) {
		if val != "" && allowed(k, *dst == "") {
			if *dst != val || field != "" {
				origins[k] = v.Provider
			}
			*dst = val
		}
	}
	size := func(k string, dst **float64, val *float64) {
		if val != nil && allowed(k, *dst == nil) {
			if *dst == nil || **dst != *val || field != "" {
				origins[k] = v.Provider
			}
			*dst = val
		}
	}
	src := v.Info
	text("kana", &p.Kana, src.Kana)
	text("birthday", &p.Birthday, src.Birthday)
	text("birthplace", &p.Birthplace, src.Birthplace)
	text("blood_type", &p.BloodType, src.BloodType)
	text("cup", &p.Cup, src.Cup)
	text("agency", &p.Agency, src.Agency)
	text("debut_date", &p.Debut, src.Debut)
	text("hobbies", &p.Hobbies, src.Hobbies)
	text("skills", &p.Skills, src.Skills)
	size("height_cm", &p.Height, src.Height)
	size("weight_kg", &p.Weight, src.Weight)
	size("bust_cm", &p.Bust, src.Bust)
	size("waist_cm", &p.Waist, src.Waist)
	size("hip_cm", &p.Hip, src.Hip)
	text("biography", &biography, v.Biography)
	if field != "" {
		if len(origins) == 0 {
			return errors.New("字段已锁定或来源无有效值，请刷新后核对")
		}
		p.Locked = append(p.Locked, field)
	}
	if len(origins) == 0 {
		return nil
	}
	if e := p.Normalize(time.Now().In(time.FixedZone("CST", 8*3600))); e != nil {
		return e
	}
	if e := saveActorInfo(ctx, tx, id, &p); e != nil {
		return e
	}
	encoded, e := json.Marshal(origins)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `UPDATE actors SET biography=$2,profile_origins=profile_origins || $3::jsonb,updated_at=now() WHERE id=$1`, id, biography, string(encoded))
	return e
}

type profileMatch struct {
	bound, multiple, identityOnly bool
}

func resolveProfile(ctx context.Context, tx *sql.Tx, id int64, v *model.ProfileSource, match profileMatch) (string, error) {
	strong, err := evidence(ctx, tx, id, v)
	if err != nil {
		return "", err
	}
	switch {
	case match.bound:
		v.Reason = "已绑定 ID 一致"
	case match.multiple:
		v.Reason = "多个候选，请核对身份"
		return "pending", nil
	case !strong:
		return "pending", nil
	}
	if err = applyProfile(ctx, tx, id, *v, match.identityOnly); errors.Is(err, errBound) {
		v.Reason = err.Error()
		return "pending", nil
	}
	if match.identityOnly {
		v.Reason += "，已绑定 AVBase，未写入百科资料"
	}
	return "bound", err
}

// Resolve after the network request under the same identity lock as edits and merges.
func (s Store) ObserveProfiles(ctx context.Context, id int64, provider string, expected int64, manual bool, found []model.ProfileSource) (string, error) {
	outcome := "skipped"
	err := s.identityTx(ctx, func(tx *sql.Tx) error {
		bound, e := lockProfile(ctx, tx, id, provider)
		if e != nil {
			return e
		}
		if bound != expected {
			return errChanged
		}
		var foundNames []string
		for _, v := range found {
			foundNames = append(foundNames, v.Name)
		}
		for _, v := range found {
			v.Provider = provider
			if bound != 0 && v.ExternalID != bound {
				continue
			}
			var rejected, manualPending, multiple bool
			e = tx.QueryRowContext(ctx, `SELECT
 count(*) FILTER (WHERE external_id=$2 AND status='rejected')>0,
 count(*) FILTER (WHERE external_id=$2 AND status='pending' AND observation->>'manual'='true')>0,
 CASE WHEN actor_key($4)=(SELECT actor_key(name) FROM actors WHERE id=$1) THEN
   (SELECT count(*) FROM unnest($5::text[]) n WHERE actor_key(n)=actor_key($4))>1 OR
   count(*) FILTER (WHERE external_id<>$2 AND status='pending' AND actor_key(observation->>'name')=actor_key($4))>0
 ELSE cardinality($5::text[])>1 OR count(*) FILTER (WHERE external_id<>$2 AND status='pending')>0 END
 FROM actor_profile_sources WHERE actor_id=$1 AND provider=$3`, id, v.ExternalID, provider, v.Name, pq.Array(foundNames)).Scan(&rejected, &manualPending, &multiple)
			if e != nil {
				return e
			}
			if rejected && !manual {
				continue
			}
			v.Manual = bound == 0 && (manual || manualPending)
			status, e := resolveProfile(ctx, tx, id, &v, profileMatch{bound: bound != 0, multiple: multiple})
			if e != nil {
				return e
			}
			b, e := json.Marshal(v)
			if e != nil {
				return e
			}
			_, e = tx.ExecContext(ctx, `INSERT INTO actor_profile_sources(actor_id,provider,external_id,status,observation)
 VALUES($1,$5,$2,$3,$4) ON CONFLICT(actor_id,provider,external_id) DO UPDATE SET
 status=excluded.status,observation=excluded.observation,fetched_at=now()`, id, v.ExternalID, status, string(b), provider)
			if e != nil {
				return e
			}
			outcome = status
			if status == "bound" {
				_, e = tx.ExecContext(ctx, "DELETE FROM actor_profile_sources WHERE actor_id=$1 AND provider=$2 AND status='pending'", id, provider)
				return e
			}
		}
		if bound != 0 {
			return errors.New("来源页面未返回已绑定的演员 ID，已保留原档案")
		}
		return nil
	})
	return outcome, err
}

// Recheck only the current pending observation. Keep its original fetch time and source data.
func (s Store) RecheckProfile(ctx context.Context, id int64, provider string) (string, error) {
	outcome := "skipped"
	err := s.identityTx(ctx, func(tx *sql.Tx) error {
		bound, e := lockProfile(ctx, tx, id, provider)
		if e == sql.ErrNoRows || bound != 0 {
			return nil
		}
		if e != nil {
			return e
		}
		var data []byte
		var external int64
		var match profileMatch
		// A previously fetched Wiki identity can be confirmed without importing
		// any of its fields when AVBase has already supplied the profile.
		e = tx.QueryRowContext(ctx, `SELECT external_id,observation,
 count(*) OVER()>1 AND count(*) FILTER (WHERE actor_key(observation->>'name')=actor_key(a.name)) OVER()<>1,
 p.provider='jawiki' AND EXISTS(SELECT FROM actor_profile_sources av WHERE av.actor_id=$1 AND av.provider='avbase' AND av.status='bound')
 FROM actor_profile_sources p JOIN actors a ON a.id=p.actor_id
 WHERE actor_id=$1 AND provider=$2 AND status='pending' AND NOT a.maintenance_paused
 ORDER BY actor_key(observation->>'name')=actor_key(a.name) DESC NULLS LAST LIMIT 1`, id, provider).Scan(&external, &data, &match.multiple, &match.identityOnly)
		if e == sql.ErrNoRows {
			return nil
		}
		if e != nil {
			return e
		}
		if match.multiple {
			outcome = "pending"
			return nil
		}
		var v model.ProfileSource
		if e = json.Unmarshal(data, &v); e != nil {
			return e
		}
		v.Provider, v.ExternalID = provider, external
		outcome, e = resolveProfile(ctx, tx, id, &v, match)
		if e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, `UPDATE actor_profile_sources SET status=$4,
 observation=observation || jsonb_build_object('reason',$5::text,'common',$6::text[])
 WHERE actor_id=$1 AND provider=$2 AND external_id=$3 AND status='pending'`, id, provider, external, outcome, v.Reason, pq.Array(v.Common))
		if e == nil && outcome == "bound" {
			_, e = tx.ExecContext(ctx, "DELETE FROM actor_profile_sources WHERE actor_id=$1 AND provider=$2 AND status='pending'", id, provider)
		}
		return e
	})
	return outcome, err
}

func (s Store) DecideProfile(ctx context.Context, id int64, decision model.ProfileDecision) error {
	provider, external, action := decision.Provider, decision.ExternalID, decision.Action
	if action == "adopt" && (decision.Field == "" || decision.Fetched.IsZero()) {
		return errors.New("请指定来源版本和字段")
	}
	return s.identityTx(ctx, func(tx *sql.Tx) error {
		bound, e := lockProfile(ctx, tx, id, provider)
		if e != nil {
			return e
		}
		var data []byte
		var status string
		var fetched time.Time
		if e = tx.QueryRowContext(ctx, `SELECT observation,status,fetched_at FROM actor_profile_sources WHERE actor_id=$1 AND provider=$3 AND external_id=$2 FOR UPDATE`, id, external, provider).Scan(&data, &status, &fetched); e != nil {
			return e
		}
		// Old AVBase clients did not send a timestamp. New decisions refer to the exact version reviewed.
		if !decision.Fetched.IsZero() && !fetched.Equal(decision.Fetched) {
			return errors.New("来源资料已更新，请刷新后重新核对")
		}
		switch action {
		case "bind", "adopt":
			if (action == "bind" && (status != "pending" || bound != 0)) || (action == "adopt" && (status != "bound" || bound != external)) {
				return errChanged
			}
			var v model.ProfileSource
			if e = json.Unmarshal(data, &v); e != nil {
				return e
			}
			v.Provider = provider
			if action == "adopt" {
				// Use the stored observation. Clients choose a key, never a replacement value.
				return writeProfile(ctx, tx, id, v, decision.Field)
			}
			if e = applyProfile(ctx, tx, id, v, false); e != nil {
				return e
			}
			_, e = tx.ExecContext(ctx, `UPDATE actor_profile_sources SET status=CASE WHEN external_id=$2 THEN 'bound' ELSE 'rejected' END,
 observation=CASE WHEN external_id=$2 THEN observation||'{"reason":"手动确认"}'::jsonb ELSE observation END
 WHERE actor_id=$1 AND provider=$3 AND status='pending'`, id, external, provider)
		case "reject", "unbind":
			if (action == "reject" && status != "pending") || (action == "unbind" && status != "bound") {
				return errChanged
			}
			_, e = tx.ExecContext(ctx, `UPDATE actor_profile_sources SET status='rejected' WHERE actor_id=$1 AND provider=$3 AND external_id=$2`, id, external, provider)
		default:
			return errors.New("未知档案操作")
		}
		return e
	})
}
