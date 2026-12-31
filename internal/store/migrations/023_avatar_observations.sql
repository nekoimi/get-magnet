-- Keep old local images available, but retire their retry and freshness state.
CREATE OR REPLACE VIEW image_observations AS
 SELECT true avatar,actor_id target,checked_at,succeeded_at,outcome,retry_at FROM visible_avatars
 WHERE provider IN ('gfriends','avbase')
 UNION ALL SELECT false,item_id,checked_at,succeeded_at,outcome,retry_at FROM visible_covers;
