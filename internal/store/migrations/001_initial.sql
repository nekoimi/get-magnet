CREATE TABLE IF NOT EXISTS collection_runs (
 id bigserial PRIMARY KEY,
 started_at timestamptz NOT NULL DEFAULT now(),
 finished_at timestamptz,
 entry text NOT NULL, trigger_type text NOT NULL, status text NOT NULL,
 page integer NOT NULL DEFAULT 0, added integer NOT NULL DEFAULT 0,
 duplicates integer NOT NULL DEFAULT 0, failed integer NOT NULL DEFAULT 0,
 errors text[] NOT NULL DEFAULT '{}'
);
CREATE TABLE IF NOT EXISTS items (
 id bigserial PRIMARY KEY,
 origin text NOT NULL, path text NOT NULL, source_url text NOT NULL,
 number text NOT NULL, title text NOT NULL, actors text NOT NULL,
 links text[] NOT NULL CHECK (cardinality(links)>0),
 created_at timestamptz NOT NULL DEFAULT now(),
 run_id bigint REFERENCES collection_runs(id)
);
CREATE UNIQUE INDEX IF NOT EXISTS items_origin_number ON items(origin,number) WHERE number <> '';
CREATE UNIQUE INDEX IF NOT EXISTS items_origin_path ON items(origin,path) WHERE path <> '';
CREATE INDEX IF NOT EXISTS items_time ON items(created_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS items_run ON items(run_id);
