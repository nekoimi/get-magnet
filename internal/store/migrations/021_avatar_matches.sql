ALTER TABLE media_assets ADD COLUMN dhash bigint;
CREATE TABLE actor_avatar_matches(
 actor_id bigint NOT NULL REFERENCES actors ON DELETE CASCADE,
 file_key text NOT NULL, excluded boolean NOT NULL DEFAULT false, automatic boolean NOT NULL DEFAULT false,
 candidate jsonb NOT NULL DEFAULT '{}', version text NOT NULL DEFAULT '', updated_at timestamptz DEFAULT now(),
 PRIMARY KEY(actor_id,file_key)
);
CREATE TABLE avatar_match_plan(
 actor_id bigint PRIMARY KEY REFERENCES actors ON DELETE CASCADE,
 state text NOT NULL, reason text NOT NULL, file_key text NOT NULL, candidate jsonb, version text NOT NULL
);
CREATE TABLE avatar_generation(singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton), generation bigint NOT NULL DEFAULT 0,
 planned bigint NOT NULL DEFAULT -1,version text NOT NULL DEFAULT '');
INSERT INTO avatar_generation DEFAULT VALUES;
CREATE FUNCTION avatar_dirty() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN UPDATE avatar_generation SET generation=generation+1; RETURN NULL; END $$;
CREATE TRIGGER invalidate_actor_avatars AFTER INSERT OR DELETE OR UPDATE OF name,aliases,merged_into ON actors FOR EACH STATEMENT EXECUTE FUNCTION avatar_dirty();
CREATE TRIGGER invalidate_source_avatars AFTER INSERT OR DELETE OR UPDATE OF name,actor_id,profile_aliases ON actor_sources FOR EACH STATEMENT EXECUTE FUNCTION avatar_dirty();
CREATE TRIGGER invalidate_profile_avatars AFTER INSERT OR DELETE OR UPDATE OF status,actor_id ON actor_profile_sources FOR EACH STATEMENT EXECUTE FUNCTION avatar_dirty();
CREATE OR REPLACE VIEW visible_avatars AS
 SELECT coalesce(a.merged_into,a.id) actor_id,v.asset_id,v.provider,v.checked_at,v.error,v.source_url,
 v.succeeded_at,v.outcome,v.failures,v.retry_at,v.actor_id owner_id,v.external_id
 FROM actors a JOIN actor_avatars v ON v.actor_id=a.id
 WHERE (v.provider='avbase' AND EXISTS(SELECT FROM actor_profile_sources p WHERE p.actor_id=a.id
 AND p.provider=v.provider AND p.external_id::text=v.external_id AND p.status='bound'))
 OR EXISTS(SELECT FROM actor_sources s WHERE s.actor_id=a.id AND s.source=v.provider AND s.external_id=v.external_id)
 OR (v.provider='gfriends' AND EXISTS(SELECT FROM actor_avatar_matches m WHERE m.actor_id=a.id AND m.file_key=v.external_id AND m.automatic AND NOT m.excluded));
CREATE VIEW avatar_candidates AS
 SELECT * FROM visible_avatars WHERE provider<>'gfriends'
 UNION ALL
 SELECT coalesce(a.merged_into,a.id),v.asset_id,v.provider,v.checked_at,v.error,v.source_url,
 v.succeeded_at,v.outcome,v.failures,v.retry_at,v.actor_id,v.external_id
 FROM actors a JOIN actor_avatars v ON v.actor_id=a.id JOIN actor_avatar_matches m ON m.actor_id=a.id AND m.file_key=v.external_id
 WHERE v.provider='gfriends' AND NOT m.excluded;
