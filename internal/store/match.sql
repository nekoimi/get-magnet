-- On a fresh database planner estimates for the joins can trigger several
-- seconds of LLVM compilation even for small batches.
SET LOCAL jit=off;
-- Re-evaluate only affected roots. Candidates come from indexed names and
-- the other sources for the same number, never an all-actors cross join.
CREATE TEMP TABLE changed_roots ON COMMIT DROP AS
 WITH dirty AS (DELETE FROM match_dirty RETURNING actor_id)
 SELECT DISTINCT coalesce(a.merged_into,a.id) id FROM dirty d JOIN actors a ON a.id=d.actor_id;
CREATE UNIQUE INDEX ON changed_roots(id);
ANALYZE changed_roots;
DELETE FROM actor_matches WHERE lo IN (SELECT id FROM changed_roots) OR hi IN (SELECT id FROM changed_roots);

WITH seeds AS (
 SELECT least(n.actor_id,m.actor_id) lo,greatest(n.actor_id,m.actor_id) hi
 FROM changed_roots d JOIN visible_names n ON n.actor_id=d.id
 JOIN visible_names m ON m.normalized_name=n.normalized_name AND m.actor_id<>n.actor_id
 WHERE n.normalized_name<>''
 UNION
 SELECT least(c.actor_id,b.actor_id),greatest(c.actor_id,b.actor_id)
 FROM changed_roots d JOIN observed_credits c ON c.actor_id=d.id
 JOIN observed_credits b ON b.item_id=c.item_id AND b.source_id<>c.source_id AND b.actor_id<>c.actor_id
), pairs AS MATERIALIZED (
 SELECT p.* FROM seeds p WHERE NOT EXISTS (SELECT 1 FROM excluded_roots x WHERE x.lo=p.lo AND x.hi=p.hi)
), works AS MATERIALIZED (
 SELECT c.actor_id,c.item_id,c.source_id,c.complete_cast
 FROM observed_credits c JOIN (SELECT lo id FROM pairs UNION SELECT hi FROM pairs) p ON c.actor_id=p.id
), totals AS (
 SELECT actor_id,count(DISTINCT item_id) n FROM works GROUP BY actor_id
), overlaps_by_pair AS (
 SELECT p.lo,p.hi,count(DISTINCT l.item_id) shared,
 count(DISTINCT l.item_id) FILTER(WHERE l.complete_cast AND r.complete_cast AND l.source_id<>r.source_id) solo,
 bool_or(l.source_id=r.source_id) together
 FROM pairs p JOIN works l ON p.lo=l.actor_id JOIN works r ON p.hi=r.actor_id AND l.item_id=r.item_id
 GROUP BY p.lo,p.hi
), scores AS (
 SELECT p.lo,p.hi,EXISTS(SELECT 1 FROM visible_names n JOIN visible_names m USING(normalized_name)
 WHERE n.actor_id=p.lo AND m.actor_id=p.hi AND n.normalized_name<>'') same_name,
 coalesce(o.shared,0) shared,coalesce(o.solo,0) solo,least(coalesce(l.n,0),coalesce(r.n,0)) smaller,
 EXISTS(SELECT 1 FROM visible_sources n JOIN visible_sources m USING(source) WHERE n.actor_id=p.lo AND m.actor_id=p.hi) same_site,
 coalesce(o.together,false) together
 FROM pairs p LEFT JOIN overlaps_by_pair o USING(lo,hi)
 LEFT JOIN totals l ON l.actor_id=p.lo LEFT JOIN totals r ON r.actor_id=p.hi
)
INSERT INTO actor_matches
 SELECT s.*,NOT same_site AND NOT together AND smaller>0 AND
 ((same_name AND solo>=3 AND shared*10>=smaller*8) OR (solo>=5 AND shared*10>=smaller*9))
 FROM scores s WHERE same_name OR (shared>0 AND NOT together AND NOT same_site);
DROP TABLE changed_roots;
