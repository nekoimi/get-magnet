CREATE TABLE item_metadata (
 item_id bigint PRIMARY KEY REFERENCES items ON DELETE CASCADE,
 revision bigint NOT NULL DEFAULT 0, updated_at timestamptz NOT NULL DEFAULT now(),
 title_zh text, release_date date, runtime_minutes integer CHECK(runtime_minutes>0),
 studio text,label text,directors text[],tags text[],description text,description_zh text,
 origins jsonb NOT NULL DEFAULT '{}', locks jsonb NOT NULL DEFAULT '{}',
 translated_from jsonb NOT NULL DEFAULT '{}'
);
CREATE TABLE item_metadata_sources (
 item_id bigint NOT NULL REFERENCES items ON DELETE CASCADE, provider text NOT NULL,
 work_key text NOT NULL, number text NOT NULL, url text NOT NULL, title text NOT NULL,
 fields jsonb NOT NULL, extra jsonb NOT NULL, fetched_at timestamptz NOT NULL DEFAULT now(),
 excluded boolean NOT NULL DEFAULT false, PRIMARY KEY(item_id,provider,work_key)
);
CREATE TABLE item_metadata_checks (
 item_id bigint NOT NULL REFERENCES items ON DELETE CASCADE, provider text NOT NULL,
 version int NOT NULL DEFAULT 1, status text NOT NULL, reason text NOT NULL DEFAULT '',
 checked_at timestamptz NOT NULL DEFAULT now(), failures integer NOT NULL DEFAULT 0,
 retry_at timestamptz, PRIMARY KEY(item_id,provider)
);
CREATE TABLE metadata_settings(singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 settings jsonb NOT NULL DEFAULT '{}');
INSERT INTO metadata_settings DEFAULT VALUES;
ALTER TABLE collection_runs ADD COLUMN job_data jsonb;
