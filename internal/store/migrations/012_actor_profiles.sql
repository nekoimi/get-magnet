-- Operator-maintained data belongs to the local identity, not a site account.
CREATE TABLE actor_profiles (
 actor_id bigint PRIMARY KEY REFERENCES actors ON DELETE CASCADE,
 romanized_name text NOT NULL DEFAULT '', kana text NOT NULL DEFAULT '',
 birthday date, birthplace text NOT NULL DEFAULT '', blood_type text NOT NULL DEFAULT '',
 height_cm numeric, weight_kg numeric, bust_cm numeric, waist_cm numeric, hip_cm numeric,
 cup text NOT NULL DEFAULT '', agency text NOT NULL DEFAULT '', debut_date date,
 activity text NOT NULL DEFAULT '', hobbies text NOT NULL DEFAULT '', skills text NOT NULL DEFAULT '',
 locked_fields text[] NOT NULL DEFAULT '{}',
 CHECK (height_cm > 0 AND weight_kg > 0 AND bust_cm > 0 AND waist_cm > 0 AND hip_cm > 0),
 CHECK (debut_date >= birthday)
);
INSERT INTO actor_profiles(actor_id,locked_fields)
 SELECT id, ARRAY['biography'] FROM actors WHERE biography<>'';
