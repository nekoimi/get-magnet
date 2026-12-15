-- Historical observations don't prove which fields were actually applied.
ALTER TABLE actors ADD COLUMN profile_origins jsonb NOT NULL DEFAULT '{}';
