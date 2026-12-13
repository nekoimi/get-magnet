package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/lib/pq"
	"github.com/nekoimi/get-magnet/internal/model"
)

var ErrActorInUse = errors.New("演员仍有关联资料，请先调整资料中的演员")
var ErrActorMismatch = errors.New("站点演员信息不完整或已变化，已保留原关联")

// Only a verified source id can identify an actor across different items.
// A name with no id is provisional and scoped to the item's original site.
func resolveActor(ctx context.Context, tx *sql.Tx, it model.Item, ref model.ActorRef, previous int64) (int64, error) {
	var id int64
	if ref.ExternalID == "" {
		err := tx.QueryRowContext(ctx, `INSERT INTO actors(name,pending_name,pending_origin) VALUES($1,$1,$2)
 ON CONFLICT(pending_origin,pending_name) DO UPDATE SET pending_name=excluded.pending_name RETURNING id`, ref.Name, it.Origin).Scan(&id)
		return id, err
	}
	if it.SourceKey == "" || ref.URL == "" {
		return 0, model.ErrInvalid
	}
	err := tx.QueryRowContext(ctx, `UPDATE actor_sources SET name=CASE WHEN synced_at IS NULL THEN $3 ELSE name END,url=$4
 WHERE source=$1 AND external_id=$2 RETURNING actor_id`, it.SourceKey, ref.ExternalID, ref.Name, ref.URL).Scan(&id)
	if err != sql.ErrNoRows {
		if err == nil && previous != 0 && previous != id {
			// A prior new collection may have resolved the external id first. Keep
			// edited or shared profiles, only discard an unused migration placeholder.
			_, err = tx.ExecContext(ctx, `DELETE FROM actors WHERE id=$1 AND pending_name=name
 AND updated_at=created_at AND NOT EXISTS(SELECT 1 FROM item_actors WHERE actor_id=$1)`, previous)
		}
		return id, err
	}

	// Upgrade an unverified actor only when revisiting the exact item that
	// contributed the name. A different external id gets its own record.
	if previous != 0 {
		err = tx.QueryRowContext(ctx, `UPDATE actors SET pending_name=NULL,pending_origin=NULL
 WHERE id=$1 AND pending_origin=$2 AND pending_name=$3 RETURNING id`, previous, it.Origin, ref.Name).Scan(&id)
		if err != nil && err != sql.ErrNoRows {
			return 0, err
		}
	}
	if id == 0 {
		if err = tx.QueryRowContext(ctx, "INSERT INTO actors(name) VALUES($1) RETURNING id", ref.Name).Scan(&id); err != nil {
			return 0, err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO actor_sources(actor_id,source,external_id,name,url) VALUES($1,$2,$3,$4,$5)`, id, it.SourceKey, ref.ExternalID, ref.Name, ref.URL)
	return id, err
}

func saveCast(ctx context.Context, tx *sql.Tx, it model.Item, previous map[string]int64, notify bool) error {
	for pos, ref := range it.ActorRefs {
		ref.Name = strings.TrimSpace(ref.Name)
		if ref.Name == "" {
			continue
		}
		id, err := resolveActor(ctx, tx, it, ref, previous[ref.Name])
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO item_actors(item_id,actor_id,position,identity_confirmed,unread) SELECT $1,id,$3,$4,($5 AND favorite) FROM actors WHERE id=$2
 ON CONFLICT(item_id,actor_id) DO NOTHING`, it.ID, id, pos, ref.ExternalID != "", notify); err != nil {
			return err
		}
	}
	return nil
}

func (s Store) SetActors(ctx context.Context, itemID int64, ids []int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Manual edits, including intentionally clearing the cast, take precedence.
	if err = tx.QueryRowContext(ctx, "UPDATE items SET actors_pending=false WHERE id=$1 RETURNING id", itemID).Scan(&itemID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM item_actors WHERE item_id=$1 AND NOT (actor_id=ANY($2))", itemID, pq.Array(ids)); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO item_actors(item_id,actor_id,position)
 SELECT $1,a.id,n.pos-1 FROM unnest($2::bigint[]) WITH ORDINALITY n(id,pos) JOIN actors a ON a.id=n.id
 ON CONFLICT(item_id,actor_id) DO UPDATE SET position=excluded.position`, itemID, pq.Array(ids))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if int(n) != len(ids) {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

func (s Store) PendingCast(ctx context.Context, origin string, after int64) (model.Item, error) {
	var it model.Item
	err := s.QueryRowContext(ctx, `SELECT id,origin,source_url,number FROM items
 WHERE actors_pending AND origin=$1 AND id>$2 ORDER BY id LIMIT 1`, origin, after).Scan(&it.ID, &it.Origin, &it.URL, &it.Number)
	return it, err
}

func (s Store) BackfillCast(ctx context.Context, it model.Item) (bool, error) {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var original string
	err = tx.QueryRowContext(ctx, `UPDATE items SET actors_pending=false WHERE id=$1 AND actors_pending
 AND origin=$2 AND number=$3 RETURNING actors`, it.ID, it.Origin, it.Number).Scan(&original)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	// Never remove a historical credit based on incomplete or ambiguous markup.
	names := map[string]bool{}
	external := map[string]bool{}
	for _, ref := range it.ActorRefs {
		if ref.ExternalID == "" || ref.Name == "" {
			return false, ErrActorMismatch
		}
		names[ref.Name] = true
		external[ref.ExternalID] = true
	}
	if len(names) == 0 {
		return false, ErrActorMismatch
	}
	for _, raw := range strings.Split(original, ",") {
		if name := strings.TrimSpace(raw); name != "" && !names[name] {
			return false, ErrActorMismatch
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT COALESCE(a.pending_name,''),a.id,COALESCE(src.external_id,'')
 FROM actors a JOIN item_actors ia ON ia.actor_id=a.id
 LEFT JOIN actor_sources src ON src.actor_id=a.id AND src.source=$2 AND ia.identity_confirmed
 WHERE ia.item_id=$1`, it.ID, it.SourceKey)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	previous := map[string]int64{}
	for rows.Next() {
		var name, extID string
		var id int64
		if err = rows.Scan(&name, &id, &extID); err != nil {
			return false, err
		}
		if extID != "" && !external[extID] {
			return false, ErrActorMismatch
		}
		if name != "" {
			previous[name] = id
		}
	}
	if err = rows.Err(); err != nil {
		return false, err
	}
	var unread []int64
	if err = tx.QueryRowContext(ctx, "SELECT ARRAY(SELECT actor_id FROM item_actors WHERE item_id=$1 AND unread)", it.ID).Scan(pq.Array(&unread)); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM item_actors WHERE item_id=$1", it.ID); err != nil {
		return false, err
	}
	if err = saveCast(ctx, tx, it, previous, false); err != nil {
		return false, err
	}
	if len(unread) > 0 {
		if _, err = tx.ExecContext(ctx, "UPDATE item_actors SET unread=true WHERE item_id=$1 AND actor_id=ANY($2)", it.ID, pq.Array(unread)); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}
