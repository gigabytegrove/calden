-- Database-backed attachments are included in the existing PostgreSQL backup.
-- A chore attachment belongs to one assignee on one occurrence, never the whole series.
CREATE TABLE chore_evidence (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 chore_id UUID NOT NULL,
 user_id UUID NOT NULL,
 occurrence_date DATE NOT NULL,
 uploaded_by UUID NOT NULL REFERENCES users(id),
 filename TEXT NOT NULL CHECK(char_length(filename) BETWEEN 1 AND 180),
 media_type TEXT NOT NULL CHECK(media_type IN ('image/jpeg','image/png','image/webp','application/pdf')),
 content BYTEA NOT NULL CHECK(octet_length(content) BETWEEN 1 AND 10485760),
 uploaded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 FOREIGN KEY(chore_id,user_id) REFERENCES chore_assignees(chore_id,user_id) ON DELETE CASCADE
);
CREATE INDEX chore_evidence_scope_idx ON chore_evidence(chore_id,user_id,occurrence_date,uploaded_at);
CREATE TABLE care_attachments (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 item_id UUID NOT NULL,
 occurrence_date DATE NOT NULL,
 uploaded_by UUID NOT NULL REFERENCES users(id),
 filename TEXT NOT NULL CHECK(char_length(filename) BETWEEN 1 AND 180),
 media_type TEXT NOT NULL CHECK(media_type IN ('image/jpeg','image/png','image/webp','application/pdf')),
 content BYTEA NOT NULL CHECK(octet_length(content) BETWEEN 1 AND 10485760),
 uploaded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 FOREIGN KEY(item_id,occurrence_date) REFERENCES family_care_occurrences(item_id,occurrence_date) ON DELETE CASCADE
);
CREATE INDEX care_attachments_scope_idx ON care_attachments(item_id,occurrence_date,uploaded_at);
