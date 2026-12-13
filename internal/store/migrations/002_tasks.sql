CREATE TABLE categories (
 id bigserial PRIMARY KEY, name text UNIQUE NOT NULL CHECK (btrim(name) <> ''),
 color text NOT NULL DEFAULT '', sort_order integer NOT NULL DEFAULT 0,
 description text NOT NULL DEFAULT '', is_system boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO categories (name,color,sort_order,is_system) VALUES
 ('中文字幕','#0062ff',1,false),('无中文字幕','#00875a',2,false),('未分类','#808898',99,true);

CREATE TABLE collection_tasks (
 id bigserial PRIMARY KEY, name text NOT NULL CHECK(btrim(name) <> ''),
 source text NOT NULL, entry_url text NOT NULL, category_id bigint NOT NULL REFERENCES categories,
 max_pages integer NOT NULL CHECK(max_pages BETWEEN 1 AND 20),
 cron text NOT NULL DEFAULT '', schedule_enabled boolean NOT NULL DEFAULT false,
 remark text NOT NULL DEFAULT '', created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(), CHECK(NOT schedule_enabled OR cron <> '')
);

ALTER TABLE collection_runs
 ADD COLUMN task_id bigint REFERENCES collection_tasks ON DELETE SET NULL,
 ADD COLUMN task_name text NOT NULL DEFAULT '',
 ADD COLUMN source text NOT NULL DEFAULT '',
 ADD COLUMN category_id bigint REFERENCES categories ON DELETE SET NULL,
 ADD COLUMN category_name text NOT NULL DEFAULT '',
 ADD COLUMN max_pages integer NOT NULL DEFAULT 0,
 ADD COLUMN kind text NOT NULL DEFAULT '',
 ADD COLUMN queued_at timestamptz,
 ALTER COLUMN started_at DROP NOT NULL, ALTER COLUMN started_at DROP DEFAULT;
UPDATE collection_runs SET queued_at=started_at;
ALTER TABLE collection_runs ALTER COLUMN queued_at SET NOT NULL, ALTER COLUMN queued_at SET DEFAULT now();

ALTER TABLE items ADD COLUMN category_id bigint REFERENCES categories,
 ADD COLUMN task_id bigint REFERENCES collection_tasks ON DELETE SET NULL;

CREATE INDEX items_category_time ON items(category_id,created_at DESC,id DESC);
CREATE INDEX items_task_time ON items(task_id,created_at DESC,id DESC);
CREATE INDEX runs_task_time ON collection_runs(task_id,queued_at DESC);
CREATE INDEX runs_queue ON collection_runs(queued_at,id) WHERE status='queued';
CREATE UNIQUE INDEX runs_active_task ON collection_runs(task_id)
 WHERE task_id IS NOT NULL AND status IN ('queued','running','waiting_age');
