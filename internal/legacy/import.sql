-- The target has been checked for existing data and locked by the CLI.
-- One observation per canonical path. SQL always uses Go's normalized keys.
INSERT INTO items(origin,path,source_url,number,normalized_number,title,actors,created_at,updated_at,category_id)
SELECT 'JavDB',path,url,num,num,title,array_to_string(film_cast,', '),created,updated,
       (SELECT id FROM categories WHERE is_system)
FROM legacy_stage WHERE first_source ORDER BY created,old_id;

INSERT INTO item_sources(item_id,origin,path,url,number,title,collected_at,original_cast)
SELECT i.id,'JavDB',s.path,s.url,s.raw_number,s.title,s.created,array_to_string(s.names,', ')
FROM legacy_stage s JOIN items i ON i.normalized_number=s.num ORDER BY s.created,s.old_id;

-- Earlier sources own duplicate hashes. Preserve the first preferred link.
INSERT INTO item_links(item_id,source_id,info_hash,url,created_at)
SELECT src.item_id,src.id,l.hash,l.url,s.created
FROM legacy_stage s JOIN item_sources src ON src.origin='JavDB' AND src.path=s.path
CROSS JOIN LATERAL unnest(s.hashes,s.links) WITH ORDINALITY l(hash,url,pos)
ORDER BY s.created,s.old_id,l.pos;

INSERT INTO actors(name,pending_name,pending_origin)
SELECT DISTINCT a.name,a.name,'JavDB' FROM legacy_stage s CROSS JOIN LATERAL unnest(s.names) a(name)
ORDER BY a.name;

INSERT INTO item_source_actors(source_id,name,position)
SELECT src.id,a.name,a.pos-1
FROM legacy_stage s JOIN item_sources src ON src.origin='JavDB' AND src.path=s.path
CROSS JOIN LATERAL unnest(s.names) WITH ORDINALITY a(name,pos);

INSERT INTO item_actors(item_id,actor_id,position)
SELECT i.id,actor.id,a.pos-1
FROM legacy_stage s JOIN items i ON i.normalized_number=s.num
CROSS JOIN LATERAL unnest(s.film_cast) WITH ORDINALITY a(name,pos)
JOIN actors actor ON actor.pending_origin='JavDB' AND actor.pending_name=a.name
WHERE s.first_source;
