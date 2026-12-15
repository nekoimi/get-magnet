-- Only new films collected while following a series have an outstanding notification.
CREATE TABLE series_unread (
 series_id bigint NOT NULL REFERENCES series ON DELETE CASCADE,
 item_id bigint NOT NULL REFERENCES items ON DELETE CASCADE,
 PRIMARY KEY(series_id,item_id)
);
CREATE INDEX series_unread_item ON series_unread(item_id);
