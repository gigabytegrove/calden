-- Optional, disabled unless explicitly configured. Provider tokens remain encrypted.
CREATE TABLE home_assistant_config (
 singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK(singleton),
 origin TEXT NOT NULL,
 sealed_token TEXT NOT NULL,
 enabled BOOLEAN NOT NULL DEFAULT FALSE,
 generation UUID NOT NULL DEFAULT gen_random_uuid(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE home_assistant_grants (
 entity_id TEXT PRIMARY KEY,
 label TEXT NOT NULL CHECK(char_length(label) BETWEEN 1 AND 120),
 view_users UUID[] NOT NULL DEFAULT '{}',
 control_users UUID[] NOT NULL DEFAULT '{}',
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 CHECK(control_users <@ view_users)
);
