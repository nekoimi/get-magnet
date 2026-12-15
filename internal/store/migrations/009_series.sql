CREATE TABLE series (
 id bigserial PRIMARY KEY, name text NOT NULL CHECK (btrim(name)<>''),
 aliases text[] NOT NULL DEFAULT '{}', studio text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE series_sources (
 id bigserial PRIMARY KEY, series_id bigint NOT NULL REFERENCES series,
 source text NOT NULL, external_id text NOT NULL CHECK (external_id<>''),
 name text NOT NULL, url text NOT NULL, UNIQUE(source, external_id)
);
CREATE INDEX series_sources_series ON series_sources(series_id);

ALTER TABLE item_sources ADD COLUMN series_checked_at timestamptz;
ALTER TABLE items ADD COLUMN series_locked boolean NOT NULL DEFAULT false;
CREATE TABLE item_source_series (
 source_id bigint NOT NULL REFERENCES item_sources ON DELETE CASCADE,
 series_source_id bigint NOT NULL REFERENCES series_sources,
 original_name text NOT NULL, PRIMARY KEY(source_id,series_source_id)
);
CREATE INDEX item_source_series_reverse ON item_source_series(series_source_id,source_id);

-- A manual set, including the empty set, overrides all source evidence.
CREATE TABLE item_series (
 item_id bigint NOT NULL REFERENCES items ON DELETE CASCADE,
 series_id bigint NOT NULL REFERENCES series,
 PRIMARY KEY(item_id,series_id)
);
CREATE INDEX item_series_reverse ON item_series(series_id,item_id);
CREATE VIEW visible_series AS
 SELECT m.item_id,m.series_id FROM item_series m
 UNION ALL
 SELECT DISTINCT s.item_id,r.series_id FROM item_source_series x
 JOIN item_sources s ON s.id=x.source_id
 JOIN series_sources r ON r.id=x.series_source_id
 JOIN items i ON i.id=s.item_id WHERE NOT i.series_locked;

CREATE INDEX pending_series ON item_sources(origin,id) WHERE series_checked_at IS NULL;
CREATE UNIQUE INDEX active_series_backfill ON collection_runs(source)
 WHERE kind='series_backfill' AND status IN ('queued','running','waiting_age');
