ALTER TABLE items ADD COLUMN bookmarked_at timestamptz;
CREATE INDEX items_bookmarked ON items(bookmarked_at DESC, id DESC)
 WHERE bookmarked_at IS NOT NULL;
