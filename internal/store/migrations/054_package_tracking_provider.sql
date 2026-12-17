ALTER TABLE package_mail_preferences ADD COLUMN provider_tracking boolean NOT NULL DEFAULT false;
ALTER TABLE package_shipments ADD COLUMN provider_next_scan timestamptz NOT NULL DEFAULT now(),
 ADD COLUMN provider_error text NOT NULL DEFAULT '';
CREATE INDEX package_provider_due ON package_shipments(provider_next_scan) WHERE NOT archived AND status!='delivered';
CREATE TABLE package_provider_config (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 sealed_api_key text NOT NULL,
 enabled boolean NOT NULL DEFAULT false,
 generation uuid NOT NULL DEFAULT gen_random_uuid()
);
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN (
 'event_assigned','event_family','bill_review','event_confirmation','event_change_requested',
 'event_confirmation_request','event_schedule_changed','event_cancelled','care_due','care_advance','package_update'
));
ALTER TABLE member_notification_preferences DROP CONSTRAINT IF EXISTS member_notification_preferences_enabled_kinds_check;
ALTER TABLE member_notification_preferences ADD CONSTRAINT member_notification_preferences_enabled_kinds_check CHECK(enabled_kinds <@ ARRAY[
 'event_assigned','event_family','bill_review','care_due','care_advance','package_update'
]::text[]);
