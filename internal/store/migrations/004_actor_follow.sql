ALTER TABLE actors
    ADD COLUMN favorite boolean NOT NULL DEFAULT false,
    ADD COLUMN biography text NOT NULL DEFAULT '';
CREATE INDEX favorite_actors ON actors(id) WHERE favorite;

ALTER TABLE actor_sources
    ADD COLUMN profile_aliases text[] NOT NULL DEFAULT '{}',
    ADD COLUMN avatar bytea CHECK (octet_length(avatar) <= 262144),
    ADD COLUMN synced_at timestamptz;

ALTER TABLE item_actors ADD COLUMN unread boolean NOT NULL DEFAULT false;
CREATE INDEX actor_updates ON item_actors(actor_id,item_id) WHERE unread;
CREATE UNIQUE INDEX runs_actor_profile ON collection_runs(source,entry)
    WHERE kind='actor_profile' AND status IN ('queued','running','waiting_age');
