-- Leave any existing custom category and its fixed tasks intact.
INSERT INTO categories(code,name,color,sort_order,description)
 SELECT 'ltx',candidate,'#7c3aed',3,'使用 LTX 模型去除马赛克的影片'
 FROM (SELECT n,CASE WHEN n=0 THEN 'LTX' WHEN n=1 THEN 'LTX（自动）'
                     ELSE 'LTX（自动 '||n||'）' END candidate
       FROM generate_series(0,(SELECT count(*) FROM categories)) n) names
 WHERE NOT EXISTS (SELECT FROM categories WHERE name=candidate)
 ORDER BY n LIMIT 1;

ALTER TABLE item_links ADD COLUMN ltx boolean NOT NULL DEFAULT false;
ALTER TABLE item_sources ADD COLUMN ltx_list boolean NOT NULL DEFAULT false;
ALTER TABLE collection_runs ADD COLUMN added_ltx integer NOT NULL DEFAULT 0;

-- Preserve explicit schedules and page limits on previously configured feeds.
INSERT INTO collection_tasks(name,source,entry_url,category_mode,max_pages)
 SELECT 'JavDB · LTX','javdb','https://javdb.com/censored?vft=7','auto',3
 WHERE NOT EXISTS (SELECT FROM collection_tasks WHERE source='javdb'
   AND entry_url ~ '^https://javdb[.]com/censored/?[?]([^&]*&)*vft=7(&|$)');
