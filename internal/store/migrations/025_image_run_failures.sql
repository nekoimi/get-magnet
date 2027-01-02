-- The displayed errors are capped. Keep every failed target across queue yields.
CREATE TABLE image_run_failures (
 run_id bigint NOT NULL REFERENCES collection_runs(id) ON DELETE CASCADE,
 target bigint NOT NULL,
 failed_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(run_id,target)
);
