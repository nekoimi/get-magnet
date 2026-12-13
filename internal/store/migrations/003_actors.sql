CREATE TABLE actors (
    id bigserial PRIMARY KEY,
    name text NOT NULL CHECK (btrim(name) <> ''),
    aliases text[] NOT NULL DEFAULT '{}',
    remark text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- Only unverified names from the same origin share a provisional record.
    pending_origin text,
    pending_name text,
    UNIQUE(pending_origin, pending_name)
);

CREATE TABLE actor_sources (
    id bigserial PRIMARY KEY,
    actor_id bigint NOT NULL REFERENCES actors ON DELETE CASCADE,
    source text NOT NULL,
    external_id text NOT NULL CHECK (external_id <> ''),
    name text NOT NULL,
    url text NOT NULL,
    UNIQUE(source, external_id),
    UNIQUE(actor_id, source)
);

CREATE TABLE item_actors (
    item_id bigint NOT NULL REFERENCES items ON DELETE CASCADE,
    actor_id bigint NOT NULL REFERENCES actors,
    position integer NOT NULL,
    -- A name-only migration can temporarily share an actor between items.
    identity_confirmed boolean NOT NULL DEFAULT false,
    PRIMARY KEY(item_id, actor_id)
);
CREATE INDEX item_actors_actor ON item_actors(actor_id, item_id);

-- Keep items.actors as the original text for rollback. Manual edits clear pending.
ALTER TABLE items ADD COLUMN actors_pending boolean NOT NULL DEFAULT true;
CREATE INDEX items_pending_actors ON items(origin,id) WHERE actors_pending;
CREATE TEMP TABLE actor_names ON COMMIT DROP AS
    SELECT i.id AS item_id, i.origin, btrim(n.name) AS name, min(n.pos)-1 AS position
    FROM items i CROSS JOIN LATERAL unnest(string_to_array(i.actors, ','))
        WITH ORDINALITY AS n(name,pos)
    WHERE btrim(n.name) <> ''
    GROUP BY i.id, i.origin, btrim(n.name);

INSERT INTO actors(name, pending_origin, pending_name)
    SELECT DISTINCT name, origin, name FROM actor_names ORDER BY origin, name;
INSERT INTO item_actors(item_id,actor_id,position)
    SELECT n.item_id, a.id, n.position FROM actor_names n
    JOIN actors a ON a.pending_origin=n.origin AND a.pending_name=n.name;

ALTER TABLE collection_runs ADD COLUMN updated_items integer NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX runs_actor_backfill ON collection_runs(source)
    WHERE kind='actor_backfill' AND status IN ('queued','running','waiting_age');
