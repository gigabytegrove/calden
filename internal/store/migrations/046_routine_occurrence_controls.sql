ALTER TABLE family_routines ADD COLUMN requires_approval BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE family_routine_occurrence_controls (
 routine_id UUID NOT NULL REFERENCES family_routines(id),
 user_id UUID NOT NULL REFERENCES users(id),
 occurrence_date DATE NOT NULL,
 schedule_override TEXT NOT NULL DEFAULT 'normal' CHECK(schedule_override IN ('normal','skip','extra')),
 review_status TEXT NOT NULL DEFAULT 'pending' CHECK(review_status IN ('pending','approved','rejected')),
 review_note TEXT NOT NULL DEFAULT '',
 reviewed_by UUID REFERENCES users(id),
 reviewed_at TIMESTAMPTZ,
 updated_by UUID NOT NULL REFERENCES users(id),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(routine_id,user_id,occurrence_date)
);
CREATE INDEX family_routine_occurrence_controls_date ON family_routine_occurrence_controls(occurrence_date,routine_id);
