CREATE TABLE actor_maintenance_settings (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 settings jsonb NOT NULL DEFAULT '{}'
);
INSERT INTO actor_maintenance_settings DEFAULT VALUES;

ALTER TABLE actors
 ADD COLUMN maintenance_paused boolean NOT NULL DEFAULT false,
 ADD COLUMN biography_zh text NOT NULL DEFAULT '',
 ADD COLUMN zh_locked boolean NOT NULL DEFAULT false,
 ADD COLUMN zh_original bytea,
 ADD COLUMN zh_model text NOT NULL DEFAULT '',
 ADD COLUMN zh_updated_at timestamptz;

CREATE TABLE actor_maintenance_attempts (
 actor_id bigint NOT NULL REFERENCES actors ON DELETE CASCADE,
 provider text NOT NULL,
 attempted_at timestamptz NOT NULL DEFAULT now(),
 outcome text NOT NULL,
 error text NOT NULL DEFAULT '',
 original bytea,
 PRIMARY KEY(actor_id,provider)
);
ALTER TABLE collection_runs ADD COLUMN translated integer NOT NULL DEFAULT 0;
CREATE INDEX item_sources_run ON item_sources(run_id,item_id) WHERE run_id IS NOT NULL;
CREATE UNIQUE INDEX active_maintenance ON collection_runs(kind)
 WHERE kind='profile_maintenance' AND trigger_type IN ('schedule','manual') AND status IN ('queued','running','waiting_age');
CREATE UNIQUE INDEX active_biography ON collection_runs((profile_targets[1]))
 WHERE kind='profile_translation' AND status IN ('queued','running','waiting_age');
