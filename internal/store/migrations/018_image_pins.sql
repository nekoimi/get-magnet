-- Manual choices belong to the local record. Source observations remain independent.
ALTER TABLE actors ADD COLUMN pinned_image bigint REFERENCES media_assets,
 ADD COLUMN image_provider text NOT NULL DEFAULT '', ADD COLUMN image_url text NOT NULL DEFAULT '',
 ADD COLUMN image_pinned_at timestamptz;
ALTER TABLE items ADD COLUMN pinned_image bigint REFERENCES media_assets,
 ADD COLUMN image_provider text NOT NULL DEFAULT '', ADD COLUMN image_url text NOT NULL DEFAULT '',
 ADD COLUMN image_pinned_at timestamptz;

CREATE OR REPLACE VIEW visible_avatars AS
 SELECT coalesce(a.merged_into,a.id) actor_id, v.asset_id,v.provider,v.checked_at,v.error,v.source_url
 FROM actors a JOIN actor_avatars v ON v.actor_id=a.id
 WHERE (v.provider='avbase' AND EXISTS(SELECT FROM actor_profile_sources p WHERE p.actor_id=a.id
 AND p.provider=v.provider AND p.external_id::text=v.external_id AND p.status='bound'))
 OR EXISTS(SELECT FROM actor_sources s WHERE s.actor_id=a.id AND s.source=v.provider AND s.external_id=v.external_id);

CREATE OR REPLACE VIEW visible_covers AS
 SELECT s.item_id,c.*,s.origin AS provider FROM item_sources s JOIN item_covers c ON c.source_id=s.id;
