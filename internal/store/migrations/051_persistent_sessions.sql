ALTER TABLE users ADD COLUMN session_not_before TIMESTAMPTZ;
CREATE TABLE user_sessions (
 id UUID PRIMARY KEY,
 user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 legacy_hash TEXT UNIQUE NOT NULL,
 refresh_hash TEXT NOT NULL,
 previous_refresh_hash TEXT,
 previous_refresh_until TIMESTAMPTZ,
 access_hash TEXT NOT NULL UNIQUE,
 access_expires TIMESTAMPTZ NOT NULL,
 previous_access_hash TEXT,
 previous_access_expires TIMESTAMPTZ,
 idle_expires TIMESTAMPTZ NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 revoked BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX user_sessions_user_idx ON user_sessions(user_id);
CREATE INDEX user_sessions_refresh_idx ON user_sessions(refresh_hash);
CREATE FUNCTION calden_revoke_user_sessions() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.password_hash IS DISTINCT FROM OLD.password_hash OR NEW.active IS DISTINCT FROM OLD.active THEN
   NEW.session_not_before := date_trunc('second', clock_timestamp());
   UPDATE user_sessions SET revoked=TRUE WHERE user_id=OLD.id AND NOT revoked;
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER calden_user_session_revocation BEFORE UPDATE OF password_hash,active ON users
FOR EACH ROW EXECUTE FUNCTION calden_revoke_user_sessions();
