-- Reuse the serial runner. Keep the migration short, even on large libraries.
-- The runner re-reads each candidate under the identity lock before binding.
WITH targets AS (
 SELECT DISTINCT p.provider,a.id,a.favorite
 FROM actor_profile_sources p JOIN actors a ON a.id=p.actor_id
 WHERE p.status='pending' AND p.provider IN ('avbase','jawiki')
 AND a.merged_into IS NULL AND NOT a.maintenance_paused
)
INSERT INTO collection_runs(kind,source,task_name,entry,max_pages,trigger_type,status,profile_targets)
 SELECT 'profile_maintenance',provider,
  CASE provider WHEN 'avbase' THEN 'AVBase' ELSE '日文维基百科' END || ' · 自动绑定历史档案',
  '',count(*),'auto_bind','queued',array_agg(id ORDER BY favorite DESC,id)
 FROM targets GROUP BY provider ORDER BY provider='avbase' DESC;
