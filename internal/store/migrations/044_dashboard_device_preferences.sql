-- Preserve member-level defaults and add isolated browser profile overrides.
CREATE TABLE member_dashboard_device_preferences (
 user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 device_id UUID NOT NULL,
 appearance TEXT NOT NULL CHECK (appearance IN ('system','light','dark')),
 layout TEXT NOT NULL CHECK (layout IN ('standard','simple')),
 widgets JSONB NOT NULL CHECK (jsonb_typeof(widgets)='array'),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(user_id,device_id)
);
