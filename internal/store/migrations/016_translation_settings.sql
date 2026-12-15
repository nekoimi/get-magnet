CREATE TABLE translation_settings (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 enabled boolean NOT NULL,
 base_url text NOT NULL,
 model text NOT NULL,
 timeout_seconds integer NOT NULL CHECK (timeout_seconds BETWEEN 1 AND 300),
 encrypted_key bytea,
 revision bigint NOT NULL
);
