ALTER TABLE categories ADD COLUMN code text UNIQUE;
UPDATE categories SET name='有码磁力'
 WHERE name='无中文字幕' AND NOT EXISTS (SELECT 1 FROM categories WHERE name='有码磁力');
INSERT INTO categories(name,color,sort_order)
 SELECT v.* FROM (VALUES ('中文字幕','#0062ff',1),('有码磁力','#00875a',2)) v(name,color,sort_order)
 WHERE NOT EXISTS (SELECT 1 FROM categories WHERE name=v.name);
UPDATE categories SET code=CASE WHEN is_system THEN 'uncategorized'
 WHEN name='中文字幕' THEN 'zh_subtitle' WHEN name='有码磁力' THEN 'censored_magnet' END;

ALTER TABLE collection_tasks ALTER COLUMN category_id DROP NOT NULL,
 ADD COLUMN category_mode text NOT NULL DEFAULT 'fixed' CHECK(category_mode IN ('auto','fixed'));
UPDATE collection_tasks SET category_mode='auto', category_id=NULL
 WHERE source='javdb' AND category_id IN (SELECT id FROM categories WHERE code IS NOT NULL);
-- Only replace the unmodified preset. Keep the schedule and custom entry URLs.
UPDATE collection_tasks SET name='JavDB · 有码磁力',entry_url='https://javdb.com/censored?vft=1&vst=2'
 WHERE source='javdb' AND category_mode='auto' AND name='JavDB · 中文字幕'
 AND entry_url='https://javdb.com/censored?vft=2&vst=2';
ALTER TABLE collection_runs ADD COLUMN category_mode text NOT NULL DEFAULT 'fixed',
 ADD COLUMN added_subtitles integer NOT NULL DEFAULT 0,
 ADD COLUMN added_censored integer NOT NULL DEFAULT 0,
 ADD COLUMN upgraded integer NOT NULL DEFAULT 0,
 ADD COLUMN skipped integer NOT NULL DEFAULT 0,
 ADD COLUMN magnet_source_ids bigint[];
CREATE UNIQUE INDEX active_magnet_refresh ON collection_runs(source)
 WHERE kind='magnet_refresh' AND status IN ('queued','running','waiting_age');

ALTER TABLE items ADD COLUMN category_locked boolean NOT NULL DEFAULT false;
UPDATE items SET category_locked=true WHERE category_id IN (SELECT id FROM categories WHERE code IS NULL);
ALTER TABLE item_sources ADD COLUMN last_checked_at timestamptz,
 ADD COLUMN magnet_metadata_version integer NOT NULL DEFAULT 0,
 ADD COLUMN censored boolean NOT NULL DEFAULT false,
 ADD COLUMN magnet_failed boolean NOT NULL DEFAULT false;
UPDATE item_sources s SET censored=true FROM collection_runs r
 WHERE s.run_id=r.id AND s.origin='JavDB' AND r.entry ~ '^https://javdb[.]com/censored/?([?]|$)';
-- Old booleans used filename guesses. Rank 40 keeps their order until verified.
ALTER TABLE item_links ADD COLUMN magnet_rank smallint NOT NULL DEFAULT 40;
