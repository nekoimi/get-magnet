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
	rows, e := s.QueryContext(ctx, `SELECT (observation-'solo') || jsonb_build_object('status',status,'fetched_at',fetched_at)
 FROM actor_profile_sources WHERE actor_id=$1 AND provider='avbase' AND status<>'rejected' ORDER BY status,external_id`, id)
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

func (s Store) ProfileTarget(ctx context.Context, id int64) (names []string, bound int64, path string, err error) {
	var name string
	err = s.QueryRowContext(ctx, `SELECT a.name,ARRAY(SELECT DISTINCT n.name FROM visible_names n
 WHERE n.actor_id=a.id AND n.name<>a.name ORDER BY n.name LIMIT 2),
 coalesce(p.external_id,0),coalesce(p.observation->>'url','')
 FROM actors a LEFT JOIN actor_profile_sources p ON p.actor_id=a.id AND p.provider='avbase' AND p.status='bound'
 WHERE a.id=$1 AND a.merged_into IS NULL`, id).Scan(&name, pq.Array(&names), &bound, &path)
	names = append([]string{name}, names...)
	return
}

// Compare confirmed single-cast observations on both sides, not the editable cast list.
func evidence(ctx context.Context, tx *sql.Tx, id int64, v *model.ProfileSource) (bool, error) {
	var matches, ambiguous, conflict bool
	var common []string
	err := tx.QueryRowContext(ctx, `WITH names AS (SELECT actor_key(x) k FROM unnest($2::text[]) x WHERE actor_key(x)<>'')
 SELECT EXISTS(SELECT FROM visible_names WHERE actor_id=$1 AND normalized_name IN(SELECT k FROM names)),
 EXISTS(SELECT FROM visible_names WHERE actor_id<>$1 AND normalized_name IN(SELECT k FROM names)),
 EXISTS(SELECT FROM actor_profiles WHERE actor_id=$1 AND birthday<>nullif($3,'')::date),
 ARRAY(SELECT DISTINCT i.normalized_number FROM observed_credits c JOIN items i ON i.id=c.item_id
 WHERE c.actor_id=$1 AND c.complete_cast AND i.normalized_number=ANY($4::text[]) ORDER BY i.normalized_number)`,
		id, pq.Array(append([]string{v.Name}, v.Aliases...)), v.Info.Birthday, pq.Array(v.Solo)).Scan(&matches, &ambiguous, &conflict, pq.Array(&common))
	if err != nil {
		return false, err
	}
	v.Common = common
	switch {
	case !matches:
		v.Reason = "名称或别名不一致"
	case ambiguous:
		v.Reason = "本地存在同名档案"
	case conflict:
		v.Reason = "出生日期不一致"
	case len(common) < 2:
		v.Reason = "共同单人作品不足两部"
	default:
		v.Reason = "名称与共同单人作品匹配"
		return true, nil
	}
	return false, nil
}

func lockProfile(ctx context.Context, tx *sql.Tx, id int64) (int64, error) {
	var bound int64
	err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT external_id FROM actor_profile_sources WHERE actor_id=a.id AND provider='avbase' AND status='bound'),0)
 FROM actors a WHERE id=$1 AND merged_into IS NULL FOR UPDATE`, id).Scan(&bound)
	return bound, err
}

var errBound = errors.New("该 AVBase 身份已绑定其他演员，请先核对原档案")
var errChanged = errors.New("演员绑定已变化，请刷新后重试")

func applyProfile(ctx context.Context, tx *sql.Tx, id int64, v model.ProfileSource) error {
	var taken bool
	if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM actor_profile_sources WHERE provider='avbase' AND external_id=$1 AND actor_id<>$2 AND status='bound')`, v.ExternalID, id).Scan(&taken); e != nil {
		return e
	}
	if taken {
		return errBound
	}
	var raw []byte
	if e := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT to_jsonb(p)-'actor_id' FROM actor_profiles p WHERE actor_id=$1),'{}')`, id).Scan(&raw); e != nil {
		return e
	}
	var p model.ActorInfo
	if e := json.Unmarshal(raw, &p); e != nil {
		return e
	}
	// A partial response never clears data, even for unlocked fields.
	allowed := func(k string) bool { return !slices.Contains(p.Locked, k) }
	text := func(k string, dst *string, val string) {
		if allowed(k) && val != "" {
			*dst = val
		}
	}
	size := func(k string, dst **float64, val *float64) {
		if allowed(k) && val != nil {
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
	if e := p.Normalize(time.Now().In(time.FixedZone("CST", 8*3600))); e != nil {
		return e
	}
	if e := saveActorInfo(ctx, tx, id, &p); e != nil {
		return e
	}
	_, e := tx.ExecContext(ctx, `UPDATE actors SET biography=CASE WHEN $2 AND $3<>'' THEN $3 ELSE biography END,updated_at=now() WHERE id=$1`, id, allowed("biography"), v.Biography)
	return e
}

// Resolve after the network request under the same identity lock as edits and merges.
func (s Store) ObserveProfiles(ctx context.Context, id, expected int64, manual bool, found []model.ProfileSource) (string, error) {
	outcome := "skipped"
	err := s.identityTx(ctx, func(tx *sql.Tx) error {
		bound, e := lockProfile(ctx, tx, id)
		if e != nil {
			return e
		}
		if bound != expected {
			return errChanged
		}
		for _, v := range found {
			if bound != 0 && v.ExternalID != bound {
				continue
			}
			var rejected, manualPending, otherPending bool
			e = tx.QueryRowContext(ctx, `SELECT
 count(*) FILTER (WHERE external_id=$2 AND status='rejected')>0,
 count(*) FILTER (WHERE external_id=$2 AND status='pending' AND observation->>'manual'='true')>0,
 count(*) FILTER (WHERE external_id<>$2 AND status='pending')>0
 FROM actor_profile_sources WHERE actor_id=$1 AND provider='avbase'`, id, v.ExternalID).Scan(&rejected, &manualPending, &otherPending)
			if e != nil {
				return e
			}
			if rejected && !manual {
				continue
			}
			strong, e := evidence(ctx, tx, id, &v)
			if e != nil {
				return e
			}
			status := "pending"
			switch {
			case bound != 0:
				status = "bound"
				v.Reason = "已绑定 ID 一致"
			case manual || manualPending:
				v.Manual = true
				v.Reason = "手动指定页面，请确认身份"
			case len(found) > 1 || otherPending:
				v.Reason = "多个候选，请核对身份"
			case strong:
				status = "bound"
			}
			if status == "bound" {
				if e = applyProfile(ctx, tx, id, v); errors.Is(e, errBound) {
					status = "pending"
					v.Reason = e.Error()
				} else if e != nil {
					return e
				}
			}
			b, e := json.Marshal(v)
			if e != nil {
				return e
			}
			_, e = tx.ExecContext(ctx, `INSERT INTO actor_profile_sources(actor_id,provider,external_id,status,observation)
 VALUES($1,'avbase',$2,$3,$4) ON CONFLICT(actor_id,provider,external_id) DO UPDATE SET
 status=excluded.status,observation=excluded.observation,fetched_at=now()`, id, v.ExternalID, status, string(b))
			if e != nil {
				return e
			}
			outcome = status
			if status == "bound" {
				_, e = tx.ExecContext(ctx, "DELETE FROM actor_profile_sources WHERE actor_id=$1 AND provider='avbase' AND status='pending'", id)
				return e
			}
		}
		if bound != 0 {
			return errors.New("AVBase 页面未返回已绑定的演员 ID，已保留原档案")
		}
		return nil
	})
	return outcome, err
}

func (s Store) DecideProfile(ctx context.Context, id, external int64, action string) error {
	return s.identityTx(ctx, func(tx *sql.Tx) error {
		bound, e := lockProfile(ctx, tx, id)
		if e != nil {
			return e
		}
		var data []byte
		var status string
		if e = tx.QueryRowContext(ctx, `SELECT observation,status FROM actor_profile_sources WHERE actor_id=$1 AND provider='avbase' AND external_id=$2 FOR UPDATE`, id, external).Scan(&data, &status); e != nil {
			return e
		}
		switch action {
		case "bind":
			if status != "pending" || bound != 0 {
				return errChanged
			}
			var v model.ProfileSource
			if e = json.Unmarshal(data, &v); e != nil {
				return e
			}
			if e = applyProfile(ctx, tx, id, v); e != nil {
				return e
			}
			_, e = tx.ExecContext(ctx, `UPDATE actor_profile_sources SET status=CASE WHEN external_id=$2 THEN 'bound' ELSE 'rejected' END,
 observation=CASE WHEN external_id=$2 THEN observation||'{"reason":"手动确认"}'::jsonb ELSE observation END
 WHERE actor_id=$1 AND provider='avbase' AND status='pending'`, id, external)
		case "reject", "unbind":
			if (action == "reject" && status != "pending") || (action == "unbind" && status != "bound") {
				return errChanged
			}
			_, e = tx.ExecContext(ctx, `UPDATE actor_profile_sources SET status='rejected' WHERE actor_id=$1 AND provider='avbase' AND external_id=$2`, id, external)
		default:
			return errors.New("未知档案操作")
		}
		return e
	})
}
