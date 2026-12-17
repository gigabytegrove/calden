ALTER TABLE package_mail_preferences ADD COLUMN delivery_photos boolean NOT NULL DEFAULT false;
ALTER TABLE package_mail_preferences ADD COLUMN monita_alerts boolean NOT NULL DEFAULT false;
CREATE TABLE package_delivery_photos (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 shipment_id uuid NOT NULL REFERENCES package_shipments(id) ON DELETE CASCADE,
 observed_date date NOT NULL,
 image_hash text NOT NULL,
 sealed_image text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(shipment_id,image_hash)
);
CREATE INDEX package_delivery_photo_retention ON package_delivery_photos(observed_date);
CREATE TABLE package_monita_outbox (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 owner_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 title text NOT NULL,
 message text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 attempted_at timestamptz,
 outcome text NOT NULL DEFAULT 'pending'
);
CREATE INDEX package_monita_pending ON package_monita_outbox(created_at) WHERE attempted_at IS NULL;
