CREATE TABLE media_assets (
 id bigserial PRIMARY KEY,
 sha256 text NOT NULL UNIQUE CHECK (sha256 ~ '^[a-f0-9]{64}$'),
 width int NOT NULL, height int NOT NULL, size_bytes int NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
-- Keep the physical identity even while its actor is merged.
CREATE TABLE actor_avatars (
 actor_id bigint NOT NULL REFERENCES actors ON DELETE CASCADE,
 provider text NOT NULL, external_id text NOT NULL,
 asset_id bigint REFERENCES media_assets, source_url text NOT NULL DEFAULT '',
 checked_at timestamptz NOT NULL DEFAULT now(), error text NOT NULL DEFAULT '',
 PRIMARY KEY(actor_id,provider,external_id)
);
CREATE VIEW visible_avatars AS
 SELECT coalesce(a.merged_into,a.id) actor_id, v.asset_id,v.provider,v.checked_at,v.error
 FROM actors a JOIN actor_avatars v ON v.actor_id=a.id
 WHERE (v.provider='avbase' AND EXISTS(SELECT FROM actor_profile_sources p WHERE p.actor_id=a.id
 AND p.provider=v.provider AND p.external_id::text=v.external_id AND p.status='bound'))
 OR EXISTS(SELECT FROM actor_sources s WHERE s.actor_id=a.id AND s.source=v.provider AND s.external_id=v.external_id);

ALTER TABLE item_sources ADD COLUMN cover_urls text[] NOT NULL DEFAULT '{}';
CREATE TABLE item_covers (
 source_id bigint PRIMARY KEY REFERENCES item_sources ON DELETE CASCADE,
 asset_id bigint REFERENCES media_assets, source_url text NOT NULL DEFAULT '',
 checked_at timestamptz NOT NULL DEFAULT now(), error text NOT NULL DEFAULT ''
);
CREATE VIEW visible_covers AS SELECT s.item_id,c.* FROM item_sources s JOIN item_covers c ON c.source_id=s.id;
ALTER TABLE collection_runs ADD COLUMN image_targets bigint[], ADD COLUMN image_refresh boolean NOT NULL DEFAULT false;
