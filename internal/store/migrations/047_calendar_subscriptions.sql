-- External feeds are isolated from household-maintained calendars.
CREATE TABLE calendar_subscriptions (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 calendar_id UUID NOT NULL UNIQUE REFERENCES calendars(id) ON DELETE CASCADE,
 created_by UUID NOT NULL REFERENCES users(id),
 school_subject_id UUID REFERENCES family_care_subjects(id) ON DELETE SET NULL,
 sealed_url TEXT NOT NULL,
 enabled BOOLEAN NOT NULL DEFAULT TRUE,
 interval_minutes INTEGER NOT NULL DEFAULT 30 CHECK(interval_minutes BETWEEN 15 AND 1440),
 etag TEXT NOT NULL DEFAULT '',
 last_modified TEXT NOT NULL DEFAULT '',
 next_sync TIMESTAMPTZ NOT NULL DEFAULT now(),
 last_sync TIMESTAMPTZ,
 last_success TIMESTAMPTZ,
 last_error TEXT NOT NULL DEFAULT '',
 sync_token UUID NOT NULL DEFAULT gen_random_uuid(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX calendar_subscriptions_due ON calendar_subscriptions(next_sync) WHERE enabled;
CREATE TABLE calendar_subscription_events (
 subscription_id UUID NOT NULL REFERENCES calendar_subscriptions(id) ON DELETE CASCADE,
 external_uid TEXT NOT NULL,
 event_hash TEXT NOT NULL,
 PRIMARY KEY(subscription_id,external_uid)
);
