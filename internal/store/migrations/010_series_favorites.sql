ALTER TABLE series ADD COLUMN favorited_at timestamptz;
CREATE INDEX series_favorites ON series(favorited_at DESC, id DESC)
 WHERE favorited_at IS NOT NULL;
