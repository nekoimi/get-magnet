-- Keep physical credits and identities in place so a split also recovers later observations.
ALTER TABLE actors ADD COLUMN merged_into bigint REFERENCES actors,
 ADD COLUMN name_locked boolean NOT NULL DEFAULT false,
 ADD CONSTRAINT not_self CHECK(merged_into<>id);
UPDATE actors SET name_locked=true WHERE updated_at<>created_at OR NOT EXISTS(
 SELECT 1 FROM actor_sources s WHERE s.actor_id=actors.id AND s.name=actors.name);
CREATE INDEX actor_root ON actors((coalesce(merged_into,id)));
ALTER TABLE actor_sources DROP CONSTRAINT actor_sources_actor_id_source_key;
CREATE INDEX actor_site ON actor_sources(actor_id,source);

CREATE VIEW visible_sources AS
 SELECT coalesce(a.merged_into,a.id) actor_id,s.id,s.name,s.source,s.external_id,s.url,s.synced_at,s.profile_aliases,s.avatar
 FROM actor_sources s JOIN actors a ON a.id=s.actor_id;
CREATE VIEW visible_credits AS
 SELECT coalesce(a.merged_into,a.id) actor_id,ia.item_id,min(ia.position) AS position,bool_or(ia.unread) unread
 FROM actors a JOIN item_actors ia ON ia.actor_id=a.id GROUP BY 1,2;

CREATE FUNCTION actor_key(v text) RETURNS text LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT lower(regexp_replace(normalize(v,NFKC),'[[:space:]]+','','g'))
$$;
-- Migration 003 uses this name for a transaction-local staging table.
DROP TABLE IF EXISTS pg_temp.actor_names;
CREATE TABLE actor_names(
 actor_id bigint NOT NULL REFERENCES actors ON DELETE CASCADE,
 name text NOT NULL,normalized_name text GENERATED ALWAYS AS (actor_key(name)) STORED,
 source_id bigint NOT NULL DEFAULT 0,kind text NOT NULL,
 first_seen timestamptz NOT NULL DEFAULT now(), last_seen timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(actor_id,source_id,kind,name)
);
CREATE INDEX actor_lookup ON actor_names(normalized_name,actor_id);
CREATE VIEW visible_names AS SELECT coalesce(a.merged_into,a.id) actor_id,n.name,n.normalized_name,n.source_id,n.kind,n.first_seen,n.last_seen
 FROM actor_names n JOIN actors a ON a.id=n.actor_id;

CREATE TABLE match_dirty(actor_id bigint PRIMARY KEY REFERENCES actors ON DELETE CASCADE);
CREATE TABLE match_settings(singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),automatic boolean NOT NULL DEFAULT false);
INSERT INTO match_settings DEFAULT VALUES;
CREATE TABLE match_exclusions(
 lo bigint REFERENCES actors ON DELETE CASCADE,hi bigint REFERENCES actors ON DELETE CASCADE,
 CHECK(lo<hi),PRIMARY KEY(lo,hi),created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE actor_matches(
 lo bigint REFERENCES actors ON DELETE CASCADE,hi bigint REFERENCES actors ON DELETE CASCADE,
 CHECK(lo<hi),PRIMARY KEY(lo,hi),same_name boolean NOT NULL,shared int NOT NULL,solo int NOT NULL,
 smaller int NOT NULL,same_site boolean NOT NULL,together boolean NOT NULL,eligible boolean NOT NULL);
CREATE INDEX matches_hi ON actor_matches(hi);
CREATE INDEX matches_rank ON actor_matches(eligible DESC,solo DESC,shared DESC,lo,hi);
CREATE TABLE actor_merges(
 id bigserial PRIMARY KEY, from_id bigint NOT NULL,to_id bigint NOT NULL,from_name text NOT NULL,to_name text NOT NULL,
 members bigint[] NOT NULL,method text NOT NULL,evidence jsonb NOT NULL,
 before_state jsonb NOT NULL,after_state jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),reverted_at timestamptz);
CREATE INDEX merge_target ON actor_merges(to_id,id) WHERE reverted_at IS NULL;
CREATE UNIQUE INDEX runs_identity ON collection_runs(kind) WHERE kind='actor_match' AND status IN ('queued','running','waiting_age');

CREATE FUNCTION track_names() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE owner_id bigint;
BEGIN
 IF TG_TABLE_NAME='actors' THEN
  owner_id:=NEW.id;
  DELETE FROM actor_names WHERE actor_id=owner_id AND kind IN ('display','alias');
  INSERT INTO actor_names(actor_id,name,kind) VALUES(owner_id,NEW.name,'display');
  INSERT INTO actor_names(actor_id,name,kind) SELECT owner_id,v,'alias' FROM unnest(NEW.aliases) v ON CONFLICT DO NOTHING;
 ELSE
  owner_id:=NEW.actor_id;
  INSERT INTO actor_names(actor_id,source_id,name,kind) VALUES(owner_id,NEW.id,NEW.name,'site')
   ON CONFLICT(actor_id,source_id,kind,name) DO UPDATE SET last_seen=now();
  INSERT INTO actor_names(actor_id,source_id,name,kind)
   SELECT DISTINCT owner_id,NEW.id,v,'profile' FROM unnest(NEW.profile_aliases) v
   ON CONFLICT(actor_id,source_id,kind,name) DO UPDATE SET last_seen=now();
 END IF;
 INSERT INTO match_dirty VALUES(owner_id) ON CONFLICT(actor_id) DO UPDATE SET actor_id=excluded.actor_id;
 RETURN NEW;
END $$;
CREATE TRIGGER actor_names_edit AFTER INSERT OR UPDATE OF name,aliases,merged_into ON actors
 FOR EACH ROW EXECUTE FUNCTION track_names();
CREATE TRIGGER actor_names_source AFTER INSERT OR UPDATE OF name,profile_aliases ON actor_sources
 FOR EACH ROW EXECUTE FUNCTION track_names();
INSERT INTO actor_names(actor_id,name,kind) SELECT id,name,'display' FROM actors;
INSERT INTO actor_names(actor_id,name,kind) SELECT id,unnest(aliases),'alias' FROM actors ON CONFLICT DO NOTHING;
INSERT INTO actor_names(actor_id,source_id,name,kind) SELECT actor_id,id,name,'site' FROM actor_sources;
INSERT INTO actor_names(actor_id,source_id,name,kind) SELECT actor_id,id,unnest(profile_aliases),'profile' FROM actor_sources ON CONFLICT DO NOTHING;
INSERT INTO actor_names(actor_id,source_id,name,kind,first_seen,last_seen)
 SELECT s.actor_id,s.id,c.name,'site',min(i.collected_at),max(i.collected_at)
 FROM item_source_actors c JOIN actor_sources s ON s.id=c.actor_source_id JOIN item_sources i ON i.id=c.source_id
 GROUP BY s.actor_id,s.id,c.name ON CONFLICT(actor_id,source_id,kind,name) DO UPDATE SET first_seen=excluded.first_seen;
INSERT INTO match_dirty SELECT id FROM actors;
CREATE VIEW observed_credits AS
 SELECT v.actor_id,s.item_id,s.id AS source_id,s.complete_cast
 FROM item_source_actors c JOIN visible_sources v ON v.id=c.actor_source_id
 JOIN item_sources s ON s.id=c.source_id;

CREATE VIEW excluded_roots AS
 SELECT least(coalesce(a.merged_into,a.id),coalesce(b.merged_into,b.id)) lo,
 greatest(coalesce(a.merged_into,a.id),coalesce(b.merged_into,b.id)) hi
 FROM match_exclusions x JOIN actors a ON a.id=x.lo JOIN actors b ON b.id=x.hi;
