-- Preserve existing manual shipments and calendar projections.
ALTER TABLE package_shipments ADD COLUMN email_observed_at timestamptz,
 ADD COLUMN delivery_window text NOT NULL DEFAULT '',
 ADD COLUMN sender_name text NOT NULL DEFAULT '';
CREATE TABLE package_mail_preferences (
 owner_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 carriers text[] NOT NULL DEFAULT ARRAY['ups','fedex','usps','amazon'],
 mail_previews boolean NOT NULL DEFAULT false
);
CREATE TABLE package_mail_previews (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 owner_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 digest_date date NOT NULL,
 image_hash text NOT NULL,
 sealed_image text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(owner_id,digest_date,image_hash)
);
ALTER TABLE microsoft_mail_connections ALTER COLUMN initial_since SET DEFAULT (now()-interval '30 days');
CREATE INDEX package_mail_previews_owner_date ON package_mail_previews(owner_id,digest_date DESC);
