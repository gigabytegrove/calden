-- Delegated read-only Gmail API OAuth. No mailbox password is stored.
CREATE TABLE gmail_mail_config (
 singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK(singleton),
 client_id TEXT NOT NULL,
 redirect_uri TEXT NOT NULL,
 sealed_client_secret TEXT NOT NULL,
 enabled BOOLEAN NOT NULL DEFAULT FALSE,
 generation UUID NOT NULL DEFAULT gen_random_uuid(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE gmail_mail_pending (
 owner_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 state_hash TEXT NOT NULL UNIQUE,
 browser_hash TEXT NOT NULL,
 sealed_verifier TEXT NOT NULL,
 config_generation UUID NOT NULL,
 expires_at TIMESTAMPTZ NOT NULL,
 claimed BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE TABLE gmail_mail_connections (
 owner_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 sealed_refresh_token TEXT NOT NULL,
 sealed_cursor TEXT NOT NULL DEFAULT '',
 initial_since TIMESTAMPTZ NOT NULL DEFAULT now()-interval '30 days',
 enabled BOOLEAN NOT NULL DEFAULT TRUE,
 next_scan TIMESTAMPTZ NOT NULL DEFAULT now(),
 scan_token UUID NOT NULL DEFAULT gen_random_uuid(),
 last_scan TIMESTAMPTZ,
 last_error TEXT NOT NULL DEFAULT '',
 last_imported INTEGER NOT NULL DEFAULT 0 CHECK(last_imported>=0),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX gmail_mail_due ON gmail_mail_connections(next_scan) WHERE enabled;

CREATE TABLE gmail_mail_seen (
 owner_id uuid NOT NULL REFERENCES gmail_mail_connections(owner_id) ON DELETE CASCADE,
 message_id text NOT NULL,
 seen_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(owner_id,message_id)
);
