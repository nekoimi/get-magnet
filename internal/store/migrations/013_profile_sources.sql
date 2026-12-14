CREATE TABLE actor_profile_sources (
 actor_id bigint NOT NULL REFERENCES actors ON DELETE CASCADE,
 provider text NOT NULL,
 external_id bigint NOT NULL CHECK (external_id > 0),
 status text NOT NULL CHECK (status IN ('pending','bound','rejected')),
 observation jsonb NOT NULL,
 fetched_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(actor_id,provider,external_id)
);
CREATE UNIQUE INDEX bound_profile_id ON actor_profile_sources(provider,external_id) WHERE status='bound';
CREATE UNIQUE INDEX bound_actor_profile ON actor_profile_sources(actor_id,provider) WHERE status='bound';
ALTER TABLE collection_runs ADD COLUMN profile_targets bigint[], ADD COLUMN pending_profiles integer NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX active_profile_sync ON collection_runs(kind) WHERE kind='profile_sync' AND status IN ('queued','running','waiting_age');
