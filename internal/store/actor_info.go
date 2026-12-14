package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

// Fetch these only on the detail route. Use the same visible credits and
// series memberships as the library, including manual overrides and merges.
func (s Store) actorInfo(ctx context.Context, d *model.ActorDetail) error {
	var info, origins []byte
	err := s.QueryRowContext(ctx, `SELECT
 (SELECT profile_origins FROM actors WHERE id=$1),
 coalesce((SELECT to_jsonb(p)-'actor_id' FROM actor_profiles p WHERE p.actor_id=$1),'{}'),
 (SELECT count(i.bookmarked_at) FROM visible_credits c JOIN items i ON i.id=c.item_id WHERE c.actor_id=$1)`, d.ID).Scan(&origins, &info, &d.Bookmarked)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(origins, &d.ProfileOrigins); err != nil {
		return err
	}
	d.Info = &model.ActorInfo{Locked: []string{}}
	if err = json.Unmarshal(info, d.Info); err != nil {
		return err
	}
	rows, err := s.QueryContext(ctx, `SELECT g.id,g.name,count(DISTINCT c.item_id)
 FROM visible_credits c JOIN visible_series v ON v.item_id=c.item_id
 JOIN series g ON g.id=v.series_id WHERE c.actor_id=$1
 GROUP BY g.id ORDER BY 3 DESC,g.id`, d.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	d.Series = []model.ActorSeries{}
	for rows.Next() {
		var g model.ActorSeries
		if err = rows.Scan(&g.ID, &g.Name, &g.Count); err != nil {
			return err
		}
		d.Series = append(d.Series, g)
	}
	return rows.Err()
}

// Callers apply field locks before saving a complete profile.
func saveActorInfo(ctx context.Context, tx *sql.Tx, id int64, p *model.ActorInfo) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO actor_profiles
 (actor_id,romanized_name,kana,birthday,birthplace,blood_type,height_cm,weight_kg,bust_cm,waist_cm,hip_cm,
 cup,agency,debut_date,activity,hobbies,skills,locked_fields)
 VALUES($1,$2,$3,nullif($4,'')::date,$5,$6,$7,$8,$9,$10,$11,$12,$13,nullif($14,'')::date,$15,$16,$17,coalesce($18::text[],'{}'))
 ON CONFLICT (actor_id) DO UPDATE SET
 romanized_name=excluded.romanized_name,kana=excluded.kana,birthday=excluded.birthday,birthplace=excluded.birthplace,
 blood_type=excluded.blood_type,height_cm=excluded.height_cm,weight_kg=excluded.weight_kg,bust_cm=excluded.bust_cm,
 waist_cm=excluded.waist_cm,hip_cm=excluded.hip_cm,cup=excluded.cup,agency=excluded.agency,debut_date=excluded.debut_date,
 activity=excluded.activity,hobbies=excluded.hobbies,skills=excluded.skills,locked_fields=excluded.locked_fields`,
		id, p.RomanizedName, p.Kana, p.Birthday, p.Birthplace, p.BloodType, p.Height, p.Weight, p.Bust, p.Waist, p.Hip,
		p.Cup, p.Agency, p.Debut, p.Activity, p.Hobbies, p.Skills, pq.Array(p.Locked))
	return err
}
