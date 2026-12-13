ALTER TABLE collection_runs ADD COLUMN added_links integer NOT NULL DEFAULT 0;
ALTER TABLE items ADD COLUMN normalized_number text, ADD COLUMN cast_locked boolean NOT NULL DEFAULT false,
 ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();
CREATE TEMP TABLE catalog_map ON COMMIT DROP AS
 SELECT i.id,k.k,first_value(i.id) OVER(PARTITION BY k.k ORDER BY i.created_at,i.id) AS keep
 FROM items i JOIN number_keys k ON k.id=i.id;
CREATE UNIQUE INDEX ON catalog_map(id);

CREATE TABLE item_sources(
 id bigserial PRIMARY KEY, item_id bigint NOT NULL REFERENCES items ON DELETE CASCADE,
 origin text NOT NULL, path text NOT NULL, url text NOT NULL, number text NOT NULL, title text NOT NULL,
 task_id bigint REFERENCES collection_tasks ON DELETE SET NULL,run_id bigint REFERENCES collection_runs,
 collected_at timestamptz NOT NULL, complete_cast boolean NOT NULL DEFAULT false,
 original_cast text NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX item_source_path ON item_sources(origin,path) WHERE path<>'';
CREATE INDEX item_source_item ON item_sources(item_id,id);
INSERT INTO item_sources(id,item_id,origin,path,url,number,title,task_id,run_id,collected_at,original_cast)
 SELECT i.id,m.keep,i.origin,i.path,i.source_url,i.number,i.title,i.task_id,i.run_id,i.created_at,i.actors
 FROM items i JOIN catalog_map m ON i.id=m.id;
SELECT setval('item_sources_id_seq',coalesce(max(id),1),max(id) IS NOT NULL) FROM item_sources;

CREATE TABLE item_links(
 id bigserial PRIMARY KEY,item_id bigint NOT NULL REFERENCES items ON DELETE CASCADE,
 source_id bigint NOT NULL REFERENCES item_sources,info_hash text NOT NULL,url text NOT NULL,
 name text NOT NULL DEFAULT '',size_label text NOT NULL DEFAULT '',hd boolean NOT NULL DEFAULT false,
 subtitle boolean NOT NULL DEFAULT false,created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(item_id,info_hash)
);
CREATE INDEX item_links_order ON item_links(item_id,id);
INSERT INTO item_links(item_id,source_id,info_hash,url,created_at)
 SELECT m.keep,k.id,k.hash,k.url,s.collected_at FROM link_keys k JOIN catalog_map m ON k.id=m.id
 JOIN item_sources s ON s.id=k.id ORDER BY s.collected_at,k.id,k.pos ON CONFLICT DO NOTHING;

CREATE TABLE item_source_actors(
 source_id bigint NOT NULL REFERENCES item_sources ON DELETE CASCADE,
 actor_source_id bigint REFERENCES actor_sources ON DELETE SET NULL,
 name text NOT NULL,position integer NOT NULL,PRIMARY KEY(source_id,position)
);
CREATE INDEX source_credits ON item_source_actors(actor_source_id,source_id);
-- Older credits have no completeness guarantee. Only map an unambiguous verified identity.
INSERT INTO item_source_actors(source_id,actor_source_id,name,position)
 SELECT ia.item_id,src.id,coalesce(nullif(btrim((string_to_array(s.original_cast,','))[ia.position+1]),''),src.name),ia.position FROM item_actors ia
 JOIN item_sources s ON s.id=ia.item_id LEFT JOIN collection_runs r ON r.id=s.run_id
 JOIN actor_sources src ON src.actor_id=ia.actor_id AND src.source=coalesce(nullif(r.source,''),lower(s.origin))
 WHERE ia.identity_confirmed ON CONFLICT DO NOTHING;
INSERT INTO item_actors(item_id,actor_id,position,identity_confirmed,unread)
 SELECT m.keep,ia.actor_id,min(position),bool_or(identity_confirmed),bool_or(unread)
 FROM item_actors ia JOIN catalog_map m ON m.id=ia.item_id WHERE m.keep<>m.id GROUP BY m.keep,ia.actor_id
 ON CONFLICT(item_id,actor_id) DO UPDATE SET unread=item_actors.unread OR excluded.unread,
 identity_confirmed=item_actors.identity_confirmed OR excluded.identity_confirmed;
DROP INDEX items_origin_number;
UPDATE items i SET normalized_number=m.k,number=m.k,
 cast_locked=NOT i.actors_pending AND (NOT EXISTS(SELECT 1 FROM item_actors ia WHERE ia.item_id=i.id)
 OR EXISTS(SELECT 1 FROM item_actors ia WHERE ia.item_id=i.id AND NOT ia.identity_confirmed))
 FROM catalog_map m WHERE i.id=m.id AND m.keep=m.id;
DELETE FROM items i USING catalog_map m WHERE i.id=m.id AND m.keep<>m.id;

DROP INDEX items_origin_path;
ALTER TABLE items ALTER COLUMN normalized_number SET NOT NULL;
CREATE UNIQUE INDEX items_normalized_number ON items(normalized_number);
-- Keep the first source columns for provenance and historical cast backfill.
ALTER TABLE items DROP COLUMN links;
