CREATE TABLE image_settings (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 settings jsonb NOT NULL DEFAULT '{}',
 stats jsonb, prefer_avatar boolean NOT NULL DEFAULT true
);
INSERT INTO image_settings(settings) VALUES('{"retry_days":[1,3,7]}');
CREATE FUNCTION image_retry_time(reason text, attempts int, checked timestamptz, delays jsonb)
 RETURNS timestamptz LANGUAGE sql STABLE AS $$
 SELECT checked + interval '24 hours' * CASE
 WHEN reason='missing' THEN 30
 WHEN reason='retry' THEN (delays->>(attempts-1))::int END
$$;

ALTER TABLE actor_avatars ADD COLUMN succeeded_at timestamptz,
 ADD COLUMN outcome text NOT NULL DEFAULT '', ADD COLUMN failures int NOT NULL DEFAULT 0, ADD COLUMN retry_at timestamptz;
ALTER TABLE item_covers ADD COLUMN succeeded_at timestamptz,
 ADD COLUMN outcome text NOT NULL DEFAULT '', ADD COLUMN failures int NOT NULL DEFAULT 0, ADD COLUMN retry_at timestamptz;
UPDATE actor_avatars SET succeeded_at=CASE WHEN error='' THEN checked_at END,
 outcome=CASE WHEN error='' THEN 'ok' ELSE 'retry' END,
 failures=(error<>'')::int, retry_at=CASE WHEN error<>'' THEN checked_at+interval '1 day' END;
UPDATE item_covers SET succeeded_at=CASE WHEN error='' THEN checked_at END,
 outcome=CASE WHEN error='' THEN 'ok' ELSE 'retry' END,
 failures=(error<>'')::int, retry_at=CASE WHEN error<>'' THEN checked_at+interval '1 day' END;

CREATE OR REPLACE VIEW visible_avatars AS
 SELECT coalesce(a.merged_into,a.id) actor_id,v.asset_id,v.provider,v.checked_at,v.error,v.source_url,
 v.succeeded_at,v.outcome,v.failures,v.retry_at,v.actor_id owner_id,v.external_id
 FROM actors a JOIN actor_avatars v ON v.actor_id=a.id
 WHERE (v.provider='avbase' AND EXISTS(SELECT FROM actor_profile_sources p WHERE p.actor_id=a.id
 AND p.provider=v.provider AND p.external_id::text=v.external_id AND p.status='bound'))
 OR EXISTS(SELECT FROM actor_sources s WHERE s.actor_id=a.id AND s.source=v.provider AND s.external_id=v.external_id);

CREATE OR REPLACE VIEW visible_covers AS
 SELECT s.item_id,c.source_id,c.asset_id,c.source_url,c.checked_at,c.error,s.origin provider,
 c.succeeded_at,c.outcome,c.failures,c.retry_at
 FROM item_sources s JOIN item_covers c ON c.source_id=s.id;

-- The last completed attempt across currently valid sources drives the target.
-- Attempts for one target share a transaction timestamp, so any successful
-- source supersedes failures in that batch regardless of provider order.
CREATE VIEW image_observations AS
 SELECT true avatar,actor_id target,checked_at,succeeded_at,outcome,retry_at FROM visible_avatars
 UNION ALL SELECT false,item_id,checked_at,succeeded_at,outcome,retry_at FROM visible_covers;
CREATE VIEW image_status AS
 WITH attempts AS (
 SELECT *,max(succeeded_at) OVER (PARTITION BY avatar,target) last_success FROM image_observations
), live AS (
 SELECT * FROM attempts WHERE last_success IS NULL OR checked_at>last_success OR (checked_at=last_success AND outcome='ok')
)
SELECT DISTINCT ON (avatar,target) avatar,target,checked_at,last_success AS succeeded_at,outcome,retry_at
 FROM live ORDER BY avatar,target,retry_at NULLS LAST,checked_at DESC,(outcome='ok') DESC;
CREATE INDEX actor_avatar_asset ON actor_avatars(asset_id);
CREATE INDEX item_cover_asset ON item_covers(asset_id);
CREATE INDEX pinned_avatar_asset ON actors(pinned_image) WHERE pinned_image IS NOT NULL;
CREATE INDEX pinned_cover_asset ON items(pinned_image) WHERE pinned_image IS NOT NULL;
